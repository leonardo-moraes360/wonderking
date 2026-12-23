package world

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

type econTestClient struct {
	t    *testing.T
	conn *websocket.Conn
}

func dialEconClient(t *testing.T, srv *httptest.Server) *econTestClient {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &econTestClient{t: t, conn: conn}
}

func (c *econTestClient) send(msgType string, seq int, payload any) {
	c.t.Helper()
	raw, err := protocol.MarshalEnvelope(msgType, seq, payload)
	if err != nil {
		c.t.Fatalf("marshal %s: %v", msgType, err)
	}
	if err := c.conn.WriteMessage(websocket.TextMessage, raw); err != nil {
		c.t.Fatalf("write %s: %v", msgType, err)
	}
}

func (c *econTestClient) readType(wantType string) protocol.Envelope {
	c.t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		_ = c.conn.SetReadDeadline(deadline)
		_, b, err := c.conn.ReadMessage()
		if err != nil {
			c.t.Fatalf("read waiting for %s: %v", wantType, err)
		}
		var env protocol.Envelope
		if err := json.Unmarshal(b, &env); err != nil {
			c.t.Fatalf("unmarshal env: %v", err)
		}
		if env.Type == wantType {
			return env
		}
	}
	c.t.Fatalf("timed out waiting for %s", wantType)
	return protocol.Envelope{}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return json.RawMessage(b)
}

func setupEconWorld(t *testing.T) (*httptest.Server, *World, *store.Store, *data.GameData) {
	t.Helper()
	gd, err := data.Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "econ.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	w := New(gd, st, Options{TickInterval: 25 * time.Millisecond})
	w.initEconomyHooks()
	srv := httptest.NewServer(w.Handler())
	t.Cleanup(func() {
		srv.Close()
		w.Close()
		_ = st.Close()
	})
	return srv, w, st, gd
}

