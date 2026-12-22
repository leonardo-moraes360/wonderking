package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"wonder-world/server/internal/protocol"
)

func TestCommitTradeACIDAndAntiDupe(t *testing.T) {
	gd := loadTestGameData(t)
	st, err := Open(filepath.Join(t.TempDir(), "trade.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	chA, err := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "TraderA", ClassID: 1, Gender: 1}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter A: %v", err)
	}
	chB, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{Slot: 0, Name: "TraderB", ClassID: 2, Gender: 2}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter B: %v", err)
	}

	chA.Zed = 1000
	chB.Zed = 500
	if err := st.SaveCharacter(chA); err != nil {
		t.Fatalf("SaveCharacter A: %v", err)
	}
	if err := st.SaveCharacter(chB); err != nil {
		t.Fatalf("SaveCharacter B: %v", err)
	}

	uidA, err := st.UpsertItem(chA.CharID, ItemInstance{
		ItemID: 75, Container: ContainerEquip, Slot: 5, Count: 1, EnchantLevel: 4, RareType: 2,
		Options: []ItemOption{{Type: 1, Value: 30}},
	})
	if err != nil {
		t.Fatalf("UpsertItem A: %v", err)
	}
	uidB, err := st.UpsertItem(chB.CharID, ItemInstance{
		ItemID: 380, Container: ContainerEtc, Slot: 10, Count: 25,
	})
	if err != nil {
		t.Fatalf("UpsertItem B: %v", err)
	}

	// 1. Reject non-zero-sum Zed (printing money).
	if err := st.CommitTrade(chA.CharID, chB.CharID, -100, +200, nil, nil, nil, nil); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount for non-zero-sum Zed, got %v", err)
	}
	// 2. Reject insufficient Zed.
	if err := st.CommitTrade(chA.CharID, chB.CharID, -5000, +5000, nil, nil, nil, nil); !errors.Is(err, ErrInsufficientZed) {
		t.Fatalf("expected ErrInsufficientZed, got %v", err)
	}
	// 3. Reject Cash container 4 (anti-P2W) and verify full rollback.
	if err := st.CommitTrade(
		chA.CharID, chB.CharID, -200, +200,
		[]ItemInstance{{ItemID: 380, Container: 4, Slot: 0, Count: 5}},
		nil, []int64{uidA}, []int64{uidB},
	); !errors.Is(err, ErrForbiddenContainer) {
		t.Fatalf("expected ErrForbiddenContainer, got %v", err)
	}
	// 4. Reject missing UID (anti-dupe) and verify nothing changed.
	if err := st.CommitTrade(
		chA.CharID, chB.CharID, -200, +200,
		[]ItemInstance{{ItemID: 380, Container: ContainerEtc, Slot: -1, Count: 25}},
		[]ItemInstance{{ItemID: 75, Container: ContainerEquip, Slot: -1, Count: 1}},
		[]int64{uidA, 999999}, []int64{uidB},
	); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound on missing UID, got %v", err)
	}

	// Verify rollback left A & B completely intact.
	afterFailA, _ := st.GetCharacter(chA.CharID)
	afterFailB, _ := st.GetCharacter(chB.CharID)
	if afterFailA.Zed != 1000 || afterFailB.Zed != 500 {
		t.Fatalf("rollback failed: zedA=%d zedB=%d", afterFailA.Zed, afterFailB.Zed)
	}

	// 5. Execute valid atomic trade: A gives item uidA + 300 Zed, B gives item uidB.
	if err := st.CommitTrade(
		chA.CharID, chB.CharID, -300, +300,
		[]ItemInstance{{ItemID: 380, Container: ContainerEtc, Slot: -1, Count: 25}},
		[]ItemInstance{{ItemID: 75, Container: ContainerEquip, Slot: -1, Count: 1, EnchantLevel: 4, RareType: 2, Options: []ItemOption{{Type: 1, Value: 30}}}},
		[]int64{uidA}, []int64{uidB},
	); err != nil {
		t.Fatalf("valid CommitTrade failed: %v", err)
	}

	// 6. Replaying the exact same trade MUST fail (anti-dupe: UIDs already deleted!).
	if err := st.CommitTrade(
		chA.CharID, chB.CharID, -300, +300,
		[]ItemInstance{{ItemID: 380, Container: ContainerEtc, Slot: -1, Count: 25}},
		[]ItemInstance{{ItemID: 75, Container: ContainerEquip, Slot: -1, Count: 1}},
		[]int64{uidA}, []int64{uidB},
	); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("replay trade MUST fail with ErrItemNotFound, got %v", err)
	}

	finalA, _ := st.GetCharacter(chA.CharID)
	finalB, _ := st.GetCharacter(chB.CharID)
	if finalA.Zed != 700 || finalB.Zed != 800 {
		t.Fatalf("unexpected post-trade Zed: A=%d B=%d", finalA.Zed, finalB.Zed)
	}
	var aHas380, bHas75 bool
	for _, it := range finalA.Items {
		if it.UID == uidA {
			t.Fatalf("char A still owns traded uidA=%d", uidA)
		}
		if it.ItemID == 380 && it.Count == 25 {
			aHas380 = true
		}
	}
	for _, it := range finalB.Items {
		if it.UID == uidB {
			t.Fatalf("char B still owns traded uidB=%d", uidB)
		}
		if it.ItemID == 75 && it.EnchantLevel == 4 && it.RareType == 2 && len(it.Options) == 1 && it.Options[0].Value == 30 {
			bHas75 = true
		}
	}
	if !aHas380 || !bHas75 {
		t.Fatalf("traded items missing: aHas380=%v bHas75=%v", aHas380, bHas75)
	}
}

