package world

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	pvpGvGExtKey          = "wave3:pvp_gvg"
	pvpMinPlayers         = 2
	pvpMaxPlayers         = 8
	pvpMaxTitleRunes      = 64
	pvpDefaultPointsDelta = 25
	pvpMinHitDamage       = 5
	gvgDefaultTargetScore = 3
)

type pvpParticipant struct {
	CharID      int
	InGameID    int
	Name        string
	ClassID     int
	Level       int
	HP          int
	MaxHP       int
	Ready       bool
	Team        int
	Alive       bool
	Kills       int
	Deaths      int
	Damage      int
	ReturnMapID int
	ReturnX     float64
	ReturnY     float64
}

type pvpRoom struct {
	RoomID      int64
	Title       string
	Password    string
	HostCharID  int
	MaxPlayers  int
	Mode        string
	Status      string
	ArenaMapID  int
	InstanceKey string
	Players     []*pvpParticipant
	CreatedAt   time.Time
}

type gvgParticipant struct {
	CharID      int
	InGameID    int
	Name        string
	GuildID     int
	Alive       bool
	Kills       int
	Deaths      int
	Damage      int
	ReturnMapID int
	ReturnX     float64
	ReturnY     float64
}

type gvgMatch struct {
	MatchID       int64
	GuildAID      int
	GuildBID      int
	ScoreA        int
	ScoreB        int
	TargetScore   int
	Status        string
	WinnerGuildID int
	ArenaMapID    int
	InstanceKey   string
	Participants  []*gvgParticipant
	CreatedAt     time.Time
}

type restoreTarget struct {
	CharID      int
	InGameID    int
	ReturnMapID int
	ReturnX     float64
	ReturnY     float64
}

// PvPManager coordinates authoritative WebSocket-only PvP Rooms (map 989, 24 classic ranks)
// and World-scoped GvG matches (map 991) without any legacy UDP 11050 transport.
// Locking discipline: NEVER invoke MapRoom.Do, transitionPlayerToRoom, store.*, or Session.Send while holding pm.mu.
type PvPManager struct {
	mu             sync.Mutex
	nextRoomID     atomic.Int64
	nextGvGMatchID atomic.Int64

	rooms       map[int64]*pvpRoom
	charToRoom  map[int]int64
	gvgMatches  map[int64]*gvgMatch
	guildToGvG  map[int]int64
	charToGvG   map[int]int64
}

func (w *World) pvpManager() *PvPManager {
	return w.getOrInitExt(pvpGvGExtKey, func() any {
		return &PvPManager{
			rooms:      make(map[int64]*pvpRoom),
			charToRoom: make(map[int]int64),
			gvgMatches: make(map[int64]*gvgMatch),
			guildToGvG: make(map[int]int64),
			charToGvG:  make(map[int]int64),
		}
	}).(*PvPManager)
}

