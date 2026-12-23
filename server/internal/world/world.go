package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	welcomeNotice           = "Bem-vindo a Wonder World! Explore a Floresta de Elgale."
	authCodeAlreadyLoggedIn = 3
	authCodeRateLimited     = 4
)

type Options struct {
	// RespawnOverride optionally overrides mob respawn timers (useful for fast tests).
	RespawnOverride time.Duration
	// TicketTTL optionally overrides the single-use session ticket TTL (defaults to auth.DefaultTicketTTL = 30s).
	TicketTTL time.Duration
	// TickInterval optionally overrides the MapRoom simulation tick period (defaults to 100ms).
	TickInterval time.Duration
	// LoginRateLimit optionally configures the Argon2i login rate limiter (defaults to auth.RateLimitConfig{}).
	LoginRateLimit *auth.RateLimitConfig
	// EnforceAttackCadence optionally enforces canonical per-class basic-attack cooldowns server-side.
	EnforceAttackCadence bool
}

// World coordinates sessions, channels, character lifecycle, and MapRoom goroutines.
type World struct {
	gameData *data.GameData
	store    *store.Store
	tickets  *auth.TicketStore
	opts     Options

	limiterMu    sync.RWMutex
	loginLimiter *auth.LoginRateLimiter

	roomsMu       sync.RWMutex
	rooms         map[int]*MapRoom
	instanceRooms map[string]*MapRoom

	nextSessionID atomic.Int64
	nextInGameID  atomic.Int64

	mu                 sync.RWMutex
	sessions           map[int64]*Session
	onlineByUsername   map[string]*Session
	sessionsByCharID   map[int]*Session
	sessionsByCharName map[string]*Session
	sessionsByInGameID map[int]*Session
	channelLoads       map[string]int
	wg                 sync.WaitGroup

	extMu sync.Mutex
	ext   map[string]any

	hooksMu            sync.RWMutex
	disconnectHooks    []func(s *Session)
	mapChangeHooks     []func(s *Session, fromMapID, toMapID int)
	onPlayerEnterHooks []func(s *Session)
	partyExpHook       func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance, now time.Time) bool
	dropLootHook       func(room *MapRoom, killer *PlayerEntity, itemID, count int) (ownerInGameID, partyID, lootMode int)
	questKillHook      func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance)
	mobKillHooks       []func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance)

	upgrader websocket.Upgrader
}

func New(gd *data.GameData, st *store.Store, opts Options) *World {
	var rlCfg auth.RateLimitConfig
	if opts.LoginRateLimit != nil {
		rlCfg = *opts.LoginRateLimit
	}
	w := &World{
		gameData:           gd,
		store:              st,
		tickets:            auth.NewTicketStore(opts.TicketTTL),
		opts:               opts,
		loginLimiter:       auth.NewLoginRateLimiter(rlCfg),
		rooms:              make(map[int]*MapRoom, len(gd.Maps)),
		instanceRooms:      make(map[string]*MapRoom),
		sessions:           make(map[int64]*Session),
		onlineByUsername:   make(map[string]*Session),
		sessionsByCharID:   make(map[int]*Session),
		sessionsByCharName: make(map[string]*Session),
		sessionsByInGameID: make(map[int]*Session),
		channelLoads:       make(map[string]int),
		ext:                make(map[string]any),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}
	w.nextInGameID.Store(499) // First assigned InGameID is 500 (matching docs/20).

	for mapID, md := range gd.Maps {
		r := newMapRoom(md, gd, st, opts.RespawnOverride, opts.TickInterval)
		r.world = w
		w.rooms[mapID] = r
	}

	// Register subsystem lifecycle hooks (Economy/Trade, Combat/Quests, Social/Party/Friends/Guild/Pets, Wave 3).
	w.initEconomyHooks()
	w.initCombatQuestHooks()
	w.initSocial()
	w.initWave3CommerceHooks()
	w.initWave3PvPExtrasHooks()
	w.initMonsterBook()

	return w
}

// Close shuts down all active sessions (persisting character state) and stops all MapRooms.
func (w *World) Close() {
	w.mu.Lock()
	active := make([]*Session, 0, len(w.sessions))
	for _, s := range w.sessions {
		active = append(active, s)
	}
	w.mu.Unlock()

	for _, s := range active {
		w.detachFromWorld(s)
		s.Close()
	}
	w.wg.Wait()

	w.roomsMu.Lock()
	allRooms := make([]*MapRoom, 0, len(w.rooms)+len(w.instanceRooms))
	for _, r := range w.rooms {
		allRooms = append(allRooms, r)
	}
	for k, r := range w.instanceRooms {
		allRooms = append(allRooms, r)
		delete(w.instanceRooms, k)
	}
	w.roomsMu.Unlock()

	for _, r := range allRooms {
		r.Stop()
	}
}

func (w *World) MapIDs() []int {
	w.roomsMu.RLock()
	ids := make([]int, 0, len(w.rooms))
	for id := range w.rooms {
		ids = append(ids, id)
	}
	w.roomsMu.RUnlock()
	sort.Ints(ids)
	return ids
}

// Room returns the MapRoom for mapID (or nil if not loaded).
func (w *World) Room(mapID int) *MapRoom {
	w.roomsMu.RLock()
	r := w.rooms[mapID]
	w.roomsMu.RUnlock()
	return r
}

// sessionRoom resolves the active MapRoom (instanced or global) for an in-game session.
func (w *World) sessionRoom(s *Session) *MapRoom {
	room, _ := w.sessionRoomAndID(s)
	return room
}

// sessionRoomAndID resolves the active MapRoom and inGameID using a single session RLock.
func (w *World) sessionRoomAndID(s *Session) (*MapRoom, int) {
	if s == nil {
		return nil, 0
	}
	inGameID, mapID, instKey := s.InGameLocation()
	if inGameID == 0 || mapID == 0 {
		return nil, 0
	}
	return w.lookupRoomLocked(mapID, instKey), inGameID
}

func (w *World) lookupRoomLocked(mapID int, instKey string) *MapRoom {
	w.roomsMu.RLock()
	defer w.roomsMu.RUnlock()
	if instKey != "" {
		if r, ok := w.instanceRooms[instKey]; ok {
			return r
		}
	}
	return w.rooms[mapID]
}

// resolveMapData returns loaded MapData for mapID using GameData.LoadMap (preserving 300/301,
// lazily loading real canonical maps from shared/data/maps/<id>.json with footholds/portals/spawns
// + [Mission Map] portals, and falling back safely to MapsIndex synthesis in TempDir).
func (w *World) resolveMapData(mapID int) (*data.MapData, error) {
	if mapID <= 0 || (w.gameData != nil && w.gameData.IsExcludedMap(mapID)) {
		return nil, fmt.Errorf("mapa %d bloqueado ou inválido", mapID)
	}
	if w.gameData != nil {
		if md, ok, err := w.gameData.LoadMap(mapID); err != nil {
			return nil, err
		} else if ok && md != nil {
			return md, nil
		}
	}
	return nil, fmt.Errorf("mapa %d não encontrado", mapID)
}

// getOrCreateRoom returns an existing static MapRoom or lazily creates one for any valid MapsIndex mapID.
func (w *World) getOrCreateRoom(mapID int) (*MapRoom, error) {
	if mapID <= 0 || (w.gameData != nil && w.gameData.IsExcludedMap(mapID)) {
		return nil, fmt.Errorf("mapa %d bloqueado pela política anti-P2W", mapID)
	}
	w.roomsMu.RLock()
	if r, ok := w.rooms[mapID]; ok && r != nil {
		w.roomsMu.RUnlock()
		return r, nil
	}
	w.roomsMu.RUnlock()

	md, err := w.resolveMapData(mapID)
	if err != nil {
		return nil, err
	}

	w.roomsMu.Lock()
	defer w.roomsMu.Unlock()
	if r, ok := w.rooms[mapID]; ok && r != nil {
		return r, nil
	}
	r := newMapRoom(md, w.gameData, w.store, w.opts.RespawnOverride, w.opts.TickInterval)
	r.world = w
	w.rooms[mapID] = r
	return r, nil
}

// createInstanceRoom creates an isolated instanced MapRoom (e.g. [Mission Map]) keyed by instanceKey.
// When the last player leaves, OnEmpty automatically invokes destroyInstanceRoom without goroutine leaks.
func (w *World) createInstanceRoom(mapID int, instanceKey string) (*MapRoom, error) {
	instanceKey = strings.TrimSpace(instanceKey)
	if instanceKey == "" {
		return nil, errors.New("instanceKey vazio")
	}
	md, err := w.resolveMapData(mapID)
	if err != nil {
		return nil, err
	}

	w.roomsMu.Lock()
	if existing, ok := w.instanceRooms[instanceKey]; ok && existing != nil {
		w.roomsMu.Unlock()
		return existing, nil
	}
	r := newMapRoom(md, w.gameData, w.store, w.opts.RespawnOverride, w.opts.TickInterval)
	r.world = w
	r.IsInstance = true
	r.InstanceKey = instanceKey
	r.OnEmpty = func(key string) {
		w.destroyInstanceRoom(key)
	}
	w.instanceRooms[instanceKey] = r
	w.roomsMu.Unlock()
	return r, nil
}

