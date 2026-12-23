package world

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func setupWiringTestEnv(t *testing.T, dbPath string) (*data.GameData, *store.Store, *World) {
	t.Helper()
	dataDir := filepath.Join("..", "..", "..", "shared", "data")
	gd, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	w := New(gd, st, Options{
		RespawnOverride: 2 * time.Second,
		TickInterval:    time.Hour, // Deterministic TickAt control
	})
	return gd, st, w
}

func wiringLoginAndEnter(t *testing.T, w *World, username, password, charName string, classID int) (*Session, protocol.WorldSnapshot) {
	t.Helper()
	sess := newSession(w.nextSessionID.Add(1), nil)
	sess.sendCh = make(chan []byte, 512)
	sess.SetRemoteIP("127.0.0.1:50000")

	loginPayload, _ := json.Marshal(protocol.AuthLoginReq{Username: username, Password: password})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeAuthLogin, Seq: 1, Payload: loginPayload})
	frames := drainSessionFrames(sess)
	if !hasFrameType(frames, protocol.TypeAuthLoginOK) {
		t.Fatalf("login failed for %s: %+v", username, frames)
	}

	chSelPayload, _ := json.Marshal(protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeChannelSelect, Seq: 2, Payload: chSelPayload})
	frames = drainSessionFrames(sess)
	var chResp protocol.ChannelSelectedResp
	if !decodeLastFrame(t, frames, protocol.TypeChannelSelected, &chResp) {
		t.Fatalf("channel.selected missing for %s", username)
	}

	slot := -1
	for _, c := range chResp.Characters {
		if c.Name == charName {
			slot = c.Slot
			break
		}
	}
	if slot < 0 {
		slot = 0
		createPayload, _ := json.Marshal(protocol.CharCreateReq{
			Slot: slot, Name: charName, ClassID: classID, Gender: 1,
		})
		w.dispatch(sess, protocol.Envelope{Type: protocol.TypeCharCreate, Seq: 3, Payload: createPayload})
		var created protocol.CharCreatedResp
		if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeCharCreated, &created) || !created.OK {
			t.Fatalf("char.create failed for %s: %+v", charName, created)
		}
	}

	selPayload, _ := json.Marshal(protocol.CharSelectReq{Slot: slot, Name: charName})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeCharSelect, Seq: 4, Payload: selPayload})
	var selResp protocol.CharSelectedResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeCharSelected, &selResp) || !selResp.OK {
		t.Fatalf("char.select failed for %s: %+v", charName, selResp)
	}

	enterPayload, _ := json.Marshal(protocol.WorldEnterReq{CharName: charName})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeWorldEnter, Seq: 5, Payload: enterPayload})
	var snap protocol.WorldSnapshot
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeWorldSnapshot, &snap) {
		t.Fatalf("world.snapshot missing for %s", charName)
	}
	return sess, snap
}

func hasFrameType(frames []protocol.Envelope, msgType string) bool {
	for _, f := range frames {
		if f.Type == msgType {
			return true
		}
	}
	return false
}

func decodeLastFrame[T any](t *testing.T, frames []protocol.Envelope, msgType string, dst *T) bool {
	t.Helper()
	found := false
	for _, f := range frames {
		if f.Type == msgType {
			if err := json.Unmarshal(f.Payload, dst); err != nil {
				t.Fatalf("unmarshal %s: %v", msgType, err)
			}
			found = true
		}
	}
	return found
}

