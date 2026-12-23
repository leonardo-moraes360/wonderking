package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const defaultInventoryBagSlots = 100

var (
	errInventoryFull       = errors.New("inventário cheio")
	errItemInTradeEscrow   = errors.New("item bloqueado em negociação ativa")
	errContainerForbidden  = errors.New("container Cash (4) é proibido pela política anti-P2W")
	errInvalidInventoryReq = errors.New("requisição de inventário inválida")
)

func storeItemToProto(it store.ItemInstance) protocol.ItemInstanceState {
	var opts []protocol.ItemOption
	if len(it.Options) > 0 {
		opts = make([]protocol.ItemOption, len(it.Options))
		for i, o := range it.Options {
			opts[i] = protocol.ItemOption{Type: o.Type, Value: o.Value}
		}
	}
	return protocol.ItemInstanceState{
		UID:          it.UID,
		ItemID:       it.ItemID,
		Container:    it.Container,
		Slot:         it.Slot,
		Count:        it.Count,
		EnchantLevel: it.EnchantLevel,
		RareType:     it.RareType,
		Options:      opts,
	}
}

func isAllowedPlayerContainer(container int) bool {
	return container == store.ContainerEquipped ||
		container == store.ContainerCosmeticWardrobe ||
		container == store.ContainerEquip ||
		container == store.ContainerEtc
}

func findCharItemIndex(ch *store.Character, uid int64, container, slot int) (int, bool) {
	if ch == nil {
		return -1, false
	}
	if uid > 0 {
		for i := range ch.Items {
			if ch.Items[i].UID == uid {
				return i, true
			}
		}
		return -1, false
	}
	for i := range ch.Items {
		if ch.Items[i].Container == container && ch.Items[i].Slot == slot {
			return i, true
		}
	}
	return -1, false
}

func firstFreeInventorySlot(ch *store.Character, container, maxSlots int) (int, bool) {
	if maxSlots <= 0 {
		maxSlots = defaultInventoryBagSlots
	}
	used := make(map[int]struct{}, len(ch.Items))
	for _, it := range ch.Items {
		if it.Container == container {
			used[it.Slot] = struct{}{}
		}
	}
	for s := 0; s < maxSlots; s++ {
		if _, ok := used[s]; !ok {
			return s, true
		}
	}
	return -1, false
}

func itemStackable(it store.ItemInstance, gd *data.GameData) (bool, int) {
	if it.EnchantLevel != 0 || it.RareType != 0 || len(it.Options) > 0 {
		return false, 1
	}
	maxStack := 1
	if gd != nil {
		if def, ok := gd.GetItem(it.ItemID); ok {
			maxStack = def.EffectiveMaxStack()
		} else if it.Container == store.ContainerEtc {
			maxStack = 100
		}
	} else if it.Container == store.ContainerEtc {
		maxStack = 100
	}
	return maxStack > 1, maxStack
}

func resolveItemTargetContainer(itemID, requestedContainer int, gd *data.GameData) (int, error) {
	if requestedContainer == data.ContainerCashForbidden {
		return 0, errContainerForbidden
	}
	if requestedContainer == store.ContainerEquip || requestedContainer == store.ContainerEtc || requestedContainer == store.ContainerCosmeticWardrobe {
		return requestedContainer, nil
	}
	if gd != nil {
		if def, ok := gd.GetItem(itemID); ok {
			tc := def.TargetContainer()
			if tc == data.ContainerCosmeticWardrobe {
				return store.ContainerEquip, nil
			}
			return tc, nil
		}
	}
	return store.ContainerEtc, nil
}

// canFitItemsInCharacter simulates adding items without mutating ch.
func canFitItemsInCharacter(ch *store.Character, gd *data.GameData, items []store.ItemInstance) bool {
	if ch == nil {
		return false
	}
	sim := ch.Clone()
	for _, it := range items {
		if _, err := addItemToCharacter(sim, gd, it); err != nil {
			return false
		}
	}
	return true
}

// addItemToCharacter adds an item (merging into compatible stacks up to MaxStack when applicable)
// into ch.Items while enforcing anti-P2W exclusions and banning container 4 (Cash).
func addItemToCharacter(ch *store.Character, gd *data.GameData, item store.ItemInstance) (*store.ItemInstance, error) {
	if ch == nil || item.ItemID <= 0 || item.Count <= 0 {
		return nil, errInvalidInventoryReq
	}
	if gd != nil && gd.IsExcludedItem(item.ItemID) {
		return nil, ErrExcludedP2WItem
	}
	container, err := resolveItemTargetContainer(item.ItemID, item.Container, gd)
	if err != nil {
		return nil, err
	}
	item.Container = container

	canStack, maxStack := itemStackable(item, gd)
	remaining := item.Count
	var lastAdded *store.ItemInstance

	if canStack && container == store.ContainerEtc {
		for i := range ch.Items {
			if remaining <= 0 {
				break
			}
			cur := &ch.Items[i]
			if cur.Container != container || cur.ItemID != item.ItemID {
				continue
			}
			if cur.EnchantLevel != 0 || cur.RareType != 0 || len(cur.Options) > 0 {
				continue
			}
			space := maxStack - cur.Count
			if space <= 0 {
				continue
			}
			add := remaining
			if add > space {
				add = space
			}
			cur.Count += add
			remaining -= add
			cp := *cur
			lastAdded = &cp
		}
	}

	for remaining > 0 {
		chunk := remaining
		if canStack && chunk > maxStack {
			chunk = maxStack
		} else if !canStack {
			chunk = 1
		}
		slot, ok := firstFreeInventorySlot(ch, container, defaultInventoryBagSlots)
		if !ok {
			return nil, errInventoryFull
		}
		newInst := store.ItemInstance{
			ItemID:       item.ItemID,
			Container:    container,
			Slot:         slot,
			Count:        chunk,
			EnchantLevel: item.EnchantLevel,
			RareType:     item.RareType,
			Options:      append([]store.ItemOption(nil), item.Options...),
		}
		ch.Items = append(ch.Items, newInst)
		remaining -= chunk
		cp := newInst
		lastAdded = &cp
	}

	return lastAdded, nil
}

