package store

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
)

func setupWave3Store(t *testing.T) (*Store, *Character, *Character) {
	t.Helper()
	gd, err := data.Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("load data: %v", err)
	}
	st, err := Open(filepath.Join(t.TempDir(), "wave3.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	acc1, _, _ := st.Authenticate("wk3r", "wk3r")
	acc2, _, _ := st.Authenticate("dummy", "dummy")

	ch1, err := st.CreateCharacter(acc1, protocol.CharCreateReq{
		Slot: 0, Name: "SellerHero", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		t.Fatalf("create char 1: %v", err)
	}
	ch2, err := st.CreateCharacter(acc2, protocol.CharCreateReq{
		Slot: 0, Name: "BuyerHero", ClassID: 4, Gender: 2,
	}, gd)
	if err != nil {
		t.Fatalf("create char 2: %v", err)
	}

	// Seed Zed and bag items for both characters.
	ch1.Zed = 50000
	ch1.Items = append(ch1.Items,
		ItemInstance{ItemID: 1284, Container: ContainerEtc, Slot: 10, Count: 5},
		ItemInstance{ItemID: 387, Container: ContainerEtc, Slot: 11, Count: 3},
		ItemInstance{
			ItemID: 4480, Container: ContainerEquip, Slot: 10, Count: 1,
			EnchantLevel: 4, RareType: 2, Options: []ItemOption{{Type: 1, Value: 25}},
		},
	)
	if err := st.SaveCharacter(ch1); err != nil {
		t.Fatalf("save ch1: %v", err)
	}

	ch2.Zed = 100000
	ch2.Items = append(ch2.Items, ItemInstance{ItemID: 388, Container: ContainerEtc, Slot: 10, Count: 2})
	if err := st.SaveCharacter(ch2); err != nil {
		t.Fatalf("save ch2: %v", err)
	}

	re1, _ := st.GetCharacter(ch1.CharID)
	re2, _ := st.GetCharacter(ch2.CharID)
	return st, re1, re2
}

func findItemUID(t *testing.T, ch *Character, container, itemID int) int64 {
	t.Helper()
	for _, it := range ch.Items {
		if it.Container == container && it.ItemID == itemID {
			return it.UID
		}
	}
	t.Fatalf("item (%d, %d) not found on %s", container, itemID, ch.Name)
	return 0
}

func TestWave3AuctionACIDTaxRaceAndExpiry(t *testing.T) {
	st, seller, buyer := setupWave3Store(t)

	// Create 2 listings: one partial stack (2 of 5 of item 1284), one rare equip (item 4480).
	uid1284 := findItemUID(t, seller, ContainerEtc, 1284)
	uid4480 := findItemUID(t, seller, ContainerEquip, 4480)

	now := time.Now().UTC()
	l1, err := st.AuctionCreate(seller.CharID, uid1284, 2, 10000, 500, now.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("AuctionCreate l1 failed: %v", err)
	}
	if l1.Count != 2 || l1.PriceZed != 10000 || l1.FeePaid != 500 || l1.Status != "active" {
		t.Fatalf("unexpected l1: %+v", l1)
	}
	l2, err := st.AuctionCreate(seller.CharID, uid4480, 1, 20000, 0, now.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("AuctionCreate l2 failed: %v", err)
	}

	// Verify seller inventory decremented and fee debited atomically.
	sReload, _ := st.GetCharacter(seller.CharID)
	if sReload.Zed != 49500 {
		t.Fatalf("expected seller zed 49500 after 500 fee, got %d", sReload.Zed)
	}
	found1284 := 0
	for _, it := range sReload.Items {
		if it.ItemID == 1284 && it.Container == ContainerEtc {
			found1284 += it.Count
		}
		if it.UID == uid4480 {
			t.Fatalf("expected escrowed equip uid %d removed from seller inventory", uid4480)
		}
	}
	if found1284 != 3 {
		t.Fatalf("expected remaining 3 of item 1284, got %d", found1284)
	}

	// Pagination & filtering.
	page1, err := st.AuctionList(AuctionListFilter{Page: 1, PageSize: 1, Now: now})
	if err != nil || page1.Total != 2 || len(page1.Listings) != 1 {
		t.Fatalf("unexpected page1: %+v err=%v", page1, err)
	}
	filtered, err := st.AuctionList(AuctionListFilter{ItemID: 1284, Now: now})
	if err != nil || filtered.Total != 1 || filtered.Listings[0].ID != l1.ID {
		t.Fatalf("unexpected filtered list: %+v err=%v", filtered, err)
	}

	// Seller cannot buy own listing.
	if _, err := st.AuctionBuy(seller.CharID, l1.ID, now); !errors.Is(err, ErrAuctionSelfBuy) {
		t.Fatalf("expected ErrAuctionSelfBuy, got %v", err)
	}

	// Buyer cannot cancel seller's listing.
	if _, err := st.AuctionCancel(buyer.CharID, l1.ID); !errors.Is(err, ErrAuctionForbidden) {
		t.Fatalf("expected ErrAuctionForbidden on buyer cancel, got %v", err)
	}

	// Concurrent double-buy race test: 8 goroutines attempt to buy l1 simultaneously -> EXACTLY 1 succeeds!
	var (
		wg        sync.WaitGroup
		successes atomic.Int32
		buyRes    *AuctionBuyResult
		resMu     sync.Mutex
	)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := st.AuctionBuy(buyer.CharID, l1.ID, now)
			if err == nil {
				successes.Add(1)
				resMu.Lock()
				buyRes = res
				resMu.Unlock()
			}
		}()
	}
	wg.Wait()

	if successes.Load() != 1 {
		t.Fatalf("anti-race violation: expected exactly 1 AuctionBuy success, got %d", successes.Load())
	}
	// Verify 7% tax calculation: 10000 * 7 / 100 = 700, net = 9300.
	if buyRes.TaxZed != 700 || buyRes.SellerNetZed != 9300 || buyRes.BuyerNewZed != 90000 || buyRes.SellerMailID <= 0 {
		t.Fatalf("unexpected AuctionBuyResult: %+v", buyRes)
	}

	// Seller claims the 9300 Zed proceeds from system mail.
	claimRes, err := st.MailClaim(seller.CharID, buyRes.SellerMailID)
	if err != nil || claimRes.ZedClaimed != 9300 || claimRes.NewZed != 58800 {
		t.Fatalf("expected seller to claim 9300 Zed from auction mail, got res=%+v err=%v", claimRes, err)
	}

	// Verify buyer received item 1284 (x2).
	bReload, _ := st.GetCharacter(buyer.CharID)
	if bReload.Zed != 90000 {
		t.Fatalf("expected buyer zed 90000, got %d", bReload.Zed)
	}
	gotBuyerItem := false
	for _, it := range bReload.Items {
		if it.UID == buyRes.DeliveredUID && it.ItemID == 1284 && it.Count == 2 {
			gotBuyerItem = true
		}
	}
	if !gotBuyerItem {
		t.Fatalf("expected buyer to receive item 1284 x2 (uid=%d)", buyRes.DeliveredUID)
	}

	// Expire l2 past its expires_at and verify item is returned via mail.
	if _, err := st.AuctionBuy(buyer.CharID, l2.ID, now.Add(3*time.Hour)); !errors.Is(err, ErrAuctionExpired) {
		t.Fatalf("expected ErrAuctionExpired on buying expired listing, got %v", err)
	}
	expiredN, err := st.AuctionExpireDue(now.Add(3 * time.Hour))
	if err != nil || expiredN != 1 {
		t.Fatalf("expected 1 expired listing, got %d err=%v", expiredN, err)
	}
	mails, err := st.MailList(seller.CharID, 1, 20)
	if err != nil || mails.Total < 2 {
		t.Fatalf("expected seller to receive expiry return mail, got %+v err=%v", mails, err)
	}
	var expMailID int64
	for _, m := range mails.Messages {
		if m.Item != nil && m.Item.ItemID == 4480 && m.Item.EnchantLevel == 4 {
			expMailID = m.ID
			break
		}
	}
	if expMailID == 0 {
		t.Fatalf("expected expiry mail with enchanted item 4480")
	}
	if _, err := st.MailClaim(seller.CharID, expMailID); err != nil {
		t.Fatalf("claim expired item mail failed: %v", err)
	}

	// Create and cancel a listing -> item restored directly to inventory.
	sReload2, _ := st.GetCharacter(seller.CharID)
	uid387 := findItemUID(t, sReload2, ContainerEtc, 387)
	l3, err := st.AuctionCreate(seller.CharID, uid387, 3, 5000, 0, now.Add(10*time.Hour))
	if err != nil {
		t.Fatalf("AuctionCreate l3 failed: %v", err)
	}
	if _, err := st.AuctionCancel(seller.CharID, l3.ID); err != nil {
		t.Fatalf("AuctionCancel l3 failed: %v", err)
	}
	sReload3, _ := st.GetCharacter(seller.CharID)
	restored387 := 0
	for _, it := range sReload3.Items {
		if it.ItemID == 387 && it.Container == ContainerEtc {
			restored387 += it.Count
		}
	}
	if restored387 != 3 {
		t.Fatalf("expected item 387 x3 restored after cancel, got %d", restored387)
	}
}

