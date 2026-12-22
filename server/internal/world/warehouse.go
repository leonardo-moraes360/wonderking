package world

import (
	"encoding/json"
	"errors"
	"sync"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

// WarehouseManager serializes account-shared warehouse operations per AccountID (docs/24 §4.4).
type WarehouseManager struct {
	mu    sync.Mutex
	locks map[int]*sync.Mutex
}

func (w *World) warehouseManager() *WarehouseManager {
	ext := w.getOrInitExt("warehouse", func() any {
		return &WarehouseManager{locks: make(map[int]*sync.Mutex)}
	})
	return ext.(*WarehouseManager)
}

func (wm *WarehouseManager) lockAccount(accountID int) func() {
	wm.mu.Lock()
	m, ok := wm.locks[accountID]
	if !ok {
		m = &sync.Mutex{}
		wm.locks[accountID] = m
	}
	wm.mu.Unlock()

	m.Lock()
	return m.Unlock
}

func warehouseStateToProto(ws *store.WarehouseState, playerZed int64) protocol.WarehouseStateResp {
	items := make([]protocol.ItemInstanceState, 0, len(ws.Items))
	for _, it := range ws.Items {
		var opts []protocol.ItemOption
		if len(it.Options) > 0 {
			opts = make([]protocol.ItemOption, len(it.Options))
			for i, o := range it.Options {
				opts[i] = protocol.ItemOption{Type: o.Type, Value: o.Value}
			}
		}
		items = append(items, protocol.ItemInstanceState{
			UID:          it.UID,
			ItemID:       it.ItemID,
			Container:    protocol.ContainerWarehouse,
			Slot:         it.Slot,
			Count:        it.Count,
			EnchantLevel: it.EnchantLevel,
			RareType:     it.RareType,
			Options:      opts,
		})
	}
	return protocol.WarehouseStateResp{
		OK:           true,
		AccountID:    ws.AccountID,
		MaxSlots:     ws.Bags * store.WarehouseSlotsBag,
		WarehouseZed: ws.WarehouseZed,
		PlayerZed:    playerZed,
		Items:        items,
	}
}

func sendWarehouseError(s *Session, seq int, accountID int, msg string) {
	s.Send(protocol.TypeWarehouseState, seq, protocol.WarehouseStateResp{
		OK:        false,
		AccountID: accountID,
		Items:     []protocol.ItemInstanceState{},
		Error:     msg,
	})
}

// handleWarehouseList handles `warehouse.list`: loads shared AccountID warehouse state from SQLite.
func (w *World) handleWarehouseList(s *Session, seq int, payload json.RawMessage) {
	var req protocol.WarehouseListReq
	_ = json.Unmarshal(payload, &req)

	acc := s.Account()
	if acc == nil {
		sendWarehouseError(s, seq, 0, "conta não autenticada")
		return
	}

	unlock := w.warehouseManager().lockAccount(acc.ID)
	defer unlock()

	ws, err := w.store.WarehouseList(acc.ID)
	if err != nil {
		sendWarehouseError(s, seq, acc.ID, err.Error())
		return
	}

	var playerZed int64
	if room := w.sessionRoom(s); room != nil {
		room.runLocked(func(r *MapRoom) {
			if pe, ok := r.getPlayerBySession(s); ok && pe.Char != nil {
				playerZed = int64(pe.Char.Zed)
			}
		})
	}

	s.Send(protocol.TypeWarehouseState, seq, warehouseStateToProto(ws, playerZed))
}

// handleWarehouseDeposit handles `warehouse.deposit`: atomically deposits item and/or Zed from the
// character into the account-shared warehouse (per-AccountID lock + SQLite ACID tx).
func (w *World) handleWarehouseDeposit(s *Session, seq int, payload json.RawMessage) {
	var req protocol.WarehouseDepositReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendWarehouseError(s, seq, 0, "Pedido de depósito inválido.")
		return
	}
	acc := s.Account()
	if acc == nil {
		sendWarehouseError(s, seq, 0, "conta não autenticada")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendWarehouseError(s, seq, acc.ID, ErrPlayerNotInRoom.Error())
		return
	}

	tm := w.tradeManager()
	if tm.IsCharTrading(charID) || (req.ItemUID > 0 && tm.IsItemLocked(charID, req.ItemUID)) {
		sendWarehouseError(s, seq, acc.ID, errItemInTradeEscrow.Error())
		return
	}

	unlock := w.warehouseManager().lockAccount(acc.ID)
	defer unlock()

	// Ensure latest in-memory items & Zed are flushed to SQLite before ACID warehouse transfer.
	w.flushSessionCharToStore(s)

	count := req.Count
	if req.ItemUID > 0 {
		ch, ok := w.store.GetCharacter(charID)
		if !ok {
			sendWarehouseError(s, seq, acc.ID, store.ErrCharNotFound.Error())
			return
		}
		idx, found := findCharItemIndex(ch, req.ItemUID, 0, 0)
		if !found {
			sendWarehouseError(s, seq, acc.ID, store.ErrItemNotFound.Error())
			return
		}
		if w.gameData != nil && w.gameData.IsExcludedItem(ch.Items[idx].ItemID) {
			sendWarehouseError(s, seq, acc.ID, ErrExcludedP2WItem.Error())
			return
		}
		if count <= 0 {
			count = ch.Items[idx].Count
		}
	}

	targetSlot := req.TargetSlot
	ws, err := w.store.WarehouseDeposit(acc.ID, charID, req.ItemUID, count, targetSlot, req.Zed)
	if errors.Is(err, store.ErrWarehouseSlotOccupied) && req.TargetSlot == 0 {
		// When target_slot was omitted (0 in JSON) and slot 0 is occupied, retry with auto-allocation.
		ws, err = w.store.WarehouseDeposit(acc.ID, charID, req.ItemUID, count, -1, req.Zed)
	}
	if err != nil {
		sendWarehouseError(s, seq, acc.ID, err.Error())
		return
	}

	invResp := w.reloadCharIntoRoom(s, "warehouse_deposit")
	var playerZed int64
	if invResp != nil {
		playerZed = invResp.Zed
	}

	s.Send(protocol.TypeWarehouseState, seq, warehouseStateToProto(ws, playerZed))
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}