// consumeItemFromCharacter atomically checks total quantity across all unlocked Equip/Etc stacks
// and consumes exactly count units, removing any stack that reaches 0.
func consumeItemFromCharacter(ch *store.Character, itemID, count int, lockedUIDs map[int64]bool) error {
	if ch == nil || itemID <= 0 || count <= 0 {
		return errInvalidInventoryReq
	}
	total := 0
	for _, it := range ch.Items {
		if it.Container != store.ContainerEquip && it.Container != store.ContainerEtc {
			continue
		}
		if it.ItemID != itemID {
			continue
		}
		if lockedUIDs != nil && it.UID > 0 && lockedUIDs[it.UID] {
			continue
		}
		total += it.Count
	}
	if total < count {
		return store.ErrItemNotFound
	}

	remaining := count
	kept := make([]store.ItemInstance, 0, len(ch.Items))
	for _, it := range ch.Items {
		if remaining > 0 && (it.Container == store.ContainerEquip || it.Container == store.ContainerEtc) &&
			it.ItemID == itemID && !(lockedUIDs != nil && it.UID > 0 && lockedUIDs[it.UID]) {
			if it.Count <= remaining {
				remaining -= it.Count
				continue
			}
			it.Count -= remaining
			remaining = 0
		}
		kept = append(kept, it)
	}
	ch.Items = kept
	return nil
}

// recalcAndPersistInventory synchronizes legacy views, recomputes canonical derived stats,
// persists atomically to SQLite WAL, and refreshes authoritative SQLite item UIDs into pe.Char.
func recalcAndPersistInventory(room *MapRoom, pe *PlayerEntity) error {
	if room == nil || pe == nil || pe.Char == nil {
		return ErrPlayerNotInRoom
	}
	pe.Char.SyncLegacyViews()
	room.syncPlayerDerivedLocked(pe)
	if err := room.store.SaveCharacter(pe.Char); err != nil {
		return err
	}
	if reloaded, ok := room.store.GetCharacter(pe.Char.CharID); ok {
		pe.Char.Items = reloaded.Items
		pe.Char.SyncLegacyViews()
	}
	return nil
}

// handleDropPickup handles `drop.pickup`: validates TTRO/Party/distance/anti-P2W via PickupDropRaw,
// credits Zed when ItemID == 435 (with MaxZed guard), otherwise adds item to inventory ACID,
// and sends drop.pickup + inventory.update + broadcasts drop.disappear.
func (w *World) handleDropPickup(s *Session, seq int, payload json.RawMessage) {
	var req protocol.DropPickupReq
	if err := json.Unmarshal(payload, &req); err != nil || req.ObjectID <= 0 {
		s.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:    false,
			Error: "Pedido de coleta inválido.",
		})
		return
	}

	room := w.sessionRoom(s)
	inGameID, _ := s.InGameState()
	if room == nil || inGameID <= 0 {
		s.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:    false,
			Error: ErrPlayerNotInRoom.Error(),
		})
		return
	}

	drop, err := room.PickupDropRaw(inGameID, req.ObjectID, DropPickupMaxDist, time.Now())
	if err != nil {
		s.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:       false,
			ObjectID: req.ObjectID,
			Error:    err.Error(),
		})
		return
	}

	var (
		pickupResp   protocol.DropPickupResp
		invResp      protocol.InventoryUpdateResp
		reinsert     bool
		questUpdates []protocol.QuestStateResp
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			reinsert = true
			pickupResp = protocol.DropPickupResp{OK: false, ObjectID: req.ObjectID, Error: ErrPlayerNotInRoom.Error()}
			return
		}

		if drop.ItemID == protocol.ItemIDZed {
			newZed := int64(pe.Char.Zed) + int64(drop.Amount)
			if newZed > store.MaxZed {
				newZed = store.MaxZed
			}
			pe.Char.Zed = int(newZed)
			if err := recalcAndPersistInventory(r, pe); err != nil {
				reinsert = true
				pickupResp = protocol.DropPickupResp{OK: false, ObjectID: req.ObjectID, Error: err.Error()}
				return
			}
			pickupResp = protocol.DropPickupResp{
				OK:             true,
				ObjectID:       drop.ObjectID,
				PickerInGameID: pe.InGameID,
				ItemID:         drop.ItemID,
				Amount:         drop.Amount,
				IsZed:          true,
				Zed:            int64(pe.Char.Zed),
			}
			invResp = r.buildInventoryUpdate(pe.Char)
			invResp.Reason = "drop_pickup"
			r.broadcastAll(protocol.TypeDropDisappear, protocol.DropDisappear{
				ObjectID: drop.ObjectID,
				Reason:   "picked_up",
			})
			return
		}

		added, addErr := addItemToCharacter(pe.Char, r.gameData, store.ItemInstance{
			ItemID: drop.ItemID,
			Count:  drop.Amount,
		})
		if addErr != nil {
			reinsert = true
			pickupResp = protocol.DropPickupResp{OK: false, ObjectID: drop.ObjectID, Error: addErr.Error()}
			return
		}
		if err := recalcAndPersistInventory(r, pe); err != nil {
			reinsert = true
			pickupResp = protocol.DropPickupResp{OK: false, ObjectID: drop.ObjectID, Error: err.Error()}
			return
		}

		// Resolve persisted item with real UID for response.
		var protoItem *protocol.ItemInstanceState
		if added != nil {
			if idx, ok := findCharItemIndex(pe.Char, 0, added.Container, added.Slot); ok {
				st := storeItemToProto(pe.Char.Items[idx])
				protoItem = &st
			} else {
				st := storeItemToProto(*added)
				protoItem = &st
			}
		}

		pickupResp = protocol.DropPickupResp{
			OK:             true,
			ObjectID:       drop.ObjectID,
			PickerInGameID: pe.InGameID,
			ItemID:         drop.ItemID,
			Amount:         drop.Amount,
			Zed:            int64(pe.Char.Zed),
			Item:           protoItem,
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "drop_pickup"
		questUpdates = collectQuestItemUpdatesLocked(r, pe, drop.ItemID)
		r.broadcastAll(protocol.TypeDropDisappear, protocol.DropDisappear{
			ObjectID: drop.ObjectID,
			Reason:   "picked_up",
		})
	})

	if reinsert {
		// Restore drop to the room if inventory was full or persistence failed.
		room.runLocked(func(r *MapRoom) {
			r.drops[drop.ObjectID] = drop
		})
		s.Send(protocol.TypeDropPickup, seq, pickupResp)
		return
	}

	s.Send(protocol.TypeDropPickup, seq, pickupResp)
	s.Send(protocol.TypeInventoryUpdate, 0, invResp)
	for _, qs := range questUpdates {
		s.Send(protocol.TypeQuestState, 0, qs)
	}
}