// getInstanceRoom looks up an active instanced MapRoom by instanceKey.
func (w *World) getInstanceRoom(instanceKey string) (*MapRoom, bool) {
	w.roomsMu.RLock()
	r, ok := w.instanceRooms[instanceKey]
	w.roomsMu.RUnlock()
	return r, ok && r != nil
}

// destroyInstanceRoom removes an instanced MapRoom from the registry and stops its goroutine cleanly.
func (w *World) destroyInstanceRoom(instanceKey string) {
	w.roomsMu.Lock()
	r, ok := w.instanceRooms[instanceKey]
	if ok {
		delete(w.instanceRooms, instanceKey)
	}
	w.roomsMu.Unlock()
	if ok && r != nil {
		r.Stop()
	}
}

// --- Session lookup & subsystem extension helpers ---

func (w *World) findSessionByCharID(charID int) *Session {
	if charID <= 0 {
		return nil
	}
	w.mu.RLock()
	s := w.sessionsByCharID[charID]
	w.mu.RUnlock()
	return s
}

func (w *World) findSessionByCharName(name string) *Session {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return nil
	}
	w.mu.RLock()
	s := w.sessionsByCharName[key]
	w.mu.RUnlock()
	return s
}

func (w *World) findSessionByInGameID(inGameID int) *Session {
	if inGameID <= 0 {
		return nil
	}
	w.mu.RLock()
	s := w.sessionsByInGameID[inGameID]
	w.mu.RUnlock()
	return s
}

func (w *World) allInGameSessions() []*Session {
	w.mu.RLock()
	out := make([]*Session, 0, len(w.sessionsByInGameID))
	for _, s := range w.sessionsByInGameID {
		if s != nil && s.State() == StateInGame {
			out = append(out, s)
		}
	}
	w.mu.RUnlock()
	return out
}

func (w *World) sendError(s *Session, reqType, code, msg string) {
	if s == nil {
		return
	}
	text := msg
	if code != "" && text != "" {
		text = fmt.Sprintf("[%s:%s] %s", reqType, code, msg)
	} else if code != "" {
		text = fmt.Sprintf("[%s:%s]", reqType, code)
	}
	s.Send(protocol.TypeNotice, 0, protocol.Notice{
		Level:   "warn",
		Lines:   []string{text},
		Message: text,
	})
}

// getOrInitExt lazily initializes and caches a subsystem manager under key without coupling structs in world.go.
func (w *World) getOrInitExt(key string, init func() any) any {
	w.extMu.Lock()
	defer w.extMu.Unlock()
	if v, ok := w.ext[key]; ok {
		return v
	}
	v := init()
	w.ext[key] = v
	return v
}

func (w *World) registerDisconnectHook(fn func(s *Session)) {
	if fn == nil {
		return
	}
	w.hooksMu.Lock()
	w.disconnectHooks = append(w.disconnectHooks, fn)
	w.hooksMu.Unlock()
}

func (w *World) registerMapChangeHook(fn func(s *Session, fromMapID, toMapID int)) {
	if fn == nil {
		return
	}
	w.hooksMu.Lock()
	w.mapChangeHooks = append(w.mapChangeHooks, fn)
	w.hooksMu.Unlock()
}

func (w *World) registerPlayerEnterHook(fn func(s *Session)) {
	if fn == nil {
		return
	}
	w.hooksMu.Lock()
	w.onPlayerEnterHooks = append(w.onPlayerEnterHooks, fn)
	w.hooksMu.Unlock()
}

func (w *World) setPartyExpHook(fn func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance, now time.Time) bool) {
	w.hooksMu.Lock()
	w.partyExpHook = fn
	w.hooksMu.Unlock()
}

func (w *World) setDropLootHook(fn func(room *MapRoom, killer *PlayerEntity, itemID, count int) (ownerInGameID, partyID, lootMode int)) {
	w.hooksMu.Lock()
	w.dropLootHook = fn
	w.hooksMu.Unlock()
}

func (w *World) setQuestKillHook(fn func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance)) {
	w.hooksMu.Lock()
	w.questKillHook = fn
	w.hooksMu.Unlock()
}

// addMobKillHook appends an additional mob kill observer (e.g. MonsterBook unlock) without
// overwriting the primary quest kill hook.
func (w *World) addMobKillHook(fn func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance)) {
	if fn == nil {
		return
	}
	w.hooksMu.Lock()
	w.mobKillHooks = append(w.mobKillHooks, fn)
	w.hooksMu.Unlock()
}

// SetLoginRateLimiter replaces the active Argon2i login rate limiter (useful for deterministic tests).
func (w *World) SetLoginRateLimiter(l *auth.LoginRateLimiter) {
	w.limiterMu.Lock()
	w.loginLimiter = l
	w.limiterMu.Unlock()
}

// LoginRateLimiter returns the active Argon2i login rate limiter.
func (w *World) LoginRateLimiter() *auth.LoginRateLimiter {
	w.limiterMu.RLock()
	l := w.loginLimiter
	w.limiterMu.RUnlock()
	return l
}

// reloadPlayerCharacterFromStore reloads an online player's Character snapshot from SQLite
// after out-of-band ACID store mutations (e.g. AuctionBuy, MailClaim, PlayerStoreBuy),
// synchronizes pe.Char inside its MapRoom while preserving live position/map, recalculates
// derived stats, and pushes inventory.update + player.stats_update to the client.
func (w *World) reloadPlayerCharacterFromStore(s *Session) (*store.Character, bool) {
	if s == nil || w.store == nil {
		return nil, false
	}
	charID := s.CharID()
	if charID <= 0 {
		return nil, false
	}
	fresh, ok := w.store.GetCharacter(charID)
	if !ok || fresh == nil {
		return nil, false
	}
	room := w.sessionRoom(s)
	if room == nil {
		return fresh, false
	}

	var synced bool
	room.Do(func() {
		pe, exists := room.getPlayerBySession(s)
		if !exists || pe == nil {
			return
		}
		if pe.Char != nil {
			fresh.MapID = pe.Char.MapID
			fresh.X = pe.Char.X
			fresh.Y = pe.Char.Y
			fresh.TutorialStep = pe.Char.TutorialStep
			liveHP := pe.Char.HP
			liveMP := pe.Char.MP
			pe.Char = fresh
			room.syncPlayerDerivedLocked(pe)
			if !pe.Dead {
				if liveHP > 0 && liveHP <= pe.Char.MaxHP {
					pe.Char.HP = liveHP
				}
				if liveMP >= 0 && liveMP <= pe.Char.MaxMP {
					pe.Char.MP = liveMP
				}
			} else {
				pe.Char.HP = 0
			}
		} else {
			pe.Char = fresh
			room.syncPlayerDerivedLocked(pe)
		}

		invResp := room.buildInventoryUpdate(pe.Char)
		invResp.Reason = "sync"
		statsResp := room.buildStatsUpdate(pe)
		pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
		pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
		synced = true
	})
	return fresh, synced
}

// reloadPlayerCharacterFromStoreByCharID reloads and pushes inventory/stats sync if charID is online.
func (w *World) reloadPlayerCharacterFromStoreByCharID(charID int) (*store.Character, bool) {
	sess := w.findSessionByCharID(charID)
	if sess == nil {
		return nil, false
	}
	return w.reloadPlayerCharacterFromStore(sess)
}

func (w *World) runDisconnectHooks(s *Session) {
	w.hooksMu.RLock()
	hooks := append([]func(s *Session){}, w.disconnectHooks...)
	w.hooksMu.RUnlock()
	for _, fn := range hooks {
		func(cb func(s *Session)) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[world] recovered panic in disconnect hook: %v", rec)
				}
			}()
			cb(s)
		}(fn)
	}
}

func (w *World) runMapChangeHooks(s *Session, fromMapID, toMapID int) {
	w.hooksMu.RLock()
	hooks := append([]func(s *Session, fromMapID, toMapID int){}, w.mapChangeHooks...)
	w.hooksMu.RUnlock()
	for _, fn := range hooks {
		func(cb func(s *Session, fromMapID, toMapID int)) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[world] recovered panic in map change hook: %v", rec)
				}
			}()
			cb(s, fromMapID, toMapID)
		}(fn)
	}
}

func (w *World) runPlayerEnterHooks(s *Session) {
	w.hooksMu.RLock()
	hooks := append([]func(s *Session){}, w.onPlayerEnterHooks...)
	w.hooksMu.RUnlock()
	for _, fn := range hooks {
		func(cb func(s *Session)) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[world] recovered panic in player enter hook: %v", rec)
				}
			}()
			cb(s)
		}(fn)
	}
}

// TicketStore returns the World's single-use session TicketStore.
func (w *World) TicketStore() *auth.TicketStore {
	return w.tickets
}

// Handler returns the HTTP mux exposing /ws and /health.
func (w *World) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", w.handleHealth)
	mux.HandleFunc("/ws", w.handleWS)
	return mux
}

func (w *World) handleHealth(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(rw).Encode(map[string]any{
		"status":           "ok",
		"protocol_version": protocol.ProtocolVersion,
		"maps":             w.MapIDs(),
	})
}