func (pm *PvPManager) isCharInActiveMatch(charID int) bool {
	if charID <= 0 {
		return false
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if rid, ok := pm.charToRoom[charID]; ok {
		if r := pm.rooms[rid]; r != nil && r.Status == protocol.PvPStatusInProgress {
			return true
		}
	}
	if mid, ok := pm.charToGvG[charID]; ok {
		if m := pm.gvgMatches[mid]; m != nil && m.Status == protocol.GvGStatusInProgress {
			return true
		}
	}
	return false
}

// ActivePvPRoomCount returns the number of currently tracked PvP rooms (helper for diagnostics/tests).
func (w *World) ActivePvPRoomCount() int {
	pm := w.pvpManager()
	pm.mu.Lock()
	n := len(pm.rooms)
	pm.mu.Unlock()
	return n
}

// ActiveGvGMatchCount returns the number of currently tracked GvG matches (helper for diagnostics/tests).
func (w *World) ActiveGvGMatchCount() int {
	pm := w.pvpManager()
	pm.mu.Lock()
	n := len(pm.gvgMatches)
	pm.mu.Unlock()
	return n
}

func clonePvPRoomStateLocked(r *pvpRoom) *protocol.PvPRoomState {
	if r == nil {
		return nil
	}
	players := make([]protocol.PvPPlayerState, 0, len(r.Players))
	for _, p := range r.Players {
		players = append(players, protocol.PvPPlayerState{
			CharID:   p.CharID,
			InGameID: p.InGameID,
			Name:     p.Name,
			ClassID:  p.ClassID,
			Level:    p.Level,
			HP:       p.HP,
			MaxHP:    p.MaxHP,
			Ready:    p.Ready,
			Team:     p.Team,
		})
	}
	return &protocol.PvPRoomState{
		RoomID:      r.RoomID,
		Title:       r.Title,
		HasPassword: r.Password != "",
		HostCharID:  r.HostCharID,
		MaxPlayers:  r.MaxPlayers,
		Mode:        r.Mode,
		Status:      r.Status,
		ArenaMapID:  r.ArenaMapID,
		Players:     players,
	}
}

func clonePvPScoresLocked(r *pvpRoom) []protocol.PvPScoreEntry {
	if r == nil {
		return nil
	}
	scores := make([]protocol.PvPScoreEntry, 0, len(r.Players))
	for _, p := range r.Players {
		scores = append(scores, protocol.PvPScoreEntry{
			CharID:   p.CharID,
			InGameID: p.InGameID,
			Name:     p.Name,
			Kills:    p.Kills,
			Deaths:   p.Deaths,
			Damage:   p.Damage,
		})
	}
	return scores
}

func pvpParticipantCharIDsLocked(r *pvpRoom) []int {
	if r == nil {
		return nil
	}
	ids := make([]int, 0, len(r.Players))
	for _, p := range r.Players {
		ids = append(ids, p.CharID)
	}
	return ids
}

func findPvPParticipantLocked(r *pvpRoom, charID int) (*pvpParticipant, int) {
	if r == nil {
		return nil, -1
	}
	for i, p := range r.Players {
		if p.CharID == charID {
			return p, i
		}
	}
	return nil, -1
}

func findPvPParticipantByInGameLocked(r *pvpRoom, inGameID int) *pvpParticipant {
	if r == nil {
		return nil
	}
	for _, p := range r.Players {
		if p.InGameID == inGameID {
			return p
		}
	}
	return nil
}

func assignPvPTeamLocked(r *pvpRoom) int {
	switch r.Mode {
	case protocol.PvPModeFFA:
		return 0
	default: // duel, team
		t1, t2 := 0, 0
		for _, p := range r.Players {
			if p.Team == 1 {
				t1++
			} else if p.Team == 2 {
				t2++
			}
		}
		if t1 <= t2 {
			return 1
		}
		return 2
	}
}

func (w *World) capturePlayerParticipantMeta(sess *Session) (pvpParticipant, bool) {
	if sess == nil || sess.State() != StateInGame {
		return pvpParticipant{}, false
	}
	room, inGameID := w.sessionRoomAndID(sess)
	if room == nil || inGameID <= 0 {
		return pvpParticipant{}, false
	}
	snap, ok := room.PlayerSnapshot(inGameID)
	if !ok || snap.Char == nil {
		return pvpParticipant{}, false
	}
	retMapID := snap.Char.MapID
	retX := snap.Char.X
	retY := snap.Char.Y
	if room.IsInstance || retMapID == protocol.MapIDPvPArena || retMapID == protocol.MapIDGvGArena || (w.gameData != nil && w.gameData.IsExcludedMap(retMapID)) {
		retMapID = w.safeReturnMapID(retMapID)
		retX = 0
		retY = 0
	}
	return pvpParticipant{
		CharID:      snap.Char.CharID,
		InGameID:    inGameID,
		Name:        snap.Char.Name,
		ClassID:     snap.Char.ClassID,
		Level:       snap.Char.Level,
		HP:          snap.Char.HP,
		MaxHP:       snap.Char.MaxHP,
		Alive:       !snap.Dead && snap.Char.HP > 0,
		ReturnMapID: retMapID,
		ReturnX:     retX,
		ReturnY:     retY,
	}, true
}

func (w *World) safeReturnMapID(candidate int) int {
	if candidate > 0 &&
		candidate != protocol.MapIDPvPArena &&
		candidate != protocol.MapIDGvGArena &&
		(w.gameData == nil || (!w.gameData.IsExcludedMap(candidate) && !w.gameData.IsMissionMap(candidate))) {
		if _, err := w.getOrCreateRoom(candidate); err == nil {
			return candidate
		}
	}
	if _, err := w.getOrCreateRoom(protocol.MapIDPvPLobby); err == nil {
		return protocol.MapIDPvPLobby
	}
	return 300
}

func (w *World) sendPvPStateToMembers(charIDs []int, resp protocol.PvPStateResp, actorCharID, actorSeq int) {
	if len(charIDs) == 0 {
		return
	}
	var sessBuf [pvpMaxPlayers]*Session
	var sessions []*Session
	if len(charIDs) <= len(sessBuf) {
		sessions = sessBuf[:len(charIDs)]
	} else {
		sessions = make([]*Session, len(charIDs))
	}

	var (
		actorSess  *Session
		otherCount int
	)
	w.mu.RLock()
	for i, cid := range charIDs {
		s := w.sessionsByCharID[cid]
		if s == nil {
			continue
		}
		if cid == actorCharID && actorSeq != 0 {
			actorSess = s
		} else {
			sessions[i] = s
			otherCount++
		}
	}
	w.mu.RUnlock()

	if actorSess != nil && actorSess.State() == StateInGame {
		actorSess.Send(protocol.TypePvPState, actorSeq, resp)
	}
	if otherCount == 0 {
		return
	}
	otherRaw, err := protocol.MarshalEnvelope(protocol.TypePvPState, 0, resp)
	if err != nil {
		return
	}
	for _, s := range sessions {
		if s != nil && s.State() == StateInGame {
			s.SendRaw(otherRaw)
		}
	}
}

func (w *World) sendGvGStateToChars(charIDs []int, resp protocol.GvGStateResp, actorCharID, actorSeq int) {
	if len(charIDs) == 0 {
		return
	}
	seen := make(map[int]struct{}, len(charIDs))
	targets := make([]*Session, 0, len(charIDs))
	var actorSess *Session

	w.mu.RLock()
	for _, cid := range charIDs {
		if _, dup := seen[cid]; dup {
			continue
		}
		seen[cid] = struct{}{}
		s := w.sessionsByCharID[cid]
		if s == nil {
			continue
		}
		if cid == actorCharID && actorSeq != 0 {
			actorSess = s
		} else {
			targets = append(targets, s)
		}
	}
	w.mu.RUnlock()

	if actorSess != nil && actorSess.State() == StateInGame {
		actorSess.Send(protocol.TypeGvGState, actorSeq, resp)
	}
	if len(targets) == 0 {
		return
	}
	otherRaw, err := protocol.MarshalEnvelope(protocol.TypeGvGState, 0, resp)
	if err != nil {
		return
	}
	for _, s := range targets {
		if s != nil && s.State() == StateInGame {
			s.SendRaw(otherRaw)
		}
	}
}

// restoreAndExitArena resets full HP/MP for each target (skipping skipCharID, e.g. a disconnecting session)
// and transitions them safely back to their return map, then cleans up empty arena instances.
func (w *World) restoreAndExitArena(instanceKey string, targets []restoreTarget, skipCharID int) {
	arenaRoom, _ := w.getInstanceRoom(instanceKey)

	for _, t := range targets {
		if t.CharID == skipCharID {
			continue
		}
		s := w.findSessionByCharID(t.CharID)
		if s == nil || s.State() != StateInGame {
			continue
		}
		if arenaRoom != nil {
			var statsResp protocol.PlayerStatsUpdateResp
			var hasStats bool
			arenaRoom.Do(func() {
				pe, ok := arenaRoom.players[t.InGameID]
				if !ok || pe.Char == nil {
					return
				}
				pe.Dead = false
				pe.State = "idle"
				pe.Char.HP = pe.Char.MaxHP
				pe.Char.MP = pe.Char.MaxMP
				_ = arenaRoom.store.SaveCharacter(pe.Char)
				statsResp = arenaRoom.buildStatsUpdate(pe)
				hasStats = true
			})
			if hasStats {
				s.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
			}
		}

		retMapID := w.safeReturnMapID(t.ReturnMapID)
		retRoom, err := w.getOrCreateRoom(retMapID)
		if err != nil || retRoom == nil {
			retRoom = w.Room(300)
		}
		if retRoom != nil {
			_ = w.transitionPlayerToRoom(s, retRoom, t.ReturnX, t.ReturnY)
		}
	}

	if instanceKey != "" {
		if remRoom, exists := w.getInstanceRoom(instanceKey); exists && remRoom != nil {
			var remaining int
			remRoom.Do(func() {
				remaining = len(remRoom.players)
			})
			if remaining == 0 {
				w.destroyInstanceRoom(instanceKey)
			}
		}
	}
}

func (w *World) calcAuthoritativePvPDamage(attackerPE, targetPE *PlayerEntity, skillID int) int {
	baseDmg, _ := calcDamage(attackerPE)
	if skillID > 0 && attackerPE.Char != nil {
		if lvl := attackerPE.Char.Skills[skillID]; lvl > 0 {
			baseDmg += 5 + lvl*3
		}
	}
	def := targetPE.Derived.PhysDef / 4
	if data.ResolveJob1(attackerPE.Char.ClassID) == 2 {
		def = targetPE.Derived.ElemDef / 4
	}
	dmg := baseDmg - def
	if dmg < pvpMinHitDamage {
		dmg = pvpMinHitDamage
	}
	return dmg
}

// --- PvP Handlers (100% WebSocket-only, ZERO UDP 11050) ---

func (w *World) handlePvPCreate(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PvPCreateReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Requisição de criação de sala PvP inválida.",
		})
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Informe um título para a sala PvP.",
		})
		return
	}
	if utf8.RuneCountInString(title) > pvpMaxTitleRunes {
		title = string([]rune(title)[:pvpMaxTitleRunes])
	}

	maxPlayers := req.MaxPlayers
	if maxPlayers == 0 {
		maxPlayers = pvpMinPlayers
	}
	if maxPlayers < pvpMinPlayers || maxPlayers > pvpMaxPlayers {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: fmt.Sprintf("Capacidade inválida para sala PvP (use %d a %d jogadores).", pvpMinPlayers, pvpMaxPlayers),
		})
		return
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = protocol.PvPModeDuel
	}
	switch mode {
	case protocol.PvPModeDuel, protocol.PvPModeFFA, protocol.PvPModeTeam:
	default:
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Modo PvP inválido (use duel, ffa ou team).",
		})
		return
	}

	meta, ok := w.capturePlayerParticipantMeta(sess)
	if !ok {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Jogador não está em um mapa ativo.",
		})
		return
	}

	pm := w.pvpManager()
	pm.mu.Lock()
	if _, inRoom := pm.charToRoom[meta.CharID]; inRoom {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você já está em uma sala PvP.",
		})
		return
	}
	if _, inGvG := pm.charToGvG[meta.CharID]; inGvG {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você já está em uma partida GvG.",
		})
		return
	}

	roomID := pm.nextRoomID.Add(1)
	hostPart := meta
	hostPart.Ready = false
	room := &pvpRoom{
		RoomID:     roomID,
		Title:      title,
		Password:   req.Password,
		HostCharID: hostPart.CharID,
		MaxPlayers: maxPlayers,
		Mode:       mode,
		Status:     protocol.PvPStatusWaiting,
		ArenaMapID: protocol.MapIDPvPArena,
		CreatedAt:  time.Now(),
	}
	hostPart.Team = assignPvPTeamLocked(room)
	room.Players = []*pvpParticipant{&hostPart}
	pm.rooms[roomID] = room
	pm.charToRoom[hostPart.CharID] = roomID

	roomState := clonePvPRoomStateLocked(room)
	pm.mu.Unlock()

	sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
		OK:     true,
		Event:  "created",
		Room:   roomState,
		Status: protocol.PvPStatusWaiting,
	})
}