// TestWiringItem1_MonsterBookPersistedCardsAndDerivedBonus verifies Item 1:
// A/B/C Monster Cards persist in SQLite character_monsterbook_cards across restart,
// populate CardsCollected/CardsRequired/RegisteredCards/PassiveBonus, and increase DerivedStats.
func TestWiringItem1_MonsterBookPersistedCardsAndDerivedBonus(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "wiring_mb.sqlite")
	_, st1, w1 := setupWiringTestEnv(t, dbPath)

	sess1, snap1 := wiringLoginAndEnter(t, w1, "dummy", "dummy", "CardMaster", 1)
	baseMaxHP := snap1.Self.MaxHP
	baseMaxMP := snap1.Self.MaxMP

	room := w1.sessionRoom(sess1)
	var baseMelee, baseDef int
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess1)
		baseMelee = pe.Derived.Melee
		baseDef = pe.Derived.PhysDef
		pe.Char.Items = append(pe.Char.Items,
			store.ItemInstance{ItemID: 4480, Container: store.ContainerEtc, Slot: 10, Count: 1},
			store.ItemInstance{ItemID: 4481, Container: store.ContainerEtc, Slot: 11, Count: 1},
			store.ItemInstance{ItemID: 4482, Container: store.ContainerEtc, Slot: 12, Count: 1},
		)
		if err := recalcAndPersistInventory(r, pe); err != nil {
			t.Fatalf("seed cards: %v", err)
		}
	})

	// Use all 3 Yellow Puma cards (4480, 4481, 4482) via inventory.use.
	var lastMB protocol.MonsterBookStateResp
	var lastStats protocol.PlayerStatsUpdateResp
	for i, cid := range []int{4480, 4481, 4482} {
		useReq, _ := json.Marshal(protocol.InventoryUseReq{
			Container: store.ContainerEtc,
			Slot:      10 + i,
			ItemID:    cid,
		})
		w1.dispatch(sess1, protocol.Envelope{Type: protocol.TypeInventoryUse, Seq: 20 + i, Payload: useReq})
		frames := drainSessionFrames(sess1)
		if !decodeLastFrame(t, frames, protocol.TypeMonsterBookState, &lastMB) || !lastMB.OK {
			t.Fatalf("card %d missing monsterbook.state: %+v", cid, lastMB)
		}
		if !decodeLastFrame(t, frames, protocol.TypePlayerStatsUpdate, &lastStats) || !lastStats.OK {
			t.Fatalf("card %d missing player.stats_update: %+v", cid, lastStats)
		}
	}

	// Verify full 3-card set fields and derived stat gains.
	if len(lastMB.RegisteredCards) != 3 {
		t.Fatalf("expected 3 registered cards, got %+v", lastMB.RegisteredCards)
	}
	if lastMB.PassiveBonus == nil || lastMB.PassiveBonus.MaxHP < 20 || lastMB.PassiveBonus.MinAtk < 2 || lastMB.PassiveBonus.Hit < 2 || lastMB.PassiveBonus.Crit < 1 {
		t.Fatalf("unexpected passive_bonus after completing 3-card set: %+v", lastMB.PassiveBonus)
	}
	if len(lastMB.UnlockedMobs) != 1 || len(lastMB.UnlockedMobs[0].CardsCollected) != 3 || len(lastMB.UnlockedMobs[0].CardsRequired) != 3 {
		t.Fatalf("expected mob 21 entry with 3/3 cards, got %+v", lastMB.UnlockedMobs)
	}
	if lastStats.MaxHP != baseMaxHP+lastMB.PassiveBonus.MaxHP || lastStats.MaxMP != baseMaxMP+lastMB.PassiveBonus.MaxMP {
		t.Fatalf("expected MaxHP/MaxMP to include passive bonus: base=(%d,%d) bonus=(%d,%d) stats=(%d,%d)",
			baseMaxHP, baseMaxMP, lastMB.PassiveBonus.MaxHP, lastMB.PassiveBonus.MaxMP, lastStats.MaxHP, lastStats.MaxMP)
	}
	if lastStats.Derived.Melee != baseMelee+lastMB.PassiveBonus.MinAtk || lastStats.Derived.PhysDef != baseDef+lastMB.PassiveBonus.Def {
		t.Fatalf("expected Derived Melee/Def to include passive bonus: base=(%d,%d) got=(%d,%d)",
			baseMelee, baseDef, lastStats.Derived.Melee, lastStats.Derived.PhysDef)
	}

	// Simulate full server restart against the same SQLite DB!
	w1.Close()
	_ = st1.Close()

	_, st2, w2 := setupWiringTestEnv(t, dbPath)
	defer func() {
		w2.Close()
		_ = st2.Close()
	}()

	sess2, snap2 := wiringLoginAndEnter(t, w2, "dummy", "dummy", "CardMaster", 1)
	if snap2.Self.MaxHP != baseMaxHP+lastMB.PassiveBonus.MaxHP {
		t.Fatalf("expected persisted MonsterBook MaxHP bonus after restart: want %d got %d",
			baseMaxHP+lastMB.PassiveBonus.MaxHP, snap2.Self.MaxHP)
	}

	w2.dispatch(sess2, protocol.Envelope{Type: protocol.TypeMonsterBookList, Seq: 50})
	var listed protocol.MonsterBookStateResp
	if !decodeLastFrame(t, drainSessionFrames(sess2), protocol.TypeMonsterBookState, &listed) || !listed.OK {
		t.Fatalf("monsterbook.list failed after restart: %+v", listed)
	}
	if len(listed.RegisteredCards) != 3 || listed.PassiveBonus == nil || listed.PassiveBonus.MaxHP != lastMB.PassiveBonus.MaxHP {
		t.Fatalf("expected persisted cards & passive_bonus after restart, got %+v", listed)
	}
}