func (w *World) handleWS(rw http.ResponseWriter, r *http.Request) {
	conn, err := w.upgrader.Upgrade(rw, r, nil)
	if err != nil {
		log.Printf("[ws] upgrade failed: %v", err)
		return
	}

	sid := w.nextSessionID.Add(1)
	sess := newSession(sid, conn)
	sess.SetRemoteIP(r.RemoteAddr)

	w.mu.Lock()
	w.sessions[sid] = sess
	w.mu.Unlock()

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		sess.writeLoop()
	}()
	w.wg.Add(1)
	defer w.wg.Done()
	w.readLoop(sess)
}

func (w *World) readLoop(sess *Session) {
	defer func() {
		w.onDisconnect(sess)
		sess.Close()
	}()

	sess.conn.SetReadLimit(maxMessageSize)
	_ = sess.conn.SetReadDeadline(time.Now().Add(pongWait))
	sess.conn.SetPongHandler(func(string) error {
		_ = sess.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, msgBytes, err := sess.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = sess.conn.SetReadDeadline(time.Now().Add(pongWait))

		var env protocol.Envelope
		if err := json.Unmarshal(msgBytes, &env); err != nil {
			sess.Send(protocol.TypeNotice, 0, protocol.Notice{
				Level:   "warn",
				Lines:   []string{"Pacote JSON inválido."},
				Message: "Pacote JSON inválido.",
			})
			continue
		}
		w.dispatch(sess, env)
	}
}

// onDisconnect performs atomic session cleanup on connection close (hooks + save ACID + leave room + clear active account/channel).
func (w *World) onDisconnect(sess *Session) {
	// Run subsystem disconnect hooks while session identity/room are still resolvable (e.g. cancel trade escrow, party leave, friend/guild offline).
	w.runDisconnectHooks(sess)

	w.detachFromWorld(sess)

	// Revoke any unconsumed one-time ticket bound to this session.
	if tok := sess.TakePendingTicket(); tok != "" {
		w.tickets.Consume(tok)
	}

	worldID, chanID := sess.TakeChannel()
	acc := sess.Account()
	w.mu.Lock()
	delete(w.sessions, sess.id)
	if acc != nil {
		userKey := strings.ToLower(strings.TrimSpace(acc.Username))
		if cur, ok := w.onlineByUsername[userKey]; ok && cur == sess {
			delete(w.onlineByUsername, userKey)
		}
	}
	if worldID > 0 && chanID > 0 {
		key := fmt.Sprintf("%d:%d", worldID, chanID)
		if w.channelLoads[key] > 0 {
			w.channelLoads[key]--
		}
	}
	w.mu.Unlock()

	sess.SetCharIdentity(0, "")
	sess.SetState(StateUnauth)
}

// detachFromWorld atomically removes sess from its current MapRoom, broadcasts player.leave,
// and persists the character snapshot to SQLite WAL Store (save-on-close, docs/20 §6).
func (w *World) detachFromWorld(sess *Session) {
	inGameID, mapID, instKey := sess.TakeInGameLocation()
	if inGameID == 0 || mapID == 0 {
		return
	}

	var room *MapRoom
	w.roomsMu.RLock()
	if instKey != "" {
		room = w.instanceRooms[instKey]
	}
	if room == nil {
		room = w.rooms[mapID]
	}
	w.roomsMu.RUnlock()

	charID := sess.CharID()
	charName := sess.CharName()

	if room != nil {
		if pe := room.Leave(inGameID); pe != nil {
			if err := w.store.SaveCharacter(pe.Char); err != nil {
				log.Printf("[world] save-on-close error for %s: %v", pe.Char.Name, err)
			}
			charID = pe.Char.CharID
			charName = pe.Char.Name
		}
	}

	w.mu.Lock()
	if cur, exists := w.sessionsByInGameID[inGameID]; exists && cur == sess {
		delete(w.sessionsByInGameID, inGameID)
	}
	if charID > 0 {
		if cur, exists := w.sessionsByCharID[charID]; exists && cur == sess {
			delete(w.sessionsByCharID, charID)
		}
	}
	if nameKey := strings.ToLower(strings.TrimSpace(charName)); nameKey != "" {
		if cur, exists := w.sessionsByCharName[nameKey]; exists && cur == sess {
			delete(w.sessionsByCharName, nameKey)
		}
	}
	w.mu.Unlock()

	if sess.Account() != nil {
		sess.SetState(StateLobby)
	} else {
		sess.SetState(StateUnauth)
	}
}

func (w *World) rejectOutOfState(sess *Session, env protocol.Envelope, required SessionState) {
	cur := sess.State()
	log.Printf("[session %d] fsm reject: %s in state %s (requires %s)", sess.id, env.Type, cur, required)
	switch env.Type {
	case protocol.TypeAuthLogin:
		sess.Send(protocol.TypeAuthError, env.Seq, protocol.AuthError{
			Code:    authCodeAlreadyLoggedIn,
			Reason:  "already_authenticated",
			Message: "Sessão já autenticada.",
		})
	case protocol.TypeChannelList, protocol.TypeChannelSelect, protocol.TypeChannelLeave:
		if cur == StateUnauth {
			sess.Send(protocol.TypeAuthError, env.Seq, protocol.AuthError{
				Code:    protocol.AuthCodeAccountNotExist,
				Reason:  "not_authenticated",
				Message: "Faça login antes de selecionar um canal.",
			})
		} else {
			sess.Send(protocol.TypeNotice, env.Seq, protocol.Notice{
				Level:   "warn",
				Lines:   []string{"Ação não permitida no estado atual da sessão."},
				Message: "Ação não permitida no estado atual da sessão.",
			})
		}
	case protocol.TypeCharCreate:
		sess.Send(protocol.TypeCharCreated, env.Seq, protocol.CharCreatedResp{
			OK:    false,
			Error: "Sessão fora de fase para criar personagem.",
		})
	case protocol.TypeCharDelete:
		sess.Send(protocol.TypeCharDeleted, env.Seq, protocol.CharDeletedResp{
			OK:    false,
			Error: "Sessão fora de fase para excluir personagem.",
		})
	case protocol.TypeCharSelect:
		sess.Send(protocol.TypeCharSelected, env.Seq, protocol.CharSelectedResp{
			OK:    false,
			Error: "Sessão fora de fase para selecionar personagem.",
		})
	default:
		sess.Send(protocol.TypeNotice, env.Seq, protocol.Notice{
			Level:   "warn",
			Lines:   []string{"Ação não permitida no estado atual da sessão."},
			Message: "Ação não permitida no estado atual da sessão.",
		})
	}
}

func (w *World) dispatch(sess *Session, env protocol.Envelope) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[session %d] recovered dispatch panic on %s: %v", sess.id, env.Type, rec)
		}
	}()

	state, inGameID, mapID, instKey := sess.InGameDispatchInfo()

	switch env.Type {
	case protocol.TypePing:
		var req protocol.PingPong
		_ = json.Unmarshal(env.Payload, &req)
		sess.Send(protocol.TypePong, env.Seq, req)

	case protocol.TypeAuthLogin:
		if state != StateUnauth {
			w.rejectOutOfState(sess, env, StateUnauth)
			return
		}
		w.handleAuthLogin(sess, env.Seq, env.Payload)

	case protocol.TypeChannelList:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		sess.Send(protocol.TypeChannelList, env.Seq, protocol.ChannelListResp{
			Servers: w.buildServerList(),
		})

	case protocol.TypeChannelSelect:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleChannelSelect(sess, env.Seq, env.Payload)

	case protocol.TypeChannelLeave:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleChannelLeave(sess, env.Seq)

	case protocol.TypeCharList:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleCharList(sess, env.Seq)

	case protocol.TypeCharCheckName:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleCharCheckName(sess, env.Seq, env.Payload)

	case protocol.TypeCharCreate:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleCharCreate(sess, env.Seq, env.Payload)

	case protocol.TypeCharDelete:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleCharDelete(sess, env.Seq, env.Payload)

	case protocol.TypeCharSelect:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleCharSelect(sess, env.Seq, env.Payload)

	case protocol.TypeWorldEnter:
		if state != StateLobby {
			w.rejectOutOfState(sess, env, StateLobby)
			return
		}
		w.handleWorldEnter(sess, env.Seq, env.Payload)

	case protocol.TypePlayerMove:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.PlayerMove
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleMove(inGameID, req)
				}
			}
		}

	case protocol.TypePlayerJump:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.PlayerJump
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleJump(inGameID, req)
				}
			}
		}

	case protocol.TypePlayerDash:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.PlayerDash
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleDash(inGameID, req)
				}
			}
		}

	case protocol.TypePlayerAttack:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.PlayerAttack
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleAttack(inGameID, req)
				}
			}
		}

	case protocol.TypeMapChange:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMapChangeV2(sess, env.Seq, env.Payload)

	case protocol.TypeNpcTalk:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.NpcTalkReq
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleNpcTalk(inGameID, env.Seq, req)
				}
			}
		}

	case protocol.TypeQuestAccept:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleQuestAcceptV2(sess, env.Seq, env.Payload)

	case protocol.TypeQuestComplete:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleQuestCompleteV2(sess, env.Seq, env.Payload)

	case protocol.TypeMobDamage:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.MobDamageReq
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleMobDamage(inGameID, env.Seq, req)
				}
			}
		}

	case protocol.TypeChatSend:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.ChatSendReq
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleChat(inGameID, env.Seq, req)
				}
			}
		}

	case protocol.TypeTutorialProgress:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		if inGameID > 0 && mapID > 0 {
			if room := w.lookupRoomLocked(mapID, instKey); room != nil {
				var req protocol.TutorialProgressReq
				if json.Unmarshal(env.Payload, &req) == nil {
					room.HandleTutorialProgress(inGameID, env.Seq, req)
				}
			}
		}

	// --- v1.1.0 Stats, Skills, Rest & Revive ---
	case protocol.TypePlayerAllocStat:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerAllocStat(sess, env.Seq, env.Payload)

	case protocol.TypePlayerAllocSkill:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerAllocSkill(sess, env.Seq, env.Payload)

	case protocol.TypePlayerSkill:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerSkill(sess, env.Seq, env.Payload)

	case protocol.TypePlayerRest:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerRest(sess, env.Seq, env.Payload)

	case protocol.TypePlayerRevive:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerRevive(sess, env.Seq, env.Payload)

	case protocol.TypePlayerSetQuickslot:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerSetQuickslot(sess, env.Seq, env.Payload)

	case protocol.TypePlayerOptions:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerOptions(sess, env.Seq, env.Payload)

	case protocol.TypePlayerRestart:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePlayerRestart(sess, env.Seq, env.Payload)

	// --- v1.1.0 Inventory, Drops, Shops & Warper ---
	case protocol.TypeDropPickup:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleDropPickup(sess, env.Seq, env.Payload)

	case protocol.TypeInventoryEquip:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleInventoryEquip(sess, env.Seq, env.Payload)

	case protocol.TypeInventoryUnequip:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleInventoryUnequip(sess, env.Seq, env.Payload)

	case protocol.TypeInventoryMove:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleInventoryMove(sess, env.Seq, env.Payload)

	case protocol.TypeInventoryUse:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleInventoryUse(sess, env.Seq, env.Payload)

	case protocol.TypeInventoryDrop:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleInventoryDrop(sess, env.Seq, env.Payload)

	case protocol.TypeShopBuy:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleShopBuy(sess, env.Seq, env.Payload)

	case protocol.TypeShopSell:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleShopSell(sess, env.Seq, env.Payload)

	case protocol.TypeWarperUse:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleWarperUse(sess, env.Seq, env.Payload)

	// --- v1.1.0 Quests, Job Change & PT Missions ---
	case protocol.TypeQuestAbandon:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleQuestAbandon(sess, env.Seq, env.Payload)

	case protocol.TypeJobChange:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleJobChange(sess, env.Seq, env.Payload)

	case protocol.TypePTMissionAccept:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePTMissionAccept(sess, env.Seq, env.Payload)

	case protocol.TypePTMissionComplete:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePTMissionComplete(sess, env.Seq, env.Payload)

	// --- v1.1.0 P2P Economy, Warehouse, Enchant, Craft & Mining ---
	case protocol.TypeTradeRequest:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleTradeRequest(sess, env.Seq, env.Payload)

	case protocol.TypeTradeRespond:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleTradeRespond(sess, env.Seq, env.Payload)

	case protocol.TypeTradeOffer:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleTradeOffer(sess, env.Seq, env.Payload)

	case protocol.TypeTradeLock:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleTradeLock(sess, env.Seq, env.Payload)

	case protocol.TypeTradeConfirm:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleTradeConfirm(sess, env.Seq, env.Payload)

	case protocol.TypeTradeCancel:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleTradeCancel(sess, env.Seq, env.Payload)

	case protocol.TypeWarehouseList:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleWarehouseList(sess, env.Seq, env.Payload)

	case protocol.TypeWarehouseDeposit:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleWarehouseDeposit(sess, env.Seq, env.Payload)

	case protocol.TypeWarehouseWithdraw:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleWarehouseWithdraw(sess, env.Seq, env.Payload)

	case protocol.TypeItemEnchant:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleItemEnchant(sess, env.Seq, env.Payload)

	case protocol.TypeCraftMake:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleCraftMake(sess, env.Seq, env.Payload)

	case protocol.TypeMiningGather:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMiningGather(sess, env.Seq, env.Payload)

	// --- v1.1.0 Social: Extended Chat, Party, Party Forum, Friends, Guild & Pets ---
	case protocol.TypeChatWhisper:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleChatWhisper(sess, env.Seq, env.Payload)

	case protocol.TypeChatParty:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleChatParty(sess, env.Seq, env.Payload)

	case protocol.TypeChatGuild:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleChatGuild(sess, env.Seq, env.Payload)

	case protocol.TypePartyInvite:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyInvite(sess, env.Seq, env.Payload)

	case protocol.TypePartyRespond:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyRespond(sess, env.Seq, env.Payload)

	case protocol.TypePartyLeave:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyLeave(sess, env.Seq, env.Payload)

	case protocol.TypePartyKick:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyKick(sess, env.Seq, env.Payload)

	case protocol.TypePartyTransfer:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyTransfer(sess, env.Seq, env.Payload)

	case protocol.TypePartyLootMode:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyLootMode(sess, env.Seq, env.Payload)

	case protocol.TypePartyForumPost:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyForumPost(sess, env.Seq, env.Payload)

	case protocol.TypePartyForumList:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePartyForumList(sess, env.Seq, env.Payload)

	case protocol.TypeFriendInvite:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleFriendInvite(sess, env.Seq, env.Payload)

	case protocol.TypeFriendRespond:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleFriendRespond(sess, env.Seq, env.Payload)

	case protocol.TypeFriendRemove:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleFriendRemove(sess, env.Seq, env.Payload)

	case protocol.TypeFriendBlock:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleFriendBlock(sess, env.Seq, env.Payload)

	case protocol.TypeFriendList:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleFriendList(sess, env.Seq, env.Payload)

	case protocol.TypeGuildCreate:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildCreate(sess, env.Seq, env.Payload)

	case protocol.TypeGuildInvite:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildInvite(sess, env.Seq, env.Payload)

	case protocol.TypeGuildRespond:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildRespond(sess, env.Seq, env.Payload)

	case protocol.TypeGuildLeave:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildLeave(sess, env.Seq, env.Payload)

	case protocol.TypeGuildExpel:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildExpel(sess, env.Seq, env.Payload)

	case protocol.TypeGuildPromote:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildPromote(sess, env.Seq, env.Payload)

	case protocol.TypeGuildTransfer:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildTransfer(sess, env.Seq, env.Payload)

	case protocol.TypeGuildDisband:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGuildDisband(sess, env.Seq, env.Payload)

	case protocol.TypePetSummon:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePetSummon(sess, env.Seq, env.Payload)

	case protocol.TypePetDismiss:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePetDismiss(sess, env.Seq, env.Payload)

	case protocol.TypePetFeed:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePetFeed(sess, env.Seq, env.Payload)

	case protocol.TypePetLoot:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePetLoot(sess, env.Seq, env.Payload)

	// --- v1.2.0 AuctionHouse (cross-channel, 7% fee) ---
	case protocol.TypeAuctionList:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleAuctionList(sess, env.Seq, env.Payload)

	case protocol.TypeAuctionCreate:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleAuctionCreate(sess, env.Seq, env.Payload)

	case protocol.TypeAuctionBuy:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleAuctionBuy(sess, env.Seq, env.Payload)

	case protocol.TypeAuctionCancel:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleAuctionCancel(sess, env.Seq, env.Payload)

	// --- v1.2.0 Mail Offline + ACID Attachments ---
	case protocol.TypeMailList:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMailList(sess, env.Seq, env.Payload)

	case protocol.TypeMailSend:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMailSend(sess, env.Seq, env.Payload)

	case protocol.TypeMailRead:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMailRead(sess, env.Seq, env.Payload)

	case protocol.TypeMailClaim:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMailClaim(sess, env.Seq, env.Payload)

	case protocol.TypeMailDelete:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMailDelete(sess, env.Seq, env.Payload)

	// --- v1.2.0 PlayerStore (Map 994, 0% fee) ---
	case protocol.TypePStoreOpen:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePStoreOpen(sess, env.Seq, env.Payload)

	case protocol.TypePStoreClose:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePStoreClose(sess, env.Seq, env.Payload)

	case protocol.TypePStoreList:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePStoreList(sess, env.Seq, env.Payload)

	case protocol.TypePStoreView:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePStoreView(sess, env.Seq, env.Payload)

	case protocol.TypePStoreBuy:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePStoreBuy(sess, env.Seq, env.Payload)

	// --- v1.2.0 PvP Rooms & GvG over WebSocket (ZERO UDP 11050) ---
	case protocol.TypePvPCreate:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePvPCreate(sess, env.Seq, env.Payload)

	case protocol.TypePvPJoin:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePvPJoin(sess, env.Seq, env.Payload)

	case protocol.TypePvPLeave:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePvPLeave(sess, env.Seq, env.Payload)

	case protocol.TypePvPReady:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePvPReady(sess, env.Seq, env.Payload)

	case protocol.TypePvPStart:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePvPStart(sess, env.Seq, env.Payload)

	case protocol.TypePvPHit:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePvPHit(sess, env.Seq, env.Payload)

	case protocol.TypePvPRank:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handlePvPRank(sess, env.Seq, env.Payload)

	case protocol.TypeGvGChallenge:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGvGChallenge(sess, env.Seq, env.Payload)

	case protocol.TypeGvGRespond:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleGvGRespond(sess, env.Seq, env.Payload)

	// --- v1.2.0 Classic Extra Content (MonsterBook, WonderPuzzle, WonderGate, MemoryStone) ---
	case protocol.TypeMonsterBookList:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMonsterBookList(sess, env.Seq, env.Payload)

	case protocol.TypeMonsterBookTransform:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMonsterBookTransform(sess, env.Seq, env.Payload)

	case protocol.TypeWonderPuzzleSubmit:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleWonderPuzzleSubmit(sess, env.Seq, env.Payload)

	case protocol.TypeWonderGateEnter:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleWonderGateEnter(sess, env.Seq, env.Payload)

	case protocol.TypeMemoryStoneBind:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMemoryStoneBind(sess, env.Seq, env.Payload)

	case protocol.TypeMemoryStoneUse:
		if state != StateInGame {
			w.rejectOutOfState(sess, env, StateInGame)
			return
		}
		w.handleMemoryStoneUse(sess, env.Seq, env.Payload)
	}
}

