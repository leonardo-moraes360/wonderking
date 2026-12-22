package world

import (
	"encoding/json"
	"testing"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func TestInventoryEquipReplacesLegacyStarterWeaponAndBroadcastsVisual(t *testing.T) {
	srv, w, st, _ := setupEconWorld(t)
	cA, sessA := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "InvHeroA", 0, 1, 1)
	cB, _ := loginAndEnterEcon(t, srv, w, "wk3r", "wk3r", "InvHeroB", 0, 2, 2)

	// Drain initial player.appear seen by B when entering.
	room := w.sessionRoom(sessA)
	var swordUID int64
	var charID int
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sessA)
		if !ok {
			t.Fatalf("player A not in room")
		}
		charID = pe.Char.CharID
		// Level up to 10 so Wooden Sword (71) / Iron Sword (73) equip cleanly.
		pe.Char.Level = 10
		pe.Char.Items = append(pe.Char.Items, store.ItemInstance{
			ItemID:    71, // Wooden Sword (slot_no=3)
			Container: store.ContainerEquip,
			Slot:      0,
			Count:     1,
		})
		if err := recalcAndPersistInventory(r, pe); err != nil {
			t.Fatalf("seed recalc: %v", err)
		}
		for _, it := range pe.Char.Items {
			if it.Container == store.ContainerEquip && it.ItemID == 71 {
				swordUID = it.UID
			}
		}
	})
	if swordUID <= 0 {
		t.Fatalf("failed to seed Wooden Sword (71)")
	}

	// Equip Wooden Sword (71) with TargetSlot=0 (auto-resolves to canonical SlotNo=3).
	// Must swap out starter Wooden Club (70) even though starter was seeded at legacy Slot=2!
	w.handleInventoryEquip(sessA, 100, mustJSON(t, protocol.InventoryEquipReq{
		UID:           swordUID,
		FromContainer: store.ContainerEquip,
		FromSlot:      0,
		TargetSlot:    0,
	}))

	var invResp protocol.InventoryUpdateResp
	_ = json.Unmarshal(cA.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK || invResp.Reason != "equip" {
		t.Fatalf("equip 71 failed: %+v", invResp)
	}
	cA.readType(protocol.TypePlayerStatsUpdate)

	// Verify ONLY ONE weapon is in ContainerEquipped (71), and starter club (70) returned to ContainerEquip slot 0!
	equippedWeapons := 0
	clubBackInBag := false
	for _, it := range invResp.Items {
		if it.Container == store.ContainerEquipped && (it.ItemID == 70 || it.ItemID == 71) {
			equippedWeapons++
			if it.ItemID != 71 || it.Slot != 3 {
				t.Fatalf("expected item 71 at canonical slot 3, got %+v", it)
			}
		}
		if it.Container == store.ContainerEquip && it.ItemID == 70 && it.Slot == 0 {
			clubBackInBag = true
		}
	}
	if equippedWeapons != 1 || !clubBackInBag {
		t.Fatalf("expected 1 equipped weapon (71) and starter club (70) swapped to bag slot 0; items=%+v", invResp.Items)
	}

	// Verify player B received visual player.appear broadcast with 71 in Equipped!
	var appear protocol.RemotePlayerState
	_ = json.Unmarshal(cB.readType(protocol.TypePlayerAppear).Payload, &appear)
	found71 := false
	for _, eqID := range appear.Equipped {
		if eqID == 71 {
			found71 = true
		}
	}
	if !found71 {
		t.Fatalf("expected broadcast player.appear to contain equipped item 71, got %+v", appear.Equipped)
	}

	// Verify persistence in SQLite store!
	reloaded, ok := st.GetCharacter(charID)
	if !ok {
		t.Fatalf("GetCharacter(%d) failed", charID)
	}
	persisted71 := false
	for _, it := range reloaded.Items {
		if it.Container == store.ContainerEquipped && it.ItemID == 71 && it.Slot == 3 {
			persisted71 = true
		}
	}
	if !persisted71 {
		t.Fatalf("equipped item 71 not persisted in SQLite: %+v", reloaded.Items)
	}

	// Now unequip item 71 -> should move to free Equip slot and broadcast visual update to B!
	w.handleInventoryUnequip(sessA, 101, mustJSON(t, protocol.InventoryUnequipReq{
		FromContainer: store.ContainerEquipped,
		FromSlot:      3,
	}))
	_ = json.Unmarshal(cA.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK || invResp.Reason != "unequip" {
		t.Fatalf("unequip 71 failed: %+v", invResp)
	}
	cA.readType(protocol.TypePlayerStatsUpdate)
	_ = json.Unmarshal(cB.readType(protocol.TypePlayerAppear).Payload, &appear)
	for _, eqID := range appear.Equipped {
		if eqID == 71 {
			t.Fatalf("unequipped item 71 still present in player.appear broadcast: %+v", appear.Equipped)
		}
	}
}

func TestInventoryUseMonsterCardAndAntiP2WRejection(t *testing.T) {
	srv, w, _, _ := setupEconWorld(t)
	c, sess := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "CardInvHero", 0, 1, 1)

	room := w.sessionRoom(sess)
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Items = append(pe.Char.Items,
			store.ItemInstance{ItemID: 4480, Container: store.ContainerEtc, Slot: 10, Count: 2}, // Yellow Puma Card (classic)
		)
		if err := recalcAndPersistInventory(r, pe); err != nil {
			t.Fatalf("seed card recalc: %v", err)
		}
	})

	// Use classic monster card 4480 -> decrements to 1 and emits monsterbook.state!
	w.handleInventoryUse(sess, 200, mustJSON(t, protocol.InventoryUseReq{
		Container: store.ContainerEtc,
		Slot:      10,
		ItemID:    4480,
	}))
	var invResp protocol.InventoryUpdateResp
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK || invResp.Reason != "use" {
		t.Fatalf("use monster card 4480 failed: %+v", invResp)
	}
	var mbResp protocol.MonsterBookStateResp
	_ = json.Unmarshal(c.readType(protocol.TypeMonsterBookState).Payload, &mbResp)
	if !mbResp.OK {
		t.Fatalf("expected monsterbook.state OK after using card 4480, got %+v", mbResp)
	}

	remaining := 0
	for _, it := range invResp.Items {
		if it.Container == store.ContainerEtc && it.Slot == 10 && it.ItemID == 4480 {
			remaining = it.Count
		}
	}
	if remaining != 1 {
		t.Fatalf("expected card stack to decrement 2 -> 1, got %d", remaining)
	}

	// Reject Cash container 4 across all inventory handlers (anti-P2W).
	w.handleInventoryMove(sess, 201, mustJSON(t, protocol.InventoryMoveReq{Container: 4, FromSlot: 0, ToSlot: 1}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected Cash container move to fail")
	}
	w.handleInventoryUse(sess, 202, mustJSON(t, protocol.InventoryUseReq{Container: 4, Slot: 0}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected Cash container use to fail")
	}
	w.handleInventoryDrop(sess, 203, mustJSON(t, protocol.InventoryDropReq{Container: 4, Slot: 0, Amount: 1}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected Cash container drop to fail")
	}
}

func TestInventoryMovePartialStackMergeAndSwap(t *testing.T) {
	srv, w, _, _ := setupEconWorld(t)
	c, sess := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "StackHero", 0, 1, 1)

	room := w.sessionRoom(sess)
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Items = append(pe.Char.Items,
			store.ItemInstance{ItemID: 380, Container: store.ContainerEtc, Slot: 20, Count: 80},
			store.ItemInstance{ItemID: 380, Container: store.ContainerEtc, Slot: 21, Count: 50},
			store.ItemInstance{ItemID: 381, Container: store.ContainerEtc, Slot: 22, Count: 10},
		)
		if err := recalcAndPersistInventory(r, pe); err != nil {
			t.Fatalf("seed stacks: %v", err)
		}
	})

	// Partial merge: 50 onto 80 (max_stack=100) -> slot 20 becomes 100, slot 21 becomes 30!
	w.handleInventoryMove(sess, 300, mustJSON(t, protocol.InventoryMoveReq{
		Container: store.ContainerEtc, FromSlot: 21, ToSlot: 20,
	}))
	var invResp protocol.InventoryUpdateResp
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK {
		t.Fatalf("partial merge failed: %+v", invResp)
	}
	var c20, c21 int
	for _, it := range invResp.Items {
		if it.Container == store.ContainerEtc && it.Slot == 20 {
			c20 = it.Count
		}
		if it.Container == store.ContainerEtc && it.Slot == 21 {
			c21 = it.Count
		}
	}
	if c20 != 100 || c21 != 30 {
		t.Fatalf("expected partial merge 100 / 30, got %d / %d", c20, c21)
	}

	// Swap different items: slot 21 (380x30) <-> slot 22 (381x10).
	w.handleInventoryMove(sess, 301, mustJSON(t, protocol.InventoryMoveReq{
		Container: store.ContainerEtc, FromSlot: 21, ToSlot: 22,
	}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK {
		t.Fatalf("swap failed: %+v", invResp)
	}
	var id21, id22 int
	for _, it := range invResp.Items {
		if it.Container == store.ContainerEtc && it.Slot == 21 {
			id21 = it.ItemID
		}
		if it.Container == store.ContainerEtc && it.Slot == 22 {
			id22 = it.ItemID
		}
	}
	if id21 != 381 || id22 != 380 {
		t.Fatalf("expected swapped IDs 381 / 380, got %d / %d", id21, id22)
	}
}
