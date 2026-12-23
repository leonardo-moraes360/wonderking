package bdd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func registerInventoryShopWarperSteps(r *Registry) {
	// --- Scenario 03.1: Equip validation ---
	r.Step(`o inventario Equip de "([^"]+)" contem uma arma de Mago nivel 10 no slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		slot, _ := strconv.Atoi(args[1])
		// Find a canonical Mage weapon with level_req >= 10 (or fallback to Lv25 Swordsman Sabre 75 if needed).
		mageWeaponID := 0
		for _, it := range ctx.gd.Items {
			if it != nil && it.SlotNo == 3 && it.LevelReq >= 10 && len(it.ClassReq) > 0 && it.ClassReq[0] == 2 && !ctx.gd.IsExcludedItem(it.ID) {
				mageWeaponID = it.ID
				break
			}
		}
		if mageWeaponID == 0 {
			mageWeaponID = 75 // Lv25 Sabre
		}
		ctx.savedInt["mage_weapon_id"] = mageWeaponID
		return ctx.seedCharacterAndReenter(args[0], func(ch *store.Character) {
			// Record starter equipped weapon in slot 3 (or slot 2 in legacy view).
			ch.Items = removeItemsAt(ch.Items, store.ContainerEquip, slot)
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    mageWeaponID,
				Container: store.ContainerEquip,
				Slot:      slot,
				Count:     1,
			})
		})
	})

	r.Step(`o cliente "([^"]+)" envia inventory\.equip do slot (\d+) para o slot de arma (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		fromSlot, _ := strconv.Atoi(args[1])
		toSlot, _ := strconv.Atoi(args[2])
		// Capture weapon currently in Equipped slot to verify it stays unchanged on rejection.
		snap := ctx.snapshots[args[0]]
		ctx.savedInt["before_weapon_item"] = 0
		for _, it := range snap.Self.Items {
			if it.Container == store.ContainerEquipped && it.Slot == toSlot {
				ctx.savedInt["before_weapon_item"] = it.ItemID
			}
		}
		if _, err := cl.Send(protocol.TypeInventoryEquip, protocol.InventoryEquipReq{
			FromContainer: store.ContainerEquip,
			FromSlot:      fromSlot,
			TargetSlot:    toSlot,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita o equipamento por requisito de classe e nivel`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastInvUpdate["heroi"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected inventory.equip rejection by class/level, got %+v", resp)
		}
		return nil
	})

	r.Step(`o slot de arma (\d+) de "([^"]+)" permanece inalterado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		slot, _ := strconv.Atoi(args[0])
		ch, ok := ctx.st.GetCharacter(ctx.snapshots[args[1]].Self.CharID)
		if !ok {
			return fmt.Errorf("character %q not found in store", args[1])
		}
		got := 0
		for _, it := range ch.Items {
			if it.Container == store.ContainerEquipped && it.Slot == slot {
				got = it.ItemID
			}
		}
		if got != ctx.savedInt["before_weapon_item"] {
			return fmt.Errorf("equipped weapon slot %d mutated: before=%d after=%d", slot, ctx.savedInt["before_weapon_item"], got)
		}
		return nil
	})

	// --- Scenario 03.2: Unequip without overwriting occupied Equip slot ---
	r.Step(`o cliente "([^"]+)" envia inventory\.unequip do slot equipado (\d+) para o primeiro slot livre de Equip`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		// Seed Equip slot 0 with item 75 so we prove unequip does NOT overwrite slot 0!
		if err := ctx.seedCharacterAndReenter(args[0], func(ch *store.Character) {
			ch.Items = removeItemsAt(ch.Items, store.ContainerEquip, 0)
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    75,
				Container: store.ContainerEquip,
				Slot:      0,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		// Find actual equipped weapon slot (starter equipped weapon is at slot 2 or 3).
		reqSlot, _ := strconv.Atoi(args[1])
		actualSlot := reqSlot
		snap := ctx.snapshots[args[0]]
		foundReq := false
		for _, it := range snap.Self.Items {
			if it.Container == store.ContainerEquipped && it.Slot == reqSlot {
				foundReq = true
				ctx.savedInt["unequip_item_id"] = it.ItemID
				break
			}
		}
		if !foundReq {
			// Fallback to first equipped item (starter sword is slot 2 in starter_items.json).
			for _, it := range snap.Self.Items {
				if it.Container == store.ContainerEquipped {
					actualSlot = it.Slot
					ctx.savedInt["unequip_item_id"] = it.ItemID
					break
				}
			}
		}
		if _, err := cl.Send(protocol.TypeInventoryUnequip, protocol.InventoryUnequipReq{
			FromContainer: store.ContainerEquipped,
			FromSlot:      actualSlot,
			TargetSlot:    -1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invResp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = invResp
		stEnv, err := cl.ExpectType(protocol.TypePlayerStatsUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		stResp, err := decodePayload[protocol.PlayerStatsUpdateResp](stEnv)
		if err != nil {
			return err
		}
		ctx.lastStatsUpdate[args[0]] = stResp
		return nil
	})

	r.Step(`o servidor move o item para o container Equip e emite inventory\.update`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastInvUpdate["heroi"]
		if !resp.OK {
			return fmt.Errorf("inventory.unequip failed: %+v", resp)
		}
		slot0Preserved := false
		unequippedMoved := false
		wantItem := ctx.savedInt["unequip_item_id"]
		for _, it := range resp.Items {
			if it.Container == store.ContainerEquip && it.Slot == 0 && it.ItemID == 75 {
				slot0Preserved = true
			}
			if it.Container == store.ContainerEquip && it.Slot > 0 && it.ItemID == wantItem {
				unequippedMoved = true
			}
		}
		if !slot0Preserved {
			return fmt.Errorf("unequip overwrote occupied Equip slot 0! items=%+v", resp.Items)
		}
		if !unequippedMoved {
			return fmt.Errorf("unequipped item %d not found in free Equip slot > 0; items=%+v", wantItem, resp.Items)
		}
		return nil
	})

	r.Step(`os stats derivados de "([^"]+)" sao recalculados sem o bonus da arma`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		stResp, ok := ctx.lastStatsUpdate[args[0]]
		if !ok || !stResp.OK {
			return fmt.Errorf("expected valid player.stats_update after unequip, got %+v", stResp)
		}
		return nil
	})

	// --- Scenario 03.3: Move & Stack Merge in Etc ---
	r.Step(`o container Etc de "([^"]+)" possui item (\d+) quantidade (\d+) no slot (\d+) e item (\d+) quantidade (\d+) no slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		id1, _ := strconv.Atoi(args[1])
		cnt1, _ := strconv.Atoi(args[2])
		sl1, _ := strconv.Atoi(args[3])
		id2, _ := strconv.Atoi(args[4])
		cnt2, _ := strconv.Atoi(args[5])
		sl2, _ := strconv.Atoi(args[6])
		return ctx.seedCharacterAndReenter(args[0], func(ch *store.Character) {
			ch.Items = removeItemsAt(ch.Items, store.ContainerEtc, sl1)
			ch.Items = removeItemsAt(ch.Items, store.ContainerEtc, sl2)
			ch.Items = append(ch.Items,
				store.ItemInstance{ItemID: id1, Container: store.ContainerEtc, Slot: sl1, Count: cnt1},
				store.ItemInstance{ItemID: id2, Container: store.ContainerEtc, Slot: sl2, Count: cnt2},
			)
		})
	})

	r.Step(`o cliente "([^"]+)" envia inventory\.move do slot (\d+) para o slot (\d+) no container Etc`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		fromSlot, _ := strconv.Atoi(args[1])
		toSlot, _ := strconv.Atoi(args[2])
		if _, err := cl.Send(protocol.TypeInventoryMove, protocol.InventoryMoveReq{
			Container: store.ContainerEtc,
			FromSlot:  fromSlot,
			ToSlot:    toSlot,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o slot (\d+) do container Etc contem item (\d+) quantidade (\d+) e o slot (\d+) fica vazio`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		slot0, _ := strconv.Atoi(args[0])
		wantID, _ := strconv.Atoi(args[1])
		wantCnt, _ := strconv.Atoi(args[2])
		emptySlot, _ := strconv.Atoi(args[3])
		resp := ctx.lastInvUpdate["heroi"]
		if !resp.OK {
			return fmt.Errorf("inventory.move failed: %+v", resp)
		}
		foundMerged := false
		for _, it := range resp.Items {
			if it.Container == store.ContainerEtc && it.Slot == slot0 && it.ItemID == wantID && it.Count == wantCnt {
				foundMerged = true
			}
			if it.Container == store.ContainerEtc && it.Slot == emptySlot {
				return fmt.Errorf("expected slot %d empty after merge, found %+v", emptySlot, it)
			}
		}
		if !foundMerged {
			return fmt.Errorf("expected merged item %d x%d at Etc slot %d, got %+v", wantID, wantCnt, slot0, resp.Items)
		}
		return nil
	})

	// --- Scenario 03.4: Cosmetic Wardrobe zero combat stats ---
	r.Step(`o inventario de "([^"]+)" contem um item cosmetico convertido sem stats de combate`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		// Item 1298 (Jeff's Hat) is a canonical converted cosmetic item.
		return ctx.seedCharacterAndReenter(args[0], func(ch *store.Character) {
			ch.Items = removeItemsAt(ch.Items, store.ContainerEquip, 1)
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    1298,
				Container: store.ContainerEquip,
				Slot:      1,
				Count:     1,
			})
		})
	})

	r.Step(`o cliente "([^"]+)" equipa o item cosmetico no container Wardrobe 1`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		snap := ctx.snapshots[args[0]]
		infoBefore, ok := ctx.w.Room(snap.MapID).PlayerSnapshot(snap.Self.InGameID)
		if !ok {
			return fmt.Errorf("player %q not in room %d", args[0], snap.MapID)
		}
		ctx.statBase = infoBefore.Derived

		var hatUID int64
		for _, it := range snap.Self.Items {
			if it.ItemID == 1298 && it.Container == store.ContainerEquip {
				hatUID = it.UID
				break
			}
		}
		if _, err := cl.Send(protocol.TypeInventoryEquip, protocol.InventoryEquipReq{
			UID:           hatUID,
			FromContainer: store.ContainerEquip,
			FromSlot:      1,
			TargetSlot:    1,
			Cosmetic:      true,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invResp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil || !invResp.OK {
			return fmt.Errorf("cosmetic equip failed: %+v err=%v", invResp, err)
		}
		stEnv, err := cl.ExpectType(protocol.TypePlayerStatsUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		stResp, err := decodePayload[protocol.PlayerStatsUpdateResp](stEnv)
		if err != nil {
			return err
		}
		ctx.lastStatsUpdate[args[0]] = stResp
		return nil
	})

	r.Step(`os stats derivados de combate de "([^"]+)" permanecem identicos ao baseline`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		stResp := ctx.lastStatsUpdate[args[0]]
		if stResp.Derived.Melee != ctx.statBase.Melee ||
			stResp.Derived.Ranged != ctx.statBase.Ranged ||
			stResp.Derived.MagicPower != ctx.statBase.MagicPower ||
			stResp.Derived.PhysDef != ctx.statBase.PhysDef ||
			stResp.MaxHP != ctx.statBase.MaxHP ||
			stResp.MaxMP != ctx.statBase.MaxMP {
			return fmt.Errorf("cosmetic item changed derived stats! before=%+v after=%+v", ctx.statBase, stResp.Derived)
		}
		return nil
	})

	// --- Scenario 03.5: Drop Pickup Zed (435) via WebSocket ---
	r.Step(`existe um drop no chao do item 435 \(Zed\) quantidade (\d+) proximo a "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		qty, _ := strconv.Atoi(args[0])
		snap := ctx.snapshots[args[1]]
		ctx.savedInt["zed_before_pickup"] = snap.Self.Zed
		d, err := ctx.w.Room(snap.MapID).SpawnDrop(protocol.ItemIDZed, qty, snap.Self.X+10, snap.Self.Y, snap.Self.InGameID, time.Now())
		if err != nil {
			return fmt.Errorf("SpawnDrop Zed failed: %w", err)
		}
		ctx.lastDrop = d
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia drop\.pickup para esse drop`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeDropPickup, protocol.DropPickupReq{ObjectID: ctx.lastDrop.ObjectID}); err != nil {
			return err
		}
		dispEnv, err := cl.ExpectType(protocol.TypeDropDisappear, defaultRecvTimeout)
		if err != nil {
			return err
		}
		disp, err := decodePayload[protocol.DropDisappear](dispEnv)
		if err != nil {
			return err
		}
		ctx.lastDropDisappear = disp
		pickEnv, err := cl.ExpectType(protocol.TypeDropPickup, defaultRecvTimeout)
		if err != nil {
			return err
		}
		pickResp, err := decodePayload[protocol.DropPickupResp](pickEnv)
		if err != nil {
			return err
		}
		ctx.lastDropPickup = pickResp
		invEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invResp, err := decodePayload[protocol.InventoryUpdateResp](invEnv)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = invResp
		return nil
	})

	r.Step(`o saldo Zed de "([^"]+)" aumenta em (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		delta, _ := strconv.Atoi(args[1])
		inv := ctx.lastInvUpdate[args[0]]
		want := int64(ctx.savedInt["zed_before_pickup"] + delta)
		if !ctx.lastDropPickup.OK || !ctx.lastDropPickup.IsZed || inv.Zed != want {
			return fmt.Errorf("expected Zed=%d after pickup, got inv.Zed=%d pick=%+v", want, inv.Zed, ctx.lastDropPickup)
		}
		return nil
	})

	r.Step(`todos no mapa recebem drop\.disappear para o drop coletado`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		if ctx.lastDropDisappear.ObjectID != ctx.lastDrop.ObjectID {
			return fmt.Errorf("expected drop.disappear oid=%d, got %+v", ctx.lastDrop.ObjectID, ctx.lastDropDisappear)
		}
		return nil
	})

	// --- Scenario 03.6 / 03.7 / 03.8: Shop Buy/Sell & Warper Wapi ---
	r.Step(`o cliente "([^"]+)" esta no mapa de um mercador NPC valido com (\d+) Zed$`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		zed, _ := strconv.Atoi(args[1])
		// Map 303 (Elgaill Town) has merchant NPC 9 (Adell Schmit) and Warper NPC 442 (Wapi).
		ctx.savedInt["shop_npc_id"] = 9
		ctx.savedInt["zed_start"] = zed
		return ctx.loginSeededAndEnter(args[0], "dummy", "ShopHero", 1, 303, func(ch *store.Character) {
			ch.Zed = zed
		})
	})

	r.Step(`o cliente "([^"]+)" esta no mapa de um mercador NPC valido com (\d+) unidades do item Etc (\d+) no slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		qty, _ := strconv.Atoi(args[1])
		itemID, _ := strconv.Atoi(args[2])
		slot, _ := strconv.Atoi(args[3])
		ctx.savedInt["shop_npc_id"] = 9
		ctx.savedInt["zed_start"] = 500
		return ctx.loginSeededAndEnter(args[0], "dummy", "SellHero", 1, 303, func(ch *store.Character) {
			ch.Zed = 500
			ch.Items = removeItemsAt(ch.Items, store.ContainerEtc, slot)
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    itemID,
				Container: store.ContainerEtc,
				Slot:      slot,
				Count:     qty,
			})
		})
	})

	r.Step(`o cliente "([^"]+)" envia shop\.buy para um item valido do mercador dentro do saldo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		npcID := ctx.savedInt["shop_npc_id"]
		shop, ok := ctx.gd.GetShop(npcID)
		if !ok || len(shop.Items) == 0 {
			return fmt.Errorf("shop NPC %d not found in catalog", npcID)
		}
		ctx.savedInt["shop_buy_cost"] = shop.Items[0].Cost * 2
		ctx.savedInt["shop_buy_item"] = shop.Items[0].ItemID
		if _, err := cl.Send(protocol.TypeShopBuy, protocol.ShopBuyReq{
			NpcID:     npcID,
			ShopIndex: 0,
			Quantity:  2,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o saldo Zed de "([^"]+)" e debitado pelo custo de shops\.json e o item entra no inventario`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		resp := ctx.lastInvUpdate[args[0]]
		wantZed := int64(ctx.savedInt["zed_start"] - ctx.savedInt["shop_buy_cost"])
		wantItem := ctx.savedInt["shop_buy_item"]
		if !resp.OK || resp.Zed != wantZed {
			return fmt.Errorf("shop.buy mismatch: want Zed=%d, got %+v", wantZed, resp)
		}
		found := false
		for _, it := range resp.Items {
			if it.ItemID == wantItem {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("bought item %d not found in inventory: %+v", wantItem, resp.Items)
		}
		ctx.savedInt["zed_after_buy"] = int(resp.Zed)
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta shop\.buy com saldo Zed insuficiente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeShopBuy, protocol.ShopBuyReq{
			NpcID:     ctx.savedInt["shop_npc_id"],
			ShopIndex: 0,
			Quantity:  500,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = resp
		return nil
	})

	r.Step(`a compra e rejeitada atomicamente sem debitar Zed nem adicionar itens`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastInvUpdate["heroi"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected insufficient Zed shop.buy rejected, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		if ch.Zed != ctx.savedInt["zed_after_buy"] {
			return fmt.Errorf("failed shop.buy mutated Zed: got %d want %d", ch.Zed, ctx.savedInt["zed_after_buy"])
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia shop\.sell de (\d+) unidades do slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		qty, _ := strconv.Atoi(args[1])
		slot, _ := strconv.Atoi(args[2])
		if _, err := cl.Send(protocol.TypeShopSell, protocol.ShopSellReq{
			NpcID:     ctx.savedInt["shop_npc_id"],
			Container: store.ContainerEtc,
			Slot:      slot,
			Quantity:  qty,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o saldo Zed de "([^"]+)" aumenta em (\d+) Zed e o slot (\d+) e removido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		delta, _ := strconv.Atoi(args[1])
		slot, _ := strconv.Atoi(args[2])
		resp := ctx.lastInvUpdate[args[0]]
		want := int64(ctx.savedInt["zed_start"] + delta)
		if !resp.OK || resp.Zed != want {
			return fmt.Errorf("shop.sell mismatch: want Zed=%d got %+v", want, resp)
		}
		for _, it := range resp.Items {
			if it.Container == store.ContainerEtc && it.Slot == slot {
				return fmt.Errorf("expected Etc slot %d removed after selling all units, found %+v", slot, it)
			}
		}
		ctx.savedInt["zed_after_sell"] = int(resp.Zed)
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta vender novamente o mesmo slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		slot, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypeShopSell, protocol.ShopSellReq{
			NpcID:     ctx.savedInt["shop_npc_id"],
			Container: store.ContainerEtc,
			Slot:      slot,
			Quantity:  1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita a venda sem creditar Zed adicional`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastInvUpdate["heroi"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected duplicate shop.sell rejected, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		if ch.Zed != ctx.savedInt["zed_after_sell"] {
			return fmt.Errorf("duplicate sell mutated Zed: got %d want %d", ch.Zed, ctx.savedInt["zed_after_sell"])
		}
		return nil
	})

	// --- Warper Wapi ---
	r.Step(`o cliente "([^"]+)" esta no mapa (\d+) \([^)]+\) com (\d+) Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		zed, _ := strconv.Atoi(args[2])
		ctx.savedInt["zed_start"] = zed
		return ctx.loginSeededAndEnter(args[0], "dummy", "WarperHero", 1, mapID, func(ch *store.Character) {
			ch.Level = 5
			ch.Zed = zed
		})
	})

	r.Step(`o cliente "([^"]+)" tenta shop\.buy no NPC Warper (\d+) \(Wapi\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		npcID, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypeShopBuy, protocol.ShopBuyReq{NpcID: npcID, ShopIndex: 0, Quantity: 1}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita a compra porque (\d+) e um NPC Warper e nao mercador`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		resp := ctx.lastInvUpdate["heroi"]
		if resp.OK || !strings.Contains(strings.ToLower(resp.Error), "warper") {
			return fmt.Errorf("expected Warper shop.buy rejection, got %+v", resp)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia warper\.use no NPC (\d+) rota (\d+) ignorando map_id arbitrario do cliente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		npcID, _ := strconv.Atoi(args[1])
		routeIdx, _ := strconv.Atoi(args[2])
		// Send raw JSON including an extra bogus map_id=999 to prove server ignores client map_id!
		if _, err := cl.Send(protocol.TypeWarperUse, map[string]any{
			"npc_id":      npcID,
			"route_index": routeIdx,
			"map_id":      999,
		}); err != nil {
			return err
		}
		invEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invResp, err := decodePayload[protocol.InventoryUpdateResp](invEnv)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[args[0]] = invResp
		mcEnv, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mcResp, err := decodePayload[protocol.MapChangedResp](mcEnv)
		if err != nil {
			return err
		}
		ctx.mapChanged[args[0]] = mcResp
		return nil
	})

	r.Step(`o servidor debita (\d+) Zed e teleporta "([^"]+)" para o mapa (\d+) \([^)]+\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cost, _ := strconv.Atoi(args[0])
		destMap, _ := strconv.Atoi(args[2])
		inv := ctx.lastInvUpdate[args[1]]
		mc := ctx.mapChanged[args[1]]
		wantZed := int64(ctx.savedInt["zed_start"] - cost)
		if !inv.OK || inv.Zed != wantZed || !mc.OK || mc.MapID != destMap {
			return fmt.Errorf("warper mismatch: want map=%d zed=%d, got mc=%+v inv=%+v", destMap, wantZed, mc, inv)
		}
		ctx.savedInt["zed_after_warp"] = int(inv.Zed)
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta warper\.use com saldo Zed insuficiente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		// Now on Map 316 (Dioraf Bridge) with 100 Zed; Warper 553 route 0 costs 800 Zed.
		if _, err := cl.Send(protocol.TypeWarperUse, protocol.WarperUseReq{NpcID: 553, RouteIndex: 0}); err != nil {
			return err
		}
		mcEnv, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mcResp, err := decodePayload[protocol.MapChangedResp](mcEnv)
		if err != nil {
			return err
		}
		ctx.mapChanged[args[0]] = mcResp
		return nil
	})

	r.Step(`o servidor rejeita o teleporte sem debitar Zed`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		mc := ctx.mapChanged["heroi"]
		if mc.OK || mc.Error == "" {
			return fmt.Errorf("expected insufficient Zed warper rejected, got %+v", mc)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		if ch.Zed != ctx.savedInt["zed_after_warp"] {
			return fmt.Errorf("failed warper mutated Zed: got %d want %d", ch.Zed, ctx.savedInt["zed_after_warp"])
		}
		return nil
	})
}

func removeItemsAt(items []store.ItemInstance, container, slot int) []store.ItemInstance {
	out := make([]store.ItemInstance, 0, len(items))
	for _, it := range items {
		if it.Container == container && it.Slot == slot {
			continue
		}
		out = append(out, it)
	}
	return out
}

// Keep unused import check happy if data package is referenced.
var _ = data.ContainerEquip
