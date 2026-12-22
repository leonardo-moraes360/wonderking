package world

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	classicsExtraExtKey = "wave3:classics_extra"

	// MemoryStoneZedFallbackCost is the classic anti-P2W Zed teleport fee charged when
	// the player does not carry a craftable Teleport Stone [M] (item 4125) in inventory.
	// Legacy cash global Teleport Stone (3702) remains strictly banned.
	MemoryStoneZedFallbackCost = 1000

	memoryStoneMaxLabelRunes = 48
)

type wonderPuzzleDef struct {
	PuzzleID  int
	Round     int
	Solution  []int
	RewardZed int64
}

type wonderGateEntry struct {
	GateID      int64
	SourceMapID int
	DestMapID   int
	X           float64
	Y           float64
	Active      bool
	ExpiresAt   int64
}

// ClassicsManager coordinates Wave 3 classic extra systems:
//   - MonsterBook (data-driven mob unlock hook + transform validation)
//   - WonderPuzzle (authoritative server-side puzzle validation + 1x anti-dupe closed rewards)
//   - WonderGate (channel-scoped active gate registry for Bonus Maps 903/904)
//   - MemoryStone (whitelist-enforced bind + craftable item 4125 / classic Zed teleport)
type ClassicsManager struct {
	mu            sync.Mutex
	hooksOnce     sync.Once
	puzzles       map[int]wonderPuzzleDef
	solvedPuzzles map[int]map[int]bool // [charID][puzzleID] -> claimed
	gates         map[int64]*wonderGateEntry
}

func defaultWonderPuzzles() map[int]wonderPuzzleDef {
	return map[int]wonderPuzzleDef{
		1: {PuzzleID: 1, Round: 1, Solution: []int{0, 1, 2, 3}, RewardZed: 500},
		2: {PuzzleID: 2, Round: 2, Solution: []int{2, 0, 3, 1}, RewardZed: 1000},
		3: {PuzzleID: 3, Round: 3, Solution: []int{1, 3, 0, 2}, RewardZed: 1500},
		4: {PuzzleID: 4, Round: 4, Solution: []int{3, 2, 1, 0}, RewardZed: 2000},
		5: {PuzzleID: 5, Round: 5, Solution: []int{0, 2, 1, 3}, RewardZed: 2500},
	}
}

func defaultWonderGates() map[int64]*wonderGateEntry {
	return map[int64]*wonderGateEntry{
		1: {
			GateID:      1,
			SourceMapID: 300,
			DestMapID:   protocol.MapIDWonderGateBonusI, // 903 [Bonus Map I]
			X:           1002,
			Y:           1319,
			Active:      false,
		},
		2: {
			GateID:      2,
			SourceMapID: 301,
			DestMapID:   protocol.MapIDWonderGateBonusII, // 904 [Bonus Map II]
			X:           1002,
			Y:           1319,
			Active:      false,
		},
	}
}

func (w *World) classicsManager() *ClassicsManager {
	return w.getOrInitExt(classicsExtraExtKey, func() any {
		return &ClassicsManager{
			puzzles:       defaultWonderPuzzles(),
			solvedPuzzles: make(map[int]map[int]bool),
			gates:         defaultWonderGates(),
		}
	}).(*ClassicsManager)
}

// initWave3PvPExtrasHooks registers Wave 3 PvP/GvG disconnect cleanup and MonsterBook hooks.
// Safe to invoke multiple times (idempotent via sync.Once).
func (w *World) initWave3PvPExtrasHooks() {
	_ = w.pvpManager()
	w.InitMonsterBook()
	cm := w.classicsManager()
	cm.hooksOnce.Do(func() {
		w.registerDisconnectHook(w.onPvPGvGDisconnect)
	})
}

// handleMonsterBookList delegates to the canonical MonsterBook subsystem (monsterbook.go).
func (w *World) handleMonsterBookList(sess *Session, seq int, raw json.RawMessage) {
	w.HandleMonsterBookList(sess, seq, raw)
}

// handleMonsterBookTransform delegates to the canonical MonsterBook subsystem (monsterbook.go).
func (w *World) handleMonsterBookTransform(sess *Session, seq int, raw json.RawMessage) {
	w.HandleMonsterBookTransform(sess, seq, raw)
}

// --- WonderPuzzle (Strictly Server-Side Validation + 1x Anti-Dupe Closed Rewards) ---