func TestAccountWarehouseSharedACID(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "warehouse.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	ch1, _ := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "SharedOne", ClassID: 1, Gender: 1}, gd)
	ch2, _ := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 1, Name: "SharedTwo", ClassID: 2, Gender: 2}, gd)
	otherChar, _ := st.CreateCharacter(wk3r, protocol.CharCreateReq{Slot: 0, Name: "Outsider", ClassID: 3, Gender: 1}, gd)

	ch1.Zed = 5000
	if err := st.SaveCharacter(ch1); err != nil {
		t.Fatalf("SaveCharacter ch1: %v", err)
	}
	swordUID, err := st.UpsertItem(ch1.CharID, ItemInstance{
		ItemID: 75, Container: ContainerEquip, Slot: 2, Count: 1, EnchantLevel: 6, RareType: 3,
		Options: []ItemOption{{Type: 1, Value: 55}, {Type: 7, Value: 120}},
	})
	if err != nil {
		t.Fatalf("UpsertItem sword: %v", err)
	}
	potUID, err := st.UpsertItem(ch1.CharID, ItemInstance{
		ItemID: 380, Container: ContainerEtc, Slot: 8, Count: 50,
	})
	if err != nil {
		t.Fatalf("UpsertItem pot: %v", err)
	}

	// Outsider character from another account cannot deposit into dummy's warehouse.
	if _, err := st.WarehouseDeposit(dummy.ID, otherChar.CharID, 0, 0, -1, 10); !errors.Is(err, ErrCharNotFound) {
		t.Fatalf("expected ErrCharNotFound for cross-account warehouse deposit, got %v", err)
	}

	// Deposit enchanted sword + 2000 Zed from ch1 into shared account warehouse.
	ws, err := st.WarehouseDeposit(dummy.ID, ch1.CharID, swordUID, 1, 0, 2000)
	if err != nil {
		t.Fatalf("WarehouseDeposit sword+zed: %v", err)
	}
	if ws.WarehouseZed != 2000 || len(ws.Items) != 1 || ws.Items[0].EnchantLevel != 6 || ws.Items[0].RareType != 3 {
		t.Fatalf("unexpected warehouse state after deposit: %+v", ws)
	}

	// Partial stack deposit (20 of 50 potions), then merge 15 more into same slot.
	ws, err = st.WarehouseDeposit(dummy.ID, ch1.CharID, potUID, 20, 1, 0)
	if err != nil {
		t.Fatalf("WarehouseDeposit partial stack: %v", err)
	}
	ws, err = st.WarehouseDeposit(dummy.ID, ch1.CharID, potUID, 15, 1, 0)
	if err != nil {
		t.Fatalf("WarehouseDeposit merge stack: %v", err)
	}
	if len(ws.Items) != 2 || ws.Items[1].Count != 35 {
		t.Fatalf("expected merged warehouse stack of 35, got %+v", ws.Items)
	}

	// Verify ch1 has remaining 15 potions and 3000 Zed (no sword).
	c1After, _ := st.GetCharacter(ch1.CharID)
	if c1After.Zed != 3000 {
		t.Fatalf("expected ch1 zed=3000, got %d", c1After.Zed)
	}
	var c1Pots int
	for _, it := range c1After.Items {
		if it.UID == swordUID {
			t.Fatalf("sword still in ch1 inventory after deposit")
		}
		if it.UID == potUID {
			c1Pots = it.Count
		}
	}
	if c1Pots != 15 {
		t.Fatalf("expected 15 remaining potions on ch1, got %d", c1Pots)
	}

	// Reject withdrawing into banned Cash container=4.
	if _, err := st.WarehouseWithdraw(dummy.ID, ch2.CharID, ws.Items[0].UID, 1, 4, -1, 0); !errors.Is(err, ErrForbiddenContainer) {
		t.Fatalf("expected ErrForbiddenContainer on Cash container withdraw, got %v", err)
	}
	// Reject withdrawing more Zed than stored.
	if _, err := st.WarehouseWithdraw(dummy.ID, ch2.CharID, 0, 0, 0, -1, 9999); !errors.Is(err, ErrInsufficientZed) {
		t.Fatalf("expected ErrInsufficientZed on overdraft, got %v", err)
	}

	// Second character on SAME account withdraws sword + 1500 Zed!
	ws2, err := st.WarehouseWithdraw(dummy.ID, ch2.CharID, ws.Items[0].UID, 1, ContainerEquip, -1, 1500)
	if err != nil {
		t.Fatalf("WarehouseWithdraw by ch2: %v", err)
	}
	if ws2.WarehouseZed != 500 || len(ws2.Items) != 1 {
		t.Fatalf("unexpected warehouse state after ch2 withdraw: %+v", ws2)
	}
	c2After, _ := st.GetCharacter(ch2.CharID)
	if c2After.Zed != 1500 {
		t.Fatalf("expected ch2 zed=1500, got %d", c2After.Zed)
	}
	var c2GotSword bool
	for _, it := range c2After.Items {
		if it.ItemID == 75 && it.EnchantLevel == 6 && it.RareType == 3 && len(it.Options) == 2 {
			c2GotSword = true
		}
	}
	if !c2GotSword {
		t.Fatalf("ch2 did not receive enchanted sword from shared warehouse: %+v", c2After.Items)
	}

	// Verify WarehouseList matches after Close + Open.
	_ = st.Close()
	stReopen, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer stReopen.Close()
	listed, err := stReopen.WarehouseList(dummy.ID)
	if err != nil || listed.WarehouseZed != 500 || len(listed.Items) != 1 || listed.Items[0].Count != 35 {
		t.Fatalf("persisted warehouse list mismatch: err=%v ws=%+v", err, listed)
	}
}