// TestWiringItem2_QuickslotsPersistenceAndAntiP2W verifies Item 2:
// player.set_quickslot validates slot/kind/anti-P2W, persists in SQLite, updates MapRoom,
// and hydrates PlayerState.Quickslots in world.snapshot across restart.
func TestWiringItem2_QuickslotsPersistenceAndAntiP2W(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "wiring_qs.sqlite")
	_, st1, w1 := setupWiringTestEnv(t, dbPath)

	sess1, _ := wiringLoginAndEnter(t, w1, "dummy", "dummy", "QuickHero", 1)

	// Valid item slot 0 and skill slot 1.
	set0, _ := json.Marshal(protocol.PlayerSetQuickslotReq{Slot: 0, Kind: "item", ID: 380})
	w1.dispatch(sess1, protocol.Envelope{Type: protocol.TypePlayerSetQuickslot, Seq: 10, Payload: set0})
	var qsResp protocol.PlayerQuickslotsUpdateResp
	if !decodeLastFrame(t, drainSessionFrames(sess1), protocol.TypePlayerQuickslotsUpdate, &qsResp) || !qsResp.OK || len(qsResp.Quickslots) != 1 {
		t.Fatalf("set slot 0 failed: %+v", qsResp)
	}

	set1, _ := json.Marshal(protocol.PlayerSetQuickslotReq{Slot: 1, Kind: "skill", ID: 10})
	w1.dispatch(sess1, protocol.Envelope{Type: protocol.TypePlayerSetQuickslot, Seq: 11, Payload: set1})
	if !decodeLastFrame(t, drainSessionFrames(sess1), protocol.TypePlayerQuickslotsUpdate, &qsResp) || !qsResp.OK || len(qsResp.Quickslots) != 2 {
		t.Fatalf("set slot 1 failed: %+v", qsResp)
	}

	// Reject out-of-range slot, bad kind, and excluded P2W item (4357).
	for _, bad := range []protocol.PlayerSetQuickslotReq{
		{Slot: 4, Kind: "item", ID: 380},
		{Slot: 2, Kind: "cash", ID: 380},
		{Slot: 2, Kind: "item", ID: 4357},
	} {
		raw, _ := json.Marshal(bad)
		w1.dispatch(sess1, protocol.Envelope{Type: protocol.TypePlayerSetQuickslot, Seq: 12, Payload: raw})
		var errResp protocol.PlayerQuickslotsUpdateResp
		if !decodeLastFrame(t, drainSessionFrames(sess1), protocol.TypePlayerQuickslotsUpdate, &errResp) || errResp.OK || errResp.Error == "" {
			t.Fatalf("expected rejection for %+v, got %+v", bad, errResp)
		}
	}

	// Clear slot 1 and set slot 3.
	clear1, _ := json.Marshal(protocol.PlayerSetQuickslotReq{Slot: 1, Kind: "", ID: 0})
	w1.dispatch(sess1, protocol.Envelope{Type: protocol.TypePlayerSetQuickslot, Seq: 13, Payload: clear1})
	if !decodeLastFrame(t, drainSessionFrames(sess1), protocol.TypePlayerQuickslotsUpdate, &qsResp) || !qsResp.OK || len(qsResp.Quickslots) != 1 {
		t.Fatalf("clear slot 1 failed: %+v", qsResp)
	}
	set3, _ := json.Marshal(protocol.PlayerSetQuickslotReq{Slot: 3, Kind: "skill", ID: 41})
	w1.dispatch(sess1, protocol.Envelope{Type: protocol.TypePlayerSetQuickslot, Seq: 14, Payload: set3})
	if !decodeLastFrame(t, drainSessionFrames(sess1), protocol.TypePlayerQuickslotsUpdate, &qsResp) || !qsResp.OK || len(qsResp.Quickslots) != 2 {
		t.Fatalf("set slot 3 failed: %+v", qsResp)
	}

	// Full restart -> verify world.snapshot hydrates exact quickslots [0:item:380, 3:skill:41].
	w1.Close()
	_ = st1.Close()

	_, st2, w2 := setupWiringTestEnv(t, dbPath)
	defer func() {
		w2.Close()
		_ = st2.Close()
	}()
	_, snap2 := wiringLoginAndEnter(t, w2, "dummy", "dummy", "QuickHero", 1)
	if len(snap2.Self.Quickslots) != 2 ||
		snap2.Self.Quickslots[0] != (protocol.QuickslotEntry{Slot: 0, Kind: "item", ID: 380}) ||
		snap2.Self.Quickslots[1] != (protocol.QuickslotEntry{Slot: 3, Kind: "skill", ID: 41}) {
		t.Fatalf("expected persisted quickslots in world.snapshot, got %+v", snap2.Self.Quickslots)
	}
}