func TestWave3MailOfflineAntiDupeAndDeleteGuard(t *testing.T) {
	st, sender, recipient := setupWave3Store(t)

	uid387 := findItemUID(t, sender, ContainerEtc, 387)
	// Send mail to recipient by case-insensitive name (works even when recipient is offline).
	msg, err := st.MailSend(sender.CharID, "buyerhero", "Presente", "Aproveite!", 2500, uid387, 2)
	if err != nil {
		t.Fatalf("MailSend failed: %v", err)
	}
	if msg.ZedAmount != 2500 || msg.Item == nil || msg.Item.ItemID != 387 || msg.Item.Count != 2 {
		t.Fatalf("unexpected mail message: %+v", msg)
	}

	// Sender's Zed and item count were atomically deducted.
	sAfter, _ := st.GetCharacter(sender.CharID)
	if sAfter.Zed != 47500 {
		t.Fatalf("expected sender zed 47500, got %d", sAfter.Zed)
	}

	// Recipient cannot delete mail while attachment is unclaimed!
	if err := st.MailDelete(recipient.CharID, msg.ID); !errors.Is(err, ErrMailUnclaimedAttachment) {
		t.Fatalf("expected ErrMailUnclaimedAttachment, got %v", err)
	}

	// Mark read and list.
	if err := st.MailMarkRead(recipient.CharID, msg.ID); err != nil {
		t.Fatalf("MailMarkRead failed: %v", err)
	}
	inbox, err := st.MailList(recipient.CharID, 1, 13)
	if err != nil || inbox.Total != 1 || inbox.Unread != 0 || !inbox.Messages[0].IsRead {
		t.Fatalf("unexpected inbox state: %+v err=%v", inbox, err)
	}

	// Concurrent MailClaim anti-dupe test: 8 goroutines -> EXACTLY 1 succeeds!
	var (
		wg        sync.WaitGroup
		successes atomic.Int32
	)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := st.MailClaim(recipient.CharID, msg.ID); err == nil {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("anti-dupe violation: expected exactly 1 MailClaim success, got %d", successes.Load())
	}

	// Second sequential claim fails with ErrMailAlreadyClaimed.
	if _, err := st.MailClaim(recipient.CharID, msg.ID); !errors.Is(err, ErrMailAlreadyClaimed) {
		t.Fatalf("expected ErrMailAlreadyClaimed, got %v", err)
	}

	// Recipient Zed increased by exactly 2500 and item delivered once.
	rAfter, _ := st.GetCharacter(recipient.CharID)
	if rAfter.Zed != 102500 {
		t.Fatalf("expected recipient zed 102500, got %d", rAfter.Zed)
	}

	// Now deletion succeeds because attachment was claimed.
	if err := st.MailDelete(recipient.CharID, msg.ID); err != nil {
		t.Fatalf("expected MailDelete to succeed after claim, got %v", err)
	}
}

