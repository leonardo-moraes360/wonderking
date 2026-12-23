package world

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const tradeRequestTTL = 30 * time.Second

type tradeOfferedEntry struct {
	Item  store.ItemInstance
	Count int
}

type tradeSide struct {
	CharID    int
	InGameID  int
	Name      string
	Session   *Session
	Zed       int64
	Offers    map[int64]*tradeOfferedEntry // keyed by source ItemInstance.UID
	Locked    bool
	Confirmed bool
}

func (ts *tradeSide) toProto() *protocol.TradeSideState {
	if ts == nil {
		return nil
	}
	uids := make([]int64, 0, len(ts.Offers))
	for uid := range ts.Offers {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })

	items := make([]protocol.TradeOfferItem, 0, len(uids))
	for _, uid := range uids {
		oe := ts.Offers[uid]
		var opts []protocol.ItemOption
		if len(oe.Item.Options) > 0 {
			opts = make([]protocol.ItemOption, len(oe.Item.Options))
			for i, o := range oe.Item.Options {
				opts[i] = protocol.ItemOption{Type: o.Type, Value: o.Value}
			}
		}
		items = append(items, protocol.TradeOfferItem{
			UID:          oe.Item.UID,
			ItemID:       oe.Item.ItemID,
			Count:        oe.Count,
			EnchantLevel: oe.Item.EnchantLevel,
			RareType:     oe.Item.RareType,
			Options:      opts,
		})
	}
	return &protocol.TradeSideState{
		CharID:    ts.CharID,
		InGameID:  ts.InGameID,
		Name:      ts.Name,
		Zed:       ts.Zed,
		Items:     items,
		Locked:    ts.Locked,
		Confirmed: ts.Confirmed,
	}
}

type tradeSession struct {
	ID        int64
	Status    string // requested | open | locked_one | locked_both | completed | cancelled
	MapID     int
	CreatedAt time.Time
	Initiator *tradeSide
	Partner   *tradeSide
}

func (ts *tradeSession) sideFor(charID int) (*tradeSide, *tradeSide) {
	if ts.Initiator != nil && ts.Initiator.CharID == charID {
		return ts.Initiator, ts.Partner
	}
	if ts.Partner != nil && ts.Partner.CharID == charID {
		return ts.Partner, ts.Initiator
	}
	return nil, nil
}

func (ts *tradeSession) toState(ok bool, reason, errMsg string) protocol.TradeStateResp {
	return protocol.TradeStateResp{
		OK:        ok,
		TradeID:   ts.ID,
		Status:    ts.Status,
		Initiator: ts.Initiator.toProto(),
		Partner:   ts.Partner.toProto(),
		Reason:    reason,
		Error:     errMsg,
	}
}

// TradeManager manages PlayerTrade FSM sessions, escrow UID locks, deterministic commit locking,
// and automatic cancellation on disconnect or map change.
type TradeManager struct {
	world       *World
	nextTradeID atomic.Int64

	mu            sync.Mutex
	byID          map[int64]*tradeSession
	byCharID      map[int]*tradeSession
	escrowByChar  map[int]map[int64]bool
	charMutexesMu sync.Mutex
	charMutexes   map[int]*sync.Mutex
}

func (w *World) tradeManager() *TradeManager {
	ext := w.getOrInitExt("trade", func() any {
		tm := &TradeManager{
			world:        w,
			byID:         make(map[int64]*tradeSession),
			byCharID:     make(map[int]*tradeSession),
			escrowByChar: make(map[int]map[int64]bool),
			charMutexes:  make(map[int]*sync.Mutex),
		}
		w.registerDisconnectHook(tm.onDisconnect)
		w.registerMapChangeHook(tm.onMapChange)
		return tm
	})
	return ext.(*TradeManager)
}

// initEconomyHooks eagerly registers economy lifecycle hooks (disconnect/map-change trade cleanup).
func (w *World) initEconomyHooks() {
	_ = w.tradeManager()
}

func (tm *TradeManager) charLock(charID int) *sync.Mutex {
	tm.charMutexesMu.Lock()
	defer tm.charMutexesMu.Unlock()
	m, ok := tm.charMutexes[charID]
	if !ok {
		m = &sync.Mutex{}
		tm.charMutexes[charID] = m
	}
	return m
}

