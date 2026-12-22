package bdd

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	_ "modernc.org/sqlite"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
	"wonder-world/server/internal/world"
)

const defaultRecvTimeout = 3 * time.Second

// WSClient is a deterministic WebSocket test client bound to a ScenarioContext.
type WSClient struct {
	name   string
	conn   *websocket.Conn
	seq    int
	recvCh chan protocol.Envelope
	closed chan struct{}
	done   bool
}

func dialWSClient(name string, srv *httptest.Server) (*WSClient, error) {
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("dial %s for client %q: %w", wsURL, name, err)
	}
	c := &WSClient{
		name:   name,
		conn:   conn,
		recvCh: make(chan protocol.Envelope, 512),
		closed: make(chan struct{}),
	}
	go func() {
		defer close(c.closed)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env protocol.Envelope
			if err := json.Unmarshal(raw, &env); err == nil {
				c.recvCh <- env
			}
		}
	}()
	return c, nil
}

// Close closes the underlying WebSocket connection and waits for its reader goroutine to exit.
func (c *WSClient) Close() {
	if c == nil || c.done {
		return
	}
	c.done = true
	_ = c.conn.Close()
	<-c.closed
}

// Drain empties any already-buffered envelopes on this client.
func (c *WSClient) Drain() {
	if c == nil {
		return
	}
	for {
		select {
		case <-c.recvCh:
		default:
			return
		}
	}
}

// Send marshals and sends a typed JSON envelope.
func (c *WSClient) Send(msgType string, payload any) (int, error) {
	c.seq++
	raw, err := protocol.MarshalEnvelope(msgType, c.seq, payload)
	if err != nil {
		return 0, fmt.Errorf("client %q marshal %s: %w", c.name, msgType, err)
	}
	if err := c.conn.WriteMessage(websocket.TextMessage, raw); err != nil {
		return 0, fmt.Errorf("client %q write %s: %w", c.name, msgType, err)
	}
	return c.seq, nil
}

// Recv waits up to timeout for the next WebSocket envelope.
func (c *WSClient) Recv(timeout time.Duration) (protocol.Envelope, bool) {
	select {
	case env := <-c.recvCh:
		return env, true
	case <-time.After(timeout):
		return protocol.Envelope{}, false
	}
}

// ExpectType drains envelopes until one with msgType arrives or timeout expires.
func (c *WSClient) ExpectType(msgType string, timeout time.Duration) (protocol.Envelope, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		env, ok := c.Recv(time.Until(deadline))
		if !ok {
			return protocol.Envelope{}, fmt.Errorf("client %q timed out waiting for %s", c.name, msgType)
		}
		if env.Type == msgType {
			return env, nil
		}
	}
	return protocol.Envelope{}, fmt.Errorf("client %q timed out waiting for %s", c.name, msgType)
}

// ExpectTypeSeq drains envelopes until one with msgType and matching seq arrives or timeout expires.
func (c *WSClient) ExpectTypeSeq(msgType string, seq int, timeout time.Duration) (protocol.Envelope, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		env, ok := c.Recv(time.Until(deadline))
		if !ok {
			return protocol.Envelope{}, fmt.Errorf("client %q timed out waiting for %s (seq=%d)", c.name, msgType, seq)
		}
		if env.Type == msgType && env.Seq == seq {
			return env, nil
		}
	}
	return protocol.Envelope{}, fmt.Errorf("client %q timed out waiting for %s (seq=%d)", c.name, msgType, seq)
}

// AssertNoType fails if a message of forbiddenType arrives within wait.
func (c *WSClient) AssertNoType(forbiddenType string, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		env, ok := c.Recv(time.Until(deadline))
		if !ok {
			return nil
		}
		if env.Type == forbiddenType {
			return fmt.Errorf("client %q expected NO %s, but got: %s", c.name, forbiddenType, string(env.Payload))
		}
	}
	return nil
}