func (w *World) buildServerList() []protocol.ServerInfo {
	w.mu.RLock()
	defer w.mu.RUnlock()

	makeChannels := func(worldID int, groups []string, perGroup int) []protocol.ChannelInfo {
		chans := make([]protocol.ChannelInfo, 0, len(groups)*perGroup)
		cid := 1
		for _, g := range groups {
			for i := 1; i <= perGroup; i++ {
				key := fmt.Sprintf("%d:%d", worldID, cid)
				load := w.channelLoads[key]
				maxLoad := 100
				status := "excellent"
				if load >= 80 {
					status = "busy"
				} else if load >= 40 {
					status = "normal"
				}
				chans = append(chans, protocol.ChannelInfo{
					ChannelID: cid,
					Label:     fmt.Sprintf("CH.%s - %02d", g, i),
					Load:      load,
					MaxLoad:   maxLoad,
					Status:    status,
				})
				cid++
			}
		}
		return chans
	}

	return []protocol.ServerInfo{
		{
			WorldID:  1,
			Name:     "Windus",
			Status:   "open",
			Channels: makeChannels(1, []string{"A", "B", "C"}, 5),
		},
		{
			WorldID:  2,
			Name:     "Kadopan",
			Status:   "open",
			Channels: makeChannels(2, []string{"A"}, 5),
		},
	}
}