func TestGuildLifecyclePetsPTMissionsFriendsAndQuestMigration(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "social_pets.db")

	// 1. Pre-create a legacy Wave 1 character_quests table WITHOUT objectives_json to test idempotent ALTER TABLE migration!
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("raw sql.Open: %v", err)
	}
	_, err = rawDB.Exec(`
		CREATE TABLE character_quests (
			char_id    INTEGER NOT NULL,
			quest_id   INTEGER NOT NULL,
			status     TEXT NOT NULL,
			progress   INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (char_id, quest_id)
		);
	`)
	if err != nil {
		t.Fatalf("seed legacy character_quests: %v", err)
	}
	_ = rawDB.Close()

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open with legacy character_quests migration failed: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	c1, _ := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "GuildMaster", ClassID: 1, Gender: 1}, gd)
	c2, _ := st.CreateCharacter(wk3r, protocol.CharCreateReq{Slot: 0, Name: "OfficerTwo", ClassID: 2, Gender: 2}, gd)
	c3, _ := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 1, Name: "MemberThree", ClassID: 3, Gender: 1}, gd)

	// 2. Multi-objective quests persisted in migrated objectives_json column.
	c1.Quests[114] = &StoredQuest{
		QuestID:    114,
		Status:     "active",
		Progress:   5,
		Objectives: map[string]int{"mob:647": 5, "item:4896": 1},
	}
	if err := st.SaveCharacter(c1); err != nil {
		t.Fatalf("SaveCharacter multi-objective quest: %v", err)
	}
	c1Loaded, ok := st.GetCharacter(c1.CharID)
	if !ok || c1Loaded.Quests[114] == nil || c1Loaded.Quests[114].Objectives["mob:647"] != 5 || c1Loaded.Quests[114].Objectives["item:4896"] != 1 {
		t.Fatalf("multi-objective quest persistence failed: %+v", c1Loaded.Quests[114])
	}

	// 3. Guild CRUD + case-insensitive uniqueness + transfer + disband.
	g, err := st.CreateGuild("ElgaillKnights", c1.CharID, "Bem-vindos!", []byte{0xDE, 0xAD, 0xBE, 0xEF})
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	if g.LeaderCharID != c1.CharID || len(g.Members) != 1 || g.Members[0].Rank != GuildRankMaster {
		t.Fatalf("unexpected created guild: %+v", g)
	}
	// Duplicate name case-insensitive rejected.
	if _, err := st.CreateGuild("elgaillknights", c2.CharID, "", nil); !errors.Is(err, ErrGuildNameTaken) {
		t.Fatalf("expected ErrGuildNameTaken, got %v", err)
	}
	// Already in guild rejected.
	if _, err := st.CreateGuild("SecondGuild", c1.CharID, "", nil); !errors.Is(err, ErrAlreadyInGuild) {
		t.Fatalf("expected ErrAlreadyInGuild, got %v", err)
	}

	if err := st.AddGuildMember(g.ID, c2.CharID, GuildRankMember); err != nil {
		t.Fatalf("AddGuildMember c2: %v", err)
	}
	if err := st.AddGuildMember(g.ID, c3.CharID, GuildRankMember); err != nil {
		t.Fatalf("AddGuildMember c3: %v", err)
	}
	// Multi-guild membership blocked by UNIQUE(char_id).
	if err := st.AddGuildMember(g.ID, c2.CharID, GuildRankMember); !errors.Is(err, ErrAlreadyInGuild) {
		t.Fatalf("expected ErrAlreadyInGuild for duplicate member, got %v", err)
	}
	// Promote c2 to Elder (3), reject rank 5 via UpdateGuildMemberRank.
	if err := st.UpdateGuildMemberRank(g.ID, c2.CharID, GuildRankElder); err != nil {
		t.Fatalf("UpdateGuildMemberRank: %v", err)
	}
	if err := st.UpdateGuildMemberRank(g.ID, c2.CharID, GuildRankMaster); !errors.Is(err, ErrInvalidGuildRank) {
		t.Fatalf("expected ErrInvalidGuildRank for rank=5 without transfer, got %v", err)
	}
	// Leader cannot leave without transferring.
	if err := st.RemoveGuildMember(g.ID, c1.CharID); !errors.Is(err, ErrCannotRemoveLeader) {
		t.Fatalf("expected ErrCannotRemoveLeader, got %v", err)
	}
	// Transfer leadership c1 -> c2.
	if err := st.TransferGuildLeader(g.ID, c1.CharID, c2.CharID); err != nil {
		t.Fatalf("TransferGuildLeader: %v", err)
	}
	gLoaded, found, err := st.GetGuildByChar(c2.CharID)
	if err != nil || !found || gLoaded.LeaderCharID != c2.CharID || len(gLoaded.Members) != 3 {
		t.Fatalf("GetGuildByChar after transfer mismatch: err=%v found=%v g=%+v", err, found, gLoaded)
	}
	// Remove c3, then Disband guild.
	if err := st.RemoveGuildMember(g.ID, c3.CharID); err != nil {
		t.Fatalf("RemoveGuildMember c3: %v", err)
	}
	if err := st.DisbandGuild(g.ID); err != nil {
		t.Fatalf("DisbandGuild: %v", err)
	}
	if _, found, err := st.GetGuildByID(g.ID); err != nil || found {
		t.Fatalf("expected disbanded guild gone, got found=%v err=%v", found, err)
	}

	// 4. Pets CRUD + single-active invariant.
	pet1UID, err := st.UpsertPet(StoredPet{CharID: c1.CharID, PetItemID: 3933, PetID: 10, Name: "Draco", Level: 1, Exp: 0, Satiety: 100, IsActive: true})
	if err != nil || pet1UID <= 0 {
		t.Fatalf("UpsertPet 1: uid=%d err=%v", pet1UID, err)
	}
	pet2UID, err := st.UpsertPet(StoredPet{CharID: c1.CharID, PetItemID: 3947, PetID: 16, Name: "Panda", Level: 2, Exp: 50, Satiety: 80, IsActive: false})
	if err != nil || pet2UID <= 0 {
		t.Fatalf("UpsertPet 2: uid=%d err=%v", pet2UID, err)
	}
	if err := st.SetActivePet(c1.CharID, pet2UID); err != nil {
		t.Fatalf("SetActivePet pet2: %v", err)
	}
	pets, err := st.ListPets(c1.CharID)
	if err != nil || len(pets) != 2 || pets[0].IsActive || !pets[1].IsActive {
		t.Fatalf("expected only pet2 active, got %+v (err=%v)", pets, err)
	}
	// Update pet2 satiety/exp in place.
	pets[1].Satiety = 95
	pets[1].Exp = 120
	if _, err := st.UpsertPet(pets[1]); err != nil {
		t.Fatalf("UpsertPet update: %v", err)
	}
	// Dismiss active pet.
	if err := st.SetActivePet(c1.CharID, 0); err != nil {
		t.Fatalf("SetActivePet dismiss: %v", err)
	}
	pets, _ = st.ListPets(c1.CharID)
	if pets[0].IsActive || pets[1].IsActive || pets[1].Satiety != 95 || pets[1].Exp != 120 {
		t.Fatalf("unexpected pets after dismiss/update: %+v", pets)
	}

	// 5. Part-Time Missions CRUD.
	if err := st.UpsertPTMission(StoredPTMission{CharID: c1.CharID, MissionID: 1, Status: "active", Progress: 3}); err != nil {
		t.Fatalf("UpsertPTMission active: %v", err)
	}
	if err := st.UpsertPTMission(StoredPTMission{CharID: c1.CharID, MissionID: 1, Status: "completed", Progress: 10}); err != nil {
		t.Fatalf("UpsertPTMission completed: %v", err)
	}
	ptList, err := st.ListPTMissions(c1.CharID)
	if err != nil || len(ptList) != 1 || ptList[0].Status != "completed" || ptList[0].Progress != 10 || ptList[0].CompletedAt == "" {
		t.Fatalf("ListPTMissions mismatch: err=%v list=%+v", err, ptList)
	}

	// 6. Mutual Friends & Blocklist.
	if err := st.AddFriendMutual(c1.CharID, c2.CharID); err != nil {
		t.Fatalf("AddFriendMutual: %v", err)
	}
	if err := st.SetBlocked(c1.CharID, c2.CharID, true); err != nil {
		t.Fatalf("SetBlocked true: %v", err)
	}
	// Blocking removes mutual friendship and adds block entry.
	f1, _ := st.ListFriends(c1.CharID)
	f2, _ := st.ListFriends(c2.CharID)
	if len(f1) != 0 || len(f2) != 0 {
		t.Fatalf("expected mutual friendship cleared on block, got f1=%v f2=%v", f1, f2)
	}
	if blocked, err := st.IsBlocked(c1.CharID, c2.CharID); err != nil || !blocked {
		t.Fatalf("expected c1 blocks c2, got blocked=%v err=%v", blocked, err)
	}
	if err := st.SetBlocked(c1.CharID, c2.CharID, false); err != nil {
		t.Fatalf("SetBlocked false: %v", err)
	}
	if blocked, _ := st.IsBlocked(c1.CharID, c2.CharID); blocked {
		t.Fatalf("expected c2 unblocked")
	}
	if err := st.AddFriendMutual(c1.CharID, c3.CharID); err != nil {
		t.Fatalf("AddFriendMutual c1-c3: %v", err)
	}
	if err := st.RemoveFriendMutual(c1.CharID, c3.CharID); err != nil {
		t.Fatalf("RemoveFriendMutual c1-c3: %v", err)
	}
	if f3, _ := st.ListFriends(c3.CharID); len(f3) != 0 {
		t.Fatalf("expected c3 friends empty after mutual remove, got %v", f3)
	}
}