// AssertNoMessage verifies no message arrives within wait.
func (c *WSClient) AssertNoMessage(wait time.Duration) error {
	if env, ok := c.Recv(wait); ok {
		return fmt.Errorf("client %q expected NO message, but got %s: %s", c.name, env.Type, string(env.Payload))
	}
	return nil
}

func decodePayload[T any](env protocol.Envelope) (T, error) {
	var v T
	if err := json.Unmarshal(env.Payload, &v); err != nil {
		return v, fmt.Errorf("decode payload for %s: %w (raw: %s)", env.Type, err, string(env.Payload))
	}
	return v, nil
}

// ScenarioContext carries isolated server, SQLite WAL store, WebSocket clients, and
// intermediate scenario state for a single Gherkin scenario execution.
type ScenarioContext struct {
	T *testing.T

	dbPath  string
	dataDir string
	opts    world.Options

	gd  *data.GameData
	st  *store.Store
	w   *world.World
	srv *httptest.Server

	clients    map[string]*WSClient
	clientUser map[string]string // client alias -> account username
	clientSlot map[string]int    // client alias -> char slot
	clientChan map[string]int    // client alias -> channel ID
	snapshots  map[string]protocol.WorldSnapshot
	mapChanged map[string]protocol.MapChangedResp
	authErrs   map[string]protocol.AuthError
	authOKs    map[string]protocol.AuthLoginOK
	charCreats map[string]protocol.CharCreatedResp
	notices    map[string]protocol.Notice
	warnBatch  map[string][]protocol.Notice
	lastExp    map[string]protocol.PlayerExp
	lastDialog map[string]protocol.NpcDialogResp
	savedPos   map[string][2]float64

	// Wave 2 protocol response caches & scratchpads
	savedInt         map[string]int
	savedInt64       map[string]int64
	savedStr         map[string]string
	lastInvUpdate    map[string]protocol.InventoryUpdateResp
	lastStatsUpdate  map[string]protocol.PlayerStatsUpdateResp
	lastSkillResp    map[string]protocol.PlayerSkill
	lastQuestState   map[string]protocol.QuestStateResp
	lastJobChanged   map[string]protocol.JobChangedResp
	lastPTMission    map[string]protocol.PTMissionUpdateResp
	lastTradeState   map[string]protocol.TradeStateResp
	lastWHState      map[string]protocol.WarehouseStateResp
	lastEnchant      map[string]protocol.ItemEnchantResultResp
	lastCraft        map[string]protocol.CraftResultResp
	lastMining       map[string]protocol.MiningResultResp
	lastWhisper      map[string]protocol.ChatWhisper
	lastPartyState   map[string]protocol.PartyStateResp
	lastForumState   map[string]protocol.PartyForumStateResp
	lastFriendState  map[string]protocol.FriendStateResp
	lastFriendStatus map[string][]protocol.FriendStatusNotify
	lastGuildState   map[string]protocol.GuildStateResp
	lastPetState     map[string]protocol.PetStateResp
	lastDropPickup    protocol.DropPickupResp
	lastDropDisappear protocol.DropDisappear

	// Wave 3 protocol response caches & deterministic clock scratchpads
	lastAuctionState map[string]protocol.AuctionStateResp
	lastMailState    map[string]protocol.MailStateResp
	lastPStoreState  map[string]protocol.PStoreStateResp
	lastPvPState     map[string]protocol.PvPStateResp
	lastPvPRank      map[string]protocol.PvPRankResp
	lastGvGState     map[string]protocol.GvGStateResp
	lastMonsterBook  map[string]protocol.MonsterBookStateResp
	lastWonderPuzzle map[string]protocol.WonderPuzzleStateResp
	lastWonderGate   map[string]protocol.WonderGateStateResp
	lastMemoryStone  map[string]protocol.MemoryStoneStateResp
	lastQuickslots   map[string]protocol.PlayerQuickslotsUpdateResp
	mobMoves         map[string][]protocol.MobMove
	mobAttacks       map[string][]protocol.MobAttack
	lastDeath        map[string]protocol.PlayerDeath
	lastRevived      map[string]protocol.PlayerRevived
	rateLimitMu      sync.Mutex
	rateLimitNow     time.Time
	lastElapsed      time.Duration

	// Crypto / formula / deterministic clock / combat / drop scratchpads
	salt       string
	password   string
	argonHash  string
	baseTime   time.Time
	buffBaseT  time.Time
	baseHP     int
	hpAfter1   int
	baseMaxHP  int
	hpRegenAmt int
	mobOID     int
	lastDrop   *world.DropInstance
	lastPickup protocol.ItemStack
	lastRevMap int
	lastRevX   float64
	lastRevY   float64
	p2wIDs     []int
	statBase   data.DerivedStats
	statCosm   data.DerivedStats
}