func (w *World) findChannel(worldID, channelID int) (worldName, channelLabel string, ok bool) {
	for _, srv := range w.buildServerList() {
		if srv.WorldID != worldID || srv.Status != "open" {
			continue
		}
		for _, ch := range srv.Channels {
			if ch.ChannelID == channelID {
				return srv.Name, ch.Label, true
			}
		}
	}
	return "", "", false
}

func (w *World) handleAuthLogin(sess *Session, seq int, raw json.RawMessage) {
	var req protocol.AuthLoginReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeAuthError, seq, protocol.AuthError{
			Code:    protocol.AuthCodeAccountNotExist,
			Reason:  "account_not_exist",
			Message: "Requisição de login inválida.",
		})
		return
	}

	// Enforce Argon2i login rate-limit BEFORE invoking VerifyPassword (docs/22 §4.2, docs/25 §7.2).
	limiter := w.LoginRateLimiter()
	remoteIP := sess.RemoteIP()
	if limiter != nil {
		if allowed, retryAfter := limiter.Allow(remoteIP, req.Username); !allowed {
			secs := int(retryAfter.Seconds())
			if secs < 1 {
				secs = 1
			}
			sess.Send(protocol.TypeAuthError, seq, protocol.AuthError{
				Code:    authCodeRateLimited,
				Reason:  "rate_limited",
				Message: fmt.Sprintf("Muitas tentativas de login. Tente novamente em %d segundos.", secs),
			})
			return
		}
	}

	acc, code, msg := w.store.Authenticate(req.Username, req.Password)
	if code != protocol.AuthCodeOK {
		if limiter != nil {
			limiter.RecordFailure(remoteIP, req.Username)
		}
		reason := "account_not_exist"
		if code == protocol.AuthCodeWrongPassword {
			reason = "wrong_password"
		}
		sess.Send(protocol.TypeAuthError, seq, protocol.AuthError{
			Code:    code,
			Reason:  reason,
			Message: msg,
		})
		return
	}
	if limiter != nil {
		limiter.RecordSuccess(remoteIP, req.Username)
	}

	// Enforce case-insensitive active session uniqueness per account (docs/22 §4.2, docs/25 §7.2).
	userKey := strings.ToLower(strings.TrimSpace(acc.Username))
	w.mu.Lock()
	if existing, active := w.onlineByUsername[userKey]; active && existing != nil && existing != sess {
		w.mu.Unlock()
		log.Printf("[session %d] rejected duplicate login for account %q (already active on session %d)", sess.id, acc.Username, existing.id)
		sess.Send(protocol.TypeAuthError, seq, protocol.AuthError{
			Code:    authCodeAlreadyLoggedIn,
			Reason:  "already_logged_in",
			Message: "Esta conta já está conectada em outra sessão.",
		})
		return
	}
	w.onlineByUsername[userKey] = sess
	w.mu.Unlock()

	sess.SetAccount(acc)
	sess.SetState(StateLobby)
	sess.Send(protocol.TypeAuthLoginOK, seq, protocol.AuthLoginOK{
		Code:      protocol.AuthCodeOK,
		AccountID: acc.ID,
		Username:  acc.Username,
		IsGM:      acc.IsGM,
		Servers:   w.buildServerList(),
	})
}

func (w *World) handleChannelSelect(sess *Session, seq int, raw json.RawMessage) {
	acc := sess.Account()
	if acc == nil {
		sess.Send(protocol.TypeAuthError, seq, protocol.AuthError{
			Code:    protocol.AuthCodeAccountNotExist,
			Reason:  "not_authenticated",
			Message: "Faça login antes de selecionar um canal.",
		})
		return
	}
	var req protocol.ChannelSelectReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	worldName, chanLabel, ok := w.findChannel(req.WorldID, req.ChannelID)
	if !ok {
		sess.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "warn",
			Lines:   []string{"Servidor ou canal inválido."},
			Message: "Servidor ou canal inválido.",
		})
		return
	}

	prevWorld, prevChan := sess.Channel()
	w.mu.Lock()
	if prevWorld > 0 && prevChan > 0 {
		prevKey := fmt.Sprintf("%d:%d", prevWorld, prevChan)
		if w.channelLoads[prevKey] > 0 {
			w.channelLoads[prevKey]--
		}
	}
	w.channelLoads[fmt.Sprintf("%d:%d", req.WorldID, req.ChannelID)]++
	w.mu.Unlock()

	sess.SetChannel(req.WorldID, req.ChannelID)
	chars := w.summarizeCharacters(acc.ID)
	sess.Send(protocol.TypeChannelSelected, seq, protocol.ChannelSelectedResp{
		WorldID:      req.WorldID,
		WorldName:    worldName,
		ChannelID:    req.ChannelID,
		ChannelLabel: chanLabel,
		MaxSlots:     store.MaxSlotsPerAccount,
		Characters:   chars,
	})
}

// handleChannelLeave handles `channel.leave` (v1.2.2): clears the session's selected channel in StateLobby,
// decrements the previous channel's load counter if one was selected, stays authenticated on the same WS
// connection, and responds with an updated `channel.list` snapshot. Safe & idempotent when no channel is selected.
func (w *World) handleChannelLeave(sess *Session, seq int) {
	if sess.Account() == nil {
		sess.Send(protocol.TypeAuthError, seq, protocol.AuthError{
			Code:    protocol.AuthCodeAccountNotExist,
			Reason:  "not_authenticated",
			Message: "Faça login antes de sair de um canal.",
		})
		return
	}

	prevWorld, prevChan := sess.TakeChannel()
	if prevWorld > 0 && prevChan > 0 {
		prevKey := fmt.Sprintf("%d:%d", prevWorld, prevChan)
		w.mu.Lock()
		if w.channelLoads[prevKey] > 0 {
			w.channelLoads[prevKey]--
		}
		w.mu.Unlock()
	}

	sess.SetSelectedChar("")
	if tok := sess.TakePendingTicket(); tok != "" {
		w.tickets.Consume(tok)
	}

	sess.Send(protocol.TypeChannelList, seq, protocol.ChannelListResp{
		Servers: w.buildServerList(),
	})
}