func (w *World) handlePvPJoin(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PvPJoinReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Requisição para entrar na sala PvP inválida.",
		})
		return
	}

	meta, ok := w.capturePlayerParticipantMeta(sess)
	if !ok {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Jogador não está em um mapa ativo.",
		})
		return
	}

	pm := w.pvpManager()
	pm.mu.Lock()
	if _, inRoom := pm.charToRoom[meta.CharID]; inRoom {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você já está em uma sala PvP.",
		})
		return
	}
	if _, inGvG := pm.charToGvG[meta.CharID]; inGvG {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você já está em uma partida GvG.",
		})
		return
	}

	room, exists := pm.rooms[req.RoomID]
	if !exists || room == nil {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Sala PvP não encontrada.",
		})
		return
	}
	if room.Status != protocol.PvPStatusWaiting {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Esta sala PvP já iniciou ou foi encerrada.",
		})
		return
	}
	if len(room.Players) >= room.MaxPlayers {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "A sala PvP está lotada.",
		})
		return
	}
	if room.Password != "" {
		if len(req.Password) != len(room.Password) || subtle.ConstantTimeCompare([]byte(req.Password), []byte(room.Password)) != 1 {
			pm.mu.Unlock()
			sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
				OK:    false,
				Error: "Senha da sala PvP incorreta.",
			})
			return
		}
	}

	joiner := meta
	joiner.Ready = false
	joiner.Team = assignPvPTeamLocked(room)
	room.Players = append(room.Players, &joiner)
	pm.charToRoom[joiner.CharID] = room.RoomID

	roomState := clonePvPRoomStateLocked(room)
	memberIDs := pvpParticipantCharIDsLocked(room)
	pm.mu.Unlock()

	w.sendPvPStateToMembers(memberIDs, protocol.PvPStateResp{
		OK:     true,
		Event:  "joined",
		Room:   roomState,
		Status: roomState.Status,
	}, joiner.CharID, seq)
}

func (w *World) handlePvPReady(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PvPReadyReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Requisição de prontidão PvP inválida.",
		})
		return
	}

	charID := sess.CharID()
	pm := w.pvpManager()
	pm.mu.Lock()
	roomID, inRoom := pm.charToRoom[charID]
	room := pm.rooms[roomID]
	if !inRoom || room == nil {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você não está em uma sala PvP.",
		})
		return
	}
	if room.Status != protocol.PvPStatusWaiting {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Não é possível alterar prontidão com a partida em andamento.",
		})
		return
	}
	part, _ := findPvPParticipantLocked(room, charID)
	if part == nil {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Participante não encontrado na sala PvP.",
		})
		return
	}
	part.Ready = req.Ready

	roomState := clonePvPRoomStateLocked(room)
	memberIDs := pvpParticipantCharIDsLocked(room)
	pm.mu.Unlock()

	w.sendPvPStateToMembers(memberIDs, protocol.PvPStateResp{
		OK:     true,
		Event:  "ready",
		Room:   roomState,
		Status: roomState.Status,
	}, charID, seq)
}

func (w *World) handlePvPStart(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	charID := sess.CharID()

	pm := w.pvpManager()
	pm.mu.Lock()
	roomID, inRoom := pm.charToRoom[charID]
	room := pm.rooms[roomID]
	if !inRoom || room == nil {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você não está em uma sala PvP.",
		})
		return
	}
	if room.HostCharID != charID {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Apenas o anfitrião da sala pode iniciar a partida PvP.",
		})
		return
	}
	if room.Status != protocol.PvPStatusWaiting {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "A sala PvP não está aguardando início.",
		})
		return
	}
	if len(room.Players) < pvpMinPlayers {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "São necessários pelo menos 2 jogadores para iniciar o PvP.",
		})
		return
	}
	for _, p := range room.Players {
		if !p.Ready {
			pm.mu.Unlock()
			sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
				OK:    false,
				Error: fmt.Sprintf("Jogador %s ainda não está pronto.", p.Name),
			})
			return
		}
	}

	instanceKey := fmt.Sprintf("pvp:room:%d", room.RoomID)
	room.Status = protocol.PvPStatusCountdown
	room.ArenaMapID = protocol.MapIDPvPArena
	room.InstanceKey = instanceKey
	participantsCopy := make([]pvpParticipant, 0, len(room.Players))
	for _, p := range room.Players {
		participantsCopy = append(participantsCopy, *p)
	}
	pm.mu.Unlock()

	// Verify all participants are online and capture fresh return locations before creating the arena.
	sessions := make([]*Session, 0, len(participantsCopy))
	freshReturn := make(map[int]pvpParticipant, len(participantsCopy))
	for _, p := range participantsCopy {
		ps := w.findSessionByCharID(p.CharID)
		if ps == nil || ps.State() != StateInGame {
			pm.mu.Lock()
			if r := pm.rooms[roomID]; r != nil && r.Status == protocol.PvPStatusCountdown {
				r.Status = protocol.PvPStatusWaiting
				r.InstanceKey = ""
			}
			pm.mu.Unlock()
			sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
				OK:    false,
				Error: fmt.Sprintf("Jogador %s não está online para iniciar.", p.Name),
			})
			return
		}
		meta, ok := w.capturePlayerParticipantMeta(ps)
		if !ok {
			pm.mu.Lock()
			if r := pm.rooms[roomID]; r != nil && r.Status == protocol.PvPStatusCountdown {
				r.Status = protocol.PvPStatusWaiting
				r.InstanceKey = ""
			}
			pm.mu.Unlock()
			sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
				OK:    false,
				Error: fmt.Sprintf("Jogador %s não está em um mapa válido.", p.Name),
			})
			return
		}
		sessions = append(sessions, ps)
		freshReturn[p.CharID] = meta
	}

	arenaRoom, err := w.createInstanceRoom(protocol.MapIDPvPArena, instanceKey)
	if err != nil {
		pm.mu.Lock()
		if r := pm.rooms[roomID]; r != nil && r.Status == protocol.PvPStatusCountdown {
			r.Status = protocol.PvPStatusWaiting
			r.InstanceKey = ""
		}
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: fmt.Sprintf("Falha ao instanciar arena PvP: %v", err),
		})
		return
	}

	// Move every participant into the dedicated arena 989 with full HP/MP.
	spawnY := arenaRoom.mapData.DefaultSpawn.Y
	if spawnY <= 0 {
		spawnY = 500
	}
	hpByChar := make(map[int][2]int, len(sessions))
	for i, ps := range sessions {
		spawnX := 200.0 + float64(i)*140.0
		if err := w.transitionPlayerToRoom(ps, arenaRoom, spawnX, spawnY); err != nil {
			continue
		}
		inGameID, _ := ps.InGameState()
		var statsResp protocol.PlayerStatsUpdateResp
		var hasStats bool
		arenaRoom.Do(func() {
			pe, ok := arenaRoom.players[inGameID]
			if !ok || pe.Char == nil {
				return
			}
			pe.Dead = false
			pe.State = "idle"
			pe.Char.HP = pe.Char.MaxHP
			pe.Char.MP = pe.Char.MaxMP
			_ = arenaRoom.store.SaveCharacter(pe.Char)
			hpByChar[pe.Char.CharID] = [2]int{pe.Char.HP, pe.Char.MaxHP}
			statsResp = arenaRoom.buildStatsUpdate(pe)
			hasStats = true
		})
		if hasStats {
			ps.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
		}
	}

	pm.mu.Lock()
	room = pm.rooms[roomID]
	if room == nil {
		pm.mu.Unlock()
		w.destroyInstanceRoom(instanceKey)
		return
	}
	room.Status = protocol.PvPStatusInProgress
	for _, p := range room.Players {
		if m, ok := freshReturn[p.CharID]; ok {
			p.InGameID = m.InGameID
			p.ReturnMapID = m.ReturnMapID
			p.ReturnX = m.ReturnX
			p.ReturnY = m.ReturnY
			p.Level = m.Level
		}
		if vitals, ok := hpByChar[p.CharID]; ok {
			p.HP = vitals[0]
			p.MaxHP = vitals[1]
		}
		p.Alive = true
		p.Kills = 0
		p.Deaths = 0
		p.Damage = 0
	}
	roomState := clonePvPRoomStateLocked(room)
	scores := clonePvPScoresLocked(room)
	memberIDs := pvpParticipantCharIDsLocked(room)
	pm.mu.Unlock()

	w.sendPvPStateToMembers(memberIDs, protocol.PvPStateResp{
		OK:     true,
		Event:  "started",
		Room:   roomState,
		Scores: scores,
		Status: protocol.PvPStatusInProgress,
	}, charID, seq)
}