// NewScenarioContext creates a fresh isolated context with automatic cleanup.
func NewScenarioContext(t *testing.T) *ScenarioContext {
	t.Helper()
	ctx := &ScenarioContext{
		T:                t,
		dbPath:           filepath.Join(t.TempDir(), "bdd.db"),
		dataDir:          filepath.Join("..", "..", "..", "shared", "data"),
		clients:          make(map[string]*WSClient),
		clientUser:       make(map[string]string),
		clientSlot:       make(map[string]int),
		clientChan:       make(map[string]int),
		snapshots:        make(map[string]protocol.WorldSnapshot),
		mapChanged:       make(map[string]protocol.MapChangedResp),
		authErrs:         make(map[string]protocol.AuthError),
		authOKs:          make(map[string]protocol.AuthLoginOK),
		charCreats:       make(map[string]protocol.CharCreatedResp),
		notices:          make(map[string]protocol.Notice),
		warnBatch:        make(map[string][]protocol.Notice),
		lastExp:          make(map[string]protocol.PlayerExp),
		lastDialog:       make(map[string]protocol.NpcDialogResp),
		savedPos:         make(map[string][2]float64),
		savedInt:         make(map[string]int),
		savedInt64:       make(map[string]int64),
		savedStr:         make(map[string]string),
		lastInvUpdate:    make(map[string]protocol.InventoryUpdateResp),
		lastStatsUpdate:  make(map[string]protocol.PlayerStatsUpdateResp),
		lastSkillResp:    make(map[string]protocol.PlayerSkill),
		lastQuestState:   make(map[string]protocol.QuestStateResp),
		lastJobChanged:   make(map[string]protocol.JobChangedResp),
		lastPTMission:    make(map[string]protocol.PTMissionUpdateResp),
		lastTradeState:   make(map[string]protocol.TradeStateResp),
		lastWHState:      make(map[string]protocol.WarehouseStateResp),
		lastEnchant:      make(map[string]protocol.ItemEnchantResultResp),
		lastCraft:        make(map[string]protocol.CraftResultResp),
		lastMining:       make(map[string]protocol.MiningResultResp),
		lastWhisper:      make(map[string]protocol.ChatWhisper),
		lastPartyState:   make(map[string]protocol.PartyStateResp),
		lastForumState:   make(map[string]protocol.PartyForumStateResp),
		lastFriendState:  make(map[string]protocol.FriendStateResp),
		lastFriendStatus: make(map[string][]protocol.FriendStatusNotify),
		lastGuildState:   make(map[string]protocol.GuildStateResp),
		lastPetState:     make(map[string]protocol.PetStateResp),
		lastAuctionState: make(map[string]protocol.AuctionStateResp),
		lastMailState:    make(map[string]protocol.MailStateResp),
		lastPStoreState:  make(map[string]protocol.PStoreStateResp),
		lastPvPState:     make(map[string]protocol.PvPStateResp),
		lastPvPRank:      make(map[string]protocol.PvPRankResp),
		lastGvGState:     make(map[string]protocol.GvGStateResp),
		lastMonsterBook:  make(map[string]protocol.MonsterBookStateResp),
		lastWonderPuzzle: make(map[string]protocol.WonderPuzzleStateResp),
		lastWonderGate:   make(map[string]protocol.WonderGateStateResp),
		lastMemoryStone:  make(map[string]protocol.MemoryStoneStateResp),
		lastQuickslots:   make(map[string]protocol.PlayerQuickslotsUpdateResp),
		mobMoves:         make(map[string][]protocol.MobMove),
		mobAttacks:       make(map[string][]protocol.MobAttack),
		lastDeath:        make(map[string]protocol.PlayerDeath),
		lastRevived:      make(map[string]protocol.PlayerRevived),
	}
	t.Cleanup(ctx.Shutdown)
	return ctx
}