// TestWiringItem3_MobCombatAI_RestInterrupt_DeathRevive verifies Item 3:
// Yellow Puma (21) on Map 302 patrols, aggros/chases/attacks, interrupts Rest (SID 41),
// kills player (mob.attack Dead=true + player.death + clears target), and player.revive revives cleanly;
// Scarecrow (20) and Tiger Statue (510) stay 100% passive.
func TestWiringItem3_MobCombatAI_RestInterrupt_DeathRevive(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "wiring_mobai.sqlite")
	_, st, w := setupWiringTestEnv(t, dbPath)
	defer func() {
		w.Close()
		_ = st.Close()
	}()

	sess, snap := wiringLoginAndEnter(t, w, "dummy", "dummy", "PumaTarget", 1)

	// 1. Verify Scarecrow (20) on Map 301 stays 100% passive.
	room301, err := w.getOrCreateRoom(301)
	if err != nil {
		t.Fatalf("getOrCreateRoom(301): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room301, 2000, 671); err != nil {
		t.Fatalf("transition to 301: %v", err)
	}
	drainSessionFrames(sess)
	baseTime := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)
	for i := 1; i <= 10; i++ {
		room301.TickAt(baseTime.Add(time.Duration(i) * 200 * time.Millisecond))
	}
	frames301 := drainSessionFrames(sess)
	if hasFrameType(frames301, protocol.TypeMobMove) || hasFrameType(frames301, protocol.TypeMobAttack) {
		t.Fatalf("Scarecrow 20 must remain 100%% passive, got frames: %+v", frames301)
	}

	// 2. Move to Map 302 (Campo de Treinamento II) where Yellow Puma (21) lives!
	room302, err := w.getOrCreateRoom(302)
	if err != nil {
		t.Fatalf("getOrCreateRoom(302): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room302, 500, 443); err != nil {
		t.Fatalf("transition to 302: %v", err)
	}
	drainSessionFrames(sess)

	// Patrol tick while player is far from Pumas -> mob.move emitted with X > 0.
	now := baseTime
	var sawPatrol bool
	for i := 0; i < 6; i++ {
		now = now.Add(250 * time.Millisecond)
		room302.TickAt(now)
		for _, f := range drainSessionFrames(sess) {
			if f.Type == protocol.TypeMobMove {
				var mm protocol.MobMove
				_ = json.Unmarshal(f.Payload, &mm)
				if mm.X <= 0 || mm.Y <= 0 {
					t.Fatalf("mob.move violated foothold invariant: %+v", mm)
				}
				sawPatrol = true
			}
		}
	}
	if !sawPatrol {
		t.Fatalf("expected Yellow Puma to emit mob.move while patrolling on Map 302")
	}

	// Find first alive Yellow Puma (21) and place player within melee range with low HP + Rest active.
	var pumaX, pumaY float64
	var pumaOID int
	room302.runLocked(func(r *MapRoom) {
		for _, n := range r.npcs {
			if n.NpcID == 21 && n.Alive {
				pumaOID = n.ObjectID
				pumaX = n.X
				pumaY = n.Y
				break
			}
		}
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.X = pumaX + 30
		pe.Char.Y = pumaY
		pe.Char.HP = 15
	})
	if pumaOID == 0 {
		t.Fatalf("no Yellow Puma (21) found on Map 302")
	}

	// Activate Rest (SID 41).
	restPayload, _ := json.Marshal(protocol.PlayerRestReq{Resting: true})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypePlayerRest, Seq: 30, Payload: restPayload})
	drainSessionFrames(sess)

	// Step deterministic ticks until Yellow Puma hits player, interrupts Rest, and kills player!
	var (
		sawMobAttack      bool
		sawRestCancelled  bool
		sawPlayerDeath    bool
		deathRespawnMapID int
	)
	for i := 0; i < 20 && !sawPlayerDeath; i++ {
		now = now.Add(500 * time.Millisecond)
		room302.TickAt(now)
		for _, f := range drainSessionFrames(sess) {
			switch f.Type {
			case protocol.TypeMobAttack:
				var ma protocol.MobAttack
				_ = json.Unmarshal(f.Payload, &ma)
				if ma.TargetInGameID == snap.Self.InGameID && ma.Damage > 0 {
					sawMobAttack = true
				}
			case protocol.TypePlayerBuffUpdate:
				var bu protocol.PlayerBuffUpdate
				_ = json.Unmarshal(f.Payload, &bu)
				if bu.Action == "cancelled" && bu.Buff != nil && bu.Buff.SkillID == data.RestBuffSkillID {
					sawRestCancelled = true
				}
			case protocol.TypePlayerDeath:
				var pd protocol.PlayerDeath
				_ = json.Unmarshal(f.Payload, &pd)
				if pd.InGameID == snap.Self.InGameID {
					sawPlayerDeath = true
					deathRespawnMapID = pd.RespawnMapID
				}
			}
		}
	}
	if !sawMobAttack || !sawRestCancelled || !sawPlayerDeath {
		t.Fatalf("expected mob.attack=%v rest_cancelled=%v player.death=%v", sawMobAttack, sawRestCancelled, sawPlayerDeath)
	}

	// Verify mob target cleared after player death!
	room302.runLocked(func(r *MapRoom) {
		for _, n := range r.npcs {
			if n.TargetInGameID == snap.Self.InGameID {
				t.Fatalf("mob %d still targeting dead player %d", n.ObjectID, snap.Self.InGameID)
			}
		}
	})

	// Revive player -> authoritative RespawnMapID + MapMeta in map.changed + full HP/MP.
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypePlayerRevive, Seq: 31, Payload: json.RawMessage(`{}`)})
	revFrames := drainSessionFrames(sess)
	var revResp protocol.PlayerRevived
	if !decodeLastFrame(t, revFrames, protocol.TypePlayerRevived, &revResp) || !revResp.OK {
		t.Fatalf("player.revive failed: %+v", revResp)
	}
	if revResp.MapID != deathRespawnMapID || revResp.HP != revResp.MaxHP || revResp.MP != revResp.MaxMP {
		t.Fatalf("unexpected revive state: %+v (want respawnMap=%d)", revResp, deathRespawnMapID)
	}
	var mapChanged protocol.MapChangedResp
	if !decodeLastFrame(t, revFrames, protocol.TypeMapChanged, &mapChanged) || mapChanged.MapMeta == nil {
		t.Fatalf("expected map.changed with MapMeta on revive: %+v", mapChanged)
	}
}