func (w *World) handlePvPLeave(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	charID := sess.CharID()
	pm := w.pvpManager()

	pm.mu.Lock()
	_, inPvP := pm.charToRoom[charID]
	_, inGvG := pm.charToGvG[charID]
	pm.mu.Unlock()

	if inPvP {
		w.removePlayerFromPvP(sess, seq, false)
		return
	}
	if inGvG {
		w.removePlayerFromGvG(sess, seq, false)
		return
	}
	sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
		OK:    false,
		Error: "Você não está em uma sala PvP.",
	})
}

func (w *World) removePlayerFromPvP(sess *Session, seq int, isDisconnect bool) {
	if sess == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}

	pm := w.pvpManager()
	pm.mu.Lock()
	roomID, inRoom := pm.charToRoom[charID]
	room := pm.rooms[roomID]
	if !inRoom || room == nil {
		pm.mu.Unlock()
		if !isDisconnect {
			sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
				OK:    false,
				Error: "Você não está em uma sala PvP.",
			})
		}
		return
	}

	leaver, idx := findPvPParticipantLocked(room, charID)
	delete(pm.charToRoom, charID)

	// Waiting room leave: remove player, rotate host, or close if empty.
	if room.Status == protocol.PvPStatusWaiting || room.Status == protocol.PvPStatusCountdown {
		if idx >= 0 {
			room.Players = append(room.Players[:idx], room.Players[idx+1:]...)
		}
		if len(room.Players) == 0 {
			room.Status = protocol.PvPStatusClosed
			closedState := clonePvPRoomStateLocked(room)
			delete(pm.rooms, roomID)
			pm.mu.Unlock()
			if !isDisconnect {
				sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
					OK:     true,
					Event:  "closed",
					Room:   closedState,
					Status: protocol.PvPStatusClosed,
				})
			}
			return
		}
		if room.HostCharID == charID {
			room.HostCharID = room.Players[0].CharID
		}
		roomState := clonePvPRoomStateLocked(room)
		memberIDs := pvpParticipantCharIDsLocked(room)
		pm.mu.Unlock()

		if !isDisconnect {
			sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
				OK:     true,
				Event:  "left",
				Room:   roomState,
				Status: roomState.Status,
			})
		}
		w.sendPvPStateToMembers(memberIDs, protocol.PvPStateResp{
			OK:     true,
			Event:  "player_left",
			Room:   roomState,
			Status: roomState.Status,
		}, 0, 0)
		return
	}

	// Active in_progress match leave/disconnect -> forfeit leaver, determine if match concludes.
	var leaverTarget restoreTarget
	if leaver != nil {
		leaver.Alive = false
		leaver.Deaths++
		leaverTarget = restoreTarget{
			CharID:      leaver.CharID,
			InGameID:    leaver.InGameID,
			ReturnMapID: leaver.ReturnMapID,
			ReturnX:     leaver.ReturnX,
			ReturnY:     leaver.ReturnY,
		}
	}

	winner, matchEnded := evaluatePvPWinnerLocked(room, charID)
	if !matchEnded {
		// Remove leaver from active roster and continue match for remaining players.
		if idx >= 0 {
			room.Players = append(room.Players[:idx], room.Players[idx+1:]...)
		}
		roomState := clonePvPRoomStateLocked(room)
		scores := clonePvPScoresLocked(room)
		memberIDs := pvpParticipantCharIDsLocked(room)
		instKey := room.InstanceKey
		pm.mu.Unlock()

		if !isDisconnect {
			w.restoreAndExitArena(instKey, []restoreTarget{leaverTarget}, 0)
			sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
				OK:     true,
				Event:  "left",
				Room:   roomState,
				Scores: scores,
				Status: roomState.Status,
			})
		}
		w.sendPvPStateToMembers(memberIDs, protocol.PvPStateResp{
			OK:     true,
			Event:  "player_left",
			Room:   roomState,
			Scores: scores,
			Status: roomState.Status,
		}, 0, 0)
		return
	}

	// Match ends cleanly due to forfeit/disconnect.
	room.Status = protocol.PvPStatusEnded
	delete(pm.rooms, roomID)
	targets := make([]restoreTarget, 0, len(room.Players))
	allMemberIDs := make([]int, 0, len(room.Players))
	losers := make([]int, 0, len(room.Players))
	winnerCharID := 0
	winnerInGameID := 0
	if winner != nil {
		winnerCharID = winner.CharID
		winnerInGameID = winner.InGameID
	}
	for _, p := range room.Players {
		delete(pm.charToRoom, p.CharID)
		allMemberIDs = append(allMemberIDs, p.CharID)
		targets = append(targets, restoreTarget{
			CharID:      p.CharID,
			InGameID:    p.InGameID,
			ReturnMapID: p.ReturnMapID,
			ReturnX:     p.ReturnX,
			ReturnY:     p.ReturnY,
		})
		if winnerCharID > 0 && p.CharID != winnerCharID {
			losers = append(losers, p.CharID)
		}
	}
	instKey := room.InstanceKey
	endedState := clonePvPRoomStateLocked(room)
	scores := clonePvPScoresLocked(room)
	pm.mu.Unlock()

	if winnerCharID > 0 && w.store != nil {
		for _, loserID := range losers {
			_, _, _ = w.store.PvPRecordMatch(winnerCharID, loserID, false, pvpDefaultPointsDelta)
		}
	}

	skipID := 0
	if isDisconnect {
		skipID = charID
	}
	w.restoreAndExitArena(instKey, targets, skipID)

	resp := protocol.PvPStateResp{
		OK:             true,
		Event:          "ended",
		Room:           endedState,
		Scores:         scores,
		Status:         protocol.PvPStatusEnded,
		WinnerInGameID: winnerInGameID,
	}
	actorID := 0
	if !isDisconnect {
		actorID = charID
	}
	w.sendPvPStateToMembers(allMemberIDs, resp, actorID, seq)
}

// evaluatePvPWinnerLocked checks whether a PvP match has reached a victory condition.
// excludeCharID optionally excludes a player currently forfeiting/disconnecting.
// Zero-allocation hot path used on every PvP hit.
func evaluatePvPWinnerLocked(r *pvpRoom, excludeCharID int) (*pvpParticipant, bool) {
	var (
		aliveCount int
		lastAlive  *pvpParticipant
		best       *pvpParticipant
		firstTeam  int
		hasTeam    bool
		multiTeam  bool
	)
	for _, p := range r.Players {
		if p.CharID == excludeCharID || !p.Alive {
			continue
		}
		aliveCount++
		lastAlive = p
		if r.Mode == protocol.PvPModeTeam {
			if !hasTeam {
				firstTeam = p.Team
				hasTeam = true
			} else if p.Team != firstTeam {
				multiTeam = true
			}
			if best == nil || p.Kills > best.Kills || (p.Kills == best.Kills && p.Damage > best.Damage) {
				best = p
			}
		}
	}
	if aliveCount == 0 {
		return nil, true
	}
	if r.Mode == protocol.PvPModeTeam {
		if !multiTeam {
			return best, true
		}
		return nil, false
	}
	if aliveCount == 1 {
		return lastAlive, true
	}
	return nil, false
}