// StartServer boots data.Load + SQLite WAL store.Open + world.New + httptest.Server.
func (c *ScenarioContext) StartServer(opts world.Options) error {
	if c.srv != nil {
		return nil
	}
	c.opts = opts
	gd, err := data.Load(c.dataDir)
	if err != nil {
		return fmt.Errorf("data.Load(%s): %w", c.dataDir, err)
	}
	st, err := store.Open(c.dbPath)
	if err != nil {
		return fmt.Errorf("store.Open(%s): %w", c.dbPath, err)
	}
	w := world.New(gd, st, opts)
	srv := httptest.NewServer(w.Handler())
	c.gd = gd
	c.st = st
	c.w = w
	c.srv = srv
	return nil
}

// EnsureAccount seeds an additional SQLite account (username/password=username) if not already present.
func (c *ScenarioContext) EnsureAccount(username string, isGM bool) error {
	if acc, code, _ := c.st.Authenticate(username, username); code == protocol.AuthCodeOK && acc != nil {
		return nil
	}
	db, err := sql.Open("sqlite", c.dbPath)
	if err != nil {
		return fmt.Errorf("open sqlite for account seed: %w", err)
	}
	defer db.Close()
	salt, err := auth.GenerateSalt()
	if err != nil {
		return err
	}
	hash := auth.HashPassword(username, salt)
	gmVal := 0
	if isGM {
		gmVal = 1
	}
	_, err = db.Exec(
		`INSERT OR IGNORE INTO accounts (username, password_hash, salt, is_gm) VALUES (?, ?, ?, ?)`,
		username, hash, salt, gmVal,
	)
	return err
}

// RestartServer closes all active clients and restarts World + Store against the same SQLite WAL dbPath.
func (c *ScenarioContext) RestartServer() error {
	for name, cl := range c.clients {
		cl.Close()
		delete(c.clients, name)
	}
	if c.w != nil {
		c.w.Close()
		c.w = nil
	}
	if c.srv != nil {
		c.srv.Close()
		c.srv = nil
	}
	if c.st != nil {
		if err := c.st.Close(); err != nil {
			return fmt.Errorf("close store before restart: %w", err)
		}
		c.st = nil
	}
	c.gd = nil
	return c.StartServer(c.opts)
}

// Shutdown tears down clients, World, httptest.Server, and SQLite Store cleanly.
func (c *ScenarioContext) Shutdown() {
	for name, cl := range c.clients {
		cl.Close()
		delete(c.clients, name)
	}
	if c.w != nil {
		c.w.Close()
		c.w = nil
	}
	if c.srv != nil {
		c.srv.Close()
		c.srv = nil
	}
	if c.st != nil {
		_ = c.st.Close()
		c.st = nil
	}
}

// Client returns an existing named WebSocket client or dials a new one.
func (c *ScenarioContext) Client(name string) (*WSClient, error) {
	if cl, ok := c.clients[name]; ok && !cl.done {
		return cl, nil
	}
	if c.srv == nil {
		return nil, fmt.Errorf("server not started before dialing client %q", name)
	}
	cl, err := dialWSClient(name, c.srv)
	if err != nil {
		return nil, err
	}
	c.clients[name] = cl
	return cl, nil
}