// lockPairDeterministic acquires per-character commit mutexes in strictly ascending CharID order (anti-deadlock).
func (tm *TradeManager) lockPairDeterministic(charA, charB int) func() {
	a, b := charA, charB
	if a > b {
		a, b = b, a
	}
	muA := tm.charLock(a)
	muB := tm.charLock(b)
	muA.Lock()
	if b != a {
		muB.Lock()
	}
	return func() {
		if b != a {
			muB.Unlock()
		}
		muA.Unlock()
	}
}

// IsItemLocked reports whether itemUID of charID is currently held in an active trade escrow.
func (tm *TradeManager) IsItemLocked(charID int, itemUID int64) bool {
	if itemUID <= 0 || charID <= 0 {
		return false
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if m, ok := tm.escrowByChar[charID]; ok {
		return m[itemUID]
	}
	return false
}

// LockedUIDsCopy returns a snapshot of all trade-locked UIDs for charID.
func (tm *TradeManager) LockedUIDsCopy(charID int) map[int64]bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	src := tm.escrowByChar[charID]
	if len(src) == 0 {
		return nil
	}
	cp := make(map[int64]bool, len(src))
	for k, v := range src {
		if v {
			cp[k] = true
		}
	}
	return cp
}

// IsCharTrading reports whether charID currently participates in an open/pending trade.
func (tm *TradeManager) IsCharTrading(charID int) bool {
	if charID <= 0 {
		return false
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	_, ok := tm.byCharID[charID]
	return ok
}

func (tm *TradeManager) releaseTradeLocked(ts *tradeSession) {
	if ts == nil {
		return
	}
	delete(tm.byID, ts.ID)
	if ts.Initiator != nil {
		if cur, ok := tm.byCharID[ts.Initiator.CharID]; ok && cur == ts {
			delete(tm.byCharID, ts.Initiator.CharID)
		}
		delete(tm.escrowByChar, ts.Initiator.CharID)
	}
	if ts.Partner != nil {
		if cur, ok := tm.byCharID[ts.Partner.CharID]; ok && cur == ts {
			delete(tm.byCharID, ts.Partner.CharID)
		}
		delete(tm.escrowByChar, ts.Partner.CharID)
	}
}

func (tm *TradeManager) cancelForChar(charID int, reason string) {
	if charID <= 0 {
		return
	}
	tm.mu.Lock()
	ts, ok := tm.byCharID[charID]
	if !ok {
		tm.mu.Unlock()
		return
	}
	ts.Status = protocol.TradeStatusCancelled
	resp := ts.toState(true, reason, "")
	initSess := ts.Initiator.Session
	partSess := ts.Partner.Session
	tm.releaseTradeLocked(ts)
	tm.mu.Unlock()

	if initSess != nil {
		initSess.Send(protocol.TypeTradeState, 0, resp)
	}
	if partSess != nil {
		partSess.Send(protocol.TypeTradeState, 0, resp)
	}
}

func (tm *TradeManager) onDisconnect(s *Session) {
	if s == nil {
		return
	}
	tm.cancelForChar(s.CharID(), "disconnect")
}

func (tm *TradeManager) onMapChange(s *Session, _, _ int) {
	if s == nil {
		return
	}
	tm.cancelForChar(s.CharID(), "map_change")
}

func (tm *TradeManager) pruneExpiredLocked(now time.Time) {
	for _, ts := range tm.byID {
		if ts.Status == protocol.TradeStatusRequested && now.Sub(ts.CreatedAt) > tradeRequestTTL {
			tm.releaseTradeLocked(ts)
		}
	}
}

func sendTradeError(s *Session, seq int, tradeID int64, msg string) {
	s.Send(protocol.TypeTradeState, seq, protocol.TradeStateResp{
		OK:      false,
		TradeID: tradeID,
		Error:   msg,
	})
}

// handleTradeRequest handles `trade.request`: initiates a P2P trade request (same map, neither trading).
func (w *World) handleTradeRequest(s *Session, seq int, payload json.RawMessage) {
	var req protocol.TradeRequestReq
	if err := json.Unmarshal(payload, &req); err != nil || req.TargetInGameID <= 0 {
		sendTradeError(s, seq, 0, "Pedido de troca inválido.")
		return
	}

	myIGID, myMapID, myInst := s.InGameLocation()
	if myIGID <= 0 || myIGID == req.TargetInGameID {
		sendTradeError(s, seq, 0, "Alvo de troca inválido.")
		return
	}
	targetSess := w.findSessionByInGameID(req.TargetInGameID)
	if targetSess == nil {
		sendTradeError(s, seq, 0, "Jogador alvo não encontrado online.")
		return
	}
	_, tgtMapID, tgtInst := targetSess.InGameLocation()
	if myMapID != tgtMapID || myInst != tgtInst {
		sendTradeError(s, seq, 0, "Ambos os jogadores precisam estar no mesmo mapa para negociar.")
		return
	}
	if targetSess.Options().RefuseTrade {
		sendTradeError(s, seq, 0, "O jogador alvo está recusando pedidos de troca.")
		return
	}

	tm := w.tradeManager()
	tm.mu.Lock()
	tm.pruneExpiredLocked(time.Now())
	if _, busy := tm.byCharID[s.CharID()]; busy {
		tm.mu.Unlock()
		sendTradeError(s, seq, 0, "Você já está em uma negociação ativa.")
		return
	}
	if _, busy := tm.byCharID[targetSess.CharID()]; busy {
		tm.mu.Unlock()
		sendTradeError(s, seq, 0, "O jogador alvo já está em outra negociação.")
		return
	}

	tid := tm.nextTradeID.Add(1)
	ts := &tradeSession{
		ID:        tid,
		Status:    protocol.TradeStatusRequested,
		MapID:     myMapID,
		CreatedAt: time.Now(),
		Initiator: &tradeSide{
			CharID:   s.CharID(),
			InGameID: myIGID,
			Name:     s.CharName(),
			Session:  s,
			Offers:   make(map[int64]*tradeOfferedEntry),
		},
		Partner: &tradeSide{
			CharID:   targetSess.CharID(),
			InGameID: req.TargetInGameID,
			Name:     targetSess.CharName(),
			Session:  targetSess,
			Offers:   make(map[int64]*tradeOfferedEntry),
		},
	}
	tm.byID[tid] = ts
	tm.byCharID[ts.Initiator.CharID] = ts
	tm.byCharID[ts.Partner.CharID] = ts
	tm.escrowByChar[ts.Initiator.CharID] = make(map[int64]bool)
	tm.escrowByChar[ts.Partner.CharID] = make(map[int64]bool)
	resp := ts.toState(true, "requested", "")
	tm.mu.Unlock()

	s.Send(protocol.TypeTradeState, seq, resp)
	targetSess.Send(protocol.TypeTradeState, 0, resp)
}

// handleTradeRespond handles `trade.respond`: accepts (requested -> open) or declines (cancelled).
func (w *World) handleTradeRespond(s *Session, seq int, payload json.RawMessage) {
	var req protocol.TradeRespondReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendTradeError(s, seq, 0, "Resposta de troca inválida.")
		return
	}

	tm := w.tradeManager()
	tm.mu.Lock()
	tm.pruneExpiredLocked(time.Now())

	ts, ok := tm.byCharID[s.CharID()]
	if !ok || ts.Status != protocol.TradeStatusRequested {
		tm.mu.Unlock()
		sendTradeError(s, seq, req.TradeID, "Nenhum pedido de troca pendente.")
		return
	}
	if req.TradeID > 0 && ts.ID != req.TradeID {
		tm.mu.Unlock()
		sendTradeError(s, seq, req.TradeID, "ID de troca não corresponde ao pedido ativo.")
		return
	}
	if ts.Partner.CharID != s.CharID() {
		tm.mu.Unlock()
		sendTradeError(s, seq, ts.ID, "Apenas o jogador convidado pode responder ao pedido.")
		return
	}

	initSess := ts.Initiator.Session
	partSess := ts.Partner.Session
	if !req.Accept {
		ts.Status = protocol.TradeStatusCancelled
		resp := ts.toState(true, "declined", "")
		tm.releaseTradeLocked(ts)
		tm.mu.Unlock()
		partSess.Send(protocol.TypeTradeState, seq, resp)
		if initSess != nil {
			initSess.Send(protocol.TypeTradeState, 0, resp)
		}
		return
	}

	ts.Status = protocol.TradeStatusOpen
	resp := ts.toState(true, "accepted", "")
	tm.mu.Unlock()

	partSess.Send(protocol.TypeTradeState, seq, resp)
	if initSess != nil {
		initSess.Send(protocol.TypeTradeState, 0, resp)
	}
}