func (w *World) handlePvPHit(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PvPHitReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Requisição de ataque PvP inválida.",
		})
		return
	}

	charID := sess.CharID()
	attackerInGameID, _ := sess.InGameState()

	pm := w.pvpManager()
	pm.mu.Lock()
	if _, inGvG := pm.charToGvG[charID]; inGvG {
		pm.mu.Unlock()
		w.handleGvGHitReq(sess, seq, req)
		return
	}
	roomID, inPvP := pm.charToRoom[charID]
	if !inPvP {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você não está em uma partida PvP ativa.",
		})
		return
	}
	if req.TargetInGameID <= 0 || req.TargetInGameID == attackerInGameID {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Alvo de ataque PvP inválido.",
		})
		return
	}
	room := pm.rooms[roomID]
	if room == nil || room.Status != protocol.PvPStatusInProgress {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "A partida PvP não está em andamento.",
		})
		return
	}
	attacker, _ := findPvPParticipantLocked(room, charID)
	target := findPvPParticipantByInGameLocked(room, req.TargetInGameID)
	if attacker == nil || !attacker.Alive {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Você não pode atacar estando derrotado.",
		})
		return
	}
	if target == nil || !target.Alive {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Alvo PvP inválido ou já derrotado.",
		})
		return
	}
	if room.Mode == protocol.PvPModeTeam && attacker.Team != 0 && attacker.Team == target.Team {
		pm.mu.Unlock()
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Não é permitido atacar um aliado do mesmo time.",
		})
		return
	}
	instKey := room.InstanceKey
	targetCharID := target.CharID
	pm.mu.Unlock()

	arenaRoom, ok := w.getInstanceRoom(instKey)
	if !ok || arenaRoom == nil {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Arena PvP não encontrada.",
		})
		return
	}

	var (
		appliedDmg   int
		targetHPAft  int
		targetMaxHP  int
		targetKilled bool
		hitValid     bool
	)
	arenaRoom.Do(func() {
		atkPE, okA := arenaRoom.players[attackerInGameID]
		tgtPE, okT := arenaRoom.players[req.TargetInGameID]
		if !okA || !okT || atkPE.Dead || atkPE.Char.HP <= 0 || tgtPE.Dead || tgtPE.Char.HP <= 0 {
			return
		}
		if atkPE.Char.CharID != charID || tgtPE.Char.CharID != targetCharID {
			return
		}
		atkPE.HitCount++
		appliedDmg = w.calcAuthoritativePvPDamage(atkPE, tgtPE, req.SkillID)
		tgtPE.interruptRestLocked()
		tgtPE.Char.HP -= appliedDmg
		if tgtPE.Char.HP <= 0 {
			tgtPE.Char.HP = 0
			tgtPE.Dead = true
			tgtPE.State = "dead"
			targetKilled = true
			arenaRoom.broadcastAll(protocol.TypePlayerDeath, protocol.PlayerDeath{
				InGameID:     tgtPE.InGameID,
				RespawnMapID: protocol.MapIDPvPLobby,
			})
		}
		targetHPAft = tgtPE.Char.HP
		targetMaxHP = tgtPE.Char.MaxHP
		hitValid = true
	})

	if !hitValid {
		sess.Send(protocol.TypePvPState, seq, protocol.PvPStateResp{
			OK:    false,
			Error: "Ataque PvP rejeitado (participantes fora da arena ou derrotados).",
		})
		return
	}

	pm.mu.Lock()
	room = pm.rooms[roomID]
	if room == nil || room.Status != protocol.PvPStatusInProgress {
		pm.mu.Unlock()
		return
	}
	attacker, _ = findPvPParticipantLocked(room, charID)
	target, _ = findPvPParticipantLocked(room, targetCharID)
	if attacker == nil || target == nil {
		pm.mu.Unlock()
		return
	}
	attacker.Damage += appliedDmg
	target.HP = targetHPAft
	target.MaxHP = targetMaxHP
	if targetKilled {
		attacker.Kills++
		target.Deaths++
		target.Alive = false
	}

	winner, matchEnded := evaluatePvPWinnerLocked(room, 0)
	if !matchEnded {
		roomState := clonePvPRoomStateLocked(room)
		scores := clonePvPScoresLocked(room)
		var memberBuf [pvpMaxPlayers]int
		var memberIDs []int
		if len(room.Players) <= len(memberBuf) {
			memberIDs = memberBuf[:0]
			for _, p := range room.Players {
				memberIDs = append(memberIDs, p.CharID)
			}
		} else {
			memberIDs = pvpParticipantCharIDsLocked(room)
		}
		pm.mu.Unlock()

		w.sendPvPStateToMembers(memberIDs, protocol.PvPStateResp{
			OK:     true,
			Event:  "hit",
			Room:   roomState,
			Scores: scores,
			Status: protocol.PvPStatusInProgress,
		}, charID, seq)
		return
	}

	// Match ended! Transition cleanly out of pm.rooms before DB/room operations.
	room.Status = protocol.PvPStatusEnded
	delete(pm.rooms, roomID)
	winnerCharID := 0
	winnerInGameID := 0
	if winner != nil {
		winnerCharID = winner.CharID
		winnerInGameID = winner.InGameID
	}
	targets := make([]restoreTarget, 0, len(room.Players))
	allMemberIDs := make([]int, 0, len(room.Players))
	losers := make([]int, 0, len(room.Players))
	for _, p := range room.Players {
		delete(pm.charToRoom, p.CharID)
		allMemberIDs = append(allMemberIDs, p.CharID)
		targets = append(targets, restoreTarget{
			CharID:      p.CharID,
			InGameID:    p.InGameID,
			ReturnMapID: p.ReturnMapID,
			ReturnX:     p.ReturnX,
			ReturnY:     p.ReturnY,
		})
		if winnerCharID > 0 && p.CharID != winnerCharID {
			losers = append(losers, p.CharID)
		}
	}
	endedState := clonePvPRoomStateLocked(room)
	scores := clonePvPScoresLocked(room)
	pm.mu.Unlock()

	if winnerCharID > 0 && w.store != nil {
		for _, loserID := range losers {
			_, _, _ = w.store.PvPRecordMatch(winnerCharID, loserID, false, pvpDefaultPointsDelta)
		}
	}

	w.restoreAndExitArena(instKey, targets, 0)

	w.sendPvPStateToMembers(allMemberIDs, protocol.PvPStateResp{
		OK:             true,
		Event:          "ended",
		Room:           endedState,
		Scores:         scores,
		Status:         protocol.PvPStatusEnded,
		WinnerInGameID: winnerInGameID,
	}, charID, seq)
}

func (w *World) handlePvPRank(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PvPRankReq
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			sess.Send(protocol.TypePvPRank, seq, protocol.PvPRankResp{
				OK:    false,
				Error: "Requisição de ranking PvP inválida.",
			})
			return
		}
	}

	targetCharID := req.CharID
	if targetCharID <= 0 {
		targetCharID = sess.CharID()
	}
	rk, err := w.store.PvPGetRanking(targetCharID)
	if err != nil {
		sess.Send(protocol.TypePvPRank, seq, protocol.PvPRankResp{
			OK:    false,
			Error: fmt.Sprintf("Falha ao consultar ranking PvP: %v", err),
		})
		return
	}

	rankDef := w.gameData.GetPvPRank(rk.Points)
	rankLevel := rk.RankLevel
	if rankLevel <= 0 {
		rankLevel = data.ResolvePvPRankLevel(rk.Points)
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	lbRows, err := w.store.PvPLeaderboard(limit)
	if err != nil {
		lbRows = nil
	}
	leaderboard := make([]protocol.PvPLeaderboardEntry, 0, len(lbRows))
	for _, row := range lbRows {
		rDef := w.gameData.GetPvPRank(row.Points)
		rl := row.RankLevel
		if rl <= 0 {
			rl = data.ResolvePvPRankLevel(row.Points)
		}
		leaderboard = append(leaderboard, protocol.PvPLeaderboardEntry{
			CharID:    row.CharID,
			Name:      row.CharName,
			Points:    row.Points,
			Wins:      row.Wins,
			Losses:    row.Losses,
			Draws:     row.Draws,
			RankLevel: rl,
			RankName:  rDef.Name,
		})
	}

	sess.Send(protocol.TypePvPRank, seq, protocol.PvPRankResp{
		OK:          true,
		Points:      rk.Points,
		Wins:        rk.Wins,
		Losses:      rk.Losses,
		Draws:       rk.Draws,
		RankLevel:   rankLevel,
		RankName:    rankDef.Name,
		Leaderboard: leaderboard,
	})
}

