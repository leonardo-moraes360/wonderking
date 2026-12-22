package world

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func setupWave3CommerceWorld(t *testing.T, extraAccounts ...string) (*httptest.Server, *World, *store.Store, *data.GameData) {
	t.Helper()
	gd, err := data.Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "wave3_commerce.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if len(extraAccounts) > 0 {
		seedDB, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatalf("sql.Open seed: %v", err)
		}
		for _, uname := range extraAccounts {
			salt, err := auth.GenerateSalt()
			if err != nil {
				t.Fatalf("GenerateSalt: %v", err)
			}
			hash := auth.HashPassword(uname, salt)
			if _, err := seedDB.Exec(
				`INSERT INTO accounts (username, password_hash, salt, is_gm) VALUES (?, ?, ?, 0)`,
				uname, hash, salt,
			); err != nil {
				t.Fatalf("seed account %s: %v", uname, err)
			}
		}
		_ = seedDB.Close()
	}

	w := New(gd, st, Options{TickInterval: 25 * time.Millisecond})
	w.initEconomyHooks()
	w.initWave3CommerceHooks()
	srv := httptest.NewServer(w.Handler())
	t.Cleanup(func() {
		srv.Close()
		w.Close()
		_ = st.Close()
	})
	return srv, w, st, gd
}

func seedWave3CommerceItem(t *testing.T, w *World, s *Session, zed int, items ...store.ItemInstance) {
	t.Helper()
	room := w.sessionRoom(s)
	if room == nil {
		t.Fatalf("session not in room")
	}
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok || pe.Char == nil {
			t.Fatalf("player entity missing")
		}
		pe.Char.Zed = zed
		pe.Char.Items = append(pe.Char.Items, items...)
		if err := recalcAndPersistInventory(r, pe); err != nil {
			t.Fatalf("seed persist failed: %v", err)
		}
	})
	_ = w.reloadCharIntoRoom(s, "seed")
}

func findSessionItemUID(t *testing.T, w *World, s *Session, container, itemID int) int64 {
	t.Helper()
	ch, ok := w.store.GetCharacter(s.CharID())
	if !ok {
		t.Fatalf("char %d not found", s.CharID())
	}
	for _, it := range ch.Items {
		if it.Container == container && it.ItemID == itemID {
			return it.UID
		}
	}
	t.Fatalf("item (%d,%d) not found on char %d", container, itemID, s.CharID())
	return 0
}