// DisconnectClient closes and removes a named WebSocket client.
func (c *ScenarioContext) DisconnectClient(name string) {
	if cl, ok := c.clients[name]; ok {
		cl.Close()
		delete(c.clients, name)
	}
}

// LoginCreateAndEnter performs the complete auth -> channel -> char.create -> char.select -> world.enter flow.
func (c *ScenarioContext) LoginCreateAndEnter(clientName, username, password, charName string, classID int) (protocol.WorldSnapshot, error) {
	return c.LoginCreateAndEnterOnChannel(clientName, username, password, charName, 0, classID, 1)
}

// LoginCreateAndEnterOnChannel logs in on a chosen channel and creates (if missing) + enters a character.
func (c *ScenarioContext) LoginCreateAndEnterOnChannel(clientName, username, password, charName string, slot, classID, channelID int) (protocol.WorldSnapshot, error) {
	cl, err := c.Client(clientName)
	if err != nil {
		return protocol.WorldSnapshot{}, err
	}
	c.clientUser[clientName] = username
	c.clientSlot[clientName] = slot
	c.clientChan[clientName] = channelID

	if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: username, Password: password}); err != nil {
		return protocol.WorldSnapshot{}, err
	}
	if _, err := cl.ExpectType(protocol.TypeAuthLoginOK, defaultRecvTimeout); err != nil {
		return protocol.WorldSnapshot{}, err
	}
	if _, err := cl.Send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: channelID}); err != nil {
		return protocol.WorldSnapshot{}, err
	}
	chEnv, err := cl.ExpectType(protocol.TypeChannelSelected, defaultRecvTimeout)
	if err != nil {
		return protocol.WorldSnapshot{}, err
	}
	chSel, err := decodePayload[protocol.ChannelSelectedResp](chEnv)
	if err != nil {
		return protocol.WorldSnapshot{}, err
	}
	exists := false
	for _, ch := range chSel.Characters {
		if strings.EqualFold(ch.Name, charName) {
			exists = true
			slot = ch.Slot
			c.clientSlot[clientName] = slot
			break
		}
	}
	if !exists {
		if _, err := cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{
			Slot: slot, Name: charName, ClassID: classID, Gender: 1,
		}); err != nil {
			return protocol.WorldSnapshot{}, err
		}
		env, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
		if err != nil {
			return protocol.WorldSnapshot{}, err
		}
		cr, err := decodePayload[protocol.CharCreatedResp](env)
		if err != nil || !cr.OK {
			return protocol.WorldSnapshot{}, fmt.Errorf("char.create %q failed: ok=%v err=%v resp=%+v", charName, cr.OK, err, cr)
		}
	}
	return c.SelectAndEnter(clientName, slot, charName)
}

// loginSeededAndEnter creates the character via SQLite/WS, applies mutate(ch) to SQLite WAL before entering,
// and performs full real WebSocket char.select + world.enter into mapID!
func (c *ScenarioContext) loginSeededAndEnter(clientName, username, charName string, classID, mapID int, mutate func(ch *store.Character)) error {
	if err := c.EnsureAccount(username, username == "wk3r"); err != nil {
		return err
	}
	cl, err := c.Client(clientName)
	if err != nil {
		return err
	}
	c.clientUser[clientName] = username
	c.clientSlot[clientName] = 0
	c.clientChan[clientName] = 1

	if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: username, Password: username}); err != nil {
		return err
	}
	if _, err := cl.ExpectType(protocol.TypeAuthLoginOK, defaultRecvTimeout); err != nil {
		return err
	}
	if _, err := cl.Send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1}); err != nil {
		return err
	}
	if _, err := cl.ExpectType(protocol.TypeChannelSelected, defaultRecvTimeout); err != nil {
		return err
	}
	if _, err := cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{
		Slot: 0, Name: charName, ClassID: classID, Gender: 1,
	}); err != nil {
		return err
	}
	crEnv, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
	if err != nil {
		return err
	}
	cr, err := decodePayload[protocol.CharCreatedResp](crEnv)
	if err != nil || !cr.OK || cr.Character == nil {
		return fmt.Errorf("char.create %q failed: %+v err=%v", charName, cr, err)
	}

	ch, ok := c.st.GetCharacter(cr.Character.CharID)
	if !ok {
		return fmt.Errorf("character %d not found after create", cr.Character.CharID)
	}
	if mapID > 0 {
		ch.MapID = mapID
	}
	if mutate != nil {
		mutate(ch)
	}
	ch.SyncLegacyViews()
	if err := c.st.SaveCharacter(ch); err != nil {
		return fmt.Errorf("save seeded character %q: %w", charName, err)
	}

	snap, err := c.SelectAndEnter(clientName, 0, charName)
	if err != nil {
		return err
	}
	if mapID > 0 && snap.MapID != mapID {
		return fmt.Errorf("expected seeded client %q to enter map %d, got map %d (handleWorldEnter bug?)", clientName, mapID, snap.MapID)
	}
	return nil
}