// --- GvG Handlers (Authoritative WebSocket, World-scoped Arena 991) ---

func (w *World) handleGvGChallenge(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GvGChallengeReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Requisição de desafio GvG inválida.",
		})
		return
	}

	callerCharID := sess.CharID()
	guildA, inGuild, err := w.store.GetGuildByChar(callerCharID)
	if err != nil || !inGuild || guildA == nil {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Você precisa pertencer a uma guilda para desafiar em GvG.",
		})
		return
	}
	callerMember, exists := findGuildMember(guildA, callerCharID)
	if !exists || !w.guildHasPermission(callerMember.Rank, "gvg_manage") {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Apenas o Mestre ou Vice-Mestre da guilda pode iniciar um desafio GvG.",
		})
		return
	}

	targetGuildID := int(req.TargetGuildID)
	if targetGuildID <= 0 || targetGuildID == guildA.ID {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Guilda alvo inválida para GvG.",
		})
		return
	}
	guildB, found, err := w.store.GetGuildByID(targetGuildID)
	if err != nil || !found || guildB == nil {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Guilda desafiada não encontrada.",
		})
		return
	}

	// Verify target guild has online members and collect online leaders/members to notify.
	notifyIDs := make([]int, 0, len(guildB.Members)+1)
	notifyIDs = append(notifyIDs, callerCharID)
	targetOnlineCount := 0
	for _, m := range guildB.Members {
		if ms := w.findSessionByCharID(m.CharID); ms != nil && ms.State() == StateInGame {
			targetOnlineCount++
			if w.guildHasPermission(m.Rank, "gvg_manage") {
				notifyIDs = append(notifyIDs, m.CharID)
			}
		}
	}
	if targetOnlineCount == 0 {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "A guilda desafiada não possui membros online no momento.",
		})
		return
	}

	pm := w.pvpManager()
	pm.mu.Lock()
	if _, busyA := pm.guildToGvG[guildA.ID]; busyA {
		pm.mu.Unlock()
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Sua guilda já possui um desafio ou partida GvG ativa.",
		})
		return
	}
	if _, busyB := pm.guildToGvG[guildB.ID]; busyB {
		pm.mu.Unlock()
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "A guilda desafiada já está em um desafio ou partida GvG.",
		})
		return
	}

	matchID := pm.nextGvGMatchID.Add(1)
	match := &gvgMatch{
		MatchID:     matchID,
		GuildAID:    guildA.ID,
		GuildBID:    guildB.ID,
		TargetScore: gvgDefaultTargetScore,
		Status:      protocol.GvGStatusConsideringChallenge,
		ArenaMapID:  protocol.MapIDGvGArena,
		CreatedAt:   time.Now(),
	}
	pm.gvgMatches[matchID] = match
	pm.guildToGvG[guildA.ID] = matchID
	pm.guildToGvG[guildB.ID] = matchID
	pm.mu.Unlock()

	resp := protocol.GvGStateResp{
		OK:       true,
		Event:    "challenged",
		MatchID:  matchID,
		GuildAID: int64(guildA.ID),
		GuildBID: int64(guildB.ID),
		ScoreA:   0,
		ScoreB:   0,
		Status:   protocol.GvGStatusConsideringChallenge,
	}
	w.sendGvGStateToChars(notifyIDs, resp, callerCharID, seq)
}

func (w *World) handleGvGRespond(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GvGRespondReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Resposta de desafio GvG inválida.",
		})
		return
	}

	callerCharID := sess.CharID()
	guildB, inGuild, err := w.store.GetGuildByChar(callerCharID)
	if err != nil || !inGuild || guildB == nil {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Você não pertence a uma guilda.",
		})
		return
	}
	callerMember, exists := findGuildMember(guildB, callerCharID)
	if !exists || !w.guildHasPermission(callerMember.Rank, "gvg_manage") {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Apenas o Mestre ou Vice-Mestre da guilda desafiada pode responder ao GvG.",
		})
		return
	}

	pm := w.pvpManager()
	pm.mu.Lock()
	matchID := req.MatchID
	if matchID <= 0 {
		matchID = pm.guildToGvG[guildB.ID]
	}
	match := pm.gvgMatches[matchID]
	if match == nil || match.Status != protocol.GvGStatusConsideringChallenge || match.GuildBID != guildB.ID {
		pm.mu.Unlock()
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Desafio GvG pendente não encontrado para sua guilda.",
		})
		return
	}
	guildAID := match.GuildAID

	if !req.Accept {
		match.Status = protocol.GvGStatusCancelled
		delete(pm.gvgMatches, matchID)
		delete(pm.guildToGvG, guildAID)
		delete(pm.guildToGvG, guildB.ID)
		pm.mu.Unlock()

		notifyIDs := []int{callerCharID}
		if gA, ok, _ := w.store.GetGuildByID(guildAID); ok && gA != nil {
			for _, m := range gA.Members {
				notifyIDs = append(notifyIDs, m.CharID)
			}
		}
		for _, m := range guildB.Members {
			notifyIDs = append(notifyIDs, m.CharID)
		}
		w.sendGvGStateToChars(notifyIDs, protocol.GvGStateResp{
			OK:       true,
			Event:    "declined",
			MatchID:  matchID,
			GuildAID: int64(guildAID),
			GuildBID: int64(guildB.ID),
			Status:   protocol.GvGStatusCancelled,
		}, callerCharID, seq)
		return
	}

	match.Status = protocol.GvGStatusStandby
	pm.mu.Unlock()

	guildA, okA, errA := w.store.GetGuildByID(guildAID)
	if errA != nil || !okA || guildA == nil {
		w.cancelPendingGvG(matchID, guildAID, guildB.ID)
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Guilda desafiante não encontrada.",
		})
		return
	}

	// Collect eligible online participants from both guilds.
	participants := make([]*gvgParticipant, 0, len(guildA.Members)+len(guildB.Members))
	sessionsA := make([]*Session, 0, len(guildA.Members))
	sessionsB := make([]*Session, 0, len(guildB.Members))

	collectMembers := func(g *store.Guild, outSess *[]*Session) {
		for _, m := range g.Members {
			ms := w.findSessionByCharID(m.CharID)
			if ms == nil || ms.State() != StateInGame {
				continue
			}
			pm.mu.Lock()
			_, inPvP := pm.charToRoom[m.CharID]
			pm.mu.Unlock()
			if inPvP {
				continue
			}
			meta, ok := w.capturePlayerParticipantMeta(ms)
			if !ok {
				continue
			}
			participants = append(participants, &gvgParticipant{
				CharID:      meta.CharID,
				InGameID:    meta.InGameID,
				Name:        meta.Name,
				GuildID:     g.ID,
				Alive:       true,
				ReturnMapID: meta.ReturnMapID,
				ReturnX:     meta.ReturnX,
				ReturnY:     meta.ReturnY,
			})
			*outSess = append(*outSess, ms)
		}
	}
	collectMembers(guildA, &sessionsA)
	collectMembers(guildB, &sessionsB)

	if len(sessionsA) == 0 || len(sessionsB) == 0 {
		w.cancelPendingGvG(matchID, guildAID, guildB.ID)
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Ambas as guildas precisam ter membros online disponíveis para iniciar o GvG.",
		})
		return
	}

	instanceKey := fmt.Sprintf("gvg:match:%d", matchID)
	arenaRoom, err := w.createInstanceRoom(protocol.MapIDGvGArena, instanceKey)
	if err != nil {
		w.cancelPendingGvG(matchID, guildAID, guildB.ID)
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: fmt.Sprintf("Falha ao instanciar arena GvG: %v", err),
		})
		return
	}

	spawnY := arenaRoom.mapData.DefaultSpawn.Y
	if spawnY <= 0 {
		spawnY = 500
	}
	moveSide := func(list []*Session, baseX float64) {
		for i, ps := range list {
			_ = w.transitionPlayerToRoom(ps, arenaRoom, baseX+float64(i)*70.0, spawnY)
			inGameID, _ := ps.InGameState()
			var statsResp protocol.PlayerStatsUpdateResp
			var hasStats bool
			arenaRoom.Do(func() {
				pe, ok := arenaRoom.players[inGameID]
				if !ok || pe.Char == nil {
					return
				}
				pe.Dead = false
				pe.State = "idle"
				pe.Char.HP = pe.Char.MaxHP
				pe.Char.MP = pe.Char.MaxMP
				_ = arenaRoom.store.SaveCharacter(pe.Char)
				statsResp = arenaRoom.buildStatsUpdate(pe)
				hasStats = true
			})
			if hasStats {
				ps.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
			}
		}
	}
	moveSide(sessionsA, 200.0)
	moveSide(sessionsB, 800.0)

	pm.mu.Lock()
	match = pm.gvgMatches[matchID]
	if match == nil {
		pm.mu.Unlock()
		w.destroyInstanceRoom(instanceKey)
		return
	}
	match.Status = protocol.GvGStatusInProgress
	match.InstanceKey = instanceKey
	match.Participants = participants
	memberIDs := make([]int, 0, len(participants))
	for _, p := range participants {
		pm.charToGvG[p.CharID] = matchID
		memberIDs = append(memberIDs, p.CharID)
	}
	pm.mu.Unlock()

	w.sendGvGStateToChars(memberIDs, protocol.GvGStateResp{
		OK:       true,
		Event:    "started",
		MatchID:  matchID,
		GuildAID: int64(guildAID),
		GuildBID: int64(guildB.ID),
		ScoreA:   0,
		ScoreB:   0,
		Status:   protocol.GvGStatusInProgress,
	}, callerCharID, seq)
}