func TestWave3AuctionWorldHandlersTaxRaceCancelAndExpiry(t *testing.T) {
	srv, w, _, _ := setupWave3CommerceWorld(t, "buyer2")

	cSeller, sSeller := loginAndEnterEcon(t, srv, w, "wk3r", "wk3r", "AucSeller", 0, 1, 1)
	cBuyer1, sBuyer1 := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "AucBuyer1", 0, 4, 2)
	cBuyer2, sBuyer2 := loginAndEnterEcon(t, srv, w, "buyer2", "buyer2", "AucBuyer2", 0, 2, 1)

	seedWave3CommerceItem(t, w, sSeller, 10000,
		store.ItemInstance{ItemID: 1284, Container: store.ContainerEtc, Slot: 20, Count: 5},
		store.ItemInstance{ItemID: 387, Container: store.ContainerEtc, Slot: 21, Count: 2},
		store.ItemInstance{ItemID: 388, Container: store.ContainerEtc, Slot: 22, Count: 1},
	)
	seedWave3CommerceItem(t, w, sBuyer1, 50000)
	seedWave3CommerceItem(t, w, sBuyer2, 50000)

	uid1284 := findSessionItemUID(t, w, sSeller, store.ContainerEtc, 1284)
	uid387 := findSessionItemUID(t, w, sSeller, store.ContainerEtc, 387)
	uid388 := findSessionItemUID(t, w, sSeller, store.ContainerEtc, 388)

	// Create 2 listings via handler.
	w.handleAuctionCreate(sSeller, 10, mustJSON(t, protocol.AuctionCreateReq{
		ItemUID: uid1284, Count: 3, PriceZed: 10000, DurationHours: 24,
	}))
	var cr1 protocol.AuctionStateResp
	_ = json.Unmarshal(cSeller.readType(protocol.TypeAuctionState).Payload, &cr1)
	if !cr1.OK || cr1.Event != "created" || cr1.FeeRatePct != 7 || len(cr1.Listings) != 1 {
		t.Fatalf("unexpected auction create 1: %+v", cr1)
	}
	listing1ID := cr1.Listings[0].ListingID

	w.handleAuctionCreate(sSeller, 11, mustJSON(t, protocol.AuctionCreateReq{
		ItemUID: uid387, Count: 2, PriceZed: 5000, DurationHours: 1,
	}))
	var cr2 protocol.AuctionStateResp
	_ = json.Unmarshal(cSeller.readType(protocol.TypeAuctionState).Payload, &cr2)
	if !cr2.OK || len(cr2.Listings) != 1 {
		t.Fatalf("unexpected auction create 2: %+v", cr2)
	}
	listing2ID := cr2.Listings[0].ListingID

	// List paginated (page_size=1, total=2).
	w.handleAuctionList(sBuyer1, 12, mustJSON(t, protocol.AuctionListReq{Page: 1, PageSize: 1}))
	var listResp protocol.AuctionStateResp
	_ = json.Unmarshal(cBuyer1.readType(protocol.TypeAuctionState).Payload, &listResp)
	if !listResp.OK || listResp.Total != 2 || len(listResp.Listings) != 1 || listResp.FeeRatePct != 7 {
		t.Fatalf("unexpected auction list: %+v", listResp)
	}

	// Self-buy rejected.
	w.handleAuctionBuy(sSeller, 13, mustJSON(t, protocol.AuctionBuyReq{ListingID: listing1ID}))
	var selfBuy protocol.AuctionStateResp
	_ = json.Unmarshal(cSeller.readType(protocol.TypeAuctionState).Payload, &selfBuy)
	if selfBuy.OK || selfBuy.Error == "" {
		t.Fatalf("expected self-buy rejected, got %+v", selfBuy)
	}

	// Non-seller cancel rejected.
	w.handleAuctionCancel(sBuyer1, 14, mustJSON(t, protocol.AuctionCancelReq{ListingID: listing1ID}))
	var badCancel protocol.AuctionStateResp
	_ = json.Unmarshal(cBuyer1.readType(protocol.TypeAuctionState).Payload, &badCancel)
	if badCancel.OK || badCancel.Error == "" {
		t.Fatalf("expected buyer cancel rejected, got %+v", badCancel)
	}

	// Anti-race: Buyer1 and Buyer2 buy listing1ID concurrently -> EXACTLY 1 succeeds!
	var wg sync.WaitGroup
	var wins atomic.Int32
	wg.Add(2)
	go func() {
		defer wg.Done()
		w.handleAuctionBuy(sBuyer1, 15, mustJSON(t, protocol.AuctionBuyReq{ListingID: listing1ID}))
	}()
	go func() {
		defer wg.Done()
		w.handleAuctionBuy(sBuyer2, 16, mustJSON(t, protocol.AuctionBuyReq{ListingID: listing1ID}))
	}()
	wg.Wait()

	var b1Resp, b2Resp protocol.AuctionStateResp
	_ = json.Unmarshal(cBuyer1.readType(protocol.TypeAuctionState).Payload, &b1Resp)
	_ = json.Unmarshal(cBuyer2.readType(protocol.TypeAuctionState).Payload, &b2Resp)
	if b1Resp.OK {
		wins.Add(1)
	}
	if b2Resp.OK {
		wins.Add(1)
	}
	if wins.Load() != 1 {
		t.Fatalf("expected exactly 1 concurrent auction buyer to win, got b1=%+v b2=%+v", b1Resp, b2Resp)
	}

	// Online seller received real-time mail notification with 9300 Zed (10000 - 7% tax).
	var sellerMail protocol.MailStateResp
	_ = json.Unmarshal(cSeller.readType(protocol.TypeMailState).Payload, &sellerMail)
	if !sellerMail.OK || len(sellerMail.Messages) == 0 || sellerMail.Messages[0].ZedAmount != 9300 {
		t.Fatalf("expected seller to receive 9300 Zed proceeds mail, got %+v", sellerMail)
	}

	// Seller cancels listing2ID -> item 387 x2 restored.
	w.handleAuctionCancel(sSeller, 17, mustJSON(t, protocol.AuctionCancelReq{ListingID: listing2ID}))
	var cancelResp protocol.AuctionStateResp
	_ = json.Unmarshal(cSeller.readType(protocol.TypeAuctionState).Payload, &cancelResp)
	if !cancelResp.OK || cancelResp.Event != "cancelled" {
		t.Fatalf("expected auction cancel OK, got %+v", cancelResp)
	}

	// Create listing 3 and expire it via ExpireDueAuctions.
	w.handleAuctionCreate(sSeller, 18, mustJSON(t, protocol.AuctionCreateReq{
		ItemUID: uid388, Count: 1, PriceZed: 2000, DurationHours: 1,
	}))
	var cr3 protocol.AuctionStateResp
	_ = json.Unmarshal(cSeller.readType(protocol.TypeAuctionState).Payload, &cr3)
	if !cr3.OK {
		t.Fatalf("auction create 3 failed: %+v", cr3)
	}
	expN, err := w.ExpireDueAuctions(time.Now().UTC().Add(2 * time.Hour))
	if err != nil || expN != 1 {
		t.Fatalf("expected 1 expired auction, got %d err=%v", expN, err)
	}
}