func TestWave3PlayerStoreMap994EscrowZeroTaxAndAutoClose(t *testing.T) {
	st, owner, buyer := setupWave3Store(t)

	uid1284 := findItemUID(t, owner, ContainerEtc, 1284)
	uid387 := findItemUID(t, owner, ContainerEtc, 387)

	// Opening outside map 994 must fail.
	if _, err := st.PlayerStoreOpen(owner.CharID, "Loja ilegal", 303, 100, 200, []PlayerStoreItemInput{
		{ItemUID: uid1284, PriceZed: 1500},
	}); !errors.Is(err, ErrStoreInvalidMap) {
		t.Fatalf("expected ErrStoreInvalidMap outside map 994, got %v", err)
	}

	// Open valid store in map 994 with 2 escrowed items.
	ps, err := st.PlayerStoreOpen(owner.CharID, "Bazar Elgale", 994, 1200, 1100, []PlayerStoreItemInput{
		{ItemUID: uid1284, PriceZed: 4000},
		{ItemUID: uid387, PriceZed: 1000},
	})
	if err != nil {
		t.Fatalf("PlayerStoreOpen failed: %v", err)
	}
	if len(ps.Items) != 2 || ps.MapID != 994 || ps.Status != "open" {
		t.Fatalf("unexpected opened store: %+v", ps)
	}

	// Owner cannot open a second store while already open.
	if _, err := st.PlayerStoreOpen(owner.CharID, "Dup", 994, 1200, 1100, []PlayerStoreItemInput{
		{ItemUID: uid1284, PriceZed: 100},
	}); !errors.Is(err, ErrStoreAlreadyOpen) {
		t.Fatalf("expected ErrStoreAlreadyOpen, got %v", err)
	}

	// List & Get.
	list, err := st.PlayerStoreList(994)
	if err != nil || len(list) != 1 || list[0].StoreID != ps.StoreID {
		t.Fatalf("unexpected PlayerStoreList: %+v err=%v", list, err)
	}
	got, ok, err := st.PlayerStoreGet(ps.StoreID)
	if err != nil || !ok || len(got.Items) != 2 {
		t.Fatalf("unexpected PlayerStoreGet: ok=%v err=%v %+v", ok, err, got)
	}

	// Owner cannot buy from own store.
	if _, err := st.PlayerStoreBuy(owner.CharID, ps.StoreID, uid1284); !errors.Is(err, ErrStoreSelfBuy) {
		t.Fatalf("expected ErrStoreSelfBuy, got %v", err)
	}

	// Concurrent buy on first item -> exactly 1 succeeds, 0% tax!
	var (
		wg        sync.WaitGroup
		successes atomic.Int32
		buy1      *PlayerStoreBuyResult
		mu        sync.Mutex
	)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := st.PlayerStoreBuy(buyer.CharID, ps.StoreID, uid1284)
			if err == nil {
				successes.Add(1)
				mu.Lock()
				buy1 = res
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("expected exactly 1 PlayerStoreBuy success, got %d", successes.Load())
	}
	if buy1.BuyerNewZed != 96000 || buy1.OwnerNewZed != 54000 || buy1.StoreClosed {
		t.Fatalf("unexpected buy1 result (expected 0%% tax and store still open): %+v", buy1)
	}

	// Buy last remaining item via PlayerStoreBuyByID -> store automatically closes!
	buy2, err := st.PlayerStoreBuyByID(buyer.CharID, ps.StoreID, ps.Items[1].ID, 0)
	if err != nil {
		t.Fatalf("PlayerStoreBuyByID last item failed: %v", err)
	}
	if !buy2.StoreClosed || buy2.BuyerNewZed != 95000 || buy2.OwnerNewZed != 55000 {
		t.Fatalf("expected auto-close on empty store with 0%% tax, got %+v", buy2)
	}

	// Re-open with remaining item (equip 4480) and close to verify escrow return.
	ownerReload, _ := st.GetCharacter(owner.CharID)
	uid4480 := findItemUID(t, ownerReload, ContainerEquip, 4480)
	if _, err := st.PlayerStoreOpen(owner.CharID, "Reaberta", 994, 1300, 1100, []PlayerStoreItemInput{
		{ItemUID: uid4480, PriceZed: 9999},
	}); err != nil {
		t.Fatalf("reopen store failed: %v", err)
	}
	returned, err := st.PlayerStoreClose(owner.CharID)
	if err != nil || len(returned) != 1 || returned[0].ItemID != 4480 || returned[0].EnchantLevel != 4 {
		t.Fatalf("expected escrowed equip 4480 returned on PlayerStoreClose, got %+v err=%v", returned, err)
	}
}