// handleTradeOffer handles `trade.offer`: adds/removes items in escrow or adjusts offered Zed.
// Any offer modification in locked_one resets both locks and returns the FSM to open.
func (w *World) handleTradeOffer(s *Session, seq int, payload json.RawMessage) {
	var req protocol.TradeOfferReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendTradeError(s, seq, 0, "Oferta de troca inválida.")
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		sendTradeError(s, seq, req.TradeID, ErrPlayerNotInRoom.Error())
		return
	}

	// Snapshot character items & Zed safely on the room goroutine.
	var charSnap *store.Character
	room.runLocked(func(r *MapRoom) {
		if pe, ok := r.getPlayerBySession(s); ok && pe.Char != nil {
			charSnap = pe.Char.Clone()
		}
	})
	if charSnap == nil {
		sendTradeError(s, seq, req.TradeID, ErrPlayerNotInRoom.Error())
		return
	}

	tm := w.tradeManager()
	tm.mu.Lock()
	ts, ok := tm.byCharID[s.CharID()]
	if !ok {
		tm.mu.Unlock()
		sendTradeError(s, seq, req.TradeID, "Nenhuma troca ativa.")
		return
	}
	if req.TradeID > 0 && ts.ID != req.TradeID {
		tm.mu.Unlock()
		sendTradeError(s, seq, req.TradeID, "ID de troca inválido.")
		return
	}
	if ts.Status != protocol.TradeStatusOpen && ts.Status != protocol.TradeStatusLockedOne {
		tm.mu.Unlock()
		sendTradeError(s, seq, ts.ID, "Não é possível alterar ofertas neste estado da troca.")
		return
	}

	mine, other := ts.sideFor(s.CharID())
	if mine == nil {
		tm.mu.Unlock()
		sendTradeError(s, seq, ts.ID, "Participante inválido.")
		return
	}

	// Validate & apply Zed offer change.
	if req.Zed != nil {
		if *req.Zed < 0 || *req.Zed > int64(charSnap.Zed) {
			tm.mu.Unlock()
			sendTradeError(s, seq, ts.ID, store.ErrInsufficientZed.Error())
			return
		}
		mine.Zed = *req.Zed
	}

	// Validate & apply RemoveItemUID.
	if req.RemoveItemUID > 0 {
		if _, exists := mine.Offers[req.RemoveItemUID]; !exists {
			tm.mu.Unlock()
			sendTradeError(s, seq, ts.ID, store.ErrItemNotFound.Error())
			return
		}
		delete(mine.Offers, req.RemoveItemUID)
		if em := tm.escrowByChar[mine.CharID]; em != nil {
			delete(em, req.RemoveItemUID)
		}
	}

	// Validate & apply AddItemUID (into escrow, rejecting duplicate UID, equipped, Cash, or excluded P2W).
	if req.AddItemUID > 0 {
		if _, already := mine.Offers[req.AddItemUID]; already {
			tm.mu.Unlock()
			sendTradeError(s, seq, ts.ID, "item já está ofertado em escrow nesta troca")
			return
		}
		idx, found := findCharItemIndex(charSnap, req.AddItemUID, 0, 0)
		if !found {
			tm.mu.Unlock()
			sendTradeError(s, seq, ts.ID, store.ErrItemNotFound.Error())
			return
		}
		item := charSnap.Items[idx]
		if item.Container != store.ContainerEquip && item.Container != store.ContainerEtc {
			tm.mu.Unlock()
			sendTradeError(s, seq, ts.ID, "apenas itens das bolsas Equip ou Etc podem ser negociados")
			return
		}
		if w.gameData != nil && w.gameData.IsExcludedItem(item.ItemID) {
			tm.mu.Unlock()
			sendTradeError(s, seq, ts.ID, ErrExcludedP2WItem.Error())
			return
		}
		cnt := req.AddCount
		if cnt <= 0 {
			cnt = item.Count
		}
		if cnt > item.Count {
			tm.mu.Unlock()
			sendTradeError(s, seq, ts.ID, store.ErrInvalidAmount.Error())
			return
		}
		mine.Offers[item.UID] = &tradeOfferedEntry{Item: item, Count: cnt}
		if tm.escrowByChar[mine.CharID] == nil {
			tm.escrowByChar[mine.CharID] = make(map[int64]bool)
		}
		tm.escrowByChar[mine.CharID][item.UID] = true
	}

	// Any offer modification unlocks BOTH sides and returns FSM to open (docs/24 §4.1).
	mine.Locked = false
	mine.Confirmed = false
	other.Locked = false
	other.Confirmed = false
	ts.Status = protocol.TradeStatusOpen

	resp := ts.toState(true, "offer_updated", "")
	otherSess := other.Session
	tm.mu.Unlock()

	s.Send(protocol.TypeTradeState, seq, resp)
	if otherSess != nil {
		otherSess.Send(protocol.TypeTradeState, 0, resp)
	}
}

