package store

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
)

func loadTestGameData(t *testing.T) *data.GameData {
	t.Helper()
	gd, err := data.Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("data.Load failed: %v", err)
	}
	return gd
}

func TestStoreSeedAuthAndPersistence(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "db.json")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	// Seeded accounts (case-insensitive login).
	wk3r, code, _ := st.Authenticate("wk3r", "wk3r")
	if code != protocol.AuthCodeOK || wk3r == nil || !wk3r.IsGM {
		t.Fatalf("expected wk3r GM login ok, got code=%d acc=%+v", code, wk3r)
	}
	if accUpper, cUpper, _ := st.Authenticate("WK3R", "wk3r"); cUpper != protocol.AuthCodeOK || accUpper == nil {
		t.Fatalf("expected case-insensitive WK3R login ok, got code=%d", cUpper)
	}
	dummy, code, _ := st.Authenticate("dummy", "dummy")
	if code != protocol.AuthCodeOK || dummy == nil || dummy.IsGM {
		t.Fatalf("expected dummy non-GM login ok, got code=%d acc=%+v", code, dummy)
	}
	if _, code, _ := st.Authenticate("dummy", "wrong"); code != protocol.AuthCodeWrongPassword {
		t.Fatalf("expected code 2 wrong_password, got %d", code)
	}
	if _, code, _ := st.Authenticate("ghost", "ghost"); code != protocol.AuthCodeAccountNotExist {
		t.Fatalf("expected code 1 account_not_exist, got %d", code)
	}

	// Create characters, check duplicate rejection.
	ch1, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "HeroiUm", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter class 1 failed: %v", err)
	}
	if ch1.MapID != 300 || ch1.ClassName != "Espadachim" || ch1.Stats.Str != 13 || ch1.JobTier != 1 {
		t.Fatalf("unexpected char 1: %+v", ch1)
	}

	// Case-insensitive duplicate name must be rejected!
	if _, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{
		Slot: 0, Name: "heroium", ClassID: 2, Gender: 2,
	}, gd); err != ErrNameTaken {
		t.Fatalf("expected ErrNameTaken for duplicate name, got %v", err)
	}

	// Invalid names rejected via both CheckName and CheckNameAvailable.
	if avail, code, _ := st.CheckName("A"); avail || code != protocol.NameCodeInvalid {
		t.Fatalf("expected short name invalid, got avail=%v code=%d", avail, code)
	}
	if avail, code, _ := st.CheckNameAvailable("Bad : Name"); avail || code != protocol.NameCodeInvalid {
		t.Fatalf("expected colon name invalid, got avail=%v code=%d", avail, code)
	}
	if avail, code, _ := st.CheckNameAvailable("HEROIUM"); avail || code != protocol.NameCodeTaken {
		t.Fatalf("expected HEROIUM taken, got avail=%v code=%d", avail, code)
	}

	// Save mutated position and reopen store from disk.
	ch1.MapID = 301
	ch1.X = 1027
	ch1.Y = 491
	ch1.TutorialStep = 7
	ch1.Quests[4] = &StoredQuest{QuestID: 4, Status: "completed", Progress: 1}
	if err := st.SaveCharacter(ch1); err != nil {
		t.Fatalf("SaveCharacter failed: %v", err)
	}

	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer st2.Close()

	reloaded, ok := st2.GetCharacterByName(dummy.ID, "HeroiUm")
	if !ok {
		t.Fatalf("expected persisted character on reopen")
	}
	if reloaded.MapID != 301 || reloaded.X != 1027 || reloaded.Y != 491 || reloaded.TutorialStep != 7 {
		t.Fatalf("persisted fields mismatch: %+v", reloaded)
	}
	if reloaded.Quests[4] == nil || reloaded.Quests[4].Status != "completed" {
		t.Fatalf("persisted quest mismatch: %+v", reloaded.Quests)
	}
}

