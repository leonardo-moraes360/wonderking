package world

import (
	"encoding/json"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func setupMonsterBookTestWorld(t *testing.T) (*World, *Session, *Session, *MapRoom) {
	t.Helper()
	dataDir := filepath.Join("..", "..", "..", "shared", "data")
	gd, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "mb_test.sqlite"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	w := New(gd, st, Options{RespawnOverride: 2 * time.Second})
	w.InitMonsterBook()
	t.Cleanup(func() {
		w.Close()
		_ = st.Close()
	})

	acc1, code1, msg1 := st.Authenticate("wk3r", "wk3r")
	if code1 != protocol.AuthCodeOK || acc1 == nil {
		t.Fatalf("Authenticate 1 failed (%d): %s", code1, msg1)
	}
	ch1, err := st.CreateCharacter(acc1, protocol.CharCreateReq{
		Slot: 0, Name: "BestiarioOne", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter 1: %v", err)
	}

	acc2, code2, msg2 := st.Authenticate("dummy", "dummy")
	if code2 != protocol.AuthCodeOK || acc2 == nil {
		t.Fatalf("Authenticate 2 failed (%d): %s", code2, msg2)
	}
	ch2, err := st.CreateCharacter(acc2, protocol.CharCreateReq{
		Slot: 0, Name: "BestiarioTwo", ClassID: 2, Gender: 2,
	}, gd)
	if err != nil {
		t.Fatalf("CreateCharacter 2: %v", err)
	}

	room := w.Room(301)
	if room == nil {
		t.Fatalf("expected map 301 room to exist")
	}

	s1 := newSession(101, nil)
	s1.SetAccount(acc1)
	s1.SetState(StateInGame)
	s1.SetCharIdentity(ch1.CharID, ch1.Name)
	s1.SetInGameState(501, 301)
	room.Enter(&PlayerEntity{
		InGameID: 501,
		Char:     ch1,
		Session:  s1,
		Facing:   1,
		State:    "idle",
		gameData: gd,
	})

	s2 := newSession(102, nil)
	s2.SetAccount(acc2)
	s2.SetState(StateInGame)
	s2.SetCharIdentity(ch2.CharID, ch2.Name)
	s2.SetInGameState(502, 301)
	room.Enter(&PlayerEntity{
		InGameID: 502,
		Char:     ch2,
		Session:  s2,
		Facing:   1,
		State:    "idle",
		gameData: gd,
	})

	// Drain initial presence frames.
	drainSessionFrames(s1)
	drainSessionFrames(s2)
	return w, s1, s2, room
}

func drainSessionFrames(s *Session) []protocol.Envelope {
	var out []protocol.Envelope
	for {
		select {
		case raw := <-s.sendCh:
			var env protocol.Envelope
			if err := json.Unmarshal(raw, &env); err == nil {
				out = append(out, env)
			}
		default:
			return out
		}
	}
}

func lastMonsterBookFrame(t *testing.T, frames []protocol.Envelope) (protocol.MonsterBookStateResp, bool) {
	t.Helper()
	var (
		resp  protocol.MonsterBookStateResp
		found bool
	)
	for _, f := range frames {
		if f.Type == protocol.TypeMonsterBookState {
			if err := json.Unmarshal(f.Payload, &resp); err != nil {
				t.Fatalf("unmarshal monsterbook.state: %v", err)
			}
			found = true
		}
	}
	return resp, found
}

func TestMonsterBookListEmptyAndMobKillAutoUnlock(t *testing.T) {
	w, s1, _, room := setupMonsterBookTestWorld(t)

	// 1. Initial list is empty and OK.
	w.HandleMonsterBookList(s1, 1, nil)
	resp, ok := lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || resp.Event != "list" {
		t.Fatalf("expected list ok, got ok=%v resp=%+v", ok, resp)
	}
	if len(resp.UnlockedMobs) != 0 || resp.TransformedMobID != 0 {
		t.Fatalf("expected empty unlocked list and transform=0, got %+v", resp)
	}

	// 2. Kill Scarecrow (mob 20) in Map 301 -> auto-unlocks via mobKillHook!
	room.runLocked(func(r *MapRoom) {
		pe, okPe := r.getPlayerBySession(s1)
		if !okPe {
			t.Fatalf("player not found in room 301")
		}
		var scarecrow *NPCInstance
		for _, n := range r.npcs {
			if n.NpcID == 20 {
				scarecrow = n
				break
			}
		}
		if scarecrow == nil {
			t.Fatalf("scarecrow mob 20 not found in room 301")
		}
		r.killMobLocked(scarecrow, pe)
	})

	resp, ok = lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || resp.Event != "unlocked" {
		t.Fatalf("expected unlocked event after first kill, got ok=%v resp=%+v", ok, resp)
	}
	if len(resp.UnlockedMobs) != 1 || resp.UnlockedMobs[0].MobID != 20 || resp.UnlockedMobs[0].Kills != 1 {
		t.Fatalf("expected mob 20 kills=1, got %+v", resp.UnlockedMobs)
	}

	// 3. Second kill increments kills to 2 and emits "updated".
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(s1)
		for _, n := range r.npcs {
			if n.NpcID == 20 {
				n.Alive = true
				n.HP = n.MaxHP
				r.killMobLocked(n, pe)
				break
			}
		}
	})
	resp, ok = lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || resp.Event != "updated" || resp.UnlockedMobs[0].Kills != 2 {
		t.Fatalf("expected updated kills=2, got ok=%v resp=%+v", ok, resp)
	}
}