func TestWave3MailWorldHandlersOfflineAttachmentsAntiDupeAndDeleteGuard(t *testing.T) {
	srv, w, st, gd := setupEconWorld(t)
	w.initWave3CommerceHooks()

	// Create an OFFLINE recipient character directly in store (not logged in).
	accRecip, _, _ := st.Authenticate("dummy", "dummy")
	offlineRecip, err := st.CreateCharacter(accRecip, protocol.CharCreateReq{
		Slot: 0, Name: "OfflineHero", ClassID: 4, Gender: 2,
	}, gd)
	if err != nil {
		t.Fatalf("create offline recipient: %v", err)
	}

	cSender, sSender := loginAndEnterEcon(t, srv, w, "wk3r", "wk3r", "MailSender", 0, 1, 1)
	seedWave3CommerceItem(t, w, sSender, 20000,
		store.ItemInstance{ItemID: 1284, Container: store.ContainerEtc, Slot: 20, Count: 4},
	)
	uid1284 := findSessionItemUID(t, w, sSender, store.ContainerEtc, 1284)

	// Send mail with 3000 Zed + 2x item 1284 to OFFLINE recipient.
	w.handleMailSend(sSender, 20, mustJSON(t, protocol.MailSendReq{
		ToName:    "offlinehero",
		Subject:   "Suprimentos",
		Body:      "Para a masmorra!",
		ZedAmount: 3000,
		ItemUID:   uid1284,
		ItemCount: 2,
	}))
	var sentResp protocol.MailStateResp
	_ = json.Unmarshal(cSender.readType(protocol.TypeMailState).Payload, &sentResp)
	if !sentResp.OK || sentResp.Event != "sent" || len(sentResp.Messages) != 1 {
		t.Fatalf("expected mail sent OK, got %+v", sentResp)
	}
	mailID := sentResp.Messages[0].MailID

	// Now offline recipient logs in and lists mail.
	cRecip, sRecip := loginAndEnterEcon(t, srv, w, "dummy", "dummy", offlineRecip.Name, 0, 4, 2)
	w.handleMailList(sRecip, 21, mustJSON(t, protocol.MailListReq{}))
	var listResp protocol.MailStateResp
	_ = json.Unmarshal(cRecip.readType(protocol.TypeMailState).Payload, &listResp)
	if !listResp.OK || listResp.UnreadCount != 1 || len(listResp.Messages) != 1 || listResp.Messages[0].MailID != mailID {
		t.Fatalf("expected 1 unread mail for formerly offline recipient, got %+v", listResp)
	}

	// Mark read -> unread_count drops to 0.
	w.handleMailRead(sRecip, 22, mustJSON(t, protocol.MailReadReq{MailID: mailID}))
	var readResp protocol.MailStateResp
	_ = json.Unmarshal(cRecip.readType(protocol.TypeMailState).Payload, &readResp)
	if !readResp.OK || readResp.UnreadCount != 0 {
		t.Fatalf("expected unread_count=0 after read, got %+v", readResp)
	}

	// Delete must fail while attachment is unclaimed!
	w.handleMailDelete(sRecip, 23, mustJSON(t, protocol.MailDeleteReq{MailID: mailID}))
	var badDel protocol.MailStateResp
	_ = json.Unmarshal(cRecip.readType(protocol.TypeMailState).Payload, &badDel)
	if badDel.OK || badDel.Error == "" {
		t.Fatalf("expected MailDelete rejected for unclaimed attachment, got %+v", badDel)
	}

	// Claim once -> succeeds and delivers 3000 Zed + item 1284 x2.
	w.handleMailClaim(sRecip, 24, mustJSON(t, protocol.MailClaimReq{MailID: mailID}))
	var claim1 protocol.MailStateResp
	_ = json.Unmarshal(cRecip.readType(protocol.TypeMailState).Payload, &claim1)
	if !claim1.OK || claim1.Event != "claimed" {
		t.Fatalf("expected first mail.claim OK, got %+v", claim1)
	}
	var invUpd protocol.InventoryUpdateResp
	_ = json.Unmarshal(cRecip.readType(protocol.TypeInventoryUpdate).Payload, &invUpd)
	if invUpd.Zed != 3000 {
		t.Fatalf("expected recipient Zed=3000 after claim, got %d", invUpd.Zed)
	}

	// Second claim fails (anti-dupe).
	w.handleMailClaim(sRecip, 25, mustJSON(t, protocol.MailClaimReq{MailID: mailID}))
	var claim2 protocol.MailStateResp
	_ = json.Unmarshal(cRecip.readType(protocol.TypeMailState).Payload, &claim2)
	if claim2.OK || claim2.Error == "" {
		t.Fatalf("expected second mail.claim rejected (anti-dupe), got %+v", claim2)
	}

	// Delete now succeeds after claim.
	w.handleMailDelete(sRecip, 26, mustJSON(t, protocol.MailDeleteReq{MailID: mailID}))
	var delOK protocol.MailStateResp
	_ = json.Unmarshal(cRecip.readType(protocol.TypeMailState).Payload, &delOK)
	if !delOK.OK || len(delOK.Messages) != 0 {
		t.Fatalf("expected mail.delete OK after claim, got %+v", delOK)
	}
}