func TestSQLiteWALPragmasAndCloseReopenPersistence(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "wonderworld.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	// Verify SQLite PRAGMAs.
	var journalMode string
	if err := st.db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if strings.ToLower(journalMode) != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q", journalMode)
	}

	var fk int
	if err := st.db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fk)
	}

	var busyTimeout int
	if err := st.db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("query busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("expected busy_timeout=5000, got %d", busyTimeout)
	}

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	ch1, err := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "Cavaleiro", ClassID: 1, Gender: 1}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter ch1: %v", err)
	}
	ch2, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{Slot: 0, Name: "Feiticeira", ClassID: 2, Gender: 2}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter ch2: %v", err)
	}

	// Mutate extended progression fields, normalized items (incl. CosmeticWardrobe container=1), quests, skills.
	ch1.Level = 35
	ch1.Exp = 12345
	ch1.MaxExp = 50000
	ch1.Zed = 98765
	ch1.BonusStats = 15
	ch1.SkillPoints = 8
	ch1.JobTier = 2
	ch1.Job2ID = 5 // Warrior
	ch1.Job3ID = 0
	ch1.Items = append(ch1.Items,
		ItemInstance{
			ItemID:       9001,
			Container:    ContainerCosmeticWardrobe, // 1 = CosmeticWardrobe (0-stats)
			Slot:         0,
			Count:        1,
			EnchantLevel: 0,
			RareType:     0,
		},
		ItemInstance{
			ItemID:       4414,
			Container:    ContainerEquip,
			Slot:         0,
			Count:        1,
			EnchantLevel: 7,
			RareType:     2,
			Options:      []ItemOption{{Type: 1, Value: 42}, {Type: 7, Value: 15}},
		},
	)
	ch1.Quests[4] = &StoredQuest{QuestID: 4, Status: "completed", Progress: 1}
	ch1.Quests[2] = &StoredQuest{QuestID: 2, Status: "active", Progress: 2}
	ch1.Skills[101] = 5
	ch1.Skills[205] = 3

	if err := st.SaveCharacterProgress(ch1); err != nil {
		t.Fatalf("SaveCharacterProgress failed: %v", err)
	}
	if err := st.AddFriend(ch1.CharID, ch2.CharID); err != nil {
		t.Fatalf("AddFriend failed: %v", err)
	}

	// Close completely and reopen.
	if err := st.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen after Close failed: %v", err)
	}
	defer st2.Close()

	got, ok := st2.GetCharacter(ch1.CharID)
	if !ok {
		t.Fatalf("GetCharacter(%d) not found after reopen", ch1.CharID)
	}
	if got.Level != 35 || got.Zed != 98765 || got.BonusStats != 15 || got.SkillPoints != 8 || got.JobTier != 2 || got.Job2ID != 5 {
		t.Fatalf("extended fields mismatch after reopen: %+v", got)
	}
	if got.Skills[101] != 5 || got.Skills[205] != 3 {
		t.Fatalf("skills mismatch after reopen: %+v", got.Skills)
	}
	if got.Quests[4] == nil || got.Quests[4].Status != "completed" || got.Quests[2] == nil || got.Quests[2].Progress != 2 {
		t.Fatalf("quests mismatch after reopen: %+v", got.Quests)
	}

	var foundCosmetic, foundRare bool
	for _, it := range got.Items {
		if it.ItemID == 9001 && it.Container == ContainerCosmeticWardrobe {
			foundCosmetic = true
		}
		if it.ItemID == 4414 && it.Container == ContainerEquip && it.EnchantLevel == 7 && it.RareType == 2 && len(it.Options) == 2 && it.Options[0].Value == 42 {
			foundRare = true
		}
	}
	if !foundCosmetic || !foundRare {
		t.Fatalf("expected cosmetic & rare items persisted, got: %+v", got.Items)
	}

	// Verify Inventory view stays synchronized with ContainerEquip/Etc (4414 in Inventory, cosmetic 9001 NOT in combat Equipped).
	foundInv4414 := false
	for _, stack := range got.Inventory {
		if stack.ItemID == 4414 && stack.Amount == 1 {
			foundInv4414 = true
		}
	}
	if !foundInv4414 {
		t.Fatalf("expected item 4414 reflected in legacy Inventory view: %+v", got.Inventory)
	}
	for _, eqID := range got.Equipped {
		if eqID == 9001 {
			t.Fatalf("cosmetic wardrobe item 9001 must not leak into combat Equipped view: %+v", got.Equipped)
		}
	}

	// Verify bidirectional friendship survived Close+Open.
	f1, err := st2.ListFriends(ch1.CharID)
	if err != nil || len(f1) != 1 || f1[0] != ch2.CharID {
		t.Fatalf("expected ch1 friends=[%d], got %v (err=%v)", ch2.CharID, f1, err)
	}
	f2, err := st2.ListFriends(ch2.CharID)
	if err != nil || len(f2) != 1 || f2[0] != ch1.CharID {
		t.Fatalf("expected ch2 friends=[%d], got %v (err=%v)", ch1.CharID, f2, err)
	}
}