func loginAndEnterEcon(t *testing.T, srv *httptest.Server, w *World, user, pass, charName string, slot, classID, gender int) (*econTestClient, *Session) {
	t.Helper()
	c := dialEconClient(t, srv)
	c.send(protocol.TypeAuthLogin, 1, protocol.AuthLoginReq{Username: user, Password: pass})
	c.readType(protocol.TypeAuthLoginOK)

	c.send(protocol.TypeChannelSelect, 2, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	c.readType(protocol.TypeChannelSelected)

	c.send(protocol.TypeCharCreate, 3, protocol.CharCreateReq{
		Slot: slot, Name: charName, ClassID: classID, Gender: gender,
	})
	envCreate := c.readType(protocol.TypeCharCreated)
	var cr protocol.CharCreatedResp
	_ = json.Unmarshal(envCreate.Payload, &cr)
	if !cr.OK {
		// Character may already exist on the account.
		c.send(protocol.TypeCharSelect, 4, protocol.CharSelectReq{Slot: slot, Name: charName})
	} else {
		c.send(protocol.TypeCharSelect, 4, protocol.CharSelectReq{Slot: slot, Name: charName})
	}
	c.readType(protocol.TypeCharSelected)

	c.send(protocol.TypeWorldEnter, 5, protocol.WorldEnterReq{CharName: charName})
	c.readType(protocol.TypeWorldSnapshot)

	sess := w.findSessionByCharName(charName)
	if sess == nil {
		t.Fatalf("session not indexed for %s", charName)
	}
	return c, sess
}

func TestEconomyInventoryEquipUnequipMoveUseDropAndPickup(t *testing.T) {
	srv, w, _, gd := setupEconWorld(t)
	c, sess := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "EconHero", 0, 1, 1)

	// Seed character inventory: Lv25 Swordsman Sabre (75), Lv10+ Mage weapon or high-level item,
	// converted cosmetic Jeff's Hat (1298), potions (380) in 2 stacks, and sanitized box (5026).
	room := w.sessionRoom(sess)
	var baselineMelee, baselinePhysDef int
	var hatUID, potSlot0UID int64
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok {
			t.Fatalf("player not in room")
		}
		pe.Char.HP = 20
		pe.Char.Zed = 500
		// Remove starter etc items for clean test slots.
		kept := make([]store.ItemInstance, 0, len(pe.Char.Items))
		for _, it := range pe.Char.Items {
			if it.Container == store.ContainerEquipped {
				kept = append(kept, it)
			}
		}
		pe.Char.Items = kept
		// Add Lv25 Swordsman Sabre (75) at Equip slot 0 (hero is Lv1 -> equip must FAIL).
		pe.Char.Items = append(pe.Char.Items,
			store.ItemInstance{ItemID: 75, Container: store.ContainerEquip, Slot: 0, Count: 1},
			store.ItemInstance{ItemID: 1298, Container: store.ContainerEquip, Slot: 1, Count: 1}, // Jeff's Hat (cosmetic)
			store.ItemInstance{ItemID: 380, Container: store.ContainerEtc, Slot: 0, Count: 5},
			store.ItemInstance{ItemID: 380, Container: store.ContainerEtc, Slot: 1, Count: 7},
			store.ItemInstance{ItemID: 5026, Container: store.ContainerEtc, Slot: 2, Count: 1}, // Sanitized Gift Box
		)
		if err := recalcAndPersistInventory(r, pe); err != nil {
			t.Fatalf("seed recalc: %v", err)
		}
		baselineMelee = pe.Derived.Melee
		baselinePhysDef = pe.Derived.PhysDef
		for _, it := range pe.Char.Items {
			if it.ItemID == 1298 {
				hatUID = it.UID
			}
			if it.ItemID == 380 && it.Slot == 0 {
				potSlot0UID = it.UID
			}
		}
	})

	// 1. Equip Lv25 Sabre at Lv1 must be rejected; Cash container 4 must be rejected.
	w.handleInventoryEquip(sess, 10, mustJSON(t, protocol.InventoryEquipReq{
		FromContainer: store.ContainerEquip, FromSlot: 0, TargetSlot: 3,
	}))
	var invResp protocol.InventoryUpdateResp
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected Lv25 Sabre equip at Lv1 to fail")
	}

	w.handleInventoryEquip(sess, 11, mustJSON(t, protocol.InventoryEquipReq{
		FromContainer: 4, FromSlot: 0, TargetSlot: 3,
	}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected Cash container 4 equip to be rejected")
	}

	// 2. Equip cosmetic Jeff's Hat (1298) into CosmeticWardrobe (1): stats MUST stay identical!
	w.handleInventoryEquip(sess, 12, mustJSON(t, protocol.InventoryEquipReq{
		UID: hatUID, FromContainer: store.ContainerEquip, FromSlot: 1, TargetSlot: 1, Cosmetic: true,
	}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK {
		t.Fatalf("cosmetic equip failed: %s", invResp.Error)
	}
	var stResp protocol.PlayerStatsUpdateResp
	_ = json.Unmarshal(c.readType(protocol.TypePlayerStatsUpdate).Payload, &stResp)
	if stResp.Derived.Melee != baselineMelee || stResp.Derived.PhysDef != baselinePhysDef {
		t.Fatalf("cosmetic item altered combat stats! melee=%d/%d def=%d/%d", stResp.Derived.Melee, baselineMelee, stResp.Derived.PhysDef, baselinePhysDef)
	}

	// 3. Unequip starter weapon (ContainerEquipped slot 2) -> lands in first free Equip slot without overwriting slot 0!
	w.handleInventoryUnequip(sess, 13, mustJSON(t, protocol.InventoryUnequipReq{
		FromContainer: store.ContainerEquipped, FromSlot: 2,
	}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK {
		t.Fatalf("unequip failed: %s", invResp.Error)
	}
	c.readType(protocol.TypePlayerStatsUpdate)
	slot0Still75 := false
	for _, it := range invResp.Items {
		if it.Container == store.ContainerEquip && it.Slot == 0 && it.ItemID == 75 {
			slot0Still75 = true
		}
	}
	if !slot0Still75 {
		t.Fatalf("unequip overwrote Equip slot 0!")
	}

	// 4. Move & stack merge: Etc slot 1 (7x 380) -> Etc slot 0 (5x 380) => slot 0 becomes 12, slot 1 empty.
	w.handleInventoryMove(sess, 14, mustJSON(t, protocol.InventoryMoveReq{
		Container: store.ContainerEtc, FromSlot: 1, ToSlot: 0,
	}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK {
		t.Fatalf("stack merge move failed: %s", invResp.Error)
	}
	found12 := false
	slot1Used := false
	for _, it := range invResp.Items {
		if it.Container == store.ContainerEtc && it.Slot == 0 && it.ItemID == 380 && it.Count == 12 {
			found12 = true
		}
		if it.Container == store.ContainerEtc && it.Slot == 1 {
			slot1Used = true
		}
	}
	if !found12 || slot1Used {
		t.Fatalf("expected merged stack 12 at slot 0 and empty slot 1; items=%+v", invResp.Items)
	}

	// 5. Use HP Potion (380) heals +50 HP and decrements stack to 11.
	w.handleInventoryUse(sess, 15, mustJSON(t, protocol.InventoryUseReq{
		UID: potSlot0UID, Container: store.ContainerEtc, Slot: 0, ItemID: 380,
	}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK {
		t.Fatalf("use HP potion failed: %s", invResp.Error)
	}
	_ = json.Unmarshal(c.readType(protocol.TypePlayerStatsUpdate).Payload, &stResp)
	if stResp.HP != 70 {
		t.Fatalf("expected HP 20+50=70 after HP Potion (S), got %d", stResp.HP)
	}

	// 6. Use sanitized Event_Gift box (5026): grants only non-P2W item.
	w.handleInventoryUse(sess, 16, mustJSON(t, protocol.InventoryUseReq{
		Container: store.ContainerEtc, Slot: 2, ItemID: 5026,
	}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK || len(invResp.GrantedItems) != 1 {
		t.Fatalf("use box 5026 failed: %+v", invResp)
	}
	if gd.IsExcludedItem(invResp.GrantedItems[0].ItemID) {
		t.Fatalf("box 5026 granted excluded P2W item %d!", invResp.GrantedItems[0].ItemID)
	}

	// 7. Drop 250 Zed (item 435) on ground and pick it back up via handleDropPickup!
	w.handleInventoryDrop(sess, 17, mustJSON(t, protocol.InventoryDropReq{ZedAmount: 250}))
	var dropSpawn protocol.DropSpawn
	_ = json.Unmarshal(c.readType(protocol.TypeDropSpawn).Payload, &dropSpawn)
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK || invResp.Zed != 250 || dropSpawn.ItemID != protocol.ItemIDZed || dropSpawn.Amount != 250 {
		t.Fatalf("drop Zed mismatch: spawn=%+v inv=%+v", dropSpawn, invResp)
	}

	w.handleDropPickup(sess, 18, mustJSON(t, protocol.DropPickupReq{ObjectID: dropSpawn.ObjectID}))
	var disp protocol.DropDisappear
	_ = json.Unmarshal(c.readType(protocol.TypeDropDisappear).Payload, &disp)
	var pickResp protocol.DropPickupResp
	_ = json.Unmarshal(c.readType(protocol.TypeDropPickup).Payload, &pickResp)
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !pickResp.OK || !pickResp.IsZed || pickResp.Zed != 500 || disp.ObjectID != dropSpawn.ObjectID {
		t.Fatalf("pickup Zed mismatch: pick=%+v disp=%+v", pickResp, disp)
	}
}

func TestEconomyShopBuySellAndWarperWapi(t *testing.T) {
	srv, w, _, _ := setupEconWorld(t)
	c, sess := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "ShopWarper", 0, 1, 1)

	// Move player to Map 303 (Elgaill Town, where merchant 9 Adell Schmit and Warper 442 Wapi reside).
	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom(303): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room303, room303.mapData.DefaultSpawn.X, room303.mapData.DefaultSpawn.Y); err != nil {
		t.Fatalf("transition to 303: %v", err)
	}
	c.readType(protocol.TypeMapChanged)

	// Give Level 5 + 1000 Zed + 2x Etc item 380 at slot 15.
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 5
		pe.Char.Zed = 1000
		pe.Char.Items = append(pe.Char.Items, store.ItemInstance{ItemID: 380, Container: store.ContainerEtc, Slot: 15, Count: 2})
		_ = recalcAndPersistInventory(r, pe)
	})

	// 1. Reject shop.buy on Warper NPC 442 (Wapi).
	w.handleShopBuy(sess, 20, mustJSON(t, protocol.ShopBuyReq{NpcID: 442, ShopIndex: 0, Quantity: 1}))
	var invResp protocol.InventoryUpdateResp
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected shop.buy on Warper 442 to be rejected")
	}

	// 2. Valid shop.buy on merchant 9 (Adell Schmit), index 0 (Wooden Club, 100 Zed) x2 = 200 Zed.
	w.handleShopBuy(sess, 21, mustJSON(t, protocol.ShopBuyReq{NpcID: 9, ShopIndex: 0, Quantity: 2}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK || invResp.Zed != 800 {
		t.Fatalf("valid shop.buy failed: %+v", invResp)
	}

	// 3. Reject shop.buy with insufficient Zed (100 * 50 = 5000 > 800).
	w.handleShopBuy(sess, 22, mustJSON(t, protocol.ShopBuyReq{NpcID: 9, ShopIndex: 0, Quantity: 50}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected insufficient Zed buy to fail")
	}

	// 4. Sell 2x item 380 at Etc slot 15 -> +40 Zed (800 -> 840); selling same slot again fails!
	w.handleShopSell(sess, 23, mustJSON(t, protocol.ShopSellReq{NpcID: 9, Container: store.ContainerEtc, Slot: 15, Quantity: 2}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if !invResp.OK || invResp.Zed != 840 {
		t.Fatalf("valid shop.sell failed: %+v", invResp)
	}
	w.handleShopSell(sess, 24, mustJSON(t, protocol.ShopSellReq{NpcID: 9, Container: store.ContainerEtc, Slot: 15, Quantity: 1}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	if invResp.OK {
		t.Fatalf("expected duplicate sell of empty slot 15 to fail")
	}

	// 5. Warper 442 route 0 (Elgaill Town 303 -> Dioraf Bridge 316, cost 500 Zed): 840 -> 340 Zed!
	w.handleWarperUse(sess, 25, mustJSON(t, protocol.WarperUseReq{NpcID: 442, RouteIndex: 0}))
	_ = json.Unmarshal(c.readType(protocol.TypeInventoryUpdate).Payload, &invResp)
	var mcResp protocol.MapChangedResp
	_ = json.Unmarshal(c.readType(protocol.TypeMapChanged).Payload, &mcResp)
	if !mcResp.OK || mcResp.MapID != 316 || invResp.Zed != 340 {
		t.Fatalf("warper 442 route 0 mismatch: inv=%+v mc=%+v", invResp, mcResp)
	}

	// 6. On Map 316 with 340 Zed, Warper 553 route 0 costs 800 Zed -> MUST fail without debiting Zed!
	w.handleWarperUse(sess, 26, mustJSON(t, protocol.WarperUseReq{NpcID: 553, RouteIndex: 0}))
	_ = json.Unmarshal(c.readType(protocol.TypeMapChanged).Payload, &mcResp)
	if mcResp.OK {
		t.Fatalf("expected insufficient Zed warper to fail")
	}
}

func TestEconomyPlayerTradeFSMAndWarehouseAndEnchantCraftMining(t *testing.T) {
	srv, w, st, _ := setupEconWorld(t)
	cA, sessA := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "AliceEcon", 0, 1, 2)
	cB, sessB := loginAndEnterEcon(t, srv, w, "wk3r", "wk3r", "BobEcon", 0, 2, 1)

	// Seed Alice with Lv25 Sabre (75) + 20000 Zed + weapon stone (1284) + craft recipe (1844) mats + pickaxe (436).
	// Seed Bob with 1000 Zed.
	room300 := w.sessionRoom(sessA)
	var aliceSabreUID, aliceStoneUID, aliceEquippedWeaponUID int64
	room300.runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		peB, _ := r.getPlayerBySession(sessB)
		peA.Char.Zed = 20000
		peB.Char.Zed = 1000
		peA.Char.Items = append(peA.Char.Items,
			store.ItemInstance{ItemID: 75, Container: store.ContainerEquip, Slot: 5, Count: 1},
			store.ItemInstance{ItemID: 1284, Container: store.ContainerEtc, Slot: 10, Count: 5},
			// Recipe 1844 materials split across 2 stacks: 847x1, 588x15 (split 7+8), 576x3, 1405x3.
			store.ItemInstance{ItemID: 847, Container: store.ContainerEtc, Slot: 11, Count: 1},
			store.ItemInstance{ItemID: 588, Container: store.ContainerEtc, Slot: 12, Count: 7},
			store.ItemInstance{ItemID: 588, Container: store.ContainerEtc, Slot: 13, Count: 8},
			store.ItemInstance{ItemID: 576, Container: store.ContainerEtc, Slot: 14, Count: 3},
			store.ItemInstance{ItemID: 1405, Container: store.ContainerEtc, Slot: 15, Count: 3},
		)
		_ = recalcAndPersistInventory(r, peA)
		_ = recalcAndPersistInventory(r, peB)
		for _, it := range peA.Char.Items {
			if it.ItemID == 75 && it.Container == store.ContainerEquip {
				aliceSabreUID = it.UID
			}
			if it.ItemID == 1284 {
				aliceStoneUID = it.UID
			}
			if it.Container == store.ContainerEquipped && it.Slot == 2 {
				aliceEquippedWeaponUID = it.UID
			}
		}
	})

	// --- 1. PlayerTrade FSM + Escrow + Unlock-on-Modify + CommitTrade ---
	bobIGID, _ := sessB.InGameState()
	w.handleTradeRequest(sessA, 30, mustJSON(t, protocol.TradeRequestReq{TargetInGameID: bobIGID}))
	var trA, trB protocol.TradeStateResp
	_ = json.Unmarshal(cA.readType(protocol.TypeTradeState).Payload, &trA)
	_ = json.Unmarshal(cB.readType(protocol.TypeTradeState).Payload, &trB)
	if !trA.OK || trA.Status != protocol.TradeStatusRequested {
		t.Fatalf("expected requested trade state, got %+v", trA)
	}

	w.handleTradeRespond(sessB, 31, mustJSON(t, protocol.TradeRespondReq{TradeID: trA.TradeID, Accept: true}))
	_ = json.Unmarshal(cB.readType(protocol.TypeTradeState).Payload, &trB)
	_ = json.Unmarshal(cA.readType(protocol.TypeTradeState).Payload, &trA)
	if trB.Status != protocol.TradeStatusOpen {
		t.Fatalf("expected open trade state, got %+v", trB)
	}

	// Alice offers Sabre UID; verify escrow blocks dropping or offering duplicate UID!
	w.handleTradeOffer(sessA, 32, mustJSON(t, protocol.TradeOfferReq{TradeID: trA.TradeID, AddItemUID: aliceSabreUID, AddCount: 1}))
	_ = json.Unmarshal(cA.readType(protocol.TypeTradeState).Payload, &trA)
	cB.readType(protocol.TypeTradeState)
	if !trA.OK || len(trA.Initiator.Items) != 1 {
		t.Fatalf("expected Alice offer registered: %+v", trA)
	}

	// Escrow blocks inventory.drop while offered!
	w.handleInventoryDrop(sessA, 33, mustJSON(t, protocol.InventoryDropReq{UID: aliceSabreUID, Container: store.ContainerEquip, Slot: 5, Amount: 1}))
	var dropBlocked protocol.InventoryUpdateResp
	_ = json.Unmarshal(cA.readType(protocol.TypeInventoryUpdate).Payload, &dropBlocked)
	if dropBlocked.OK {
		t.Fatalf("escrow MUST block dropping trade-locked item")
	}

	// Alice locks (open -> locked_one); Bob modifies Zed offer (500) -> unlocks BOTH back to open!
	w.handleTradeLock(sessA, 34, mustJSON(t, protocol.TradeLockReq{TradeID: trA.TradeID}))
	_ = json.Unmarshal(cA.readType(protocol.TypeTradeState).Payload, &trA)
	cB.readType(protocol.TypeTradeState)
	if trA.Status != protocol.TradeStatusLockedOne {
		t.Fatalf("expected locked_one, got %s", trA.Status)
	}

	zed500 := int64(500)
	w.handleTradeOffer(sessB, 35, mustJSON(t, protocol.TradeOfferReq{TradeID: trA.TradeID, Zed: &zed500}))
	_ = json.Unmarshal(cB.readType(protocol.TypeTradeState).Payload, &trB)
	cA.readType(protocol.TypeTradeState)
	if trB.Status != protocol.TradeStatusOpen || trB.Initiator.Locked {
		t.Fatalf("offer change MUST unlock both sides and return to open, got %+v", trB)
	}

	// Both lock -> locked_both -> both confirm -> CommitTrade ACID!
	w.handleTradeLock(sessA, 36, mustJSON(t, protocol.TradeLockReq{TradeID: trA.TradeID}))
	cA.readType(protocol.TypeTradeState)
	cB.readType(protocol.TypeTradeState)
	w.handleTradeLock(sessB, 37, mustJSON(t, protocol.TradeLockReq{TradeID: trA.TradeID}))
	_ = json.Unmarshal(cB.readType(protocol.TypeTradeState).Payload, &trB)
	cA.readType(protocol.TypeTradeState)
	if trB.Status != protocol.TradeStatusLockedBoth {
		t.Fatalf("expected locked_both, got %s", trB.Status)
	}

	w.handleTradeConfirm(sessA, 38, mustJSON(t, protocol.TradeConfirmReq{TradeID: trA.TradeID}))
	cA.readType(protocol.TypeTradeState)
	cB.readType(protocol.TypeTradeState)
	w.handleTradeConfirm(sessB, 39, mustJSON(t, protocol.TradeConfirmReq{TradeID: trA.TradeID}))
	_ = json.Unmarshal(cB.readType(protocol.TypeTradeState).Payload, &trB)
	_ = json.Unmarshal(cA.readType(protocol.TypeTradeState).Payload, &trA)
	var invA, invB protocol.InventoryUpdateResp
	_ = json.Unmarshal(cA.readType(protocol.TypeInventoryUpdate).Payload, &invA)
	_ = json.Unmarshal(cB.readType(protocol.TypeInventoryUpdate).Payload, &invB)
	if trA.Status != protocol.TradeStatusCompleted || invA.Zed != 20500 || invB.Zed != 500 {
		t.Fatalf("trade commit mismatch: status=%s zedA=%d zedB=%d", trA.Status, invA.Zed, invB.Zed)
	}

	// --- 2. Warehouse shared across characters of same AccountID ---
	w.handleWarehouseDeposit(sessA, 40, mustJSON(t, protocol.WarehouseDepositReq{Zed: 300}))
	var whResp protocol.WarehouseStateResp
	_ = json.Unmarshal(cA.readType(protocol.TypeWarehouseState).Payload, &whResp)
	cA.readType(protocol.TypeInventoryUpdate)
	if !whResp.OK || whResp.WarehouseZed != 300 || whResp.PlayerZed != 20200 {
		t.Fatalf("warehouse deposit mismatch: %+v", whResp)
	}
	w.handleWarehouseList(sessA, 41, mustJSON(t, protocol.WarehouseListReq{}))
	_ = json.Unmarshal(cA.readType(protocol.TypeWarehouseState).Payload, &whResp)
	if !whResp.OK || whResp.WarehouseZed != 300 {
		t.Fatalf("warehouse list mismatch: %+v", whResp)
	}
	w.handleWarehouseWithdraw(sessA, 42, mustJSON(t, protocol.WarehouseWithdrawReq{Zed: 300}))
	_ = json.Unmarshal(cA.readType(protocol.TypeWarehouseState).Payload, &whResp)
	cA.readType(protocol.TypeInventoryUpdate)
	if !whResp.OK || whResp.WarehouseZed != 0 || whResp.PlayerZed != 20500 {
		t.Fatalf("warehouse withdraw mismatch: %+v", whResp)
	}

	// --- 3. Enchant: reject equipped item, succeed/fail safely without underflow on Equip item ---
	w.handleItemEnchant(sessA, 43, mustJSON(t, protocol.ItemEnchantReq{
		TargetItemUID: aliceEquippedWeaponUID, StoneItemUID: aliceStoneUID,
	}))
	var enchResp protocol.ItemEnchantResultResp
	_ = json.Unmarshal(cA.readType(protocol.TypeItemEnchantResult).Payload, &enchResp)
	if enchResp.OK {
		t.Fatalf("enchant on equipped item MUST be rejected")
	}

	// Give Alice a fresh +0 weapon in Equip and enchant it with weapon stone 1284.
	var freshSwordUID int64
	room300.runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		peA.Char.Items = append(peA.Char.Items, store.ItemInstance{ItemID: 75, Container: store.ContainerEquip, Slot: 9, Count: 1})
		_ = recalcAndPersistInventory(r, peA)
		for _, it := range peA.Char.Items {
			if it.ItemID == 75 && it.Container == store.ContainerEquip && it.Slot == 9 {
				freshSwordUID = it.UID
			}
		}
	})
	w.handleItemEnchant(sessA, 44, mustJSON(t, protocol.ItemEnchantReq{
		TargetItemUID: freshSwordUID, StoneItemUID: aliceStoneUID,
	}))
	_ = json.Unmarshal(cA.readType(protocol.TypeItemEnchantResult).Payload, &enchResp)
	cA.readType(protocol.TypeInventoryUpdate)
	if !enchResp.OK || enchResp.Destroyed || enchResp.NewLevel < 0 || enchResp.NewLevel > 3 {
		t.Fatalf("unexpected +0 enchant result: %+v", enchResp)
	}

	// --- 4. Craft recipe 1844 (consumes multi-stack materials + 10000 Zed) ---
	w.handleCraftMake(sessA, 45, mustJSON(t, protocol.CraftMakeReq{Mode: "craft", RecipeItemID: 1844}))
	var craftResp protocol.CraftResultResp
	_ = json.Unmarshal(cA.readType(protocol.TypeCraftResult).Payload, &craftResp)
	cA.readType(protocol.TypeInventoryUpdate)
	if !craftResp.OK || craftResp.ZedSpent != 10000 || craftResp.ResultItem == nil || craftResp.ResultItem.ItemID != 846 || craftResp.MixerLevel != 1 {
		t.Fatalf("craft 1844 failed: %+v", craftResp)
	}
	// Second attempt without materials must fail atomically without debiting Zed!
	zedBefore := craftResp.Zed
	w.handleCraftMake(sessA, 46, mustJSON(t, protocol.CraftMakeReq{Mode: "craft", RecipeItemID: 1844}))
	_ = json.Unmarshal(cA.readType(protocol.TypeCraftResult).Payload, &craftResp)
	if craftResp.OK {
		t.Fatalf("expected second craft without materials to fail")
	}
	if chCheck, ok := st.GetCharacter(sessA.CharID()); !ok || int64(chCheck.Zed) != zedBefore {
		t.Fatalf("failed craft mutated Zed: got %d want %d", chCheck.Zed, zedBefore)
	}

	// --- 5. Mining: reject on map 300, reject on map 890 without pickaxe 436, succeed with pickaxe 436 ---
	w.handleMiningGather(sessA, 47, mustJSON(t, protocol.MiningGatherReq{Action: "gather"}))
	var mineResp protocol.MiningResultResp
	_ = json.Unmarshal(cA.readType(protocol.TypeMiningResult).Payload, &mineResp)
	if mineResp.OK {
		t.Fatalf("mining outside map 890 MUST be rejected")
	}

	room890, err := w.getOrCreateRoom(890)
	if err != nil {
		t.Fatalf("getOrCreateRoom(890): %v", err)
	}
	if err := w.transitionPlayerToRoom(sessA, room890, room890.mapData.DefaultSpawn.X, room890.mapData.DefaultSpawn.Y); err != nil {
		t.Fatalf("transition to 890: %v", err)
	}
	cA.readType(protocol.TypeMapChanged)

	w.handleMiningGather(sessA, 48, mustJSON(t, protocol.MiningGatherReq{Action: "gather"}))
	_ = json.Unmarshal(cA.readType(protocol.TypeMiningResult).Payload, &mineResp)
	if mineResp.OK {
		t.Fatalf("mining on map 890 without Pickaxe 436 MUST be rejected")
	}

	room890.runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		peA.Char.Items = append(peA.Char.Items, store.ItemInstance{ItemID: protocol.ItemIDPickaxe, Container: store.ContainerEtc, Slot: 19, Count: 1})
		_ = recalcAndPersistInventory(r, peA)
	})
	w.handleMiningGather(sessA, 49, mustJSON(t, protocol.MiningGatherReq{Action: "gather"}))
	_ = json.Unmarshal(cA.readType(protocol.TypeMiningResult).Payload, &mineResp)
	if !mineResp.OK || !mineResp.Active {
		t.Fatalf("mining with Pickaxe 436 on map 890 failed: %+v", mineResp)
	}
}

func TestEconomyTradeCancelOnDisconnectReleasesEscrow(t *testing.T) {
	srv, w, _, _ := setupEconWorld(t)
	cA, sessA := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "EscrowAlice", 0, 1, 2)
	cB, sessB := loginAndEnterEcon(t, srv, w, "wk3r", "wk3r", "EscrowBob", 0, 2, 1)

	var sabreUID int64
	room300 := w.sessionRoom(sessA)
	room300.runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		peA.Char.Items = append(peA.Char.Items, store.ItemInstance{ItemID: 75, Container: store.ContainerEquip, Slot: 6, Count: 1})
		_ = recalcAndPersistInventory(r, peA)
		for _, it := range peA.Char.Items {
			if it.ItemID == 75 && it.Slot == 6 {
				sabreUID = it.UID
			}
		}
	})

	bobIGID, _ := sessB.InGameState()
	w.handleTradeRequest(sessA, 1, mustJSON(t, protocol.TradeRequestReq{TargetInGameID: bobIGID}))
	var tr protocol.TradeStateResp
	_ = json.Unmarshal(cA.readType(protocol.TypeTradeState).Payload, &tr)
	cB.readType(protocol.TypeTradeState)

	w.handleTradeRespond(sessB, 2, mustJSON(t, protocol.TradeRespondReq{TradeID: tr.TradeID, Accept: true}))
	cB.readType(protocol.TypeTradeState)
	cA.readType(protocol.TypeTradeState)

	w.handleTradeOffer(sessA, 3, mustJSON(t, protocol.TradeOfferReq{TradeID: tr.TradeID, AddItemUID: sabreUID, AddCount: 1}))
	cA.readType(protocol.TypeTradeState)
	cB.readType(protocol.TypeTradeState)

	if !w.tradeManager().IsItemLocked(sessA.CharID(), sabreUID) {
		t.Fatalf("expected sabreUID locked in escrow")
	}

	// Bob disconnects abruptly -> disconnect hook cancels trade and releases Alice's escrow!
	_ = cB.conn.Close()
	_ = json.Unmarshal(cA.readType(protocol.TypeTradeState).Payload, &tr)
	if tr.Status != protocol.TradeStatusCancelled || tr.Reason != "disconnect" {
		t.Fatalf("expected trade cancelled on disconnect, got %+v", tr)
	}
	if w.tradeManager().IsItemLocked(sessA.CharID(), sabreUID) || w.tradeManager().IsCharTrading(sessA.CharID()) {
		t.Fatalf("expected Alice's escrow completely released after partner disconnect")
	}
}