// GetWonderPuzzleSolution returns a defensive copy of the server-side authoritative solution
// for puzzleID (useful for integration tests; never exposed via client protocol).
func (w *World) GetWonderPuzzleSolution(puzzleID int) ([]int, bool) {
	cm := w.classicsManager()
	cm.mu.Lock()
	def, ok := cm.puzzles[puzzleID]
	cm.mu.Unlock()
	if !ok {
		return nil, false
	}
	cp := make([]int, len(def.Solution))
	copy(cp, def.Solution)
	return cp, true
}

func (w *World) handleWonderPuzzleSubmit(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.WonderPuzzleSubmitReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
			OK:     false,
			Solved: false,
			Error:  "Requisição de WonderPuzzle inválida.",
		})
		return
	}

	cm := w.classicsManager()
	cm.mu.Lock()
	def, exists := cm.puzzles[req.PuzzleID]
	cm.mu.Unlock()
	if !exists {
		sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
			OK:       false,
			PuzzleID: req.PuzzleID,
			Solved:   false,
			Error:    fmt.Sprintf("WonderPuzzle %d inválido ou fora da tabela fechada.", req.PuzzleID),
		})
		return
	}

	// Strictly validate client indices against server-side solution.
	if len(req.AnswerIndices) != len(def.Solution) {
		sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
			OK:       false,
			PuzzleID: req.PuzzleID,
			Solved:   false,
			Error:    "Resposta do WonderPuzzle incorreta.",
		})
		return
	}
	for i := range def.Solution {
		if req.AnswerIndices[i] != def.Solution[i] {
			sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
				OK:       false,
				PuzzleID: req.PuzzleID,
				Solved:   false,
				Error:    "Resposta do WonderPuzzle incorreta.",
			})
			return
		}
	}

	// Resolve reward exclusively from the closed anti-P2W reward table (GetWonderPuzzleReward).
	rw, ok := w.gameData.GetWonderPuzzleReward(def.Round)
	if !ok || rw.ItemID <= 0 || rw.Count <= 0 || w.gameData.IsExcludedItem(rw.ItemID) {
		sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
			OK:       false,
			PuzzleID: req.PuzzleID,
			Solved:   false,
			Error:    "Recompensa do WonderPuzzle indisponível ou bloqueada.",
		})
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
			OK:       false,
			PuzzleID: req.PuzzleID,
			Solved:   false,
			Error:    "Jogador não está em um mapa ativo.",
		})
		return
	}

	charID := sess.CharID()

	// Reserve 1x claim atomically before mutating inventory/Zed (prevents concurrent double-claim).
	cm.mu.Lock()
	if cm.solvedPuzzles[charID] == nil {
		cm.solvedPuzzles[charID] = make(map[int]bool)
	}
	if cm.solvedPuzzles[charID][req.PuzzleID] {
		cm.mu.Unlock()
		sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
			OK:       false,
			PuzzleID: req.PuzzleID,
			Solved:   true,
			Error:    "Recompensa deste WonderPuzzle já foi resgatada.",
		})
		return
	}
	cm.solvedPuzzles[charID][req.PuzzleID] = true
	cm.mu.Unlock()

	var (
		grantErr string
		invResp  protocol.InventoryUpdateResp
	)
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			grantErr = "Jogador não encontrado no mapa."
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			grantErr = "Personagem derrotado não pode resgatar recompensa."
			return
		}
		rewardItem := store.ItemInstance{
			ItemID: rw.ItemID,
			Count:  rw.Count,
		}
		if !canFitItemsInCharacter(pe.Char, r.gameData, []store.ItemInstance{rewardItem}) {
			grantErr = "Inventário cheio para receber a recompensa do WonderPuzzle."
			return
		}
		if _, err := addItemToCharacter(pe.Char, r.gameData, rewardItem); err != nil {
			grantErr = fmt.Sprintf("Falha ao entregar item de recompensa: %v", err)
			return
		}
		if def.RewardZed > 0 {
			nextZed := int64(pe.Char.Zed) + def.RewardZed
			if nextZed > store.MaxZed {
				nextZed = store.MaxZed
			}
			pe.Char.Zed = int(nextZed)
		}
		pe.Char.SyncLegacyViews()
		if err := r.store.SaveCharacter(pe.Char); err != nil {
			grantErr = fmt.Sprintf("Falha ao persistir recompensa: %v", err)
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "wonderpuzzle_reward"
	})

	if grantErr != "" {
		// Roll back claim reservation so player can retry after clearing bag space.
		cm.mu.Lock()
		delete(cm.solvedPuzzles[charID], req.PuzzleID)
		cm.mu.Unlock()
		sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
			OK:       false,
			PuzzleID: req.PuzzleID,
			Solved:   false,
			Error:    grantErr,
		})
		return
	}

	sess.Send(protocol.TypeInventoryUpdate, 0, invResp)
	sess.Send(protocol.TypeWonderPuzzleState, seq, protocol.WonderPuzzleStateResp{
		OK:           true,
		Event:        "solved",
		PuzzleID:     req.PuzzleID,
		Solved:       true,
		RewardZed:    def.RewardZed,
		RewardItemID: rw.ItemID,
	})
}