// findEquippedConflictIndex locates an already-equipped item occupying the same semantic slot
// (preferring canonical SlotNo match for single-slot items so legacy sequentially-seeded starter
// items swap out cleanly), falling back to exact (targetContainer, targetSlot) match.
func findEquippedConflictIndex(ch *store.Character, gd *data.GameData, excludeIdx, targetContainer, targetSlot int, newDef *data.ItemDef) (int, bool) {
	if gd != nil && newDef != nil && targetContainer == store.ContainerEquipped && newDef.SlotNo > 0 && newDef.SlotNo2 == 0 {
		for i := range ch.Items {
			if i == excludeIdx || ch.Items[i].Container != store.ContainerEquipped {
				continue
			}
			if curDef, ok := gd.GetItem(ch.Items[i].ItemID); ok && curDef != nil && curDef.SlotNo == newDef.SlotNo && curDef.SlotNo2 == 0 {
				return i, true
			}
		}
	}
	if prevIdx, hasPrev := findCharItemIndex(ch, 0, targetContainer, targetSlot); hasPrev && prevIdx != excludeIdx {
		return prevIdx, true
	}
	return -1, false
}

// vacateTargetEquipSlotIfLegacy relocates an unrelated legacy-seeded item sitting at (targetContainer, targetSlot)
// to its own canonical SlotNo (or a free equipped slot) so placing the new item never hits UNIQUE(container, slot).
func vacateTargetEquipSlotIfLegacy(ch *store.Character, gd *data.GameData, excludeIdx, targetContainer, targetSlot int) {
	occIdx, occupied := findCharItemIndex(ch, 0, targetContainer, targetSlot)
	if !occupied || occIdx == excludeIdx {
		return
	}
	used := make(map[int]struct{}, len(ch.Items)+1)
	for i, it := range ch.Items {
		if i != occIdx && it.Container == targetContainer {
			used[it.Slot] = struct{}{}
		}
	}
	used[targetSlot] = struct{}{}
	if gd != nil {
		if occDef, ok := gd.GetItem(ch.Items[occIdx].ItemID); ok && occDef != nil && occDef.SlotNo > 0 {
			if _, taken := used[occDef.SlotNo]; !taken {
				ch.Items[occIdx].Slot = occDef.SlotNo
				return
			}
		}
	}
	for s := 20; s < defaultInventoryBagSlots; s++ {
		if _, taken := used[s]; !taken {
			ch.Items[occIdx].Slot = s
			return
		}
	}
}

func syncAppearanceFromEquipped(ch *store.Character, gd *data.GameData) {
	if ch == nil || gd == nil {
		return
	}
	for _, it := range ch.Items {
		if it.Container != store.ContainerEquipped {
			continue
		}
		if def, ok := gd.GetItem(it.ItemID); ok && def != nil {
			if def.SlotNo == 2 && it.ItemID >= 49 && it.ItemID <= 54 {
				ch.Appearance.ShirtID = it.ItemID
			} else if def.SlotNo == 5 && it.ItemID >= 55 && it.ItemID <= 60 {
				ch.Appearance.BottomID = it.ItemID
			}
		}
	}
}

