package store

import (
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
)

func openBenchStore(b *testing.B) (*Store, *data.GameData) {
	b.Helper()
	gd, err := data.Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		b.Fatalf("data.Load failed: %v", err)
	}
	dbPath := filepath.Join(b.TempDir(), "bench_wal.db")
	st, err := Open(dbPath)
	if err != nil {
		b.Fatalf("store.Open failed: %v", err)
	}
	b.Cleanup(func() { _ = st.Close() })
	return st, gd
}

func seedRichBenchCharacter(b *testing.B, st *Store, gd *data.GameData, acc *Account, slot int, name string) *Character {
	b.Helper()
	ch, err := st.CreateCharacter(acc, protocol.CharCreateReq{
		Slot:    slot,
		Name:    name,
		ClassID: 1,
		Gender:  1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter(%s): %v", name, err)
	}
	ch.Level = 35
	ch.Exp = 12345
	ch.MaxExp = int(data.ExpForNextLevel(ch.Level))
	ch.HP = 1200
	ch.MaxHP = 1400
	ch.MP = 420
	ch.MaxMP = 500
	ch.Zed = 50000
	ch.BonusStats = 10
	ch.SkillPoints = 6

	// Add realistic inventory items (equipped + equip bag + consumables/etc).
	baseSlot := len(ch.Items)
	extraItems := []ItemInstance{
		{ItemID: 75, Container: ContainerEquip, Slot: 0, Count: 1, EnchantLevel: 5, RareType: 2, Options: []ItemOption{{Type: 1, Value: 24}, {Type: 4, Value: 10}}},
		{ItemID: 76, Container: ContainerEquip, Slot: 1, Count: 1, EnchantLevel: 3, RareType: 1, Options: []ItemOption{{Type: 3, Value: 15}}},
		{ItemID: 380, Container: ContainerEtc, Slot: baseSlot + 1, Count: 50},
		{ItemID: 381, Container: ContainerEtc, Slot: baseSlot + 2, Count: 30},
		{ItemID: 436, Container: ContainerEtc, Slot: baseSlot + 3, Count: 1},
		{ItemID: 1284, Container: ContainerEtc, Slot: baseSlot + 4, Count: 10},
	}
	ch.Items = append(ch.Items, extraItems...)
	ch.SyncLegacyViews()

	// Add realistic quests and skills.
	for q := 1; q <= 6; q++ {
		ch.Quests[q] = &StoredQuest{
			QuestID:    q,
			Status:     "active",
			Progress:   q,
			Objectives: map[string]int{"kill": q, "collect": q + 1},
		}
	}
	for sk := 1; sk <= 8; sk++ {
		ch.Skills[sk] = (sk % 5) + 1
	}

	if err := st.SaveCharacterProgress(ch); err != nil {
		b.Fatalf("SaveCharacterProgress(%s): %v", name, err)
	}
	loaded, ok := st.GetCharacter(ch.CharID)
	if !ok {
		b.Fatalf("GetCharacter(%s) failed", name)
	}
	return loaded
}

func BenchmarkStoreSaveCharacterProgress(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	ch := seedRichBenchCharacter(b, st, gd, dummy, 0, "BenchSaveHero")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ch.Exp++
		ch.X = 150 + float64(i%500)
		if i%4 == 0 {
			ch.Quests[1].Progress = (i % 10) + 1
		}
		if err := st.SaveCharacterProgress(ch); err != nil {
			b.Fatalf("SaveCharacterProgress: %v", err)
		}
	}
}