func (w *World) cancelPendingGvG(matchID int64, guildAID, guildBID int) {
	pm := w.pvpManager()
	pm.mu.Lock()
	delete(pm.gvgMatches, matchID)
	if pm.guildToGvG[guildAID] == matchID {
		delete(pm.guildToGvG, guildAID)
	}
	if pm.guildToGvG[guildBID] == matchID {
		delete(pm.guildToGvG, guildBID)
	}
	pm.mu.Unlock()
}

// handleGvGHit handles explicit GvG combat hits (also routed transparently from handlePvPHit).
func (w *World) handleGvGHit(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PvPHitReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Requisição de ataque GvG inválida.",
		})
		return
	}
	w.handleGvGHitReq(sess, seq, req)
}

func (w *World) handleGvGHitReq(sess *Session, seq int, req protocol.PvPHitReq) {
	charID := sess.CharID()
	attackerInGameID, _ := sess.InGameState()
	if req.TargetInGameID <= 0 || req.TargetInGameID == attackerInGameID {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Alvo de ataque GvG inválido.",
		})
		return
	}

	pm := w.pvpManager()
	pm.mu.Lock()
	matchID, ok := pm.charToGvG[charID]
	match := pm.gvgMatches[matchID]
	if !ok || match == nil || match.Status != protocol.GvGStatusInProgress {
		pm.mu.Unlock()
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Você não está em uma partida GvG em andamento.",
		})
		return
	}
	var attacker, target *gvgParticipant
	for _, p := range match.Participants {
		if p.CharID == charID {
			attacker = p
		}
		if p.InGameID == req.TargetInGameID {
			target = p
		}
	}
	if attacker == nil || !attacker.Alive {
		pm.mu.Unlock()
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Você não pode atacar estando derrotado no GvG.",
		})
		return
	}
	if target == nil || !target.Alive {
		pm.mu.Unlock()
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Alvo GvG inválido ou já derrotado.",
		})
		return
	}
	if attacker.GuildID == target.GuildID {
		pm.mu.Unlock()
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Não é permitido atacar membros da mesma guilda no GvG.",
		})
		return
	}
	instKey := match.InstanceKey
	targetCharID := target.CharID
	pm.mu.Unlock()

	arenaRoom, exists := w.getInstanceRoom(instKey)
	if !exists || arenaRoom == nil {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Arena GvG não encontrada.",
		})
		return
	}

	var (
		appliedDmg   int
		targetKilled bool
		hitValid     bool
	)
	arenaRoom.Do(func() {
		atkPE, okA := arenaRoom.players[attackerInGameID]
		tgtPE, okT := arenaRoom.players[req.TargetInGameID]
		if !okA || !okT || atkPE.Dead || atkPE.Char.HP <= 0 || tgtPE.Dead || tgtPE.Char.HP <= 0 {
			return
		}
		if atkPE.Char.CharID != charID || tgtPE.Char.CharID != targetCharID {
			return
		}
		atkPE.HitCount++
		appliedDmg = w.calcAuthoritativePvPDamage(atkPE, tgtPE, req.SkillID)
		tgtPE.interruptRestLocked()
		tgtPE.Char.HP -= appliedDmg
		if tgtPE.Char.HP <= 0 {
			tgtPE.Char.HP = 0
			tgtPE.Dead = true
			tgtPE.State = "dead"
			targetKilled = true
			arenaRoom.broadcastAll(protocol.TypePlayerDeath, protocol.PlayerDeath{
				InGameID:     tgtPE.InGameID,
				RespawnMapID: protocol.MapIDPvPLobby,
			})
		}
		hitValid = true
	})

	if !hitValid {
		sess.Send(protocol.TypeGvGState, seq, protocol.GvGStateResp{
			OK:    false,
			Error: "Ataque GvG rejeitado (participantes fora da arena ou derrotados).",
		})
		return
	}

	pm.mu.Lock()
	match = pm.gvgMatches[matchID]
	if match == nil || match.Status != protocol.GvGStatusInProgress {
		pm.mu.Unlock()
		return
	}
	attacker, target = nil, nil
	for _, p := range match.Participants {
		if p.CharID == charID {
			attacker = p
		}
		if p.CharID == targetCharID {
			target = p
		}
	}
	if attacker == nil || target == nil {
		pm.mu.Unlock()
		return
	}
	attacker.Damage += appliedDmg
	if targetKilled {
		attacker.Kills++
		target.Deaths++
		target.Alive = false
		if attacker.GuildID == match.GuildAID {
			match.ScoreA++
		} else {
			match.ScoreB++
		}
	}

	winnerGuildID, ended := evaluateGvGWinnerLocked(match, 0)
	if !ended {
		memberIDs := make([]int, 0, len(match.Participants))
		for _, p := range match.Participants {
			memberIDs = append(memberIDs, p.CharID)
		}
		resp := protocol.GvGStateResp{
			OK:       true,
			Event:    "hit",
			MatchID:  match.MatchID,
			GuildAID: int64(match.GuildAID),
			GuildBID: int64(match.GuildBID),
			ScoreA:   match.ScoreA,
			ScoreB:   match.ScoreB,
			Status:   protocol.GvGStatusInProgress,
		}
		pm.mu.Unlock()
		w.sendGvGStateToChars(memberIDs, resp, charID, seq)
		return
	}

	match.Status = protocol.GvGStatusEnded
	match.WinnerGuildID = winnerGuildID
	guildAID, guildBID := match.GuildAID, match.GuildBID
	scoreA, scoreB := match.ScoreA, match.ScoreB
	delete(pm.gvgMatches, matchID)
	delete(pm.guildToGvG, guildAID)
	delete(pm.guildToGvG, guildBID)
	targets := make([]restoreTarget, 0, len(match.Participants))
	memberIDs := make([]int, 0, len(match.Participants))
	for _, p := range match.Participants {
		delete(pm.charToGvG, p.CharID)
		memberIDs = append(memberIDs, p.CharID)
		targets = append(targets, restoreTarget{
			CharID:      p.CharID,
			InGameID:    p.InGameID,
			ReturnMapID: p.ReturnMapID,
			ReturnX:     p.ReturnX,
			ReturnY:     p.ReturnY,
		})
	}
	pm.mu.Unlock()

	if w.store != nil {
		_, _ = w.store.GvGRecordMatch(guildAID, guildBID, scoreA, scoreB, winnerGuildID)
	}
	w.restoreAndExitArena(instKey, targets, 0)

	w.sendGvGStateToChars(memberIDs, protocol.GvGStateResp{
		OK:            true,
		Event:         "ended",
		MatchID:       matchID,
		GuildAID:      int64(guildAID),
		GuildBID:      int64(guildBID),
		ScoreA:        scoreA,
		ScoreB:        scoreB,
		Status:        protocol.GvGStatusEnded,
		WinnerGuildID: int64(winnerGuildID),
	}, charID, seq)
}