func rollbackInventorySnapshot(r *MapRoom, pe *PlayerEntity, prevItems []store.ItemInstance, prevHP, prevMP, prevZed int, prevApp protocol.Appearance) {
	if pe == nil || pe.Char == nil {
		return
	}
	pe.Char.Items = prevItems
	pe.Char.HP = prevHP
	pe.Char.MP = prevMP
	pe.Char.Zed = prevZed
	pe.Char.Appearance = prevApp
	pe.Char.SyncLegacyViews()
	if r != nil {
		r.syncPlayerDerivedLocked(pe)
	}
}

// handleInventoryEquip handles `inventory.equip`: validates class/gender/level/slotNo/slotNo2,
// forbids container 4 (Cash), places cosmetic items in ContainerCosmeticWardrobe (1, zero combat stats),
// recalculates stats, persists ACID with safe rollback, broadcasts visual equipment to other players,
// and sends inventory.update + player.stats_update.
func (w *World) handleInventoryEquip(s *Session, seq int, payload json.RawMessage) {
	var req protocol.InventoryEquipReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendInventoryError(s, seq, "Pedido de equipar inválido.")
		return
	}
	if req.FromContainer == data.ContainerCashForbidden {
		w.sendInventoryError(s, seq, errContainerForbidden.Error())
		return
	}
	if req.FromContainer != store.ContainerEquip && req.FromContainer != store.ContainerEtc {
		w.sendInventoryError(s, seq, "Container de origem inválido para equipar.")
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		w.sendInventoryError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	tm := w.tradeManager()
	var (
		invResp   protocol.InventoryUpdateResp
		statsResp protocol.PlayerStatsUpdateResp
		hasStats  bool
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		idx, found := findCharItemIndex(pe.Char, req.UID, req.FromContainer, req.FromSlot)
		if !found {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrItemNotFound.Error()}
			return
		}
		item := pe.Char.Items[idx]
		if item.Container == data.ContainerCashForbidden {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: errContainerForbidden.Error()}
			return
		}
		if tm.IsItemLocked(pe.Char.CharID, item.UID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: errItemInTradeEscrow.Error()}
			return
		}
		if r.gameData != nil && r.gameData.IsExcludedItem(item.ItemID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrExcludedP2WItem.Error()}
			return
		}

		targetContainer := store.ContainerEquipped
		targetSlot := req.TargetSlot
		var itemDef *data.ItemDef
		if def, ok := r.gameData.GetItem(item.ItemID); ok {
			itemDef = def
			if req.Cosmetic || def.IsCosmetic {
				targetContainer = store.ContainerCosmeticWardrobe
			} else {
				if okEq, reason := def.CanEquip(pe.Char.ClassID, pe.Char.Job2ID, pe.Char.Job3ID, pe.Char.Gender, pe.Char.Level); !okEq {
					invResp = protocol.InventoryUpdateResp{OK: false, Error: reason}
					return
				}
			}
			// Validate target slot against canonical slotNo / slotNo2 when provided.
			if def.SlotNo != 0 || def.SlotNo2 != 0 {
				if targetSlot <= 0 {
					targetSlot = def.SlotNo
				} else if targetSlot != def.SlotNo && (def.SlotNo2 == 0 || targetSlot != def.SlotNo2) {
					invResp = protocol.InventoryUpdateResp{
						OK:    false,
						Error: fmt.Sprintf("slot de destino %d incompatível com o item (esperado %d)", targetSlot, def.SlotNo),
					}
					return
				}
			}
		} else if req.Cosmetic {
			targetContainer = store.ContainerCosmeticWardrobe
		}
		if targetSlot < 0 {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "slot de equipamento inválido"}
			return
		}

		prevItems := append([]store.ItemInstance(nil), pe.Char.Items...)
		prevHP, prevMP, prevZed, prevApp := pe.Char.HP, pe.Char.MP, pe.Char.Zed, pe.Char.Appearance

		// Swap out any item currently occupying the same semantic or physical slot back into source slot.
		origContainer := item.Container
		origSlot := item.Slot
		if prevIdx, hasPrev := findEquippedConflictIndex(pe.Char, r.gameData, idx, targetContainer, targetSlot, itemDef); hasPrev {
			pe.Char.Items[prevIdx].Container = origContainer
			pe.Char.Items[prevIdx].Slot = origSlot
		}
		vacateTargetEquipSlotIfLegacy(pe.Char, r.gameData, idx, targetContainer, targetSlot)

		pe.Char.Items[idx].Container = targetContainer
		pe.Char.Items[idx].Slot = targetSlot
		syncAppearanceFromEquipped(pe.Char, r.gameData)

		if err := recalcAndPersistInventory(r, pe); err != nil {
			rollbackInventorySnapshot(r, pe, prevItems, prevHP, prevMP, prevZed, prevApp)
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "equip"
		statsResp = r.buildStatsUpdate(pe)
		hasStats = true
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerAppear, pe.toRemoteState())
		if pe.PartyID > 0 && w != nil {
			go w.syncPartyMemberVitals(s)
		}
	})

	s.Send(protocol.TypeInventoryUpdate, seq, invResp)
	if hasStats {
		s.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
	}
}