func BenchmarkStoreCommitTrade(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	chA, err := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "BenchTradeA", ClassID: 1, Gender: 1}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter A: %v", err)
	}
	chB, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{Slot: 0, Name: "BenchTradeB", ClassID: 2, Gender: 2}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter B: %v", err)
	}
	chA.Zed = 100000
	chB.Zed = 100000
	if err := st.SaveCharacter(chA); err != nil {
		b.Fatalf("SaveCharacter A: %v", err)
	}
	if err := st.SaveCharacter(chB); err != nil {
		b.Fatalf("SaveCharacter B: %v", err)
	}

	itemA := ItemInstance{
		ItemID: 75, Container: ContainerEquip, Slot: 5, Count: 1, EnchantLevel: 4, RareType: 2,
		Options: []ItemOption{{Type: 1, Value: 30}},
	}
	itemB := ItemInstance{
		ItemID: 380, Container: ContainerEtc, Slot: 10, Count: 25,
	}

	uidA, err := st.UpsertItem(chA.CharID, itemA)
	if err != nil {
		b.Fatalf("UpsertItem A: %v", err)
	}
	uidB, err := st.UpsertItem(chB.CharID, itemB)
	if err != nil {
		b.Fatalf("UpsertItem B: %v", err)
	}

	// Track AUTOINCREMENT UIDs deterministically: CommitTrade inserts itemsToA first, then itemsToB.
	lastUID := uidB
	curA := uidA
	curB := uidB
	itemAForTrade := itemA
	itemAForTrade.Slot = -1
	itemBForTrade := itemB
	itemBForTrade.Slot = -1

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			err = st.CommitTrade(
				chA.CharID, chB.CharID,
				-100, +100,
				[]ItemInstance{itemBForTrade},
				[]ItemInstance{itemAForTrade},
				[]int64{curA},
				[]int64{curB},
			)
		} else {
			err = st.CommitTrade(
				chA.CharID, chB.CharID,
				+100, -100,
				[]ItemInstance{itemAForTrade},
				[]ItemInstance{itemBForTrade},
				[]int64{curA},
				[]int64{curB},
			)
		}
		if err != nil {
			b.Fatalf("CommitTrade iter %d failed: %v", i, err)
		}
		// New UIDs assigned in CommitTrade: itemsToA gets lastUID+1, itemsToB gets lastUID+2.
		curA = lastUID + 1
		curB = lastUID + 2
		lastUID += 2
	}
}

func BenchmarkStoreGetCharacter(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	ch := seedRichBenchCharacter(b, st, gd, dummy, 0, "BenchLoadHero")

	b.ReportAllocs()
	b.ResetTimer()
	var last *Character
	for i := 0; i < b.N; i++ {
		loaded, ok := st.GetCharacter(ch.CharID)
		if !ok {
			b.Fatalf("GetCharacter failed")
		}
		last = loaded
	}
	if last == nil || last.CharID != ch.CharID {
		b.Fatalf("unexpected character loaded")
	}
}

func BenchmarkStoreConcurrentReadsAndWrites(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	baseChars := []*Character{
		seedRichBenchCharacter(b, st, gd, dummy, 0, "BenchConc1"),
		seedRichBenchCharacter(b, st, gd, dummy, 1, "BenchConc2"),
		seedRichBenchCharacter(b, st, gd, wk3r, 0, "BenchConc3"),
		seedRichBenchCharacter(b, st, gd, wk3r, 1, "BenchConc4"),
	}

	var workerSeq atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		wid := int(workerSeq.Add(1) - 1)
		localChar := baseChars[wid%len(baseChars)].Clone()
		iter := 0
		for pb.Next() {
			iter++
			if iter%4 == 0 {
				localChar.Exp++
				localChar.X = float64(100 + (iter % 400))
				if err := st.SaveCharacterProgress(localChar); err != nil {
					b.Errorf("concurrent SaveCharacterProgress(%s): %v", fmt.Sprintf("w%d", wid), err)
					return
				}
			} else {
				targetID := baseChars[(wid+iter)%len(baseChars)].CharID
				if _, ok := st.GetCharacter(targetID); !ok {
					b.Errorf("concurrent GetCharacter(%d) failed", targetID)
					return
				}
			}
		}
	})
}

func seedBenchAuctionListings(b *testing.B, st *Store, sellerID int, count int, expiresAt time.Time) []int64 {
	b.Helper()
	itemIDs := []int{380, 381, 1284, 75}
	perItem := (count + len(itemIDs) - 1) / len(itemIDs)
	listingIDs := make([]int64, 0, count)
	for idx, itemID := range itemIDs {
		rem := count - len(listingIDs)
		if rem <= 0 {
			break
		}
		batch := perItem
		if batch > rem {
			batch = rem
		}
		uid, err := st.UpsertItem(sellerID, ItemInstance{
			ItemID:       itemID,
			Container:    ContainerEtc,
			Slot:         30 + idx,
			Count:        batch + 1,
			EnchantLevel: idx % 4,
			RareType:     idx % 3,
		})
		if err != nil {
			b.Fatalf("UpsertItem %d: %v", itemID, err)
		}
		for k := 0; k < batch; k++ {
			al, err := st.AuctionCreate(sellerID, uid, 1, int64(500+(k*25)+idx*10), 0, expiresAt)
			if err != nil {
				b.Fatalf("AuctionCreate %d/%d: %v", idx, k, err)
			}
			listingIDs = append(listingIDs, al.ID)
		}
	}
	return listingIDs
}