// --- WonderGate (Channel-Scoped Active Gate Validation -> Bonus Maps 903 / 904) ---

// SetWonderGateActive enables or disables a WonderGate in this channel.
// Default gates map 1 -> MapIDWonderGateBonusI (903) and 2 -> MapIDWonderGateBonusII (904).
func (w *World) SetWonderGateActive(gateID int, active bool) {
	if gateID <= 0 {
		return
	}
	cm := w.classicsManager()
	gid := int64(gateID)
	cm.mu.Lock()
	defer cm.mu.Unlock()
	g, exists := cm.gates[gid]
	if !exists {
		destMap := protocol.MapIDWonderGateBonusI
		if gateID%2 == 0 {
			destMap = protocol.MapIDWonderGateBonusII
		}
		g = &wonderGateEntry{
			GateID:      gid,
			SourceMapID: 300,
			DestMapID:   destMap,
			X:           1002,
			Y:           1319,
		}
		cm.gates[gid] = g
	}
	g.Active = active
	if active {
		g.ExpiresAt = time.Now().Add(15 * time.Minute).Unix()
	} else {
		g.ExpiresAt = 0
	}
}

// ActiveWonderGates returns a deterministic sorted list of currently active WonderGates in this channel.
func (w *World) ActiveWonderGates() []protocol.WonderGateInfo {
	cm := w.classicsManager()
	nowUnix := time.Now().Unix()
	cm.mu.Lock()
	out := make([]protocol.WonderGateInfo, 0, len(cm.gates))
	for _, g := range cm.gates {
		if !g.Active {
			continue
		}
		if g.ExpiresAt > 0 && nowUnix >= g.ExpiresAt {
			g.Active = false
			continue
		}
		out = append(out, protocol.WonderGateInfo{
			GateID:      g.GateID,
			SourceMapID: g.SourceMapID,
			DestMapID:   g.DestMapID,
			X:           g.X,
			Y:           g.Y,
			ExpiresAt:   g.ExpiresAt,
		})
	}
	cm.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].GateID < out[j].GateID })
	return out
}

func (w *World) handleWonderGateEnter(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.WonderGateEnterReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeWonderGateState, seq, protocol.WonderGateStateResp{
			OK:          false,
			ActiveGates: w.ActiveWonderGates(),
			Error:       "Requisição de WonderGate inválida.",
		})
		return
	}

	if w.pvpManager().isCharInActiveMatch(sess.CharID()) {
		sess.Send(protocol.TypeWonderGateState, seq, protocol.WonderGateStateResp{
			OK:          false,
			ActiveGates: w.ActiveWonderGates(),
			Error:       "Não é possível entrar em WonderGate durante uma partida PvP/GvG.",
		})
		return
	}

	cm := w.classicsManager()
	nowUnix := time.Now().Unix()
	cm.mu.Lock()
	g, exists := cm.gates[req.GateID]
	var selected wonderGateEntry
	isActive := false
	if exists && g != nil && g.Active {
		if g.ExpiresAt == 0 || nowUnix < g.ExpiresAt {
			selected = *g
			isActive = true
		} else {
			g.Active = false
		}
	}
	cm.mu.Unlock()

	activeList := w.ActiveWonderGates()
	if !isActive {
		sess.Send(protocol.TypeWonderGateState, seq, protocol.WonderGateStateResp{
			OK:          false,
			ActiveGates: activeList,
			Error:       fmt.Sprintf("WonderGate %d não está ativo neste canal.", req.GateID),
		})
		return
	}

	bonusRoom, err := w.getOrCreateRoom(selected.DestMapID)
	if err != nil || bonusRoom == nil {
		sess.Send(protocol.TypeWonderGateState, seq, protocol.WonderGateStateResp{
			OK:          false,
			ActiveGates: activeList,
			Error:       fmt.Sprintf("Sala bônus %d indisponível.", selected.DestMapID),
		})
		return
	}

	if err := w.transitionPlayerToRoom(sess, bonusRoom, selected.X, selected.Y); err != nil {
		sess.Send(protocol.TypeWonderGateState, seq, protocol.WonderGateStateResp{
			OK:          false,
			ActiveGates: activeList,
			Error:       fmt.Sprintf("Falha ao entrar na sala bônus: %v", err),
		})
		return
	}

	sess.Send(protocol.TypeWonderGateState, seq, protocol.WonderGateStateResp{
		OK:            true,
		Event:         "entered",
		ActiveGates:   activeList,
		CurrentGateID: selected.GateID,
	})
}