// handleTradeLock handles `trade.lock`: locks caller's offer (open -> locked_one -> locked_both).
func (w *World) handleTradeLock(s *Session, seq int, payload json.RawMessage) {
	var req protocol.TradeLockReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendTradeError(s, seq, 0, "Pedido de trava inválido.")
		return
	}

	tm := w.tradeManager()
	tm.mu.Lock()
	ts, ok := tm.byCharID[s.CharID()]
	if !ok {
		tm.mu.Unlock()
		sendTradeError(s, seq, req.TradeID, "Nenhuma troca ativa.")
		return
	}
	if ts.Status != protocol.TradeStatusOpen && ts.Status != protocol.TradeStatusLockedOne {
		tm.mu.Unlock()
		sendTradeError(s, seq, ts.ID, "Estado da troca não permite travar ofertas.")
		return
	}

	mine, other := ts.sideFor(s.CharID())
	mine.Locked = true
	if mine.Locked && other.Locked {
		ts.Status = protocol.TradeStatusLockedBoth
	} else {
		ts.Status = protocol.TradeStatusLockedOne
	}
	resp := ts.toState(true, "locked", "")
	otherSess := other.Session
	tm.mu.Unlock()

	s.Send(protocol.TypeTradeState, seq, resp)
	if otherSess != nil {
		otherSess.Send(protocol.TypeTradeState, 0, resp)
	}
}

