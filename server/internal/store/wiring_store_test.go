package store

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
)

func TestWiringMonsterBookCardsCRUDAndConcurrency(t *testing.T) {
	st, ch1, _ := setupWave3Store(t)

	// Empty list returns non-nil empty slice.
	cards0, err := st.MonsterBookListCards(ch1.CharID)
	if err != nil || cards0 == nil || len(cards0) != 0 {
		t.Fatalf("expected empty card list initially, got %+v err=%v", cards0, err)
	}

	// Input validation.
	if _, err := st.MonsterBookRegisterCard(0, 21, 4480); !errors.Is(err, ErrCharNotFound) {
		t.Fatalf("expected ErrCharNotFound for charID=0, got %v", err)
	}
	if _, err := st.MonsterBookRegisterCard(999999, 21, 4480); !errors.Is(err, ErrCharNotFound) {
		t.Fatalf("expected ErrCharNotFound for missing char, got %v", err)
	}
	if _, err := st.MonsterBookRegisterCard(ch1.CharID, 0, 4480); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount for mobID=0, got %v", err)
	}
	if _, err := st.MonsterBookRegisterCard(ch1.CharID, 21, 0); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount for cardItemID=0, got %v", err)
	}

	// Register Puma Card A/B/C (4480, 4481, 4482) idempotently.
	added, err := st.MonsterBookRegisterCard(ch1.CharID, 21, 4480)
	if err != nil || !added {
		t.Fatalf("first register 4480: added=%v err=%v", added, err)
	}
	addedDup, err := st.MonsterBookRegisterCard(ch1.CharID, 21, 4480)
	if err != nil || addedDup {
		t.Fatalf("duplicate register 4480 must return newlyAdded=false: added=%v err=%v", addedDup, err)
	}

	// Concurrent registration of 4481 -> exactly one caller observes newlyAdded=true.
	var (
		wg         sync.WaitGroup
		newlyCount atomic.Int32
	)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, rerr := st.MonsterBookRegisterCard(ch1.CharID, 21, 4481)
			if rerr != nil {
				t.Errorf("concurrent MonsterBookRegisterCard failed: %v", rerr)
				return
			}
			if ok {
				newlyCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if newlyCount.Load() != 1 {
		t.Fatalf("expected exactly 1 newlyAdded=true under concurrency, got %d", newlyCount.Load())
	}

	// Register card for another mob to verify deterministic ordering (mob_id ASC, card_item_id ASC).
	if added2, err := st.MonsterBookRegisterCard(ch1.CharID, 191, 4500); err != nil || !added2 {
		t.Fatalf("register mob 191 card 4500 failed: added=%v err=%v", added2, err)
	}
	if added3, err := st.MonsterBookRegisterCard(ch1.CharID, 21, 4482); err != nil || !added3 {
		t.Fatalf("register mob 21 card 4482 failed: added=%v err=%v", added3, err)
	}

	cards, err := st.MonsterBookListCards(ch1.CharID)
	if err != nil {
		t.Fatalf("MonsterBookListCards failed: %v", err)
	}
	if len(cards) != 4 {
		t.Fatalf("expected 4 registered cards, got %d (%+v)", len(cards), cards)
	}
	wantOrder := [][2]int{{21, 4480}, {21, 4481}, {21, 4482}, {191, 4500}}
	for i, w := range wantOrder {
		if cards[i].MobID != w[0] || cards[i].CardItemID != w[1] || cards[i].RegisteredAt.IsZero() {
			t.Fatalf("card[%d] mismatch: got %+v want mob=%d card=%d", i, cards[i], w[0], w[1])
		}
	}
}