func TestWave3PvPGvGMonsterBookAndMemoryStone(t *testing.T) {
	st, ch1, ch2 := setupWave3Store(t)

	// PvP default ranking before matches.
	rk0, err := st.PvPGetRanking(ch1.CharID)
	if err != nil || rk0.RankLevel != 1 || rk0.Points != 0 {
		t.Fatalf("expected default rank 1 / 0 pts, got %+v err=%v", rk0, err)
	}

	// Record win (+350 pts -> Challenger3 rank 4) and draw.
	w1, l1, err := st.PvPRecordMatch(ch1.CharID, ch2.CharID, false, 350)
	if err != nil {
		t.Fatalf("PvPRecordMatch win failed: %v", err)
	}
	if w1.Wins != 1 || w1.Points != 350 || w1.RankLevel != 4 || l1.Losses != 1 || l1.Points != 0 || l1.RankLevel != 1 {
		t.Fatalf("unexpected pvp match result: w=%+v l=%+v", w1, l1)
	}
	w2, l2, err := st.PvPRecordMatch(ch1.CharID, ch2.CharID, true, 100)
	if err != nil || w2.Draws != 1 || l2.Draws != 1 {
		t.Fatalf("unexpected pvp draw result: w=%+v l=%+v err=%v", w2, l2, err)
	}
	lb, err := st.PvPLeaderboard(10)
	if err != nil || len(lb) != 2 || lb[0].CharID != ch1.CharID || lb[0].CharName != ch1.Name {
		t.Fatalf("unexpected leaderboard: %+v err=%v", lb, err)
	}

	// GvG records.
	g1, err := st.CreateGuild("AlphaGuard", ch1.CharID, "Notice A", nil)
	if err != nil {
		t.Fatalf("create guild 1: %v", err)
	}
	g2, err := st.CreateGuild("BetaBlade", ch2.CharID, "Notice B", nil)
	if err != nil {
		t.Fatalf("create guild 2: %v", err)
	}
	gvgRec, err := st.GvGRecordMatch(g1.ID, g2.ID, 15, 9, g1.ID)
	if err != nil || gvgRec.WinnerGuildID != g1.ID || gvgRec.ScoreA != 15 {
		t.Fatalf("unexpected GvGRecordMatch: %+v err=%v", gvgRec, err)
	}
	gvgList, err := st.GvGListRecords(g1.ID, 10)
	if err != nil || len(gvgList) != 1 || gvgList[0].ID != gvgRec.ID {
		t.Fatalf("unexpected GvGListRecords: %+v err=%v", gvgList, err)
	}

	// MonsterBook unlock + kill increments across multiple mobs (not hardcoded to mob 21).
	mb1, err := st.MonsterBookUnlock(ch1.CharID, 21, 1)
	if err != nil || mb1.Kills != 1 {
		t.Fatalf("MonsterBookUnlock mob 21 failed: %+v err=%v", mb1, err)
	}
	mb1b, err := st.MonsterBookUnlock(ch1.CharID, 21, 4)
	if err != nil || mb1b.Kills != 5 {
		t.Fatalf("MonsterBookUnlock increment failed: %+v err=%v", mb1b, err)
	}
	if _, err := st.MonsterBookUnlock(ch1.CharID, 191, 2); err != nil {
		t.Fatalf("MonsterBookUnlock mob 191 failed: %v", err)
	}
	mbList, err := st.MonsterBookList(ch1.CharID)
	if err != nil || len(mbList) != 2 || mbList[0].MobID != 21 || mbList[1].MobID != 191 {
		t.Fatalf("unexpected MonsterBookList: %+v err=%v", mbList, err)
	}

	// MemoryStone bind, overwrite, list, delete + anti-P2W map 999 & slot bounds rejection.
	if _, err := st.MemoryStoneBind(ch1.CharID, 0, 999, 100, 100, "Item Mall"); !errors.Is(err, ErrInvalidMemoryMap) {
		t.Fatalf("expected map 999 rejected in MemoryStoneBind, got %v", err)
	}
	if _, err := st.MemoryStoneBind(ch1.CharID, 10, 303, 100, 100, "OOB"); !errors.Is(err, ErrInvalidMemorySlot) {
		t.Fatalf("expected slot 10 rejected in MemoryStoneBind, got %v", err)
	}
	ms0, err := st.MemoryStoneBind(ch1.CharID, 0, 303, 1250.5, 980.0, "Vila de Elgale")
	if err != nil || ms0.MapID != 303 || ms0.Label != "Vila de Elgale" {
		t.Fatalf("MemoryStoneBind slot 0 failed: %+v err=%v", ms0, err)
	}
	if _, err := st.MemoryStoneBind(ch1.CharID, 2, 39, 500, 400, "Francis Town"); err != nil {
		t.Fatalf("MemoryStoneBind slot 2 failed: %v", err)
	}
	msList, err := st.MemoryStoneList(ch1.CharID)
	if err != nil || len(msList) != 2 || msList[0].Slot != 0 || msList[1].Slot != 2 {
		t.Fatalf("unexpected MemoryStoneList: %+v err=%v", msList, err)
	}
	if err := st.MemoryStoneDelete(ch1.CharID, 2); err != nil {
		t.Fatalf("MemoryStoneDelete failed: %v", err)
	}
	msList2, _ := st.MemoryStoneList(ch1.CharID)
	if len(msList2) != 1 {
		t.Fatalf("expected 1 MemoryStone slot after delete, got %d", len(msList2))
	}
}