func BenchmarkStoreAuctionListPaginated(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	seller, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "BenchAucList", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter: %v", err)
	}

	now := time.Now().UTC()
	seedBenchAuctionListings(b, st, seller.CharID, 200, now.Add(72*time.Hour))

	b.ReportAllocs()
	b.ResetTimer()
	var total int
	for i := 0; i < b.N; i++ {
		page, err := st.AuctionList(AuctionListFilter{
			Status:   "active",
			Now:      now,
			Page:     (i % 5) + 1,
			PageSize: 20,
		})
		if err != nil {
			b.Fatalf("AuctionList: %v", err)
		}
		total += len(page.Listings)
	}
	if total == 0 {
		b.Fatalf("expected non-empty auction listings")
	}
}

func BenchmarkStoreAuctionBuy(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	seller, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "BenchAucSeller", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter seller: %v", err)
	}
	buyer, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{
		Slot: 0, Name: "BenchAucBuyer", ClassID: 2, Gender: 2,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter buyer: %v", err)
	}
	buyer.Zed = 100000000
	if err := st.SaveCharacter(buyer); err != nil {
		b.Fatalf("SaveCharacter buyer: %v", err)
	}

	now := time.Now().UTC()
	const batchSize = 50
	listingIDs := seedBenchAuctionListings(b, st, seller.CharID, batchSize, now.Add(72*time.Hour))

	resetBatch := func() {
		if _, err := st.db.Exec(`UPDATE auction_listings SET status = 'active', buyer_char_id = NULL`); err != nil {
			b.Fatalf("reset auction_listings: %v", err)
		}
		if _, err := st.db.Exec(`DELETE FROM character_items WHERE char_id = ? AND container = ?`, buyer.CharID, ContainerEtc); err != nil {
			b.Fatalf("reset buyer items: %v", err)
		}
		if _, err := st.db.Exec(`DELETE FROM mail_messages WHERE recipient_char_id = ?`, seller.CharID); err != nil {
			b.Fatalf("reset seller mail: %v", err)
		}
		if _, err := st.db.Exec(`UPDATE characters SET zed = 100000000 WHERE char_id = ?`, buyer.CharID); err != nil {
			b.Fatalf("reset buyer zed: %v", err)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx := i % batchSize
		if i > 0 && idx == 0 {
			b.StopTimer()
			resetBatch()
			b.StartTimer()
		}
		if _, err := st.AuctionBuy(buyer.CharID, listingIDs[idx], now); err != nil {
			b.Fatalf("AuctionBuy iter %d (listing %d): %v", i, listingIDs[idx], err)
		}
	}
}

func BenchmarkStoreMailSendAndClaim(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	chA, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "BenchMailA", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter A: %v", err)
	}
	chB, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{
		Slot: 0, Name: "BenchMailB", ClassID: 2, Gender: 2,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter B: %v", err)
	}
	chA.Zed = 1000000
	chB.Zed = 1000000
	if err := st.SaveCharacter(chA); err != nil {
		b.Fatalf("SaveCharacter A: %v", err)
	}
	if err := st.SaveCharacter(chB); err != nil {
		b.Fatalf("SaveCharacter B: %v", err)
	}

	curUID, err := st.UpsertItem(chA.CharID, ItemInstance{
		ItemID: 380, Container: ContainerEtc, Slot: 20, Count: 5,
	})
	if err != nil {
		b.Fatalf("UpsertItem A: %v", err)
	}

	sender, recipient := chA, chB

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i > 0 && i%40 == 0 {
			b.StopTimer()
			if _, err := st.db.Exec(`DELETE FROM mail_messages WHERE is_claimed = 1`); err != nil {
				b.Fatalf("prune claimed mail: %v", err)
			}
			b.StartTimer()
		}
		sent, err := st.MailSend(sender.CharID, recipient.Name, "Entrega", "Pacote de benchmark", 100, curUID, 5)
		if err != nil {
			b.Fatalf("MailSend iter %d: %v", i, err)
		}
		claimed, err := st.MailClaim(recipient.CharID, sent.ID)
		if err != nil {
			b.Fatalf("MailClaim iter %d: %v", i, err)
		}
		if claimed.DeliveredItem == nil {
			b.Fatalf("MailClaim iter %d: missing delivered item", i)
		}
		curUID = claimed.DeliveredItem.UID
		sender, recipient = recipient, sender
	}
}