func TestSQLConstraintsAntiP2WAndUniqueCaseInsensitive(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "constraints.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	ch, err := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "Guardiao", ClassID: 1, Gender: 1}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter failed: %v", err)
	}

	// 1. UNIQUE case-insensitive on accounts.username.
	if _, err := st.db.Exec(
		`INSERT INTO accounts (username, password_hash, salt, is_gm) VALUES (?, ?, ?, 0)`,
		"DUMMY", strings.Repeat("a", 32), strings.Repeat("b", 32),
	); err == nil {
		t.Fatalf("expected UNIQUE COLLATE NOCASE error on duplicate account username DUMMY")
	}

	// 2. CHECK non-empty password_hash on accounts.
	if _, err := st.db.Exec(
		`INSERT INTO accounts (username, password_hash, salt, is_gm) VALUES (?, '', ?, 0)`,
		"emptyhashuser", strings.Repeat("b", 32),
	); err == nil {
		t.Fatalf("expected CHECK constraint error for empty password_hash")
	}

	// 3. UNIQUE case-insensitive on characters.name (SQL level).
	if _, err := st.db.Exec(`
		INSERT INTO characters (account_id, slot, name, class_id, gender, hp, max_hp, mp, max_mp)
		VALUES (?, 1, 'gUaRdIaO', 1, 1, 100, 100, 50, 50)`, dummy.ID); err == nil {
		t.Fatalf("expected UNIQUE COLLATE NOCASE error on duplicate character name")
	}

	// 4. CHECK anti-Cash container = 4 (prohibited).
	if _, err := st.UpsertItem(ch.CharID, ItemInstance{
		ItemID: 9999, Container: 4, Slot: 0, Count: 1,
	}); err == nil {
		t.Fatalf("expected CHECK constraint error banning Cash container=4")
	}

	// 5. CHECK count > 0 on character_items.
	if _, err := st.UpsertItem(ch.CharID, ItemInstance{
		ItemID: 380, Container: ContainerEtc, Slot: 19, Count: 0,
	}); err == nil {
		t.Fatalf("expected CHECK constraint error for item count=0")
	}

	// 6. CHECK enchant_level BETWEEN 0 AND 10.
	if _, err := st.UpsertItem(ch.CharID, ItemInstance{
		ItemID: 218, Container: ContainerEquip, Slot: 5, Count: 1, EnchantLevel: 11,
	}); err == nil {
		t.Fatalf("expected CHECK constraint error for enchant_level=11")
	}

	// 7. CHECK zed >= 0 on characters.
	negZed := ch.Clone()
	negZed.Zed = -1
	if err := st.SaveCharacter(negZed); err == nil {
		t.Fatalf("expected CHECK constraint error for zed=-1")
	}

	// 8. CHECK anti-P2W job_tier <= 3 (fourthjob banned).
	badJob := ch.Clone()
	badJob.JobTier = 4
	if err := st.SaveCharacter(badJob); err == nil {
		t.Fatalf("expected CHECK constraint error banning job_tier=4 (fourthjob)")
	}

	// 9. CHECK self-friend banned.
	if err := st.AddFriend(ch.CharID, ch.CharID); err == nil {
		t.Fatalf("expected CHECK constraint error banning self-friendship")
	}
}

func TestACIDTransactionRollback(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "acid_rollback.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	ch, err := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "AcidHero", ClassID: 3, Gender: 1}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter failed: %v", err)
	}

	origLevel := ch.Level
	origZed := ch.Zed
	origX := ch.X

	// Mutate valid character fields AND inject an invalid container=4 item in the SAME SaveCharacter tx.
	bad := ch.Clone()
	bad.Level = 50
	bad.Zed = 50000
	bad.X = 999
	bad.BonusStats = 100
	bad.Items = append(bad.Items, ItemInstance{
		ItemID:    7777,
		Container: 4, // violates CHECK(container IN (0, 1, 2, 3))
		Slot:      0,
		Count:     1,
	})

	if err := st.SaveCharacter(bad); err == nil {
		t.Fatalf("expected SaveCharacter to fail on forbidden Cash container=4")
	}

	// Verify the ENTIRE transaction rolled back: level, zed, X, bonus_stats must be untouched.
	after, ok := st.GetCharacter(ch.CharID)
	if !ok {
		t.Fatalf("GetCharacter failed after rollback")
	}
	if after.Level != origLevel || after.Zed != origZed || after.X != origX || after.BonusStats != 0 {
		t.Fatalf("ACID rollback failed! got level=%d zed=%d x=%v bonus=%d; want level=%d zed=%d x=%v bonus=0",
			after.Level, after.Zed, after.X, after.BonusStats, origLevel, origZed, origX)
	}
}