func TestWave3AntiP2WSQLConstraints(t *testing.T) {
	st, ch1, _ := setupWave3Store(t)

	// Direct SQL insert violating anti-P2W CHECK constraints must be rejected by SQLite.
	if _, err := st.db.Exec(`
		INSERT INTO auction_listings (seller_char_id, seller_name, item_id, count, container, price_zed, expires_at)
		VALUES (?, 'SellerHero', 1284, 1, 4, 100, '2099-01-01T00:00:00Z')`, ch1.CharID); err == nil {
		t.Fatalf("expected SQLite CHECK to reject container 4 in auction_listings")
	}
	if _, err := st.db.Exec(`
		INSERT INTO player_stores (owner_char_id, owner_name, title, map_id)
		VALUES (?, 'SellerHero', 'BadMap', 303)`, ch1.CharID); err == nil {
		t.Fatalf("expected SQLite CHECK to reject map_id != 994 in player_stores")
	}
	if _, err := st.db.Exec(`
		INSERT INTO character_memory_stones (char_id, slot, map_id, x, y, label)
		VALUES (?, 0, 999, 0, 0, 'CashMall')`, ch1.CharID); err == nil {
		t.Fatalf("expected SQLite CHECK to reject map_id = 999 in character_memory_stones")
	}
}