// handleInventoryUnequip handles `inventory.unequip`: moves an item from Equipped (0) or
// CosmeticWardrobe (1) to Equip (2) (or Etc for arrows) without overwriting occupied slots.
func (w *World) handleInventoryUnequip(s *Session, seq int, payload json.RawMessage) {
	var req protocol.InventoryUnequipReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendInventoryError(s, seq, "Pedido de desequipar inválido.")
		return
	}
	if req.FromContainer == data.ContainerCashForbidden {
		w.sendInventoryError(s, seq, errContainerForbidden.Error())
		return
	}
	if req.FromContainer != store.ContainerEquipped && req.FromContainer != store.ContainerCosmeticWardrobe {
		w.sendInventoryError(s, seq, "Container de origem inválido para desequipar.")
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		w.sendInventoryError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	var (
		invResp   protocol.InventoryUpdateResp
		statsResp protocol.PlayerStatsUpdateResp
		hasStats  bool
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		idx, found := findCharItemIndex(pe.Char, req.UID, req.FromContainer, req.FromSlot)
		if !found {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrItemNotFound.Error()}
			return
		}
		item := pe.Char.Items[idx]

		destContainer := store.ContainerEquip
		if def, ok := r.gameData.GetItem(item.ItemID); ok && def.IsArrow && def.SlotNo == 0 {
			destContainer = store.ContainerEtc
		}

		var destSlot int
		if req.TargetSlot <= 0 {
			// Omitted or <= 0: pick first free slot starting at 0 without ever overwriting occupied slots.
			free, ok := firstFreeInventorySlot(pe.Char, destContainer, defaultInventoryBagSlots)
			if !ok {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: errInventoryFull.Error()}
				return
			}
			destSlot = free
		} else {
			if _, occupied := findCharItemIndex(pe.Char, 0, destContainer, req.TargetSlot); occupied {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrSlotOccupied.Error()}
				return
			}
			destSlot = req.TargetSlot
		}

		prevItems := append([]store.ItemInstance(nil), pe.Char.Items...)
		prevHP, prevMP, prevZed, prevApp := pe.Char.HP, pe.Char.MP, pe.Char.Zed, pe.Char.Appearance

		pe.Char.Items[idx].Container = destContainer
		pe.Char.Items[idx].Slot = destSlot

		if err := recalcAndPersistInventory(r, pe); err != nil {
			rollbackInventorySnapshot(r, pe, prevItems, prevHP, prevMP, prevZed, prevApp)
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "unequip"
		statsResp = r.buildStatsUpdate(pe)
		hasStats = true
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerAppear, pe.toRemoteState())
		if pe.PartyID > 0 && w != nil {
			go w.syncPartyMemberVitals(s)
		}
	})

	s.Send(protocol.TypeInventoryUpdate, seq, invResp)
	if hasStats {
		s.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
	}
}

// handleInventoryMove handles `inventory.move`: moves, swaps, or merges stacks within Equip/Etc
// respecting normalized MaxStack (>= 1) and rejecting container 4 (Cash) or trade-locked items.
func (w *World) handleInventoryMove(s *Session, seq int, payload json.RawMessage) {
	var req protocol.InventoryMoveReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendInventoryError(s, seq, "Pedido de movimentação inválido.")
		return
	}
	if req.Container == data.ContainerCashForbidden {
		w.sendInventoryError(s, seq, errContainerForbidden.Error())
		return
	}
	if req.Container != store.ContainerEquip && req.Container != store.ContainerEtc {
		w.sendInventoryError(s, seq, "Container inválido para movimentação.")
		return
	}
	if req.FromSlot < 0 || req.ToSlot < 0 || req.FromSlot >= defaultInventoryBagSlots || req.ToSlot >= defaultInventoryBagSlots {
		w.sendInventoryError(s, seq, "Slot fora do limite permitido.")
		return
	}
	if req.FromSlot == req.ToSlot {
		w.sendInventoryError(s, seq, "Slot de origem e destino são idênticos.")
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		w.sendInventoryError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	tm := w.tradeManager()
	var invResp protocol.InventoryUpdateResp

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		srcIdx, found := findCharItemIndex(pe.Char, 0, req.Container, req.FromSlot)
		if !found {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrItemNotFound.Error()}
			return
		}
		if tm.IsItemLocked(pe.Char.CharID, pe.Char.Items[srcIdx].UID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: errItemInTradeEscrow.Error()}
			return
		}

		prevItems := append([]store.ItemInstance(nil), pe.Char.Items...)
		prevHP, prevMP, prevZed, prevApp := pe.Char.HP, pe.Char.MP, pe.Char.Zed, pe.Char.Appearance

		dstIdx, hasDst := findCharItemIndex(pe.Char, 0, req.Container, req.ToSlot)
		if !hasDst {
			pe.Char.Items[srcIdx].Slot = req.ToSlot
		} else {
			if tm.IsItemLocked(pe.Char.CharID, pe.Char.Items[dstIdx].UID) {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: errItemInTradeEscrow.Error()}
				return
			}
			src := pe.Char.Items[srcIdx]
			dst := pe.Char.Items[dstIdx]
			canStack, maxStack := itemStackable(src, r.gameData)
			if canStack && src.ItemID == dst.ItemID &&
				dst.EnchantLevel == 0 && dst.RareType == 0 && len(dst.Options) == 0 &&
				dst.Count < maxStack {
				space := maxStack - dst.Count
				if src.Count <= space {
					pe.Char.Items[dstIdx].Count += src.Count
					pe.Char.Items = append(pe.Char.Items[:srcIdx], pe.Char.Items[srcIdx+1:]...)
				} else {
					pe.Char.Items[dstIdx].Count = maxStack
					pe.Char.Items[srcIdx].Count -= space
				}
			} else {
				// Atomic slot swap.
				pe.Char.Items[srcIdx].Slot = req.ToSlot
				pe.Char.Items[dstIdx].Slot = req.FromSlot
			}
		}

		if err := recalcAndPersistInventory(r, pe); err != nil {
			rollbackInventorySnapshot(r, pe, prevItems, prevHP, prevMP, prevZed, prevApp)
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "move"
	})

	s.Send(protocol.TypeInventoryUpdate, seq, invResp)
}