func TestWiringQuickslotsCRUDClearAndConcurrency(t *testing.T) {
	st, ch1, _ := setupWave3Store(t)

	// Empty list returns non-nil empty slice.
	qs0, err := st.ListQuickslots(ch1.CharID)
	if err != nil || qs0 == nil || len(qs0) != 0 {
		t.Fatalf("expected empty quickslots initially, got %+v err=%v", qs0, err)
	}

	// Validation errors.
	if err := st.SetQuickslot(0, 0, "item", 1284); !errors.Is(err, ErrCharNotFound) {
		t.Fatalf("expected ErrCharNotFound for charID=0, got %v", err)
	}
	if err := st.SetQuickslot(999999, 0, "item", 1284); !errors.Is(err, ErrCharNotFound) {
		t.Fatalf("expected ErrCharNotFound for missing char, got %v", err)
	}
	if err := st.SetQuickslot(ch1.CharID, -1, "item", 1284); !errors.Is(err, ErrInvalidQuickslot) {
		t.Fatalf("expected ErrInvalidQuickslot for slot=-1, got %v", err)
	}
	if err := st.SetQuickslot(ch1.CharID, 4, "item", 1284); !errors.Is(err, ErrInvalidQuickslot) {
		t.Fatalf("expected ErrInvalidQuickslot for slot=4, got %v", err)
	}
	if err := st.SetQuickslot(ch1.CharID, 0, "cash", 1284); !errors.Is(err, ErrInvalidQuickslotKind) {
		t.Fatalf("expected ErrInvalidQuickslotKind for kind='cash', got %v", err)
	}

	// Set item & skill slots (A=0, S=1, D=2, F=3).
	if err := st.SetQuickslot(ch1.CharID, 2, "skill", 585); err != nil {
		t.Fatalf("set slot 2 skill: %v", err)
	}
	if err := st.SetQuickslot(ch1.CharID, 0, "item", 1284); err != nil {
		t.Fatalf("set slot 0 item: %v", err)
	}
	// Upsert overwrite slot 0.
	if err := st.SetQuickslot(ch1.CharID, 0, "ITEM", 1285); err != nil {
		t.Fatalf("overwrite slot 0 item: %v", err)
	}
	if err := st.SetQuickslot(ch1.CharID, 3, "skill", 41); err != nil {
		t.Fatalf("set slot 3 skill: %v", err)
	}

	qs, err := st.ListQuickslots(ch1.CharID)
	if err != nil {
		t.Fatalf("ListQuickslots failed: %v", err)
	}
	if len(qs) != 3 || qs[0].Slot != 0 || qs[0].Kind != "item" || qs[0].TargetID != 1285 ||
		qs[1].Slot != 2 || qs[1].Kind != "skill" || qs[1].TargetID != 585 ||
		qs[2].Slot != 3 || qs[2].Kind != "skill" || qs[2].TargetID != 41 {
		t.Fatalf("unexpected quickslots state: %+v", qs)
	}

	// Clear slot 0 via kind == "" and slot 2 via targetID <= 0.
	if err := st.SetQuickslot(ch1.CharID, 0, "", 1285); err != nil {
		t.Fatalf("clear slot 0 via empty kind: %v", err)
	}
	if err := st.SetQuickslot(ch1.CharID, 2, "skill", 0); err != nil {
		t.Fatalf("clear slot 2 via targetID<=0: %v", err)
	}
	// Clearing already-empty slot 1 is idempotent.
	if err := st.SetQuickslot(ch1.CharID, 1, "", 0); err != nil {
		t.Fatalf("idempotent clear slot 1: %v", err)
	}

	qsAfter, err := st.ListQuickslots(ch1.CharID)
	if err != nil {
		t.Fatalf("ListQuickslots after clear: %v", err)
	}
	if len(qsAfter) != 1 || qsAfter[0].Slot != 3 || qsAfter[0].TargetID != 41 {
		t.Fatalf("expected only slot 3 remaining, got %+v", qsAfter)
	}

	// Concurrent writes + reads via readDB under -race.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		slot := i % QuickslotMaxSlots
		wg.Add(2)
		go func(s, tid int) {
			defer wg.Done()
			if err := st.SetQuickslot(ch1.CharID, s, "item", tid); err != nil {
				t.Errorf("concurrent SetQuickslot: %v", err)
			}
		}(slot, 1000+i)
		go func() {
			defer wg.Done()
			if _, err := st.ListQuickslots(ch1.CharID); err != nil {
				t.Errorf("concurrent ListQuickslots: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestWiringPersistenceReopenCascadeAndSQLConstraints(t *testing.T) {
	gd, err := data.Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("load data: %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "wiring_reopen.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}

	acc, code, _ := st.Authenticate("dummy", "dummy")
	if acc == nil || code != protocol.AuthCodeOK {
		t.Fatalf("authenticate dummy account failed: code=%d", code)
	}
	ch, err := st.CreateCharacter(acc, protocol.CharCreateReq{
		Slot: 0, Name: "WireHero", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		t.Fatalf("create char: %v", err)
	}

	if added, err := st.MonsterBookRegisterCard(ch.CharID, 21, 4480); err != nil || !added {
		t.Fatalf("register card before reopen: added=%v err=%v", added, err)
	}
	if err := st.SetQuickslot(ch.CharID, 0, "item", 1284); err != nil {
		t.Fatalf("set quickslot before reopen: %v", err)
	}

	// Verify SQL CHECK constraints directly at SQLite layer.
	if _, err := st.db.Exec(`INSERT INTO character_quickslots (char_id, slot, kind, target_id) VALUES (?, 4, 'item', 100)`, ch.CharID); err == nil {
		t.Fatalf("expected SQL CHECK to reject quickslot slot=4")
	}
	if _, err := st.db.Exec(`INSERT INTO character_quickslots (char_id, slot, kind, target_id) VALUES (?, 1, 'macro', 100)`, ch.CharID); err == nil {
		t.Fatalf("expected SQL CHECK to reject quickslot kind='macro'")
	}
	if _, err := st.db.Exec(`INSERT INTO character_quickslots (char_id, slot, kind, target_id) VALUES (?, 1, 'item', 0)`, ch.CharID); err == nil {
		t.Fatalf("expected SQL CHECK to reject quickslot target_id=0")
	}
	if _, err := st.db.Exec(`INSERT INTO character_monsterbook_cards (char_id, mob_id, card_item_id) VALUES (?, 0, 4480)`, ch.CharID); err == nil {
		t.Fatalf("expected SQL CHECK to reject monsterbook card mob_id=0")
	}
	if _, err := st.db.Exec(`INSERT INTO character_monsterbook_cards (char_id, mob_id, card_item_id) VALUES (?, 21, 0)`, ch.CharID); err == nil {
		t.Fatalf("expected SQL CHECK to reject monsterbook card card_item_id=0")
	}

	// Close and reopen WAL DB to verify ACID durability.
	if err := st.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen sqlite db: %v", err)
	}
	defer st2.Close()

	cards, err := st2.MonsterBookListCards(ch.CharID)
	if err != nil || len(cards) != 1 || cards[0].CardItemID != 4480 || cards[0].MobID != 21 {
		t.Fatalf("cards did not survive reopen: %+v err=%v", cards, err)
	}
	qs, err := st2.ListQuickslots(ch.CharID)
	if err != nil || len(qs) != 1 || qs[0].Slot != 0 || qs[0].Kind != "item" || qs[0].TargetID != 1284 {
		t.Fatalf("quickslots did not survive reopen: %+v err=%v", qs, err)
	}

	// Deleting character must ON DELETE CASCADE both tables.
	if err := st2.DeleteCharacter(acc.ID, 0, "WireHero"); err != nil {
		t.Fatalf("DeleteCharacter failed: %v", err)
	}
	var cardRows, qsRows int
	if err := st2.readDB.QueryRow(`SELECT COUNT(*) FROM character_monsterbook_cards WHERE char_id = ?`, ch.CharID).Scan(&cardRows); err != nil {
		t.Fatalf("count monsterbook cards after cascade: %v", err)
	}
	if err := st2.readDB.QueryRow(`SELECT COUNT(*) FROM character_quickslots WHERE char_id = ?`, ch.CharID).Scan(&qsRows); err != nil {
		t.Fatalf("count quickslots after cascade: %v", err)
	}
	if cardRows != 0 || qsRows != 0 {
		t.Fatalf("expected ON DELETE CASCADE to clear rows, got cardRows=%d qsRows=%d", cardRows, qsRows)
	}
}