// handleTradeConfirm handles `trade.confirm`: requires locked_both; once both confirm, acquires
// deterministic locks min(CharID)<max(CharID), verifies space, commits via store.CommitTrade ACID,
// reloads both characters, and sends trade.state + inventory.update to both.
func (w *World) handleTradeConfirm(s *Session, seq int, payload json.RawMessage) {
	var req protocol.TradeConfirmReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendTradeError(s, seq, 0, "Confirmação de troca inválida.")
		return
	}

	tm := w.tradeManager()
	tm.mu.Lock()
	ts, ok := tm.byCharID[s.CharID()]
	if !ok {
		tm.mu.Unlock()
		sendTradeError(s, seq, req.TradeID, "Nenhuma troca ativa.")
		return
	}
	if ts.Status != protocol.TradeStatusLockedBoth {
		tm.mu.Unlock()
		sendTradeError(s, seq, ts.ID, "Ambos os jogadores precisam travar as ofertas antes de confirmar.")
		return
	}

	mine, other := ts.sideFor(s.CharID())
	mine.Confirmed = true
	if !other.Confirmed {
		resp := ts.toState(true, "confirmed_one", "")
		otherSess := other.Session
		tm.mu.Unlock()
		s.Send(protocol.TypeTradeState, seq, resp)
		if otherSess != nil {
			otherSess.Send(protocol.TypeTradeState, 0, resp)
		}
		return
	}

	// Both confirmed: detach from active table and execute atomic commit under deterministic lock pair.
	sideA := ts.Initiator
	sideB := ts.Partner
	tm.releaseTradeLocked(ts)
	tm.mu.Unlock()

	unlockPair := tm.lockPairDeterministic(sideA.CharID, sideB.CharID)
	defer unlockPair()

	if err := w.executeTradeCommit(sideA, sideB); err != nil {
		ts.Status = protocol.TradeStatusCancelled
		failResp := ts.toState(false, "commit_failed", err.Error())
		if sideA.Session != nil {
			sideA.Session.Send(protocol.TypeTradeState, seqIfMatch(sideA.Session, s, seq), failResp)
		}
		if sideB.Session != nil {
			sideB.Session.Send(protocol.TypeTradeState, seqIfMatch(sideB.Session, s, seq), failResp)
		}
		return
	}

	// Reload persisted snapshots into in-room PlayerEntities and send inventory.update + trade.state.
	invA := w.reloadCharIntoRoom(sideA.Session, "trade_complete")
	invB := w.reloadCharIntoRoom(sideB.Session, "trade_complete")

	ts.Status = protocol.TradeStatusCompleted
	doneResp := ts.toState(true, "completed", "")
	if sideA.Session != nil {
		sideA.Session.Send(protocol.TypeTradeState, seqIfMatch(sideA.Session, s, seq), doneResp)
		if invA != nil {
			sideA.Session.Send(protocol.TypeInventoryUpdate, 0, *invA)
		}
	}
	if sideB.Session != nil {
		sideB.Session.Send(protocol.TypeTradeState, seqIfMatch(sideB.Session, s, seq), doneResp)
		if invB != nil {
			sideB.Session.Send(protocol.TypeInventoryUpdate, 0, *invB)
		}
	}
}