func (w *World) summarizeCharacters(accountID int) []protocol.CharacterSummary {
	list := w.store.ListCharacters(accountID)
	out := make([]protocol.CharacterSummary, 0, len(list))
	for _, ch := range list {
		normalizeCharacterDerived(ch, nil, false)
		out = append(out, ch.Summary())
	}
	return out
}

func (w *World) handleCharList(sess *Session, seq int) {
	acc := sess.Account()
	if acc == nil {
		return
	}
	sess.Send(protocol.TypeCharList, seq, protocol.CharListResp{
		MaxSlots:   store.MaxSlotsPerAccount,
		Characters: w.summarizeCharacters(acc.ID),
	})
}

func (w *World) handleCharCheckName(sess *Session, seq int, raw json.RawMessage) {
	var req protocol.CharCheckNameReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	avail, code, msg := w.store.CheckName(req.Name)
	sess.Send(protocol.TypeCharCheckNameResult, seq, protocol.CharCheckNameResult{
		Name:      req.Name,
		Available: avail,
		Code:      code,
		Message:   msg,
	})
}

func (w *World) handleCharCreate(sess *Session, seq int, raw json.RawMessage) {
	acc := sess.Account()
	if acc == nil {
		sess.Send(protocol.TypeCharCreated, seq, protocol.CharCreatedResp{
			OK:    false,
			Error: "Sessão não autenticada.",
		})
		return
	}
	var req protocol.CharCreateReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeCharCreated, seq, protocol.CharCreatedResp{
			OK:    false,
			Error: "Dados de criação inválidos.",
		})
		return
	}
	if w.gameData.IsExcludedJob(req.ClassID) {
		sess.Send(protocol.TypeCharCreated, seq, protocol.CharCreatedResp{
			OK:    false,
			Error: "Classe inválida ou não permitida.",
		})
		return
	}

	ch, err := w.store.CreateCharacter(acc, req, w.gameData)
	if err != nil {
		sess.Send(protocol.TypeCharCreated, seq, protocol.CharCreatedResp{
			OK:    false,
			Error: err.Error(),
		})
		return
	}

	// Align newly created character with canonical base stats, derived MaxHP/MaxMP, and EXPTable MaxExp.
	ch.Stats = data.BaseStatsForClass(ch.ClassID)
	normalizeCharacterDerived(ch, nil, true)
	if err := w.store.SaveCharacter(ch); err != nil {
		log.Printf("[world] failed to persist canonical stats for new char %s: %v", ch.Name, err)
	}

	summary := ch.Summary()
	sess.Send(protocol.TypeCharCreated, seq, protocol.CharCreatedResp{
		OK:        true,
		Character: &summary,
	})
}

func (w *World) handleCharDelete(sess *Session, seq int, raw json.RawMessage) {
	acc := sess.Account()
	if acc == nil {
		return
	}
	var req protocol.CharDeleteReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	if err := w.store.DeleteCharacter(acc.ID, req.Slot, req.Name); err != nil {
		sess.Send(protocol.TypeCharDeleted, seq, protocol.CharDeletedResp{
			OK:    false,
			Slot:  req.Slot,
			Name:  req.Name,
			Error: err.Error(),
		})
		return
	}
	// If the deleted character was currently selected on this session, revoke its pending ticket.
	if sel := sess.SelectedChar(); sel != "" && strings.EqualFold(sel, strings.TrimSpace(req.Name)) {
		sess.SetSelectedChar("")
		if tok := sess.TakePendingTicket(); tok != "" {
			w.tickets.Consume(tok)
		}
	}
	sess.Send(protocol.TypeCharDeleted, seq, protocol.CharDeletedResp{
		OK:   true,
		Slot: req.Slot,
		Name: req.Name,
	})
}

func (w *World) handleCharSelect(sess *Session, seq int, raw json.RawMessage) {
	acc := sess.Account()
	if acc == nil {
		sess.Send(protocol.TypeCharSelected, seq, protocol.CharSelectedResp{
			OK:    false,
			Error: "Sessão não autenticada.",
		})
		return
	}
	var req protocol.CharSelectReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	ch, ok := w.store.GetCharacterBySlotAndName(acc.ID, req.Slot, req.Name)
	if !ok {
		sess.Send(protocol.TypeCharSelected, seq, protocol.CharSelectedResp{
			OK:    false,
			Error: "Personagem não encontrado.",
		})
		return
	}

	// Revoke any previous unconsumed ticket before issuing a fresh single-use CSPRNG ticket.
	if prev := sess.TakePendingTicket(); prev != "" {
		w.tickets.Consume(prev)
	}
	token, err := w.tickets.Issue(acc.ID, ch.Name)
	if err != nil {
		log.Printf("[session %d] failed to issue session ticket: %v", sess.id, err)
		sess.Send(protocol.TypeCharSelected, seq, protocol.CharSelectedResp{
			OK:    false,
			Error: "Erro interno ao preparar sessão do personagem.",
		})
		return
	}

	sess.SetSelectedChar(ch.Name)
	sess.SetPendingTicket(token)
	sess.Send(protocol.TypeCharSelected, seq, protocol.CharSelectedResp{
		OK:     true,
		CharID: ch.CharID,
		Name:   ch.Name,
		MapID:  ch.MapID,
	})
}

func (w *World) handleWorldEnter(sess *Session, seq int, raw json.RawMessage) {
	acc := sess.Account()
	if acc == nil {
		return
	}
	var req protocol.WorldEnterReq
	_ = json.Unmarshal(raw, &req)

	// Consume the single-use CSPRNG ticket issued by char.select (TTL 30s).
	token := sess.TakePendingTicket()
	if token == "" {
		log.Printf("[session %d] rejected world.enter without prior char.select ticket", sess.id)
		sess.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "warn",
			Lines:   []string{"Selecione um personagem antes de entrar no mundo."},
			Message: "Selecione um personagem antes de entrar no mundo.",
		})
		return
	}
	ticket, valid := w.tickets.Consume(token)
	if !valid || ticket.AccountID != acc.ID {
		log.Printf("[session %d] rejected world.enter with invalid/expired ticket", sess.id)
		sess.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "warn",
			Lines:   []string{"Ticket de sessão inválido ou expirado. Selecione o personagem novamente."},
			Message: "Ticket de sessão inválido ou expirado. Selecione o personagem novamente.",
		})
		return
	}

	reqName := strings.TrimSpace(req.CharName)
	if reqName != "" && !strings.EqualFold(reqName, ticket.CharName) {
		log.Printf("[session %d] rejected world.enter mismatch: req=%q ticket=%q", sess.id, reqName, ticket.CharName)
		sess.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "warn",
			Lines:   []string{"Personagem solicitado não corresponde ao personagem selecionado."},
			Message: "Personagem solicitado não corresponde ao personagem selecionado.",
		})
		return
	}

	ch, ok := w.store.GetCharacterByName(acc.ID, ticket.CharName)
	if !ok {
		sess.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "warn",
			Lines:   []string{"Personagem não encontrado para entrar no mundo."},
			Message: "Personagem não encontrado para entrar no mundo.",
		})
		return
	}

	// If already in world on this session or another session with same character, cleanly detach first.
	w.detachFromWorld(sess)
	w.mu.Lock()
	oldSess := w.sessionsByCharID[ch.CharID]
	w.mu.Unlock()
	if oldSess != nil && oldSess != sess {
		w.detachFromWorld(oldSess)
		oldSess.Close()
		if refreshed, ok := w.store.GetCharacterByName(acc.ID, ticket.CharName); ok {
			ch = refreshed
		}
	}

	var room *MapRoom
	if ch.MapID > 0 && !w.gameData.IsExcludedMap(ch.MapID) && !w.gameData.IsMissionMap(ch.MapID) {
		if r, err := w.getOrCreateRoom(ch.MapID); err == nil && r != nil {
			room = r
		}
	}
	if room == nil {
		ch.MapID = 300
		room = w.Room(300)
		if room != nil {
			ch.X = room.mapData.DefaultSpawn.X
			ch.Y = room.mapData.DefaultSpawn.Y
		}
	}
	if room == nil {
		return
	}

	// Sync canonical derived stats (including equipped gear, excluding cosmetics) & EXPTable on entry.
	equipBonuses := collectEquipBonuses(ch, w.gameData)
	derived := normalizeCharacterDerivedWithEquip(ch, equipBonuses, nil, false)
	now := time.Now()

	inGameID := int(w.nextInGameID.Add(1))
	pe := &PlayerEntity{
		InGameID:       inGameID,
		IsGM:           acc.IsGM,
		Char:           ch,
		Session:        sess,
		Facing:         1,
		State:          "idle",
		Derived:        derived,
		SkillCooldowns: make(map[int]time.Time),
		Quickslots:     w.loadQuickslotsForChar(ch.CharID),
		LastHPRegenAt:  now,
		LastMPRegenAt:  now,
		Dead:           ch.HP <= 0,
		gameData:       w.gameData,
		world:          w,
	}
	applyMonsterBookBonusToPlayer(pe, w, false)
	if pe.Dead {
		pe.State = "dead"
	}

	nameKey := strings.ToLower(strings.TrimSpace(ch.Name))
	w.mu.Lock()
	w.sessionsByCharID[ch.CharID] = sess
	w.sessionsByCharName[nameKey] = sess
	w.sessionsByInGameID[inGameID] = sess
	w.mu.Unlock()
	sess.SetCharIdentity(ch.CharID, ch.Name)
	sess.SetInGameLocation(inGameID, ch.MapID, room.InstanceKey)
	sess.SetState(StateInGame)

	selfState := pe.toSelfState()
	tutStep := ch.TutorialStep
	players, npcs, drops, quests := room.Enter(pe)
	sess.Send(protocol.TypeWorldSnapshot, seq, protocol.WorldSnapshot{
		MapID:        room.mapData.MapID,
		MapName:      room.mapData.Name,
		Self:         selfState,
		Players:      players,
		NPCs:         npcs,
		Drops:        drops,
		TutorialStep: tutStep,
		Quests:       quests,
		Notice:       welcomeNotice,
	})

	// Notify subsystem enter hooks (friends online sync, guild roster, active pet hydration, etc.).
	w.runPlayerEnterHooks(sess)
}