func TestMonsterBookRegisterClassicCardsAndRejectCashP2W(t *testing.T) {
	w, s1, _, _ := setupMonsterBookTestWorld(t)

	// 1. Register all 3 classic Puma cards (4480, 4481, 4482) -> unlocks Yellow Puma (21) with kills=3.
	for i, cardID := range []int{4480, 4481, 4482} {
		if !w.IsMonsterCardItem(cardID) {
			t.Fatalf("expected card %d to be recognized as monster card", cardID)
		}
		resp, isCard, err := w.RegisterMonsterCard(s1, cardID)
		if err != nil || !isCard || resp == nil || !resp.OK {
			t.Fatalf("RegisterMonsterCard(%d) failed: isCard=%v err=%v resp=%+v", cardID, isCard, err, resp)
		}
		if resp.Event != "card_registered" {
			t.Fatalf("expected card_registered event, got %q", resp.Event)
		}
		if len(resp.UnlockedMobs) != 1 || resp.UnlockedMobs[0].MobID != 21 || resp.UnlockedMobs[0].Kills != i+1 {
			t.Fatalf("unexpected unlocked state after card %d: %+v", cardID, resp.UnlockedMobs)
		}
	}

	// Verify passive collection bonus includes the completed 3-card set!
	bonus := w.MonsterBookPassiveBonus(s1.CharID())
	if bonus.UnlockedCount != 1 || bonus.CompletedSets != 1 || bonus.MaxHP <= 5 {
		t.Fatalf("expected completed set bonus, got %+v", bonus)
	}

	// 2. Register cards from all other 6 classic sets (Pony, Bees, Hafen, Chups, Mad Woman, Chubby).
	otherClassicCards := map[int]int{
		4500: 531, // Pony
		4503: 115, // Bee
		4518: 421, // Hafen
		4797: 24,  // Chups
		4800: 127, // Mad Woman
		4836: 106, // Chubby
	}
	for cardID, wantMobID := range otherClassicCards {
		resp, isCard, err := w.RegisterMonsterCard(s1, cardID)
		if err != nil || !isCard || resp == nil || !resp.OK {
			t.Fatalf("classic card %d failed: isCard=%v err=%v", cardID, isCard, err)
		}
		found := false
		for _, e := range resp.UnlockedMobs {
			if e.MobID == wantMobID {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected card %d to unlock mob %d, got %+v", cardID, wantMobID, resp.UnlockedMobs)
		}
	}

	// 3. Anti-P2W: strictly reject all 6 legacy Cash Boss Cards.
	for _, cashCardID := range []int{4506, 4507, 4508, 4833, 4834, 4835} {
		resp, isCard, err := w.RegisterMonsterCard(s1, cashCardID)
		if !isCard || err == nil || resp != nil {
			t.Fatalf("expected cash card %d to be rejected under anti-P2W, got isCard=%v err=%v resp=%+v", cashCardID, isCard, err, resp)
		}
	}

	// 4. Non-card item (e.g. HP Potion 380) returns isCard=false cleanly.
	if w.IsMonsterCardItem(380) {
		t.Fatalf("HP Potion 380 must not be classified as monster card")
	}
	if resp, isCard, err := w.RegisterMonsterCard(s1, 380); isCard || err != nil || resp != nil {
		t.Fatalf("non-card item 380 should return (nil, false, nil), got (%+v, %v, %v)", resp, isCard, err)
	}
}

func TestMonsterBookTransformCooldownRevertAndBroadcast(t *testing.T) {
	w, s1, s2, room := setupMonsterBookTestWorld(t)

	now := time.Date(2026, 12, 21, 19, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	w.SetMonsterBookClock(func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	})
	w.SetMonsterBookTransformCooldown(5 * time.Second)

	// 1. Transforming into locked mob 21 fails cleanly.
	payload21, _ := json.Marshal(protocol.MonsterBookTransformReq{MobID: 21})
	w.HandleMonsterBookTransform(s1, 10, payload21)
	resp, ok := lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || resp.OK || resp.Error == "" {
		t.Fatalf("expected locked mob transform error, got ok=%v resp=%+v", ok, resp)
	}

	// 2. Unlock Yellow Puma (21) via card, then transform!
	if _, _, err := w.RegisterMonsterCard(s1, 4480); err != nil {
		t.Fatalf("RegisterMonsterCard(4480): %v", err)
	}
	drainSessionFrames(s1)
	drainSessionFrames(s2)

	w.HandleMonsterBookTransform(s1, 11, payload21)
	resp, ok = lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || resp.Event != "transformed" || resp.TransformedMobID != 21 {
		t.Fatalf("expected transformed mob 21, got ok=%v resp=%+v", ok, resp)
	}

	// Second player on map 301 must receive broadcast of transformation.
	bcast, okB := lastMonsterBookFrame(t, drainSessionFrames(s2))
	if !okB || !bcast.OK || bcast.Event != "transformed" || bcast.TransformedMobID != 21 {
		t.Fatalf("expected room broadcast to s2, got ok=%v resp=%+v", okB, bcast)
	}

	// Verify room PlayerEntity has TransformedMobID == 21.
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(s1)
		if pe.TransformedMobID != 21 {
			t.Fatalf("expected pe.TransformedMobID=21, got %d", pe.TransformedMobID)
		}
	})

	// 3. Immediate second transform hits cooldown.
	w.HandleMonsterBookTransform(s1, 12, payload21)
	resp, ok = lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || resp.OK || resp.Error == "" {
		t.Fatalf("expected cooldown error, got ok=%v resp=%+v", ok, resp)
	}

	// 4. Revert (mob_id = 0) works immediately with zero cooldown and broadcasts.
	payload0, _ := json.Marshal(protocol.MonsterBookTransformReq{MobID: 0})
	w.HandleMonsterBookTransform(s1, 13, payload0)
	resp, ok = lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || resp.Event != "reverted" || resp.TransformedMobID != 0 {
		t.Fatalf("expected revert ok, got ok=%v resp=%+v", ok, resp)
	}
	bcast, okB = lastMonsterBookFrame(t, drainSessionFrames(s2))
	if !okB || bcast.Event != "reverted" || bcast.TransformedMobID != 0 {
		t.Fatalf("expected revert broadcast to s2, got ok=%v resp=%+v", okB, bcast)
	}

	// 5. Advance clock past cooldown -> transforming works again; advance past 30m -> auto-expires on list.
	nowMu.Lock()
	now = now.Add(6 * time.Second)
	nowMu.Unlock()

	w.HandleMonsterBookTransform(s1, 14, payload21)
	resp, ok = lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || resp.TransformedMobID != 21 {
		t.Fatalf("expected transform after cooldown, got ok=%v resp=%+v", ok, resp)
	}

	nowMu.Lock()
	now = now.Add(31 * time.Minute)
	nowMu.Unlock()

	w.HandleMonsterBookList(s1, 15, nil)
	resp, ok = lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || resp.TransformedMobID != 0 {
		t.Fatalf("expected expired transform to reset to 0 on list, got ok=%v resp=%+v", ok, resp)
	}
}