func seqIfMatch(target, caller *Session, seq int) int {
	if target == caller {
		return seq
	}
	return 0
}

func (w *World) executeTradeCommit(sideA, sideB *tradeSide) error {
	// Flush latest in-memory character states before validating against SQLite.
	w.flushSessionCharToStore(sideA.Session)
	w.flushSessionCharToStore(sideB.Session)

	charA, okA := w.store.GetCharacter(sideA.CharID)
	charB, okB := w.store.GetCharacter(sideB.CharID)
	if !okA || !okB {
		return store.ErrCharNotFound
	}

	zedDeltaA := sideB.Zed - sideA.Zed
	zedDeltaB := sideA.Zed - sideB.Zed
	if int64(charA.Zed)+zedDeltaA < 0 || int64(charA.Zed)+zedDeltaA > store.MaxZed {
		return store.ErrInsufficientZed
	}
	if int64(charB.Zed)+zedDeltaB < 0 || int64(charB.Zed)+zedDeltaB > store.MaxZed {
		return store.ErrInsufficientZed
	}

	removeA, toB, remainderA, err := buildSideTransfer(charA, sideA.Offers, w.gameData)
	if err != nil {
		return err
	}
	removeB, toA, remainderB, err := buildSideTransfer(charB, sideB.Offers, w.gameData)
	if err != nil {
		return err
	}

	// Simulate post-removal capacity in memory without mutating DB (docs/24 §4.1).
	simA := simulateRemoveUIDs(charA, removeA)
	simB := simulateRemoveUIDs(charB, removeB)
	itemsToA := append(remainderA, toA...)
	itemsToB := append(remainderB, toB...)
	if !canFitItemsInCharacter(simA, w.gameData, itemsToA) || !canFitItemsInCharacter(simB, w.gameData, itemsToB) {
		return errInventoryFull
	}

	// Pass Slot = -1 so CommitTrade allocates lowest free slot atomically inside SQLite tx.
	for i := range itemsToA {
		itemsToA[i].Slot = -1
	}
	for i := range itemsToB {
		itemsToB[i].Slot = -1
	}

	return w.store.CommitTrade(
		sideA.CharID, sideB.CharID,
		zedDeltaA, zedDeltaB,
		itemsToA, itemsToB,
		removeA, removeB,
	)
}