// --- MemoryStone (Craftable Item 4125 / Classic Zed + Whitelist IsMemoryStoneAllowedMap 350/52) ---

func storeMemorySlotsToProto(slots []store.MemoryStoneSlot) []protocol.MemoryStoneSlot {
	out := make([]protocol.MemoryStoneSlot, 0, len(slots))
	for _, s := range slots {
		out = append(out, protocol.MemoryStoneSlot{
			Slot:  s.Slot,
			MapID: s.MapID,
			X:     s.X,
			Y:     s.Y,
			Label: s.Label,
		})
	}
	return out
}

func (w *World) handleMemoryStoneBind(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.MemoryStoneBindReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: []protocol.MemoryStoneSlot{},
			Error: "Requisição de MemoryStone inválida.",
		})
		return
	}

	charID := sess.CharID()
	curSlots, _ := w.store.MemoryStoneList(charID)
	protoCur := storeMemorySlotsToProto(curSlots)

	if req.Slot < 0 || req.Slot >= protocol.MemoryStoneMaxSlots {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoCur,
			Error: fmt.Sprintf("Slot de MemoryStone inválido (use 0 a %d).", protocol.MemoryStoneMaxSlots-1),
		})
		return
	}

	curRoom, inGameID := w.sessionRoomAndID(sess)
	if curRoom == nil || inGameID <= 0 {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoCur,
			Error: "Jogador não está em um mapa ativo.",
		})
		return
	}
	snap, ok := curRoom.PlayerSnapshot(inGameID)
	if !ok || snap.Char == nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoCur,
			Error: "Estado do personagem indisponível.",
		})
		return
	}

	curMapID := snap.Char.MapID
	// Strictly enforce canonical whitelist (350 allowed / 52 denied: blocks [Mission Map], 999, 989, 991, etc.)
	// and never allow binding inside any instanced room.
	if curRoom.IsInstance || w.gameData == nil || !w.gameData.IsMemoryStoneAllowedMap(curMapID) {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoCur,
			Error: fmt.Sprintf("Mapa %d não é permitido para gravação na MemoryStone.", curMapID),
		})
		return
	}

	label := strings.TrimSpace(req.Label)
	if label == "" && curRoom.MapData() != nil {
		label = curRoom.MapData().Name
	}
	if utf8.RuneCountInString(label) > memoryStoneMaxLabelRunes {
		label = string([]rune(label)[:memoryStoneMaxLabelRunes])
	}

	if _, err := w.store.MemoryStoneBind(charID, req.Slot, curMapID, snap.Char.X, snap.Char.Y, label); err != nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoCur,
			Error: fmt.Sprintf("Falha ao gravar slot da MemoryStone: %v", err),
		})
		return
	}

	updated, err := w.store.MemoryStoneList(charID)
	if err != nil {
		updated = curSlots
	}
	sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
		OK:    true,
		Event: "bound",
		Slots: storeMemorySlotsToProto(updated),
	})
}