func TestDeleteCharacterCascadesChildTables(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "cascade.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	c1, err := st.CreateCharacter(dummy, protocol.CharCreateReq{Slot: 0, Name: "Deletavel", ClassID: 4, Gender: 2}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter c1: %v", err)
	}
	c2, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{Slot: 0, Name: "Sobrevive", ClassID: 1, Gender: 1}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter c2: %v", err)
	}

	c1.Quests[1] = &StoredQuest{QuestID: 1, Status: "completed", Progress: 1}
	c1.Skills[10] = 2
	if err := st.SaveCharacter(c1); err != nil {
		t.Fatalf("SaveCharacter c1: %v", err)
	}
	if err := st.AddFriend(c1.CharID, c2.CharID); err != nil {
		t.Fatalf("AddFriend: %v", err)
	}

	if err := st.DeleteCharacter(dummy.ID, 0, "deletavel"); err != nil {
		t.Fatalf("DeleteCharacter failed: %v", err)
	}

	tables := []struct {
		query string
		name  string
	}{
		{`SELECT COUNT(*) FROM character_items WHERE char_id = ?`, "character_items"},
		{`SELECT COUNT(*) FROM character_quests WHERE char_id = ?`, "character_quests"},
		{`SELECT COUNT(*) FROM character_skills WHERE char_id = ?`, "character_skills"},
		{`SELECT COUNT(*) FROM character_friends WHERE char_id = ? OR friend_char_id = ?`, "character_friends"},
	}
	for _, tc := range tables {
		var count int
		var err error
		if tc.name == "character_friends" {
			err = st.db.QueryRow(tc.query, c1.CharID, c1.CharID).Scan(&count)
		} else {
			err = st.db.QueryRow(tc.query, c1.CharID).Scan(&count)
		}
		if err != nil {
			t.Fatalf("count %s: %v", tc.name, err)
		}
		if count != 0 {
			t.Fatalf("expected 0 orphan rows in %s after ON DELETE CASCADE, got %d", tc.name, count)
		}
	}
}

func TestLegacyJSONMigration(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "legacy_db.json")
	sqlitePath := filepath.Join(dir, "legacy_db.db")

	salt := "d0c459515d3c26578af116ffc01a9caa"
	hash := auth.HashPassword("segredo", salt)
	legacyPayload := `{
  "next_account_id": 3,
  "next_char_id": 2,
  "accounts": {
    "legado": {
      "id": 2,
      "username": "legado",
      "password_hash": "` + hash + `",
      "salt": "` + salt + `",
      "is_gm": false
    }
  },
  "characters": {
    "1": {
      "char_id": 1,
      "account_id": 2,
      "slot": 0,
      "name": "Leonardo",
      "class_id": 3,
      "class_name": "Ladino",
      "gender": 1,
      "level": 2,
      "exp": 55,
      "max_exp": 200,
      "hp": 104,
      "max_hp": 104,
      "mp": 49,
      "max_mp": 49,
      "zed": 500,
      "map_id": 301,
      "x": 376,
      "y": 491,
      "stats": {"str":7,"dex":11,"int":5,"vit":15,"luck":9,"wis":6},
      "equipped": [51, 59, 218, 13, 38],
      "appearance": {"hair_id":13,"face_id":38,"shirt_id":51,"bottom_id":59},
      "inventory": [{"item_id":51,"amount":1},{"item_id":380,"amount":10}],
      "tutorial_step": 8,
      "quests": {"1":{"quest_id":1,"status":"completed","progress":1}}
    }
  }
}`
	if err := os.WriteFile(jsonPath, []byte(legacyPayload), 0o600); err != nil {
		t.Fatalf("write legacy json: %v", err)
	}

	st, err := Open(jsonPath)
	if err != nil {
		t.Fatalf("Open(legacy json) failed: %v", err)
	}

	acc, code, _ := st.Authenticate("legado", "segredo")
	if code != protocol.AuthCodeOK || acc == nil || acc.ID != 2 {
		t.Fatalf("expected migrated legado account auth OK, got code=%d acc=%+v", code, acc)
	}
	// Seed accounts must also exist alongside migrated accounts.
	if _, c, _ := st.Authenticate("wk3r", "wk3r"); c != protocol.AuthCodeOK {
		t.Fatalf("expected wk3r seeded alongside migration, got code=%d", c)
	}

	ch, ok := st.GetCharacterByName(acc.ID, "leonardo")
	if !ok {
		t.Fatalf("expected migrated character Leonardo")
	}
	if ch.Level != 2 || ch.Zed != 500 || ch.MapID != 301 || len(ch.Equipped) != 5 || len(ch.Inventory) != 2 || ch.Quests[1] == nil {
		t.Fatalf("migrated character mismatch: %+v", ch)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Reopen directly from the generated .db file.
	st2, err := Open(sqlitePath)
	if err != nil {
		t.Fatalf("Open(.db) after migration failed: %v", err)
	}
	defer st2.Close()

	if ch2, ok := st2.GetCharacter(1); !ok || ch2.Name != "Leonardo" || ch2.Zed != 500 {
		t.Fatalf("reopened .db character mismatch: ok=%v ch=%+v", ok, ch2)
	}
}