func buildSideTransfer(ch *store.Character, offers map[int64]*tradeOfferedEntry, gd *data.GameData) (
	removeUIDs []int64,
	toPartner []store.ItemInstance,
	remainders []store.ItemInstance,
	err error,
) {
	uids := make([]int64, 0, len(offers))
	for uid := range offers {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })

	for _, uid := range uids {
		oe := offers[uid]
		idx, found := findCharItemIndex(ch, uid, 0, 0)
		if !found {
			return nil, nil, nil, store.ErrItemNotFound
		}
		cur := ch.Items[idx]
		if cur.Container != store.ContainerEquip && cur.Container != store.ContainerEtc {
			return nil, nil, nil, errContainerForbidden
		}
		if gd != nil && gd.IsExcludedItem(cur.ItemID) {
			return nil, nil, nil, ErrExcludedP2WItem
		}
		if oe.Count <= 0 || oe.Count > cur.Count {
			return nil, nil, nil, store.ErrInvalidAmount
		}
		removeUIDs = append(removeUIDs, uid)
		transferred := store.ItemInstance{
			ItemID:       cur.ItemID,
			Container:    cur.Container,
			Slot:         -1,
			Count:        oe.Count,
			EnchantLevel: cur.EnchantLevel,
			RareType:     cur.RareType,
			Options:      append([]store.ItemOption(nil), cur.Options...),
		}
		toPartner = append(toPartner, transferred)
		if rem := cur.Count - oe.Count; rem > 0 {
			remainders = append(remainders, store.ItemInstance{
				ItemID:       cur.ItemID,
				Container:    cur.Container,
				Slot:         -1,
				Count:        rem,
				EnchantLevel: cur.EnchantLevel,
				RareType:     cur.RareType,
				Options:      append([]store.ItemOption(nil), cur.Options...),
			})
		}
	}
	return removeUIDs, toPartner, remainders, nil
}

func simulateRemoveUIDs(ch *store.Character, removeUIDs []int64) *store.Character {
	sim := ch.Clone()
	rm := make(map[int64]bool, len(removeUIDs))
	for _, u := range removeUIDs {
		rm[u] = true
	}
	kept := make([]store.ItemInstance, 0, len(sim.Items))
	for _, it := range sim.Items {
		if !rm[it.UID] {
			kept = append(kept, it)
		}
	}
	sim.Items = kept
	return sim
}

func (w *World) flushSessionCharToStore(s *Session) {
	if s == nil {
		return
	}
	room := w.sessionRoom(s)
	if room == nil {
		return
	}
	room.runLocked(func(r *MapRoom) {
		if pe, ok := r.getPlayerBySession(s); ok && pe.Char != nil {
			_ = recalcAndPersistInventory(r, pe)
		}
	})
}

func (w *World) reloadCharIntoRoom(s *Session, reason string) *protocol.InventoryUpdateResp {
	if s == nil {
		return nil
	}
	room := w.sessionRoom(s)
	if room == nil {
		return nil
	}
	var resp *protocol.InventoryUpdateResp
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok || pe.Char == nil {
			return
		}
		if fresh, okFresh := r.store.GetCharacter(pe.Char.CharID); okFresh {
			pe.Char.Zed = fresh.Zed
			pe.Char.Items = fresh.Items
			pe.Char.SyncLegacyViews()
			r.syncPlayerDerivedLocked(pe)
		}
		inv := r.buildInventoryUpdate(pe.Char)
		inv.Reason = reason
		resp = &inv
	})
	return resp
}

// handleTradeCancel handles `trade.cancel`: cancels active trade, releases escrow, notifies partner.
func (w *World) handleTradeCancel(s *Session, seq int, payload json.RawMessage) {
	var req protocol.TradeCancelReq
	_ = json.Unmarshal(payload, &req)

	tm := w.tradeManager()
	tm.mu.Lock()
	ts, ok := tm.byCharID[s.CharID()]
	if !ok {
		tm.mu.Unlock()
		sendTradeError(s, seq, req.TradeID, fmt.Sprintf("nenhuma troca ativa para cancelar"))
		return
	}
	ts.Status = protocol.TradeStatusCancelled
	resp := ts.toState(true, "cancelled", "")
	initSess := ts.Initiator.Session
	partSess := ts.Partner.Session
	tm.releaseTradeLocked(ts)
	tm.mu.Unlock()

	if initSess != nil {
		initSess.Send(protocol.TypeTradeState, seqIfMatch(initSess, s, seq), resp)
	}
	if partSess != nil {
		partSess.Send(protocol.TypeTradeState, seqIfMatch(partSess, s, seq), resp)
	}
}
