package world

import (
	"encoding/json"
	"fmt"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

// isNPCPresentOnRoom checks if npcID is spawned in room.npcs OR canonically belongs to room's mapID.
func isNPCPresentOnRoom(room *MapRoom, npcID int) bool {
	if room == nil || npcID <= 0 {
		return false
	}
	for _, inst := range room.npcs {
		if inst != nil && inst.NpcID == npcID {
			return true
		}
	}
	if room.gameData != nil {
		if def, ok := room.gameData.GetCanonicalNPC(npcID); ok && def.MapID == room.mapData.MapID {
			return true
		}
		if wdef, ok := room.gameData.GetWarper(npcID); ok && wdef.OriginMapID == room.mapData.MapID {
			return true
		}
	}
	return false
}

// handleShopBuy handles `shop.buy`: rejects Warper NPCs (Wapi), validates merchant presence,
// shop listing, anti-P2W exclusion, Zed overflow/balance, and inventory space, then commits ACID.
func (w *World) handleShopBuy(s *Session, seq int, payload json.RawMessage) {
	var req protocol.ShopBuyReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendInventoryError(s, seq, "Pedido de compra inválido.")
		return
	}
	if req.Quantity <= 0 || req.Quantity > 10000 {
		w.sendInventoryError(s, seq, store.ErrInvalidAmount.Error())
		return
	}
	if _, isWarper := w.gameData.GetWarper(req.NpcID); isWarper {
		w.sendInventoryError(s, seq, fmt.Sprintf("NPC %d é um Warper (Wapi), não um mercador.", req.NpcID))
		return
	}
	shop, ok := w.gameData.GetShop(req.NpcID)
	if !ok || shop == nil {
		w.sendInventoryError(s, seq, fmt.Sprintf("Mercador %d não encontrado.", req.NpcID))
		return
	}
	if req.ShopIndex < 0 || req.ShopIndex >= len(shop.Items) {
		w.sendInventoryError(s, seq, "Índice de item da loja inválido.")
		return
	}
	listing := shop.Items[req.ShopIndex]
	if w.gameData.IsExcludedItem(listing.ItemID) {
		w.sendInventoryError(s, seq, ErrExcludedP2WItem.Error())
		return
	}
	if listing.Cost < 0 {
		w.sendInventoryError(s, seq, store.ErrInvalidAmount.Error())
		return
	}

	totalCost := int64(listing.Cost) * int64(req.Quantity)
	if totalCost < 0 || totalCost > store.MaxZed {
		w.sendInventoryError(s, seq, store.ErrInsufficientZed.Error())
		return
	}
	unitAmount := listing.Amount
	if unitAmount <= 0 {
		unitAmount = 1
	}
	totalQty := unitAmount * req.Quantity
	if totalQty <= 0 {
		w.sendInventoryError(s, seq, store.ErrInvalidAmount.Error())
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		w.sendInventoryError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	var (
		invResp      protocol.InventoryUpdateResp
		questUpdates []protocol.QuestStateResp
	)
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "personagem morto não pode comprar itens"}
			return
		}
		if !isNPCPresentOnRoom(r, req.NpcID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "mercador não está no mapa atual"}
			return
		}
		if int64(pe.Char.Zed) < totalCost {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrInsufficientZed.Error()}
			return
		}

		toGrant := store.ItemInstance{
			ItemID: listing.ItemID,
			Count:  totalQty,
		}
		if !canFitItemsInCharacter(pe.Char, r.gameData, []store.ItemInstance{toGrant}) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: errInventoryFull.Error()}
			return
		}

		pe.Char.Zed -= int(totalCost)
		if _, err := addItemToCharacter(pe.Char, r.gameData, toGrant); err != nil {
			pe.Char.Zed += int(totalCost)
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			return
		}
		if err := recalcAndPersistInventory(r, pe); err != nil {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "shop_buy"
		invResp.GrantedItems = []protocol.ItemStack{{ItemID: listing.ItemID, Amount: totalQty}}
		questUpdates = collectQuestItemUpdatesLocked(r, pe, listing.ItemID)
	})

	s.Send(protocol.TypeInventoryUpdate, seq, invResp)
	for _, qs := range questUpdates {
		s.Send(protocol.TypeQuestState, 0, qs)
	}
}