// handleInventoryUse handles `inventory.use`: consumes potions (HP/MP via skills.json recovery)
// or sanitized Event_Gift boxes (5026..5028 via GetSanitizedEventBox, never P2W items), ACID.
func (w *World) handleInventoryUse(s *Session, seq int, payload json.RawMessage) {
	var req protocol.InventoryUseReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendInventoryError(s, seq, "Pedido de uso de item inválido.")
		return
	}
	if req.Container == data.ContainerCashForbidden {
		w.sendInventoryError(s, seq, errContainerForbidden.Error())
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		w.sendInventoryError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	tm := w.tradeManager()
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var (
		invResp         protocol.InventoryUpdateResp
		statsResp       protocol.PlayerStatsUpdateResp
		hasStats        bool
		mbResp          *protocol.MonsterBookStateResp
		townScrollDest  int
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "personagem morto não pode usar itens"}
			return
		}
		container := req.Container
		if container == 0 {
			container = store.ContainerEtc
		}
		idx, found := findCharItemIndex(pe.Char, req.UID, container, req.Slot)
		if !found {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrItemNotFound.Error()}
			return
		}
		item := pe.Char.Items[idx]
		if req.ItemID > 0 && item.ItemID != req.ItemID {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "item no slot não corresponde ao item solicitado"}
			return
		}
		if tm.IsItemLocked(pe.Char.CharID, item.UID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: errItemInTradeEscrow.Error()}
			return
		}
		if r.gameData != nil && r.gameData.IsExcludedItem(item.ItemID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrExcludedP2WItem.Error()}
			return
		}

		prevItems := append([]store.ItemInstance(nil), pe.Char.Items...)
		prevHP, prevMP, prevZed, prevApp := pe.Char.HP, pe.Char.MP, pe.Char.Zed, pe.Char.Appearance
		var granted []protocol.ItemStack

		// Case 1: Sanitized Event_Gift loot box (e.g. 5026..5028) or non-P2W item with contains[].
		if box, isBox := r.gameData.GetSanitizedEventBox(item.ItemID); isBox && len(box.SanitizedContainsNormalized) > 0 {
			entries := make([]data.ItemContainEntry, 0, len(box.SanitizedContainsNormalized))
			for _, e := range box.SanitizedContainsNormalized {
				if r.gameData.IsExcludedItem(e.ItemID) {
					continue
				}
				entries = append(entries, data.ItemContainEntry{ItemID: e.ItemID, Chance: e.RenormalizedChancePct})
			}
			rolledID, okRoll := rollWeightedContains(entries, rng)
			if !okRoll {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: "caixa sem recompensas válidas"}
				return
			}
			// Ensure space before consuming the box (if count==1, its own slot frees up).
			sim := pe.Char.Clone()
			decrementCharItemAt(sim, idx, 1)
			if _, err := addItemToCharacter(sim, r.gameData, store.ItemInstance{ItemID: rolledID, Count: 1}); err != nil {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
				return
			}
			decrementCharItemAt(pe.Char, idx, 1)
			_, _ = addItemToCharacter(pe.Char, r.gameData, store.ItemInstance{ItemID: rolledID, Count: 1})
			granted = append(granted, protocol.ItemStack{ItemID: rolledID, Amount: 1})
		} else if def, okDef := r.gameData.GetItem(item.ItemID); okDef && len(def.Contains) > 0 {
			rolledID, okRoll := rollWeightedContains(def.Contains, rng)
			if !okRoll || r.gameData.IsExcludedItem(rolledID) {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: "caixa sem recompensas válidas"}
				return
			}
			sim := pe.Char.Clone()
			decrementCharItemAt(sim, idx, 1)
			if _, err := addItemToCharacter(sim, r.gameData, store.ItemInstance{ItemID: rolledID, Count: 1}); err != nil {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
				return
			}
			decrementCharItemAt(pe.Char, idx, 1)
			_, _ = addItemToCharacter(pe.Char, r.gameData, store.ItemInstance{ItemID: rolledID, Count: 1})
			granted = append(granted, protocol.ItemStack{ItemID: rolledID, Amount: 1})
		} else if w.IsMonsterCardItem(item.ItemID) {
			// Case 1.5: Classic Monster Book Card registration (anti-P2W validated inside RegisterMonsterCardLocked).
			mbState, okCard, err := w.RegisterMonsterCardLocked(pe.Char.CharID, item.ItemID, pe.TransformedMobID)
			if err != nil || !okCard {
				errMsg := "carta de monstro inválida"
				if err != nil {
					errMsg = err.Error()
				}
				invResp = protocol.InventoryUpdateResp{OK: false, Error: errMsg}
				return
			}
			decrementCharItemAt(pe.Char, idx, 1)
			mbResp = mbState
			hasStats = true
		} else if item.ItemID == protocol.ItemIDTownScroll {
			// Case 1.75: Pergaminho da Cidade (item 432, Special_Use) — consume 1 scroll ACID
			// and teleport cleanly to the current map's respawn_map_id (fallback 303 Vila de Elgale)
			// with zero fake death and zero EXP loss.
			if tm.IsCharTrading(pe.Char.CharID) {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: "finalize ou cancele a troca antes de usar o Pergaminho da Cidade"}
				return
			}
			destMapID := r.mapData.RespawnMapID
			if destMapID <= 0 {
				destMapID = 303
			}
			if r.gameData != nil && r.gameData.IsExcludedMap(destMapID) {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: "mapa de retorno bloqueado pela política anti-P2W"}
				return
			}
			if r.gameData != nil {
				if _, okMap, errMap := r.gameData.LoadMap(destMapID); errMap != nil || !okMap {
					invResp = protocol.InventoryUpdateResp{OK: false, Error: "mapa de retorno indisponível"}
					return
				}
			}
			decrementCharItemAt(pe.Char, idx, 1)
			townScrollDest = destMapID
		} else {
			// Case 2: Consumable HP/MP potion (via skills.json MagicID or known stats/defaults).
			hpHeal, mpHeal, usable := resolveConsumableHeal(item.ItemID, pe.Char, r.gameData)
			if !usable {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: "item não é consumível"}
				return
			}
			if hpHeal > 0 {
				pe.Char.HP += hpHeal
				if pe.Char.HP > pe.Char.MaxHP {
					pe.Char.HP = pe.Char.MaxHP
				}
			}
			if mpHeal > 0 {
				pe.Char.MP += mpHeal
				if pe.Char.MP > pe.Char.MaxMP {
					pe.Char.MP = pe.Char.MaxMP
				}
			}
			decrementCharItemAt(pe.Char, idx, 1)
			hasStats = true
		}

		if err := recalcAndPersistInventory(r, pe); err != nil {
			rollbackInventorySnapshot(r, pe, prevItems, prevHP, prevMP, prevZed, prevApp)
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			hasStats = false
			mbResp = nil
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "use"
		invResp.GrantedItems = granted
		if hasStats {
			statsResp = r.buildStatsUpdate(pe)
		}
	})

	s.Send(protocol.TypeInventoryUpdate, seq, invResp)
	if mbResp != nil {
		s.Send(protocol.TypeMonsterBookState, 0, *mbResp)
		if mbResp.Announcement != "" {
			msg := "Anúncio : " + mbResp.Announcement
			s.Send(protocol.TypeNotice, 0, protocol.Notice{
				Level:   "announcement",
				Lines:   []string{msg},
				Message: msg,
			})
		}
	}
	if hasStats {
		s.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
	}
	if townScrollDest > 0 && invResp.OK {
		targetRoom, err := w.getOrCreateRoom(townScrollDest)
		if err != nil {
			s.Send(protocol.TypeMapChanged, 0, protocol.MapChangedResp{OK: false, Error: err.Error()})
			return
		}
		if err := w.transitionPlayerToRoomWithReason(s, 0, targetRoom, targetRoom.mapData.DefaultSpawn.X, targetRoom.mapData.DefaultSpawn.Y, "town_scroll", "town_scroll"); err != nil {
			s.Send(protocol.TypeMapChanged, 0, protocol.MapChangedResp{OK: false, Error: err.Error()})
		}
	}
}

