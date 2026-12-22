package world

import (
	"encoding/json"
	"errors"
	"sync"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

// PlayerStoreManager tracks open player stores in Map 994 (Open Market) and ensures
// automatic escrow release on disconnect or map change.
type PlayerStoreManager struct {
	world *World

	mu         sync.Mutex
	openByChar map[int]int64 // charID -> storeID
}

func (w *World) playerStoreManager() *PlayerStoreManager {
	ext := w.getOrInitExt("player_store", func() any {
		pm := &PlayerStoreManager{
			world:      w,
			openByChar: make(map[int]int64),
		}
		w.registerDisconnectHook(pm.onDisconnect)
		w.registerMapChangeHook(pm.onMapChange)
		return pm
	})
	return ext.(*PlayerStoreManager)
}

// initWave3CommerceHooks eagerly registers Wave 3 commerce lifecycle hooks
// (automatic PlayerStore escrow release on disconnect and map change).
func (w *World) initWave3CommerceHooks() {
	_ = w.playerStoreManager()
}

func (pm *PlayerStoreManager) setOpen(charID int, storeID int64) {
	pm.mu.Lock()
	pm.openByChar[charID] = storeID
	pm.mu.Unlock()
}

func (pm *PlayerStoreManager) clearOpen(charID int) (int64, bool) {
	pm.mu.Lock()
	id, ok := pm.openByChar[charID]
	delete(pm.openByChar, charID)
	pm.mu.Unlock()
	return id, ok
}

// HasOpenStore reports whether charID currently has an active open player store.
func (pm *PlayerStoreManager) HasOpenStore(charID int) bool {
	pm.mu.Lock()
	_, ok := pm.openByChar[charID]
	pm.mu.Unlock()
	return ok
}

func (pm *PlayerStoreManager) onDisconnect(s *Session) {
	if s == nil {
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		return
	}
	_, tracked := pm.clearOpen(charID)
	if !tracked {
		return
	}
	// Flush current character state, return escrowed items atomically, and reload into room
	// BEFORE detachFromWorld calls SaveCharacter so returned items are never overwritten.
	pm.world.flushSessionCharToStore(s)
	if _, err := pm.world.store.PlayerStoreClose(charID); err != nil && !errors.Is(err, store.ErrStoreNotFound) {
		return
	}
	_ = pm.world.reloadCharIntoRoom(s, "pstore_disconnect_close")
}

func (pm *PlayerStoreManager) onMapChange(s *Session, fromMapID, toMapID int) {
	if s == nil || fromMapID == toMapID {
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		return
	}
	allowedMap := pm.world.playerStoreAllowedMapID()
	if toMapID == allowedMap {
		return
	}
	storeID, tracked := pm.clearOpen(charID)
	if !tracked {
		return
	}
	// Close store and reload character BEFORE transitionPlayerToRoom calls SaveCharacter.
	pm.world.flushSessionCharToStore(s)
	if _, err := pm.world.store.PlayerStoreClose(charID); err != nil && !errors.Is(err, store.ErrStoreNotFound) {
		return
	}
	invResp := pm.world.reloadCharIntoRoom(s, "pstore_map_change_close")
	s.Send(protocol.TypePStoreState, 0, protocol.PStoreStateResp{
		OK:    true,
		Event: "closed",
		Store: &protocol.PStoreStateInfo{
			StoreID:       storeID,
			OwnerCharID:   charID,
			OwnerInGameID: s.InGameID(),
			OwnerName:     s.CharName(),
			MapID:         allowedMap,
			Status:        protocol.PStoreStatusClosed,
			Items:         []protocol.PStoreItemState{},
		},
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}

func (w *World) playerStoreAllowedMapID() int {
	if w.gameData != nil {
		if id := w.gameData.GetPlayerStoreMapID(); id > 0 {
			return id
		}
	}
	return protocol.MapIDPlayerStore
}

func (w *World) pstoreToProto(ps *store.PlayerStore) *protocol.PStoreStateInfo {
	if ps == nil {
		return nil
	}
	items := make([]protocol.PStoreItemState, 0, len(ps.Items))
	for _, it := range ps.Items {
		var opts []protocol.ItemOption
		if len(it.Options) > 0 {
			opts = make([]protocol.ItemOption, len(it.Options))
			for i, o := range it.Options {
				opts[i] = protocol.ItemOption{Type: o.Type, Value: o.Value}
			}
		}
		items = append(items, protocol.PStoreItemState{
			StoreItemID:  it.ID,
			ItemUID:      it.ItemUID,
			ItemID:       it.ItemID,
			Count:        it.Count,
			PriceZed:     it.PriceZed,
			EnchantLevel: it.EnchantLevel,
			RareType:     it.RareType,
			Options:      opts,
		})
	}
	var ownerInGameID int
	if ownerSess := w.findSessionByCharID(ps.OwnerCharID); ownerSess != nil {
		ownerInGameID = ownerSess.InGameID()
	}
	return &protocol.PStoreStateInfo{
		StoreID:       ps.StoreID,
		OwnerCharID:   ps.OwnerCharID,
		OwnerInGameID: ownerInGameID,
		OwnerName:     ps.OwnerName,
		Title:         ps.Title,
		MapID:         ps.MapID,
		X:             ps.X,
		Y:             ps.Y,
		Status:        ps.Status,
		Items:         items,
	}
}

func sendPStoreError(s *Session, seq int, msg string) {
	s.Send(protocol.TypePStoreState, seq, protocol.PStoreStateResp{
		OK:    false,
		Event: "error",
		Error: msg,
	})
}

// handlePStoreOpen handles `pstore.open`: restricted strictly to Map 994 (Open Market),
// validates real ItemInstance.UID ownership (anti-forgery), moves items into ACID escrow,
// and replies with `pstore.state` + `inventory.update`.
func (w *World) handlePStoreOpen(s *Session, seq int, payload json.RawMessage) {
	var req protocol.PStoreOpenReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendPStoreError(s, seq, "Pedido de abertura de loja inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendPStoreError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	room := w.sessionRoom(s)
	if room == nil || room.mapData == nil {
		sendPStoreError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	mapID := room.mapData.MapID
	allowedMapID := w.playerStoreAllowedMapID()
	if mapID != allowedMapID {
		sendPStoreError(s, seq, store.ErrStoreInvalidMap.Error())
		return
	}
	if len(req.Items) == 0 || len(req.Items) > store.PlayerStoreMaxItems {
		sendPStoreError(s, seq, store.ErrInvalidAmount.Error())
		return
	}

	tm := w.tradeManager()
	if tm.IsCharTrading(charID) {
		sendPStoreError(s, seq, errItemInTradeEscrow.Error())
		return
	}

	var posX, posY float64
	room.runLocked(func(r *MapRoom) {
		if pe, ok := r.getPlayerBySession(s); ok && pe.Char != nil {
			posX = pe.Char.X
			posY = pe.Char.Y
		}
	})

	w.flushSessionCharToStore(s)

	ch, ok := w.store.GetCharacter(charID)
	if !ok {
		sendPStoreError(s, seq, store.ErrCharNotFound.Error())
		return
	}

	inputs := make([]store.PlayerStoreItemInput, 0, len(req.Items))
	for _, ri := range req.Items {
		if ri.ItemUID <= 0 || ri.PriceZed <= 0 || ri.PriceZed > store.MaxZed || ri.Count < 0 {
			sendPStoreError(s, seq, store.ErrInvalidAmount.Error())
			return
		}
		if tm.IsItemLocked(charID, ri.ItemUID) {
			sendPStoreError(s, seq, errItemInTradeEscrow.Error())
			return
		}
		idx, found := findCharItemIndex(ch, ri.ItemUID, 0, 0)
		if !found {
			sendPStoreError(s, seq, store.ErrItemNotFound.Error())
			return
		}
		item := ch.Items[idx]
		if item.Container == data.ContainerCashForbidden {
			sendPStoreError(s, seq, errContainerForbidden.Error())
			return
		}
		if item.Container == store.ContainerEquipped {
			sendPStoreError(s, seq, "desequipe o item antes de colocá-lo na loja")
			return
		}
		if w.gameData != nil && w.gameData.IsExcludedItem(item.ItemID) {
			sendPStoreError(s, seq, ErrExcludedP2WItem.Error())
			return
		}
		cnt := ri.Count
		if cnt <= 0 {
			cnt = item.Count
		}
		if cnt > item.Count {
			sendPStoreError(s, seq, store.ErrInvalidAmount.Error())
			return
		}
		inputs = append(inputs, store.PlayerStoreItemInput{
			ItemUID:  ri.ItemUID,
			Count:    cnt,
			PriceZed: ri.PriceZed,
		})
	}

	ps, err := w.store.PlayerStoreOpen(charID, req.Title, allowedMapID, posX, posY, inputs)
	if err != nil {
		sendPStoreError(s, seq, err.Error())
		return
	}
	w.playerStoreManager().setOpen(charID, ps.StoreID)

	invResp := w.reloadCharIntoRoom(s, "pstore_open")
	s.Send(protocol.TypePStoreState, seq, protocol.PStoreStateResp{
		OK:    true,
		Event: "opened",
		Store: w.pstoreToProto(ps),
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}

// handlePStoreClose handles `pstore.close`: closes the caller's open store and returns all
// escrowed items atomically to inventory.
func (w *World) handlePStoreClose(s *Session, seq int, payload json.RawMessage) {
	var req protocol.PStoreCloseReq
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	charID := s.CharID()
	if charID <= 0 {
		sendPStoreError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	w.flushSessionCharToStore(s)

	if _, err := w.store.PlayerStoreClose(charID); err != nil {
		sendPStoreError(s, seq, err.Error())
		return
	}
	storeID, _ := w.playerStoreManager().clearOpen(charID)

	invResp := w.reloadCharIntoRoom(s, "pstore_close")
	s.Send(protocol.TypePStoreState, seq, protocol.PStoreStateResp{
		OK:    true,
		Event: "closed",
		Store: &protocol.PStoreStateInfo{
			StoreID:       storeID,
			OwnerCharID:   charID,
			OwnerInGameID: s.InGameID(),
			OwnerName:     s.CharName(),
			MapID:         w.playerStoreAllowedMapID(),
			Status:        protocol.PStoreStatusClosed,
			Items:         []protocol.PStoreItemState{},
		},
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}

// handlePStoreList handles `pstore.list`: lists all open player stores in Map 994 (Open Market).
func (w *World) handlePStoreList(s *Session, seq int, payload json.RawMessage) {
	var req protocol.PStoreListReq
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	stores, err := w.store.PlayerStoreList(w.playerStoreAllowedMapID())
	if err != nil {
		sendPStoreError(s, seq, err.Error())
		return
	}
	out := make([]protocol.PStoreStateInfo, 0, len(stores))
	for i := range stores {
		if info := w.pstoreToProto(&stores[i]); info != nil {
			out = append(out, *info)
		}
	}
	s.Send(protocol.TypePStoreState, seq, protocol.PStoreStateResp{
		OK:     true,
		Event:  "list",
		Stores: out,
	})
}

// handlePStoreView handles `pstore.view`: returns the detailed item listings of an open store.
func (w *World) handlePStoreView(s *Session, seq int, payload json.RawMessage) {
	var req protocol.PStoreViewReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendPStoreError(s, seq, "Pedido de visualização de loja inválido.")
		return
	}
	ps, ok, err := w.store.PlayerStoreGet(req.StoreID)
	if err != nil {
		sendPStoreError(s, seq, err.Error())
		return
	}
	if !ok {
		sendPStoreError(s, seq, store.ErrStoreNotFound.Error())
		return
	}
	if ps.Status != protocol.PStoreStatusOpen {
		sendPStoreError(s, seq, store.ErrStoreClosed.Error())
		return
	}
	s.Send(protocol.TypePStoreState, seq, protocol.PStoreStateResp{
		OK:    true,
		Event: "view",
		Store: w.pstoreToProto(ps),
	})
}

// handlePStoreBuy handles `pstore.buy`: executes 0%-tax ACID purchase from an open store in Map 994,
// syncs buyer & online owner inventories, and auto-closes the store if emptied.
func (w *World) handlePStoreBuy(s *Session, seq int, payload json.RawMessage) {
	var req protocol.PStoreBuyReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendPStoreError(s, seq, "Pedido de compra em loja inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendPStoreError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	if req.StoreID <= 0 || req.StoreItemID <= 0 || req.Count < 0 {
		sendPStoreError(s, seq, store.ErrInvalidAmount.Error())
		return
	}
	if w.tradeManager().IsCharTrading(charID) {
		sendPStoreError(s, seq, errItemInTradeEscrow.Error())
		return
	}

	// Flush buyer and online store owner to SQLite before ACID purchase so Zed is up to date.
	w.flushSessionCharToStore(s)
	var ownerSess *Session
	if psBefore, ok, err := w.store.PlayerStoreGet(req.StoreID); err == nil && ok {
		if psBefore.OwnerCharID != charID {
			ownerSess = w.findSessionByCharID(psBefore.OwnerCharID)
			if ownerSess != nil {
				w.flushSessionCharToStore(ownerSess)
			}
		}
	}

	res, err := w.store.PlayerStoreBuyByID(charID, req.StoreID, req.StoreItemID, req.Count)
	if err != nil {
		sendPStoreError(s, seq, err.Error())
		return
	}

	if res.StoreClosed {
		w.playerStoreManager().clearOpen(res.OwnerCharID)
	}

	var updatedStore *protocol.PStoreStateInfo
	if psAfter, ok, err := w.store.PlayerStoreGet(req.StoreID); err == nil && ok {
		updatedStore = w.pstoreToProto(psAfter)
	}

	buyerInv := w.reloadCharIntoRoom(s, "pstore_buy")
	s.Send(protocol.TypePStoreState, seq, protocol.PStoreStateResp{
		OK:    true,
		Event: "bought",
		Store: updatedStore,
	})
	if buyerInv != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *buyerInv)
	}

	if ownerSess == nil {
		ownerSess = w.findSessionByCharID(res.OwnerCharID)
	}
	if ownerSess != nil {
		ownerInv := w.reloadCharIntoRoom(ownerSess, "pstore_sold")
		ownerEvent := "sold"
		if res.StoreClosed {
			ownerEvent = "closed"
		}
		ownerSess.Send(protocol.TypePStoreState, 0, protocol.PStoreStateResp{
			OK:    true,
			Event: ownerEvent,
			Store: updatedStore,
		})
		if ownerInv != nil {
			ownerSess.Send(protocol.TypeInventoryUpdate, 0, *ownerInv)
		}
	}
}