func TestConcurrencyUnderRace(t *testing.T) {
	gd := loadTestGameData(t)
	dbPath := filepath.Join(t.TempDir(), "concurrent_wal.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	// 1. Race 12 goroutines trying to create the exact same character name (mixed case).
	const racers = 12
	var createdCount atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			acc := dummy
			name := "CorridaUnica"
			if idx%2 == 1 {
				acc = wk3r
				name = "corridaunica"
			}
			if _, err := st.CreateCharacter(acc, protocol.CharCreateReq{
				Slot: 0, Name: name, ClassID: 1, Gender: 1,
			}, gd); err == nil {
				createdCount.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if createdCount.Load() != 1 {
		t.Fatalf("expected exactly 1 winner in concurrent duplicate CreateCharacter race, got %d", createdCount.Load())
	}

	// 2. Concurrent readers & writers under WAL mode.
	baseChar, err := st.CreateCharacter(wk3r, protocol.CharCreateReq{
		Slot: 1, Name: "Concorrente", ClassID: 2, Gender: 2,
	}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter Concorrente: %v", err)
	}

	var errCount atomic.Int32
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for iter := 0; iter < 5; iter++ {
				if worker%2 == 0 {
					cp := baseChar.Clone()
					cp.Exp = worker*10 + iter
					cp.Zed = worker*100 + iter
					cp.X = float64(100 + worker*10 + iter)
					cp.Quests[4] = &StoredQuest{QuestID: 4, Status: "active", Progress: iter}
					if err := st.SaveCharacterProgress(cp); err != nil {
						errCount.Add(1)
						t.Errorf("SaveCharacterProgress error: %v", err)
					}
				} else {
					if _, ok := st.GetCharacter(baseChar.CharID); !ok {
						errCount.Add(1)
						t.Errorf("GetCharacter failed concurrently")
					}
					_ = st.ListCharacters(wk3r.ID)
					_, _, _ = st.CheckNameAvailable("Concorrente")
				}
			}
		}(i)
	}
	wg.Wait()

	if errCount.Load() != 0 {
		t.Fatalf("unexpected concurrent errors: %d", errCount.Load())
	}
}

func TestInMemoryStoreAndPathWithSpaces(t *testing.T) {
	gd := loadTestGameData(t)

	// In-memory store.
	mem, err := Open("")
	if err != nil {
		t.Fatalf("Open in-memory failed: %v", err)
	}
	defer mem.Close()

	acc, code, _ := mem.Authenticate("dummy", "dummy")
	if code != protocol.AuthCodeOK || acc == nil {
		t.Fatalf("in-memory auth failed: code=%d", code)
	}
	if _, err := mem.CreateCharacter(acc, protocol.CharCreateReq{Slot: 0, Name: "MemoriaUm", ClassID: 1, Gender: 1}, gd); err != nil {
		t.Fatalf("in-memory CreateCharacter failed: %v", err)
	}

	// File path containing spaces.
	spacePath := filepath.Join(t.TempDir(), "pasta com espaco", "wonder world.db")
	sp, err := Open(spacePath)
	if err != nil {
		t.Fatalf("Open path with spaces failed: %v", err)
	}
	defer sp.Close()

	if _, code, _ := sp.Authenticate("wk3r", "wk3r"); code != protocol.AuthCodeOK {
		t.Fatalf("path-with-spaces auth failed: code=%d", code)
	}
}