func decrementCharItemAt(ch *store.Character, idx, qty int) {
	if idx < 0 || idx >= len(ch.Items) || qty <= 0 {
		return
	}
	if ch.Items[idx].Count <= qty {
		ch.Items = append(ch.Items[:idx], ch.Items[idx+1:]...)
	} else {
		ch.Items[idx].Count -= qty
	}
}

func rollWeightedContains(entries []data.ItemContainEntry, rng *rand.Rand) (int, bool) {
	total := 0.0
	for _, e := range entries {
		if e.ItemID > 0 && e.Chance > 0 {
			total += e.Chance
		}
	}
	if total <= 0 {
		return 0, false
	}
	pick := rng.Float64() * total
	acc := 0.0
	lastValid := 0
	for _, e := range entries {
		if e.ItemID <= 0 || e.Chance <= 0 {
			continue
		}
		lastValid = e.ItemID
		acc += e.Chance
		if pick <= acc {
			return e.ItemID, true
		}
	}
	return lastValid, lastValid > 0
}

func resolveConsumableHeal(itemID int, ch *store.Character, gd *data.GameData) (hpHeal, mpHeal int, usable bool) {
	if gd != nil {
		if def, ok := gd.GetItem(itemID); ok {
			if def.MagicID > 0 {
				if sk, okSk := gd.GetSkill(def.MagicID); okSk {
					hpHeal = int(sk.ScalingValue("hp_recovery", 1))
					mpHeal = int(sk.ScalingValue("mp_recovery", 1))
					if pct := int(sk.ScalingValue("hp_recovery_pct", 1)); pct > 0 && ch != nil {
						hpHeal += (ch.MaxHP * pct) / 100
					}
					if pct := int(sk.ScalingValue("mp_recovery_pct", 1)); pct > 0 && ch != nil {
						mpHeal += (ch.MaxMP * pct) / 100
					}
					if hpHeal > 0 || mpHeal > 0 {
						return hpHeal, mpHeal, true
					}
				}
			}
			if def.Type == 41 || def.Stats.AddHP > 0 || def.Stats.AddMP > 0 {
				return def.Stats.AddHP, def.Stats.AddMP, true
			}
		}
	}
	// Fallback for isolated TempDir tests without items.json/skills.json.
	switch itemID {
	case 380: // HP Potion (S)
		return 50, 0, true
	case 381: // MP Potion (S)
		return 0, 50, true
	}
	return 0, 0, false
}