// buildMapChangedMeta serializes authoritative map geometry, portals, and NPCs/mobs from room.MapData()
// so clients can render any canonical map (304+, 316, 890, 994, 399, etc.) directly from map.changed.
func (w *World) buildMapChangedMeta(room *MapRoom, npcs []protocol.NpcInstanceState) *protocol.MapChangedMeta {
	if room == nil {
		return nil
	}
	md := room.MapData()
	if md == nil {
		return nil
	}

	footholds := make([]protocol.MapFootholdMeta, 0, len(md.Footholds))
	for _, fh := range md.Footholds {
		footholds = append(footholds, protocol.MapFootholdMeta{
			X1:   fh.X1,
			Y1:   fh.Y1,
			X2:   fh.X2,
			Y2:   fh.Y2,
			Kind: fh.Kind,
		})
	}

	portals := make([]protocol.MapPortalMeta, 0, len(md.Portals))
	for i, p := range md.Portals {
		var destX, destY float64
		if destRoom := w.Room(p.EndID); destRoom != nil && destRoom.mapData != nil {
			destX = destRoom.mapData.DefaultSpawn.X
			destY = destRoom.mapData.DefaultSpawn.Y
		} else if w.gameData != nil {
			if destMD, ok := w.gameData.Maps[p.EndID]; ok && destMD != nil {
				destX = destMD.DefaultSpawn.X
				destY = destMD.DefaultSpawn.Y
			}
		}
		pName := p.TargetName
		if pName == "" && w.gameData != nil {
			if meta, ok := w.gameData.GetMapMeta(p.EndID); ok && meta != nil {
				pName = meta.Name
			}
		}
		isMission := p.IsMissionMap || (w.gameData != nil && w.gameData.IsMissionMap(p.EndID))
		portals = append(portals, protocol.MapPortalMeta{
			ID:           i + 1,
			Name:         pName,
			X:            p.X,
			Y:            p.Y,
			DestMapID:    p.EndID,
			DestX:        destX,
			DestY:        destY,
			QuestCond:    p.QuestCond,
			IsMissionMap: isMission,
		})
	}

	npcMetas := make([]protocol.MapNPCMeta, 0, len(npcs))
	for _, n := range npcs {
		kind := n.Role
		if kind == "" {
			if n.IsHostile {
				kind = "mob"
			} else {
				kind = "npc"
			}
		}
		npcMetas = append(npcMetas, protocol.MapNPCMeta{
			NpcID: n.NpcID,
			Name:  n.Name,
			Kind:  kind,
			X:     n.X,
			Y:     n.Y,
		})
	}

	return &protocol.MapChangedMeta{
		MapID:        md.MapID,
		Name:         md.Name,
		Width:        float64(md.Width),
		Height:       float64(md.Height),
		RespawnMapID: w.ResolveRespawnMapID(md.MapID),
		IsMissionMap: room.isMissionMap,
		Footholds:    footholds,
		Portals:      portals,
		NPCs:         npcMetas,
	}
}

// transitionPlayerToRoom moves an in-game session cleanly from its current room into targetRoom,
// firing mapChangeHooks, persisting ACID, updating session location, and sending map.changed.
func (w *World) transitionPlayerToRoom(s *Session, targetRoom *MapRoom, spawnX, spawnY float64) error {
	return w.transitionPlayerToRoomWithSeq(s, 0, targetRoom, spawnX, spawnY)
}

func (w *World) transitionPlayerToRoomWithSeq(s *Session, seq int, targetRoom *MapRoom, spawnX, spawnY float64) error {
	return w.transitionPlayerToRoomWithReason(s, seq, targetRoom, spawnX, spawnY, "", "")
}

func (w *World) transitionPlayerToRoomWithReason(s *Session, seq int, targetRoom *MapRoom, spawnX, spawnY float64, reason, vfx string) error {
	if s == nil || targetRoom == nil || targetRoom.mapData == nil {
		return errors.New("sala destino inválida")
	}
	if w.gameData != nil && w.gameData.IsExcludedMap(targetRoom.mapData.MapID) {
		return fmt.Errorf("mapa %d bloqueado pela política anti-P2W", targetRoom.mapData.MapID)
	}
	inGameID, curMapID, _ := s.InGameLocation()
	if inGameID == 0 || curMapID == 0 {
		return ErrPlayerNotInRoom
	}
	curRoom := w.sessionRoom(s)
	if curRoom == nil {
		return ErrPlayerNotInRoom
	}

	targetMapID := targetRoom.mapData.MapID
	if curMapID != targetMapID || curRoom != targetRoom {
		w.runMapChangeHooks(s, curMapID, targetMapID)
	}

	pe := curRoom.Leave(inGameID)
	if pe == nil {
		return ErrPlayerNotInRoom
	}

	if spawnX <= 0 && spawnY <= 0 {
		spawnX = targetRoom.mapData.DefaultSpawn.X
		spawnY = targetRoom.mapData.DefaultSpawn.Y
	}
	if spawnX <= 0 {
		spawnX = 150
	}
	if spawnY <= 0 {
		snappedY, _, _ := data.SnapToFoothold(targetRoom.mapData, spawnX, targetRoom.mapData.DefaultSpawn.Y)
		spawnY = snappedY
	}

	pe.Char.MapID = targetMapID
	pe.Char.X = spawnX
	pe.Char.Y = spawnY
	pe.VX = 0
	pe.VY = 0
	pe.Facing = 1
	pe.State = "idle"
	pe.interruptRestLocked()
	if targetMapID == 301 && pe.Char.TutorialStep < 7 {
		pe.Char.TutorialStep = 7
	}

	_ = w.store.SaveCharacter(pe.Char)

	destX, destY, tutStep := pe.Char.X, pe.Char.Y, pe.Char.TutorialStep
	s.SetInGameLocation(inGameID, targetMapID, targetRoom.InstanceKey)
	players, npcs, drops, _ := targetRoom.Enter(pe)

	s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{
		OK:           true,
		FromMapID:    curMapID,
		MapID:        targetMapID,
		MapName:      targetRoom.mapData.Name,
		X:            destX,
		Y:            destY,
		Players:      players,
		NPCs:         npcs,
		Drops:        drops,
		TutorialStep: tutStep,
		MapMeta:      w.buildMapChangedMeta(targetRoom, npcs),
		Reason:       reason,
		VFX:          vfx,
	})
	return nil
}

func (w *World) handleMapChange(sess *Session, seq int, raw json.RawMessage) {
	inGameID, curMapID := sess.InGameState()
	if inGameID == 0 || curMapID == 0 {
		return
	}
	var req protocol.MapChangeReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}

	curRoom := w.sessionRoom(sess)
	targetRoom := w.Room(req.TargetMapID)
	if curRoom == nil || !curRoom.HasPortalTo(req.TargetMapID) || targetRoom == nil || w.gameData.IsExcludedMap(req.TargetMapID) {
		errMsg := fmt.Sprintf("Portal inválido de mapa %d para %d.", curMapID, req.TargetMapID)
		sess.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{
			OK:        false,
			FromMapID: curMapID,
			MapID:     curMapID,
			Players:   []protocol.RemotePlayerState{},
			NPCs:      []protocol.NpcInstanceState{},
			Drops:     []protocol.DropState{},
			Error:     errMsg,
		})
		return
	}

	_ = w.transitionPlayerToRoomWithSeq(sess, seq, targetRoom, 0, 0)
}

// ResolveRespawnMapID computes the authoritative respawn destination for a map using
// MapData.RespawnMapID (or MapsIndex metadata for instanced maps), falling back to currentMapID or 300.
// It NEVER trusts any client-supplied map_id (docs/23 §4.6).
func (w *World) ResolveRespawnMapID(curMapID int) int {
	if curRoom := w.Room(curMapID); curRoom != nil && curRoom.mapData != nil {
		respID := curRoom.mapData.RespawnMapID
		if respID > 0 && !w.gameData.IsExcludedMap(respID) {
			if w.Room(respID) != nil {
				return respID
			}
			if w.gameData != nil {
				if _, ok := w.gameData.GetMapMeta(respID); ok {
					return respID
				}
			}
		}
		return curMapID
	}
	if w.gameData != nil {
		if respID := w.gameData.GetRespawnMapID(curMapID); respID > 0 && !w.gameData.IsExcludedMap(respID) {
			return respID
		}
	}
	if w.Room(300) != nil {
		return 300
	}
	return curMapID
}