func (w *World) handleMemoryStoneUse(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.MemoryStoneUseReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: []protocol.MemoryStoneSlot{},
			Error: "Requisição de teleporte MemoryStone inválida.",
		})
		return
	}

	charID := sess.CharID()
	slots, err := w.store.MemoryStoneList(charID)
	if err != nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: []protocol.MemoryStoneSlot{},
			Error: fmt.Sprintf("Erro ao consultar slots de MemoryStone: %v", err),
		})
		return
	}
	protoSlots := storeMemorySlotsToProto(slots)

	if req.Slot < 0 || req.Slot >= protocol.MemoryStoneMaxSlots {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: fmt.Sprintf("Slot de MemoryStone inválido (use 0 a %d).", protocol.MemoryStoneMaxSlots-1),
		})
		return
	}

	if w.pvpManager().isCharInActiveMatch(charID) {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: "Não é possível usar MemoryStone durante uma partida PvP/GvG.",
		})
		return
	}

	var target *store.MemoryStoneSlot
	for i := range slots {
		if slots[i].Slot == req.Slot {
			cp := slots[i]
			target = &cp
			break
		}
	}
	if target == nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: fmt.Sprintf("Slot %d da MemoryStone está vazio.", req.Slot),
		})
		return
	}

	if w.gameData == nil || !w.gameData.IsMemoryStoneAllowedMap(target.MapID) {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: fmt.Sprintf("Mapa destino %d não é permitido pela whitelist da MemoryStone.", target.MapID),
		})
		return
	}

	curRoom := w.sessionRoom(sess)
	if curRoom == nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: "Jogador não está em um mapa ativo.",
		})
		return
	}

	targetRoom, err := w.getOrCreateRoom(target.MapID)
	if err != nil || targetRoom == nil {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: fmt.Sprintf("Mapa destino %d indisponível.", target.MapID),
		})
		return
	}

	// Anti-P2W payment rule:
	//   1) Consume 1x craftable Teleport Stone [M] (item 4125) if present in inventory;
	//   2) Otherwise debit MemoryStoneZedFallbackCost (1000 Zed) classic currency;
	//   3) Reject if player owns neither item 4125 nor sufficient Zed.
	// Payment + new (MapID, X, Y) are persisted atomically in a single SaveCharacter inside
	// transitionPlayerToRoom; if transition fails, in-memory payment is rolled back cleanly.
	var (
		payErr    string
		usedItem  bool
		prevZed   int
		prevItems []store.ItemInstance
		invResp   protocol.InventoryUpdateResp
	)
	curRoom.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			payErr = "Jogador não encontrado no mapa."
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			payErr = "Personagem derrotado não pode usar MemoryStone."
			return
		}
		prevZed = pe.Char.Zed
		if socialConsumeItemLocked(pe.Char, protocol.ItemIDMemoryStone, 0, 1) {
			usedItem = true
		} else if pe.Char.Zed >= MemoryStoneZedFallbackCost {
			pe.Char.Zed -= MemoryStoneZedFallbackCost
		} else {
			payErr = fmt.Sprintf("É necessário possuir MemoryStone (item %d) ou %d Zed para teleportar.", protocol.ItemIDMemoryStone, MemoryStoneZedFallbackCost)
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		if usedItem {
			invResp.Reason = "memorystone_use_item"
		} else {
			invResp.Reason = "memorystone_use_zed"
		}
	})

	if payErr != "" {
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: payErr,
		})
		return
	}

	if err := w.transitionPlayerToRoom(sess, targetRoom, target.X, target.Y); err != nil {
		// Roll back in-memory payment if room transition did not complete.
		curRoom.runLocked(func(r *MapRoom) {
			if pe, ok := r.getPlayerBySession(sess); ok && pe.Char != nil {
				if usedItem {
					if prevItems != nil {
						pe.Char.Items = prevItems
					} else {
						_, _ = addItemToCharacter(pe.Char, r.gameData, store.ItemInstance{
							ItemID: protocol.ItemIDMemoryStone,
							Count:  1,
						})
					}
					pe.Char.SyncLegacyViews()
				} else {
					pe.Char.Zed = prevZed
				}
			}
		})
		sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
			OK:    false,
			Slots: protoSlots,
			Error: fmt.Sprintf("Falha ao teleportar com MemoryStone: %v", err),
		})
		return
	}

	sess.Send(protocol.TypeInventoryUpdate, 0, invResp)
	sess.Send(protocol.TypeMemoryStoneState, seq, protocol.MemoryStoneStateResp{
		OK:    true,
		Event: "teleported",
		Slots: protoSlots,
	})
}