// handleWarehouseWithdraw handles `warehouse.withdraw`: atomically withdraws item and/or Zed from
// account_warehouse to charID (validating anti-P2W container != 4 and per-AccountID lock).
func (w *World) handleWarehouseWithdraw(s *Session, seq int, payload json.RawMessage) {
	var req protocol.WarehouseWithdrawReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendWarehouseError(s, seq, 0, "Pedido de saque inválido.")
		return
	}
	acc := s.Account()
	if acc == nil {
		sendWarehouseError(s, seq, 0, "conta não autenticada")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendWarehouseError(s, seq, acc.ID, ErrPlayerNotInRoom.Error())
		return
	}
	if w.tradeManager().IsCharTrading(charID) {
		sendWarehouseError(s, seq, acc.ID, errItemInTradeEscrow.Error())
		return
	}

	unlock := w.warehouseManager().lockAccount(acc.ID)
	defer unlock()

	w.flushSessionCharToStore(s)

	count := req.Count
	targetContainer := store.ContainerEtc
	if req.ItemUID > 0 {
		curWS, err := w.store.WarehouseList(acc.ID)
		if err != nil {
			sendWarehouseError(s, seq, acc.ID, err.Error())
			return
		}
		var foundItem *store.WarehouseItem
		for i := range curWS.Items {
			if curWS.Items[i].UID == req.ItemUID {
				foundItem = &curWS.Items[i]
				break
			}
		}
		if foundItem == nil {
			sendWarehouseError(s, seq, acc.ID, store.ErrItemNotFound.Error())
			return
		}
		if w.gameData != nil && w.gameData.IsExcludedItem(foundItem.ItemID) {
			sendWarehouseError(s, seq, acc.ID, ErrExcludedP2WItem.Error())
			return
		}
		if count <= 0 {
			count = foundItem.Count
		}
		if c, err := resolveItemTargetContainer(foundItem.ItemID, 0, w.gameData); err == nil {
			targetContainer = c
		}
	}

	targetSlot := req.TargetSlot
	ws, err := w.store.WarehouseWithdraw(acc.ID, charID, req.ItemUID, count, targetContainer, targetSlot, req.Zed)
	if errors.Is(err, store.ErrSlotOccupied) && req.TargetSlot == 0 {
		ws, err = w.store.WarehouseWithdraw(acc.ID, charID, req.ItemUID, count, targetContainer, -1, req.Zed)
	}
	if err != nil {
		sendWarehouseError(s, seq, acc.ID, err.Error())
		return
	}

	invResp := w.reloadCharIntoRoom(s, "warehouse_withdraw")
	var playerZed int64
	if invResp != nil {
		playerZed = invResp.Zed
	}

	s.Send(protocol.TypeWarehouseState, seq, warehouseStateToProto(ws, playerZed))
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}