func TestWave3PlayerStoreMap994EscrowZeroTaxAndLifecycleCleanup(t *testing.T) {
	srv, w, st, _ := setupEconWorld(t)
	w.initWave3CommerceHooks()

	cOwner, sOwner := loginAndEnterEcon(t, srv, w, "wk3r", "wk3r", "ShopOwner", 0, 1, 1)
	cBuyer, sBuyer := loginAndEnterEcon(t, srv, w, "dummy", "dummy", "ShopBuyer", 0, 4, 2)

	seedWave3CommerceItem(t, w, sOwner, 5000,
		store.ItemInstance{ItemID: 1284, Container: store.ContainerEtc, Slot: 20, Count: 2},
		store.ItemInstance{ItemID: 387, Container: store.ContainerEtc, Slot: 21, Count: 3},
	)
	seedWave3CommerceItem(t, w, sBuyer, 20000)

	uid1284 := findSessionItemUID(t, w, sOwner, store.ContainerEtc, 1284)
	uid387 := findSessionItemUID(t, w, sOwner, store.ContainerEtc, 387)

	// Opening in map 300 must be rejected (Map 994 only!).
	w.handlePStoreOpen(sOwner, 30, mustJSON(t, protocol.PStoreOpenReq{
		Title: "Loja em 300",
		Items: []protocol.PStoreOpenItem{{ItemUID: uid1284, Count: 2, PriceZed: 3000}},
	}))
	var badMap protocol.PStoreStateResp
	_ = json.Unmarshal(cOwner.readType(protocol.TypePStoreState).Payload, &badMap)
	if badMap.OK || badMap.Error == "" {
		t.Fatalf("expected pstore.open rejected outside map 994, got %+v", badMap)
	}

	// Move both players to Map 994 (Open Market).
	room994, err := w.getOrCreateRoom(protocol.MapIDPlayerStore)
	if err != nil {
		t.Fatalf("getOrCreateRoom 994: %v", err)
	}
	if err := w.transitionPlayerToRoom(sOwner, room994, 1200, 1100); err != nil {
		t.Fatalf("move owner to 994: %v", err)
	}
	cOwner.readType(protocol.TypeMapChanged)
	if err := w.transitionPlayerToRoom(sBuyer, room994, 1250, 1100); err != nil {
		t.Fatalf("move buyer to 994: %v", err)
	}
	cBuyer.readType(protocol.TypeMapChanged)

	// Open store in Map 994 with real UIDs.
	w.handlePStoreOpen(sOwner, 31, mustJSON(t, protocol.PStoreOpenReq{
		Title: "Mercado do Herói",
		Items: []protocol.PStoreOpenItem{
			{ItemUID: uid1284, Count: 2, PriceZed: 3000},
			{ItemUID: uid387, Count: 3, PriceZed: 1500},
		},
	}))
	var openResp protocol.PStoreStateResp
	_ = json.Unmarshal(cOwner.readType(protocol.TypePStoreState).Payload, &openResp)
	if !openResp.OK || openResp.Store == nil || len(openResp.Store.Items) != 2 {
		t.Fatalf("expected pstore.open OK in map 994, got %+v", openResp)
	}
	storeID := openResp.Store.StoreID
	firstStoreItemID := openResp.Store.Items[0].StoreItemID

	// Verify item in store escrow cannot be dropped from inventory!
	w.handleInventoryDrop(sOwner, 32, mustJSON(t, protocol.InventoryDropReq{UID: uid1284, Container: store.ContainerEtc, Slot: 20, Amount: 1}))
	chOwnerAfterOpen, _ := st.GetCharacter(sOwner.CharID())
	for _, it := range chOwnerAfterOpen.Items {
		if it.UID == uid1284 {
			t.Fatalf("escrowed item uid %d should not remain in character_items while store is open", uid1284)
		}
	}

	// List & view open store.
	w.handlePStoreList(sBuyer, 33, mustJSON(t, protocol.PStoreListReq{}))
	var listResp protocol.PStoreStateResp
	_ = json.Unmarshal(cBuyer.readType(protocol.TypePStoreState).Payload, &listResp)
	if !listResp.OK || len(listResp.Stores) != 1 || listResp.Stores[0].StoreID != storeID {
		t.Fatalf("unexpected pstore.list: %+v", listResp)
	}

	w.handlePStoreView(sBuyer, 34, mustJSON(t, protocol.PStoreViewReq{StoreID: storeID}))
	var viewResp protocol.PStoreStateResp
	_ = json.Unmarshal(cBuyer.readType(protocol.TypePStoreState).Payload, &viewResp)
	if !viewResp.OK || viewResp.Store == nil || len(viewResp.Store.Items) != 2 {
		t.Fatalf("unexpected pstore.view: %+v", viewResp)
	}

	// Buyer purchases first item -> 0% tax (owner gets full 3000 Zed!).
	w.handlePStoreBuy(sBuyer, 35, mustJSON(t, protocol.PStoreBuyReq{
		StoreID:     storeID,
		StoreItemID: firstStoreItemID,
		Count:       2,
	}))
	var buyResp protocol.PStoreStateResp
	_ = json.Unmarshal(cBuyer.readType(protocol.TypePStoreState).Payload, &buyResp)
	if !buyResp.OK || buyResp.Event != "bought" {
		t.Fatalf("expected pstore.buy OK, got %+v", buyResp)
	}

	chBuyer, _ := st.GetCharacter(sBuyer.CharID())
	chOwner, _ := st.GetCharacter(sOwner.CharID())
	if chBuyer.Zed != 17000 || chOwner.Zed != 8000 {
		t.Fatalf("expected 0%% tax Zed transfer (buyer=17000, owner=8000), got buyer=%d owner=%d", chBuyer.Zed, chOwner.Zed)
	}

	// Owner leaves map 994 -> map-change hook automatically closes store and restores remaining item 387 x3!
	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom 303: %v", err)
	}
	if err := w.transitionPlayerToRoom(sOwner, room303, 500, 1200); err != nil {
		t.Fatalf("move owner 994->303: %v", err)
	}
	chOwnerAfterLeave, _ := st.GetCharacter(sOwner.CharID())
	restored387 := 0
	for _, it := range chOwnerAfterLeave.Items {
		if it.ItemID == 387 {
			restored387 += it.Count
		}
	}
	if restored387 != 3 {
		t.Fatalf("expected remaining item 387 x3 restored on leaving map 994, got %d", restored387)
	}

	// Re-enter map 994, open store again, then disconnect -> disconnect hook closes store and preserves item in SQLite!
	if err := w.transitionPlayerToRoom(sOwner, room994, 1200, 1100); err != nil {
		t.Fatalf("move owner back to 994: %v", err)
	}
	uid387New := findSessionItemUID(t, w, sOwner, store.ContainerEtc, 387)
	w.handlePStoreOpen(sOwner, 36, mustJSON(t, protocol.PStoreOpenReq{
		Title: "Antes de cair",
		Items: []protocol.PStoreOpenItem{{ItemUID: uid387New, Count: 3, PriceZed: 999}},
	}))
	ownerCharID := sOwner.CharID()
	w.onDisconnect(sOwner)

	chOwnerPostDC, _ := st.GetCharacter(ownerCharID)
	restoredDC := 0
	for _, it := range chOwnerPostDC.Items {
		if it.ItemID == 387 {
			restoredDC += it.Count
		}
	}
	if restoredDC != 3 {
		t.Fatalf("expected escrowed item 387 x3 preserved in SQLite after disconnect, got %d", restoredDC)
	}
	openStores, _ := st.PlayerStoreList(protocol.MapIDPlayerStore)
	if len(openStores) != 0 {
		t.Fatalf("expected 0 open stores after owner disconnect, got %d", len(openStores))
	}
}