func TestConcurrentCommitTradeAndWarehouseAntiDupe(t *testing.T) {
	gd := loadTestGameData(t)
	st, err := Open(filepath.Join(t.TempDir(), "race_trade.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	cA, _ := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "RaceA", ClassID: 1, Gender: 1}, gd)
	cB, _ := st.CreateCharacter(wk3r, protocol.CharCreateReq{Slot: 0, Name: "RaceB", ClassID: 2, Gender: 2}, gd)
	cA.Zed = 1000
	_ = st.SaveCharacter(cA)

	itemUID, err := st.UpsertItem(cA.CharID, ItemInstance{ItemID: 75, Container: ContainerEquip, Slot: 1, Count: 1})
	if err != nil {
		t.Fatalf("UpsertItem: %v", err)
	}

	// Race 10 goroutines attempting to trade the EXACT same itemUID from A to B simultaneously!
	// Strictly ONE must win (zero duplication!).
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := st.CommitTrade(
				cA.CharID, cB.CharID, -100, +100,
				nil,
				[]ItemInstance{{ItemID: 75, Container: ContainerEquip, Slot: -1, Count: 1}},
				[]int64{itemUID}, nil,
			)
			if err == nil {
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 {
		t.Fatalf("anti-dupe race failed: expected exactly 1 winning CommitTrade, got %d", wins.Load())
	}
	finalA, _ := st.GetCharacter(cA.CharID)
	finalB, _ := st.GetCharacter(cB.CharID)
	if finalA.Zed != 900 || finalB.Zed != 100 {
		t.Fatalf("Zed conservation violated after race: A=%d B=%d", finalA.Zed, finalB.Zed)
	}
}