func BenchmarkStorePlayerStoreBuy(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	owner, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "BenchStoreOwn", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter owner: %v", err)
	}
	buyer, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{
		Slot: 0, Name: "BenchStoreBuy", ClassID: 2, Gender: 2,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter buyer: %v", err)
	}
	owner.Zed = 10000
	buyer.Zed = 100000000
	if err := st.SaveCharacter(owner); err != nil {
		b.Fatalf("SaveCharacter owner: %v", err)
	}
	if err := st.SaveCharacter(buyer); err != nil {
		b.Fatalf("SaveCharacter buyer: %v", err)
	}

	seedOpenStore := func() (int64, []int64) {
		if _, err := st.db.Exec(`DELETE FROM player_store_items`); err != nil {
			b.Fatalf("clear player_store_items: %v", err)
		}
		if _, err := st.db.Exec(`DELETE FROM player_stores`); err != nil {
			b.Fatalf("clear player_stores: %v", err)
		}
		if _, err := st.db.Exec(`DELETE FROM character_items WHERE char_id = ? AND container = ?`, buyer.CharID, ContainerEtc); err != nil {
			b.Fatalf("clear buyer items: %v", err)
		}
		if _, err := st.db.Exec(`DELETE FROM character_items WHERE char_id = ? AND container = ?`, owner.CharID, ContainerEtc); err != nil {
			b.Fatalf("clear owner items: %v", err)
		}
		if _, err := st.db.Exec(`UPDATE characters SET zed = 100000000 WHERE char_id = ?`, buyer.CharID); err != nil {
			b.Fatalf("reset buyer zed: %v", err)
		}
		if _, err := st.db.Exec(`UPDATE characters SET zed = 10000 WHERE char_id = ?`, owner.CharID); err != nil {
			b.Fatalf("reset owner zed: %v", err)
		}

		inputs := make([]PlayerStoreItemInput, 0, PlayerStoreMaxItems)
		uids := make([]int64, 0, PlayerStoreMaxItems)
		for slot := 0; slot < PlayerStoreMaxItems; slot++ {
			uid, err := st.UpsertItem(owner.CharID, ItemInstance{
				ItemID: 380 + (slot % 3), Container: ContainerEtc, Slot: 20 + slot, Count: 1,
			})
			if err != nil {
				b.Fatalf("UpsertItem slot %d: %v", slot, err)
			}
			inputs = append(inputs, PlayerStoreItemInput{
				ItemUID:  uid,
				Count:    1,
				PriceZed: int64(250 + slot*10),
			})
			uids = append(uids, uid)
		}
		ps, err := st.PlayerStoreOpen(owner.CharID, "Loja Bench Mercado 994", PlayerStoreAllowedMapID, 400, 500, inputs)
		if err != nil {
			b.Fatalf("PlayerStoreOpen: %v", err)
		}
		return ps.StoreID, uids
	}

	storeID, itemUIDs := seedOpenStore()
	idx := 0

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if idx >= len(itemUIDs) {
			b.StopTimer()
			storeID, itemUIDs = seedOpenStore()
			idx = 0
			b.StartTimer()
		}
		if _, err := st.PlayerStoreBuy(buyer.CharID, storeID, itemUIDs[idx]); err != nil {
			b.Fatalf("PlayerStoreBuy iter %d: %v", i, err)
		}
		idx++
	}
}

func BenchmarkStorePvPRecordMatch(b *testing.B) {
	st, gd := openBenchStore(b)
	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	chA, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "BenchPvPA", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter A: %v", err)
	}
	chB, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{
		Slot: 0, Name: "BenchPvPB", ClassID: 2, Gender: 2,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter B: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			if _, _, err := st.PvPRecordMatch(chA.CharID, chB.CharID, false, 25); err != nil {
				b.Fatalf("PvPRecordMatch A>B iter %d: %v", i, err)
			}
		} else {
			if _, _, err := st.PvPRecordMatch(chB.CharID, chA.CharID, false, 25); err != nil {
				b.Fatalf("PvPRecordMatch B>A iter %d: %v", i, err)
			}
		}
	}
}