// handleInventoryDrop handles `inventory.drop`: validates item or Zed ownership, rejects trade-locked
// items or negative Zed, removes from inventory ACID, and spawns a ground drop (Y-4) with drop.spawn broadcast.
func (w *World) handleInventoryDrop(s *Session, seq int, payload json.RawMessage) {
	var req protocol.InventoryDropReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendInventoryError(s, seq, "Pedido de descarte inválido.")
		return
	}
	if req.Container == data.ContainerCashForbidden {
		w.sendInventoryError(s, seq, errContainerForbidden.Error())
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		w.sendInventoryError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	tm := w.tradeManager()
	var (
		invResp      protocol.InventoryUpdateResp
		dropItemID   int
		dropAmt      int
		dropX, dropY float64
		ownerIGID    int
		shouldSpawn  bool
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "personagem morto não pode jogar itens no chão"}
			return
		}

		// Case 1: Dropping Zed (ItemID 435).
		if req.ZedAmount > 0 {
			if tm.IsCharTrading(pe.Char.CharID) {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: errItemInTradeEscrow.Error()}
				return
			}
			if int64(pe.Char.Zed) < req.ZedAmount {
				invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrInsufficientZed.Error()}
				return
			}
			prevItems := append([]store.ItemInstance(nil), pe.Char.Items...)
			prevHP, prevMP, prevZed, prevApp := pe.Char.HP, pe.Char.MP, pe.Char.Zed, pe.Char.Appearance
			pe.Char.Zed -= int(req.ZedAmount)
			if err := recalcAndPersistInventory(r, pe); err != nil {
				rollbackInventorySnapshot(r, pe, prevItems, prevHP, prevMP, prevZed, prevApp)
				invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
				return
			}
			dropItemID = protocol.ItemIDZed
			dropAmt = int(req.ZedAmount)
			dropX = pe.Char.X
			dropY = pe.Char.Y - 4.0
			ownerIGID = pe.InGameID
			shouldSpawn = true
			invResp = r.buildInventoryUpdate(pe.Char)
			invResp.Reason = "drop"
			return
		}

		if req.Container != store.ContainerEquip && req.Container != store.ContainerEtc {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "apenas itens das bolsas Equip ou Etc podem ser descartados"}
			return
		}
		idx, found := findCharItemIndex(pe.Char, req.UID, req.Container, req.Slot)
		if !found {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrItemNotFound.Error()}
			return
		}
		item := pe.Char.Items[idx]
		if tm.IsItemLocked(pe.Char.CharID, item.UID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: errItemInTradeEscrow.Error()}
			return
		}
		if r.gameData != nil && r.gameData.IsExcludedItem(item.ItemID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrExcludedP2WItem.Error()}
			return
		}
		amt := req.Amount
		if amt <= 0 {
			amt = item.Count
		}
		if amt > item.Count {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrInvalidAmount.Error()}
			return
		}

		prevItems := append([]store.ItemInstance(nil), pe.Char.Items...)
		prevHP, prevMP, prevZed, prevApp := pe.Char.HP, pe.Char.MP, pe.Char.Zed, pe.Char.Appearance
		decrementCharItemAt(pe.Char, idx, amt)
		if err := recalcAndPersistInventory(r, pe); err != nil {
			rollbackInventorySnapshot(r, pe, prevItems, prevHP, prevMP, prevZed, prevApp)
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			return
		}
		dropItemID = item.ItemID
		dropAmt = amt
		dropX = pe.Char.X
		dropY = pe.Char.Y - 4.0
		ownerIGID = pe.InGameID
		shouldSpawn = true
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "drop"
	})

	if shouldSpawn {
		if d, err := room.SpawnDrop(dropItemID, dropAmt, dropX, dropY, ownerIGID, time.Now()); err == nil && d != nil {
			room.runLocked(func(r *MapRoom) {
				r.broadcastAll(protocol.TypeDropSpawn, protocol.DropSpawn{
					ObjectID:      d.ObjectID,
					ItemID:        d.ItemID,
					Amount:        d.Amount,
					X:             d.X,
					Y:             d.Y,
					OwnerInGameID: d.OwnerInGameID,
					TTROSeconds:   int(DropTTRO.Seconds()),
					TTLSeconds:    int(DropTTL.Seconds()),
				})
			})
		}
	}

	s.Send(protocol.TypeInventoryUpdate, seq, invResp)
}

func (w *World) sendInventoryError(s *Session, seq int, msg string) {
	s.Send(protocol.TypeInventoryUpdate, seq, protocol.InventoryUpdateResp{
		OK:       false,
		Equipped: []int{},
		Items:    []protocol.ItemInstanceState{},
		Error:    msg,
	})
}