// seedCharacterAndReenter disconnects an already-in-game client, mutates its persisted SQLite WAL row,
// and reconnects it cleanly through real WebSocket auth + select + world.enter so the server reloads all state ACID!
func (c *ScenarioContext) seedCharacterAndReenter(clientName string, mutate func(ch *store.Character)) error {
	snap, ok := c.snapshots[clientName]
	if !ok {
		return fmt.Errorf("client %q has no snapshot to reenter", clientName)
	}
	username := c.clientUser[clientName]
	if username == "" {
		username = "dummy"
	}
	slot := c.clientSlot[clientName]
	chID := c.clientChan[clientName]
	if chID <= 0 {
		chID = 1
	}

	c.DisconnectClient(clientName)
	time.Sleep(60 * time.Millisecond)

	ch, exists := c.st.GetCharacter(snap.Self.CharID)
	if !exists {
		return fmt.Errorf("character %d not found in store", snap.Self.CharID)
	}
	if mutate != nil {
		mutate(ch)
	}
	ch.SyncLegacyViews()
	if err := c.st.SaveCharacter(ch); err != nil {
		return fmt.Errorf("save mutated character %q: %w", ch.Name, err)
	}

	_, err := c.LoginCreateAndEnterOnChannel(clientName, username, username, ch.Name, slot, ch.ClassID, chID)
	return err
}

// SelectAndEnter runs char.select + world.enter on an already authenticated lobby client.
func (c *ScenarioContext) SelectAndEnter(clientName string, slot int, charName string) (protocol.WorldSnapshot, error) {
	cl, err := c.Client(clientName)
	if err != nil {
		return protocol.WorldSnapshot{}, err
	}
	if _, err := cl.Send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: slot, Name: charName}); err != nil {
		return protocol.WorldSnapshot{}, err
	}
	selEnv, err := cl.ExpectType(protocol.TypeCharSelected, defaultRecvTimeout)
	if err != nil {
		return protocol.WorldSnapshot{}, err
	}
	sel, err := decodePayload[protocol.CharSelectedResp](selEnv)
	if err != nil || !sel.OK {
		return protocol.WorldSnapshot{}, fmt.Errorf("char.select %q failed: %+v err=%v", charName, sel, err)
	}
	if _, err := cl.Send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: charName}); err != nil {
		return protocol.WorldSnapshot{}, err
	}
	snapEnv, err := cl.ExpectType(protocol.TypeWorldSnapshot, defaultRecvTimeout)
	if err != nil {
		return protocol.WorldSnapshot{}, err
	}
	snap, err := decodePayload[protocol.WorldSnapshot](snapEnv)
	if err != nil {
		return protocol.WorldSnapshot{}, err
	}
	c.snapshots[clientName] = snap
	c.savedPos[clientName] = [2]float64{snap.Self.X, snap.Self.Y}
	return snap, nil
}