// handleShopSell handles `shop.sell`: validates merchant presence, item ownership (not equipped,
// not Cash=4, not in trade escrow), calculates canonical SellPrice(), credits Zed without overflow,
// and removes/decrements the item ACID.
func (w *World) handleShopSell(s *Session, seq int, payload json.RawMessage) {
	var req protocol.ShopSellReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendInventoryError(s, seq, "Pedido de venda inválido.")
		return
	}
	if req.Quantity <= 0 {
		w.sendInventoryError(s, seq, store.ErrInvalidAmount.Error())
		return
	}
	if req.Container == data.ContainerCashForbidden {
		w.sendInventoryError(s, seq, errContainerForbidden.Error())
		return
	}
	if req.Container != store.ContainerEquip && req.Container != store.ContainerEtc {
		w.sendInventoryError(s, seq, "apenas itens das bolsas Equip ou Etc podem ser vendidos")
		return
	}
	if _, isWarper := w.gameData.GetWarper(req.NpcID); isWarper {
		w.sendInventoryError(s, seq, fmt.Sprintf("NPC %d é um Warper (Wapi), não um mercador.", req.NpcID))
		return
	}
	if _, ok := w.gameData.GetShop(req.NpcID); !ok {
		w.sendInventoryError(s, seq, fmt.Sprintf("Mercador %d não encontrado.", req.NpcID))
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
		if pe.Dead || pe.Char.HP <= 0 {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "personagem morto não pode vender itens"}
			return
		}
		if !isNPCPresentOnRoom(r, req.NpcID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "mercador não está no mapa atual"}
			return
		}

		idx, found := findCharItemIndex(pe.Char, req.UID, req.Container, req.Slot)
		if !found {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrItemNotFound.Error()}
			return
		}
		item := pe.Char.Items[idx]
		if item.Container != store.ContainerEquip && item.Container != store.ContainerEtc {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "item equipado não pode ser vendido"}
			return
		}
		if tm.IsItemLocked(pe.Char.CharID, item.UID) {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: errItemInTradeEscrow.Error()}
			return
		}
		if req.Quantity > item.Count {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: store.ErrInvalidAmount.Error()}
			return
		}

		unitPrice := 20
		if def, ok := r.gameData.GetItem(item.ItemID); ok {
			unitPrice = def.SellPrice()
		}
		credit := int64(unitPrice) * int64(req.Quantity)
		if int64(pe.Char.Zed)+credit > store.MaxZed {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: "limite máximo de Zed excedido"}
			return
		}

		decrementCharItemAt(pe.Char, idx, req.Quantity)
		pe.Char.Zed += int(credit)

		if err := recalcAndPersistInventory(r, pe); err != nil {
			invResp = protocol.InventoryUpdateResp{OK: false, Error: err.Error()}
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "shop_sell"
	})

	s.Send(protocol.TypeInventoryUpdate, seq, invResp)
}

// handleWarperUse handles `warper.use`: strictly resolves destination & fare from warper_routes.json
// (never trusting any client map_id), validates Wapi NPC presence on origin map, Zed >= cost,
// blocks excluded maps, debits Zed ACID, and transitions the player to the target MapRoom.
func (w *World) handleWarperUse(s *Session, seq int, payload json.RawMessage) {
	var req protocol.WarperUseReq
	if err := json.Unmarshal(payload, &req); err != nil {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: "Pedido de teleporte inválido."})
		return
	}

	warper, ok := w.gameData.GetWarper(req.NpcID)
	if !ok || warper == nil {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: fmt.Sprintf("Warper NPC %d não encontrado.", req.NpcID)})
		return
	}
	if req.RouteIndex < 0 || req.RouteIndex >= len(warper.Routes) {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: "Índice de rota inválido."})
		return
	}
	route := warper.Routes[req.RouteIndex]
	if w.gameData.IsExcludedMap(route.DestMapID) {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: "Mapa de destino bloqueado pela política anti-P2W."})
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: ErrPlayerNotInRoom.Error()})
		return
	}
	if w.tradeManager().IsCharTrading(s.CharID()) {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: "finalize ou cancele a troca antes de usar o Warper."})
		return
	}

	targetRoom, err := w.getOrCreateRoom(route.DestMapID)
	if err != nil {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: err.Error()})
		return
	}

	var (
		invResp   protocol.InventoryUpdateResp
		debitErr  string
	)
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			debitErr = ErrPlayerNotInRoom.Error()
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			debitErr = "personagem morto não pode usar o Warper"
			return
		}
		if r.mapData.MapID != warper.OriginMapID && !isNPCPresentOnRoom(r, req.NpcID) {
			debitErr = fmt.Sprintf("Warper %d não está no mapa atual (%d)", req.NpcID, r.mapData.MapID)
			return
		}
		if route.MinLevel > 0 && pe.Char.Level < route.MinLevel {
			debitErr = fmt.Sprintf("Nível mínimo %d necessário para viajar para %s.", route.MinLevel, route.DestMapName)
			return
		}
		if pe.Char.Zed < route.CostZed {
			debitErr = store.ErrInsufficientZed.Error()
			return
		}

		pe.Char.Zed -= route.CostZed
		if err := recalcAndPersistInventory(r, pe); err != nil {
			debitErr = err.Error()
			return
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "warper_use"
	})

	if debitErr != "" {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: debitErr})
		return
	}

	s.Send(protocol.TypeInventoryUpdate, 0, invResp)
	if err := w.transitionPlayerToRoomWithSeq(s, seq, targetRoom, targetRoom.mapData.DefaultSpawn.X, targetRoom.mapData.DefaultSpawn.Y); err != nil {
		s.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{OK: false, Error: err.Error()})
	}
}