func TestMonsterBookConcurrentRaceSafety(t *testing.T) {
	w, s1, _, _ := setupMonsterBookTestWorld(t)
	w.SetMonsterBookTransformCooldown(0)

	if _, _, err := w.RegisterMonsterCard(s1, 4480); err != nil {
		t.Fatalf("seed card 4480: %v", err)
	}
	payload21, _ := json.Marshal(protocol.MonsterBookTransformReq{MobID: 21})
	payload0, _ := json.Marshal(protocol.MonsterBookTransformReq{MobID: 0})

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				switch (id + i) % 4 {
				case 0:
					w.HandleMonsterBookList(s1, i, nil)
				case 1:
					w.HandleMonsterBookTransform(s1, i, payload21)
				case 2:
					w.HandleMonsterBookTransform(s1, i, payload0)
				case 3:
					_, _, _ = w.RegisterMonsterCard(s1, 4481)
					_ = w.MonsterBookPassiveBonus(s1.CharID())
				}
			}
		}(g)
	}
	wg.Wait()
	drainSessionFrames(s1)

	// Final list must remain consistent and non-corrupted.
	w.HandleMonsterBookList(s1, 99, nil)
	resp, ok := lastMonsterBookFrame(t, drainSessionFrames(s1))
	if !ok || !resp.OK || len(resp.UnlockedMobs) == 0 {
		t.Fatalf("expected valid monsterbook state after concurrent stress, got ok=%v resp=%+v", ok, resp)
	}
}