func evaluateGvGWinnerLocked(m *gvgMatch, excludeCharID int) (int, bool) {
	if m.ScoreA >= m.TargetScore && m.TargetScore > 0 {
		return m.GuildAID, true
	}
	if m.ScoreB >= m.TargetScore && m.TargetScore > 0 {
		return m.GuildBID, true
	}
	aliveA, aliveB := 0, 0
	for _, p := range m.Participants {
		if p.CharID == excludeCharID || !p.Alive {
			continue
		}
		if p.GuildID == m.GuildAID {
			aliveA++
		} else if p.GuildID == m.GuildBID {
			aliveB++
		}
	}
	if aliveA == 0 && aliveB == 0 {
		if m.ScoreA > m.ScoreB {
			return m.GuildAID, true
		}
		if m.ScoreB > m.ScoreA {
			return m.GuildBID, true
		}
		return 0, true
	}
	if aliveB == 0 {
		return m.GuildAID, true
	}
	if aliveA == 0 {
		return m.GuildBID, true
	}
	return 0, false
}

func (w *World) removePlayerFromGvG(sess *Session, seq int, isDisconnect bool) {
	if sess == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}

	pm := w.pvpManager()
	pm.mu.Lock()
	matchID, inMatch := pm.charToGvG[charID]
	match := pm.gvgMatches[matchID]
	if !inMatch || match == nil {
		pm.mu.Unlock()
		return
	}

	var leaverTarget restoreTarget
	for _, p := range match.Participants {
		if p.CharID == charID {
			p.Alive = false
			leaverTarget = restoreTarget{
				CharID:      p.CharID,
				InGameID:    p.InGameID,
				ReturnMapID: p.ReturnMapID,
				ReturnX:     p.ReturnX,
				ReturnY:     p.ReturnY,
			}
			break
		}
	}
	delete(pm.charToGvG, charID)

	winnerGuildID, ended := evaluateGvGWinnerLocked(match, charID)
	if !ended {
		instKey := match.InstanceKey
		memberIDs := make([]int, 0, len(match.Participants))
		for _, p := range match.Participants {
			if p.CharID != charID {
				memberIDs = append(memberIDs, p.CharID)
			}
		}
		resp := protocol.GvGStateResp{
			OK:       true,
			Event:    "player_left",
			MatchID:  match.MatchID,
			GuildAID: int64(match.GuildAID),
			GuildBID: int64(match.GuildBID),
			ScoreA:   match.ScoreA,
			ScoreB:   match.ScoreB,
			Status:   match.Status,
		}
		pm.mu.Unlock()
		if !isDisconnect {
			w.restoreAndExitArena(instKey, []restoreTarget{leaverTarget}, 0)
		}
		w.sendGvGStateToChars(memberIDs, resp, 0, 0)
		return
	}

	match.Status = protocol.GvGStatusEnded
	match.WinnerGuildID = winnerGuildID
	guildAID, guildBID := match.GuildAID, match.GuildBID
	scoreA, scoreB := match.ScoreA, match.ScoreB
	instKey := match.InstanceKey
	delete(pm.gvgMatches, matchID)
	delete(pm.guildToGvG, guildAID)
	delete(pm.guildToGvG, guildBID)

	targets := make([]restoreTarget, 0, len(match.Participants))
	memberIDs := make([]int, 0, len(match.Participants))
	for _, p := range match.Participants {
		delete(pm.charToGvG, p.CharID)
		memberIDs = append(memberIDs, p.CharID)
		targets = append(targets, restoreTarget{
			CharID:      p.CharID,
			InGameID:    p.InGameID,
			ReturnMapID: p.ReturnMapID,
			ReturnX:     p.ReturnX,
			ReturnY:     p.ReturnY,
		})
	}
	pm.mu.Unlock()

	if w.store != nil {
		_, _ = w.store.GvGRecordMatch(guildAID, guildBID, scoreA, scoreB, winnerGuildID)
	}

	skipID := 0
	if isDisconnect {
		skipID = charID
	}
	w.restoreAndExitArena(instKey, targets, skipID)

	actorID := 0
	if !isDisconnect {
		actorID = charID
	}
	w.sendGvGStateToChars(memberIDs, protocol.GvGStateResp{
		OK:            true,
		Event:         "ended",
		MatchID:       matchID,
		GuildAID:      int64(guildAID),
		GuildBID:      int64(guildBID),
		ScoreA:        scoreA,
		ScoreB:        scoreB,
		Status:        protocol.GvGStatusEnded,
		WinnerGuildID: int64(winnerGuildID),
	}, actorID, seq)
}

// onPvPGvGDisconnect is registered via registerDisconnectHook to guarantee zero leaked arenas or stuck matches.
func (w *World) onPvPGvGDisconnect(sess *Session) {
	if sess == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	w.removePlayerFromPvP(sess, 0, true)
	w.removePlayerFromGvG(sess, 0, true)

	// Also cancel any pending GvG challenge if this disconnecting player was the last online member of either guild.
	if w.store == nil {
		return
	}
	g, ok, err := w.store.GetGuildByChar(charID)
	if err != nil || !ok || g == nil {
		return
	}
	pm := w.pvpManager()
	pm.mu.Lock()
	matchID, hasPending := pm.guildToGvG[g.ID]
	match := pm.gvgMatches[matchID]
	if !hasPending || match == nil || match.Status != protocol.GvGStatusConsideringChallenge {
		pm.mu.Unlock()
		return
	}
	guildAID, guildBID := match.GuildAID, match.GuildBID
	pm.mu.Unlock()

	otherOnline := false
	for _, m := range g.Members {
		if m.CharID == charID {
			continue
		}
		if ms := w.findSessionByCharID(m.CharID); ms != nil && ms.State() == StateInGame {
			otherOnline = true
			break
		}
	}
	if !otherOnline {
		w.cancelPendingGvG(matchID, guildAID, guildBID)
	}
}

// ListPvPRooms returns a sorted snapshot of all active waiting/in-progress PvP rooms.
func (w *World) ListPvPRooms() []protocol.PvPRoomState {
	pm := w.pvpManager()
	pm.mu.Lock()
	out := make([]protocol.PvPRoomState, 0, len(pm.rooms))
	for _, r := range pm.rooms {
		out = append(out, *clonePvPRoomStateLocked(r))
	}
	pm.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].RoomID < out[j].RoomID })
	return out
}