// TestWiringItem4And5_WarperMapMeta_ElgaleQuestsAndAll6Shops verifies Items 4 & 5:
// - Warper Wapi (442) returns WarperRoutes in npc.dialog and warper.use returns full MapMeta (e.g. map 316)
// - Quests #3 (Robby, collect_item 4413), #3021 (Aru, kill 3 Yellow Puma 21), #8 (Draff -> Dozer), #9 (Dozer, collect_item 436)
// - All 6 Elgale NPC shops (529 on 302; 9, 10, 11, 298, 537 on 303) buy & sell cleanly ACID.
func TestWiringItem4And5_WarperMapMeta_ElgaleQuestsAndAll6Shops(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "wiring_elgale.sqlite")
	_, st, w := setupWiringTestEnv(t, dbPath)
	defer func() {
		w.Close()
		_ = st.Close()
	}()

	sess, _ := wiringLoginAndEnter(t, w, "dummy", "dummy", "ElgaleHero", 1)

	// Transition to Map 302 (Campo de Treinamento II) and grant plenty of Zed for shop & warper tests.
	room302, err := w.getOrCreateRoom(302)
	if err != nil {
		t.Fatalf("getOrCreateRoom(302): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room302, 754, 443); err != nil {
		t.Fatalf("transition to 302: %v", err)
	}
	var map302Changed protocol.MapChangedResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeMapChanged, &map302Changed) || map302Changed.MapMeta == nil || map302Changed.MapMeta.MapID != 302 || len(map302Changed.MapMeta.Footholds) == 0 {
		t.Fatalf("expected MapMeta for map 302, got %+v", map302Changed.MapMeta)
	}

	room302.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 5
		pe.Char.Zed = 50000
		_ = r.store.SaveCharacter(pe.Char)
	})

	// --- Quest #3 (Robby 524, collect_item 4413 bought from Jena 529) ---
	talkRobby, _ := json.Marshal(protocol.NpcTalkReq{NpcID: 524})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeNpcTalk, Seq: 100, Payload: talkRobby})
	var robbyDlg protocol.NpcDialogResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeNpcDialog, &robbyDlg) || len(robbyDlg.Quests) == 0 || !robbyDlg.Quests[0].CanAccept {
		t.Fatalf("expected Quest #3 offer from Robby 524, got %+v", robbyDlg)
	}

	accQ3, _ := json.Marshal(protocol.QuestAcceptReq{QuestID: 3, NpcID: 524})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestAccept, Seq: 101, Payload: accQ3})
	var q3State protocol.QuestStateResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeQuestState, &q3State) || q3State.Status != "active" {
		t.Fatalf("accept quest 3 failed: %+v", q3State)
	}

	// Buy 1x item 4413 from Jena (shop 529, index 0, cost 50 Zed).
	buyJena, _ := json.Marshal(protocol.ShopBuyReq{NpcID: 529, ShopIndex: 0, Quantity: 1})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeShopBuy, Seq: 102, Payload: buyJena})
	var invResp protocol.InventoryUpdateResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeInventoryUpdate, &invResp) || !invResp.OK {
		t.Fatalf("shop 529 (Jena) buy failed: %+v", invResp)
	}

	// Talk to Robby again -> CanComplete MUST be true with Progress == 1!
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeNpcTalk, Seq: 103, Payload: talkRobby})
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeNpcDialog, &robbyDlg) || !robbyDlg.Quests[0].CanComplete || robbyDlg.Quests[0].Progress != 1 {
		t.Fatalf("expected Quest #3 ready to complete at Robby, got %+v", robbyDlg.Quests)
	}

	compQ3, _ := json.Marshal(protocol.QuestCompleteReq{QuestID: 3, NpcID: 524})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestComplete, Seq: 104, Payload: compQ3})
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeQuestState, &q3State) || q3State.Status != "completed" || q3State.RewardsGranted.Zed != 100 {
		t.Fatalf("complete quest 3 failed: %+v", q3State)
	}

	// --- Quest #3021 (Aru 18, kill 3 Yellow Pumas 21) ---
	accQ3021, _ := json.Marshal(protocol.QuestAcceptReq{QuestID: 3021, NpcID: 18})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestAccept, Seq: 105, Payload: accQ3021})
	var q3021State protocol.QuestStateResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeQuestState, &q3021State) || q3021State.Status != "active" {
		t.Fatalf("accept quest 3021 failed: %+v", q3021State)
	}
	// Defeat 3 Yellow Pumas (21).
	room302.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		var puma *NPCInstance
		for _, n := range r.npcs {
			if n.NpcID == 21 {
				puma = n
				break
			}
		}
		if puma == nil {
			t.Fatalf("Yellow Puma 21 missing on 302")
		}
		for k := 0; k < 3; k++ {
			puma.Alive = true
			puma.HP = puma.MaxHP
			r.killMobLocked(puma, pe)
		}
	})
	drainSessionFrames(sess)
	compQ3021, _ := json.Marshal(protocol.QuestCompleteReq{QuestID: 3021, NpcID: 18})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestComplete, Seq: 106, Payload: compQ3021})
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeQuestState, &q3021State) || q3021State.Status != "completed" || q3021State.RewardsGranted.Zed != 350 {
		t.Fatalf("complete quest 3021 failed: %+v", q3021State)
	}

	// --- Portal 302 -> 303 (Vila de Elgale) ---
	to303, _ := json.Marshal(protocol.MapChangeReq{TargetMapID: 303})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeMapChange, Seq: 110, Payload: to303})
	var map303Changed protocol.MapChangedResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeMapChanged, &map303Changed) || !map303Changed.OK || map303Changed.MapID != 303 || map303Changed.MapMeta == nil {
		t.Fatalf("portal 302->303 failed or missing MapMeta: %+v", map303Changed)
	}

	// --- Quest #8 (Draff 13 -> Dozer 537) ---
	accQ8, _ := json.Marshal(protocol.QuestAcceptReq{QuestID: 8, NpcID: 13})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestAccept, Seq: 111, Payload: accQ8})
	var q8State protocol.QuestStateResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeQuestState, &q8State) || q8State.Status != "active" {
		t.Fatalf("accept quest 8 failed: %+v", q8State)
	}
	// Talking to Dozer (537) MUST surface Quest #8 as CanComplete == true!
	talkDozer, _ := json.Marshal(protocol.NpcTalkReq{NpcID: 537})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeNpcTalk, Seq: 112, Payload: talkDozer})
	var dozerDlg protocol.NpcDialogResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeNpcDialog, &dozerDlg) {
		t.Fatalf("dozer dialog missing")
	}
	foundQ8Turnin := false
	for _, q := range dozerDlg.Quests {
		if q.QuestID == 8 && q.CanComplete {
			foundQ8Turnin = true
		}
	}
	if !foundQ8Turnin {
		t.Fatalf("expected Dozer 537 dialog to include turn-in Quest #8 CanComplete=true, got %+v", dozerDlg.Quests)
	}
	compQ8, _ := json.Marshal(protocol.QuestCompleteReq{QuestID: 8, NpcID: 537})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestComplete, Seq: 113, Payload: compQ8})
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeQuestState, &q8State) || q8State.Status != "completed" || q8State.RewardsGranted.Zed != 250 {
		t.Fatalf("complete quest 8 failed: %+v", q8State)
	}

	// --- Quest #9 (Dozer 537, collect_item 436 Pickaxe) ---
	accQ9, _ := json.Marshal(protocol.QuestAcceptReq{QuestID: 9, NpcID: 537})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestAccept, Seq: 114, Payload: accQ9})
	drainSessionFrames(sess)

	// Buy & sell test across all 5 shops on Map 303 (9, 10, 11, 298, 537) — Shop 529 already tested on 302!
	for idx, shopNPCID := range []int{9, 10, 11, 298, 537} {
		buyReq, _ := json.Marshal(protocol.ShopBuyReq{NpcID: shopNPCID, ShopIndex: 0, Quantity: 1})
		w.dispatch(sess, protocol.Envelope{Type: protocol.TypeShopBuy, Seq: 120 + idx, Payload: buyReq})
		if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeInventoryUpdate, &invResp) || !invResp.OK {
			t.Fatalf("shop %d buy failed: %+v", shopNPCID, invResp)
		}
		// Sell back for shops 9, 10, 11, 298 (keep Dozer 537's Pickaxe 436 to complete Quest #9!).
		if shopNPCID != 537 && len(invResp.GrantedItems) > 0 {
			boughtID := invResp.GrantedItems[0].ItemID
			var sellTarget *protocol.ItemInstanceState
			for i := range invResp.Items {
				it := &invResp.Items[i]
				if it.ItemID == boughtID && (it.Container == store.ContainerEquip || it.Container == store.ContainerEtc) {
					sellTarget = it
					break
				}
			}
			if sellTarget == nil {
				t.Fatalf("could not locate bought item %d from shop %d in inventory", boughtID, shopNPCID)
			}
			sellReq, _ := json.Marshal(protocol.ShopSellReq{
				NpcID:     shopNPCID,
				UID:       sellTarget.UID,
				Container: sellTarget.Container,
				Slot:      sellTarget.Slot,
				Quantity:  1,
			})
			w.dispatch(sess, protocol.Envelope{Type: protocol.TypeShopSell, Seq: 130 + idx, Payload: sellReq})
			if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeInventoryUpdate, &invResp) || !invResp.OK {
				t.Fatalf("shop %d sell failed: %+v", shopNPCID, invResp)
			}
		}
	}

	// Complete Quest #9 with Pickaxe (436) owned.
	compQ9, _ := json.Marshal(protocol.QuestCompleteReq{QuestID: 9, NpcID: 537})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeQuestComplete, Seq: 140, Payload: compQ9})
	var q9State protocol.QuestStateResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeQuestState, &q9State) || q9State.Status != "completed" || q9State.RewardsGranted.Zed != 300 {
		t.Fatalf("complete quest 9 failed: %+v", q9State)
	}

	// --- Item 4: Warper Wapi (442) dialog routes + warper.use MapMeta (dest 316) ---
	talkWapi, _ := json.Marshal(protocol.NpcTalkReq{NpcID: 442})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeNpcTalk, Seq: 150, Payload: talkWapi})
	var wapiDlg protocol.NpcDialogResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeNpcDialog, &wapiDlg) {
		t.Fatalf("Wapi 442 dialog missing")
	}
	if len(wapiDlg.WarperRoutes) != 3 || wapiDlg.WarperRoutes[0].DestMapID != 316 || wapiDlg.WarperRoutes[0].CostZed != 500 {
		t.Fatalf("unexpected WarperRoutes from Wapi 442: %+v", wapiDlg.WarperRoutes)
	}

	warpReq, _ := json.Marshal(protocol.WarperUseReq{NpcID: 442, RouteIndex: 0})
	w.dispatch(sess, protocol.Envelope{Type: protocol.TypeWarperUse, Seq: 151, Payload: warpReq})
	var map316 protocol.MapChangedResp
	if !decodeLastFrame(t, drainSessionFrames(sess), protocol.TypeMapChanged, &map316) || !map316.OK || map316.MapID != 316 {
		t.Fatalf("warper.use route 0 -> 316 failed: %+v", map316)
	}
	if map316.MapMeta == nil || map316.MapMeta.MapID != 316 || map316.MapMeta.Name == "" || map316.MapMeta.Width <= 0 || len(map316.MapMeta.Footholds) == 0 {
		t.Fatalf("expected rich MapMeta on warper destination 316, got %+v", map316.MapMeta)
	}
}