// RevivePlayer performs an authoritative server-side revive for a dead player (HP == 0).
// Destination map is derived exclusively from MapData.RespawnMapID (fallback to current map / 300).
// Restores HP/MP to 100%, persists ACID to SQLite WAL, and teleports the player cleanly.
func (w *World) RevivePlayer(inGameID int) (destMapID int, destX, destY float64, err error) {
	sess := w.findSessionByInGameID(inGameID)
	if sess == nil || sess.State() != StateInGame {
		return 0, 0, 0, ErrPlayerNotInRoom
	}
	_, curMapID, _ := sess.InGameLocation()
	curRoom := w.sessionRoom(sess)
	if curRoom == nil || curMapID == 0 {
		return 0, 0, 0, ErrPlayerNotInRoom
	}

	snap, ok := curRoom.PlayerSnapshot(inGameID)
	if !ok {
		return 0, 0, 0, ErrPlayerNotInRoom
	}
	if !snap.Dead && snap.Char.HP > 0 {
		return 0, 0, 0, ErrPlayerNotDead
	}

	destMapID = w.ResolveRespawnMapID(curMapID)
	targetRoom := w.Room(destMapID)
	if targetRoom == nil {
		var rErr error
		targetRoom, rErr = w.getOrCreateRoom(destMapID)
		if rErr != nil || targetRoom == nil {
			return 0, 0, 0, errors.New("mapa de respawn indisponível")
		}
	}

	spawnX := targetRoom.mapData.DefaultSpawn.X
	spawnY := targetRoom.mapData.DefaultSpawn.Y
	if spawnX <= 0 {
		spawnX = 150
	}
	snappedY, _, _ := data.SnapToFoothold(targetRoom.mapData, spawnX, spawnY)
	if spawnY <= 0 {
		spawnY = snappedY
	}

	if destMapID != curMapID || curRoom != targetRoom {
		w.runMapChangeHooks(sess, curMapID, destMapID)
		pe := curRoom.Leave(inGameID)
		if pe == nil {
			return 0, 0, 0, ErrPlayerNotInRoom
		}
		pe.Dead = false
		pe.State = "idle"
		pe.VX = 0
		pe.VY = 0
		pe.Facing = 1
		pe.Char.MapID = destMapID
		pe.Char.X = spawnX
		pe.Char.Y = spawnY
		pe.Derived = normalizeCharacterDerivedWithEquip(pe.Char, collectEquipBonuses(pe.Char, w.gameData), pe.collectBuffBonuses(), true)
		applyMonsterBookBonusToPlayer(pe, w, true)
		_ = w.store.SaveCharacter(pe.Char)

		destX, destY = pe.Char.X, pe.Char.Y
		tutStep := pe.Char.TutorialStep
		sess.SetInGameLocation(inGameID, destMapID, targetRoom.InstanceKey)
		players, npcs, drops, _ := targetRoom.Enter(pe)
		sess.Send(protocol.TypeMapChanged, 0, protocol.MapChangedResp{
			OK:           true,
			FromMapID:    curMapID,
			MapID:        targetRoom.mapData.MapID,
			MapName:      targetRoom.mapData.Name,
			X:            destX,
			Y:            destY,
			Players:      players,
			NPCs:         npcs,
			Drops:        drops,
			TutorialStep: tutStep,
			MapMeta:      w.buildMapChangedMeta(targetRoom, npcs),
		})
		return destMapID, destX, destY, nil
	}

	// Same-map revive executed atomically inside curRoom.
	var (
		players []protocol.RemotePlayerState
		npcs    []protocol.NpcInstanceState
		drops   []protocol.DropState
		tutStep int
		revErr  error
	)
	curRoom.Do(func() {
		pe, exists := curRoom.players[inGameID]
		if !exists {
			revErr = ErrPlayerNotInRoom
			return
		}
		if !pe.Dead && pe.Char.HP > 0 {
			revErr = ErrPlayerNotDead
			return
		}
		pe.Dead = false
		pe.State = "idle"
		pe.VX = 0
		pe.VY = 0
		pe.Facing = 1
		pe.Char.X = spawnX
		pe.Char.Y = spawnY
		pe.Derived = normalizeCharacterDerivedWithEquip(pe.Char, collectEquipBonuses(pe.Char, curRoom.gameData), pe.collectBuffBonuses(), true)
		applyMonsterBookBonusToPlayer(pe, curRoom.world, true)
		_ = curRoom.store.SaveCharacter(pe.Char)

		destX, destY = pe.Char.X, pe.Char.Y
		tutStep = pe.Char.TutorialStep
		players = curRoom.snapshotOthers(pe.InGameID)
		npcs = curRoom.snapshotNPCs()
		drops = curRoom.snapshotDrops()

		curRoom.broadcastExcept(pe.InGameID, protocol.TypePlayerMove, protocol.PlayerMove{
			InGameID: pe.InGameID,
			X:        pe.Char.X,
			Y:        pe.Char.Y,
			VX:       0,
			VY:       0,
			Facing:   pe.Facing,
			State:    "idle",
			IsSit:    false,
		})
	})
	if revErr != nil {
		return 0, 0, 0, revErr
	}
	sess.Send(protocol.TypeMapChanged, 0, protocol.MapChangedResp{
		OK:           true,
		FromMapID:    curMapID,
		MapID:        curRoom.mapData.MapID,
		MapName:      curRoom.mapData.Name,
		X:            destX,
		Y:            destY,
		Players:      players,
		NPCs:         npcs,
		Drops:        drops,
		TutorialStep: tutStep,
		MapMeta:      w.buildMapChangedMeta(curRoom, npcs),
	})
	return destMapID, destX, destY, nil
}

// handlePlayerOptions handles `player.options` (Game_Options op 74): clamps 6-step audio levels
// to [0..5], stores the 7 classic social-refusal flags on the session, and echoes an ok=true ack.
func (w *World) handlePlayerOptions(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PlayerOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &req); err != nil {
			okFalse := false
			sess.Send(protocol.TypePlayerOptions, seq, protocol.PlayerOptions{
				OK:    &okFalse,
				Error: "Pedido de opções de jogo inválido.",
			})
			return
		}
	} else {
		req = sess.Options()
	}
	if req.BgmLevel < 0 {
		req.BgmLevel = 0
	} else if req.BgmLevel > 5 {
		req.BgmLevel = 5
	}
	if req.SfxLevel < 0 {
		req.SfxLevel = 0
	} else if req.SfxLevel > 5 {
		req.SfxLevel = 5
	}
	req.OK = nil
	req.Error = ""
	sess.SetOptions(req)

	okTrue := true
	ack := req
	ack.OK = &okTrue
	sess.Send(protocol.TypePlayerOptions, seq, ack)
}

// handlePlayerRestart handles `player.restart` (Player_Restart op 73, v1.2.2):
// atomically runs disconnect hooks (trade escrow cancel, etc.), saves character ACID, leaves MapRoom
// (broadcasting player.leave), transitions StateInGame -> StateLobby on the same WebSocket,
// and replies with `char.list` ("char_select", default) or decrements channel load & replies `channel.list` ("channel").
func (w *World) handlePlayerRestart(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PlayerRestartReq
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &req)
	}
	target := strings.ToLower(strings.TrimSpace(req.Target))
	if target != "channel" {
		target = "char_select"
	}

	// Cancel active trade/subsystems while session identity & room are still resolvable.
	w.runDisconnectHooks(sess)
	// Leave MapRoom (broadcasts player.leave), save character ACID, and remove from in-game indexes.
	w.detachFromWorld(sess)

	// Clear character selection / ticket and transition cleanly to StateLobby keeping WS & account alive.
	sess.SetSelectedChar("")
	if tok := sess.TakePendingTicket(); tok != "" {
		w.tickets.Consume(tok)
	}
	sess.SetCharIdentity(0, "")
	sess.SetState(StateLobby)

	if target == "channel" {
		prevWorld, prevChan := sess.TakeChannel()
		if prevWorld > 0 && prevChan > 0 {
			prevKey := fmt.Sprintf("%d:%d", prevWorld, prevChan)
			w.mu.Lock()
			if w.channelLoads[prevKey] > 0 {
				w.channelLoads[prevKey]--
			}
			w.mu.Unlock()
		}
		sess.Send(protocol.TypeChannelList, seq, protocol.ChannelListResp{
			Servers: w.buildServerList(),
		})
		return
	}

	acc := sess.Account()
	var chars []protocol.CharacterSummary
	if acc != nil {
		chars = w.summarizeCharacters(acc.ID)
	} else {
		chars = []protocol.CharacterSummary{}
	}
	sess.Send(protocol.TypeCharList, seq, protocol.CharListResp{
		MaxSlots:   store.MaxSlotsPerAccount,
		Characters: chars,
	})
}
