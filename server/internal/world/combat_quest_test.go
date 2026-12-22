package world

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

type cqTestClient struct {
	t      *testing.T
	conn   *websocket.Conn
	seq    int
	recvCh chan protocol.Envelope
	closed chan struct{}
}

func cqSetupWorld(t *testing.T, opts Options) (*httptest.Server, *World, *store.Store) {
	t.Helper()
	dataDir := filepath.Join("..", "..", "..", "shared", "data")
	gd, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	if !gd.CatalogsLoaded() {
		t.Fatalf("expected canonical catalogs to be loaded from shared/data")
	}
	dbPath := filepath.Join(t.TempDir(), "combat_quest.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	w := New(gd, st, opts)
	w.initCombatQuestHooks()
	srv := httptest.NewServer(w.Handler())
	t.Cleanup(func() {
		w.Close()
		srv.Close()
		_ = st.Close()
	})
	return srv, w, st
}

func cqDial(t *testing.T, srv *httptest.Server) *cqTestClient {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", wsURL, err)
	}
	tc := &cqTestClient{
		t:      t,
		conn:   conn,
		recvCh: make(chan protocol.Envelope, 512),
		closed: make(chan struct{}),
	}
	go func() {
		defer close(tc.closed)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env protocol.Envelope
			if json.Unmarshal(raw, &env) == nil {
				tc.recvCh <- env
			}
		}
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-tc.closed
	})
	return tc
}

func (c *cqTestClient) send(msgType string, payload any) int {
	c.t.Helper()
	c.seq++
	raw, err := protocol.MarshalEnvelope(msgType, c.seq, payload)
	if err != nil {
		c.t.Fatalf("marshal %s: %v", msgType, err)
	}
	if err := c.conn.WriteMessage(websocket.TextMessage, raw); err != nil {
		c.t.Fatalf("write %s: %v", msgType, err)
	}
	return c.seq
}

func (c *cqTestClient) recv(timeout time.Duration) (protocol.Envelope, bool) {
	c.t.Helper()
	select {
	case env := <-c.recvCh:
		return env, true
	case <-time.After(timeout):
		return protocol.Envelope{}, false
	}
}

func (c *cqTestClient) expectType(expected string, timeout time.Duration) protocol.Envelope {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		env, ok := c.recv(time.Until(deadline))
		if !ok {
			c.t.Fatalf("timed out waiting for %s", expected)
		}
		if env.Type == expected {
			return env
		}
	}
	c.t.Fatalf("timed out waiting for %s", expected)
	return protocol.Envelope{}
}

func (c *cqTestClient) drain() {
	for {
		select {
		case <-c.recvCh:
		default:
			return
		}
	}
}

func (c *cqTestClient) assertNoType(forbidden string, wait time.Duration) {
	c.t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		env, ok := c.recv(time.Until(deadline))
		if !ok {
			return
		}
		if env.Type == forbidden {
			c.t.Fatalf("expected NO %s message, got: %s", forbidden, string(env.Payload))
		}
	}
}

func cqDecode[T any](t *testing.T, env protocol.Envelope) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(env.Payload, &v); err != nil {
		t.Fatalf("decode %s: %v (raw=%s)", env.Type, err, string(env.Payload))
	}
	return v
}

func cqMustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func cqEnterPlayer(t *testing.T, srv *httptest.Server, w *World, user, pass, charName string, slot, classID int) (*cqTestClient, *Session, protocol.WorldSnapshot) {
	t.Helper()
	c := cqDial(t, srv)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: user, Password: pass})
	c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)

	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	c.expectType(protocol.TypeChannelSelected, 2*time.Second)

	c.send(protocol.TypeCharCreate, protocol.CharCreateReq{
		Slot: slot, Name: charName, ClassID: classID, Gender: 1,
	})
	created := cqDecode[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second))
	if !created.OK {
		t.Fatalf("create char %s failed: %s", charName, created.Error)
	}

	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: slot, Name: charName})
	sel := cqDecode[protocol.CharSelectedResp](t, c.expectType(protocol.TypeCharSelected, 2*time.Second))
	if !sel.OK {
		t.Fatalf("select char %s failed: %s", charName, sel.Error)
	}

	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: charName})
	snap := cqDecode[protocol.WorldSnapshot](t, c.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	sess := w.findSessionByCharName(charName)
	if sess == nil {
		t.Fatalf("session not found for %s after world.enter", charName)
	}
	return c, sess, snap
}

func TestCombatSkillsAndStatsAlloc(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond})
	c, sess, snap := cqEnterPlayer(t, srv, w, "dummy", "dummy", "SwordHero", 0, 1) // Swordsman

	// Give character level 6, 10 BonusStats, 5 SkillPoints inside room goroutine.
	room := w.sessionRoom(sess)
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 6
		pe.Char.BonusStats = 10
		pe.Char.SkillPoints = 5
		r.syncPlayerDerivedLocked(pe)
		_ = r.store.SaveCharacter(pe.Char)
	})

	// 1. Invalid stat index must be rejected WITHOUT burning BonusStats.
	w.handlePlayerAllocStat(sess, 10, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: 9, Amount: 1}))
	stErr := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if stErr.OK || stErr.Error == "" || stErr.BonusStats != 10 {
		t.Fatalf("expected invalid stat_index rejection preserving BonusStats=10, got %+v", stErr)
	}

	// Negative amount rejected.
	w.handlePlayerAllocStat(sess, 11, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: protocol.StatIndexStr, Amount: -2}))
	stNeg := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if stNeg.OK || stNeg.BonusStats != 10 {
		t.Fatalf("expected negative amount rejection, got %+v", stNeg)
	}

	// Amount exceeding BonusStats rejected.
	w.handlePlayerAllocStat(sess, 12, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: protocol.StatIndexStr, Amount: 11}))
	stOver := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if stOver.OK || stOver.BonusStats != 10 {
		t.Fatalf("expected over-budget allocation rejection, got %+v", stOver)
	}

	// Valid allocation: +5 STR, +3 VIT -> BonusStats drops to 2, MaxHP & Melee increase, persisted ACID.
	baseStr := snap.Self.Stats.Str
	baseVit := snap.Self.Stats.Vit
	w.handlePlayerAllocStat(sess, 13, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: protocol.StatIndexStr, Amount: 5}))
	stOK1 := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !stOK1.OK || stOK1.Stats.Str != baseStr+5 || stOK1.BonusStats != 5 {
		t.Fatalf("unexpected stat alloc STR: %+v", stOK1)
	}

	w.handlePlayerAllocStat(sess, 14, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: protocol.StatIndexVit, Amount: 3}))
	stOK2 := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !stOK2.OK || stOK2.Stats.Vit != baseVit+3 || stOK2.BonusStats != 2 || stOK2.MaxHP <= stOK1.MaxHP {
		t.Fatalf("unexpected stat alloc VIT: %+v (prev maxHP=%d)", stOK2, stOK1.MaxHP)
	}

	// Verify ACID persistence in SQLite.
	persisted, ok := st.GetCharacterByName(sess.Account().ID, "SwordHero")
	if !ok || persisted.Stats.Str != baseStr+5 || persisted.Stats.Vit != baseVit+3 || persisted.BonusStats != 2 {
		t.Fatalf("expected persisted stats in SQLite, got %+v", persisted)
	}

	// 2. Skill allocation: nonexistent skill rejected WITHOUT phantom level-0 skill.
	w.handlePlayerAllocSkill(sess, 20, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 999999}))
	skBad := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if skBad.OK || skBad.SkillPoints != 5 {
		t.Fatalf("expected unknown skill rejection, got %+v", skBad)
	}

	// Wrong class skill (e.g. Mage skill 19 Holy Divine, req_job=2) rejected for Swordsman.
	w.handlePlayerAllocSkill(sess, 21, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 19}))
	skWrongClass := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if skWrongClass.OK || skWrongClass.SkillPoints != 5 {
		t.Fatalf("expected wrong-class skill rejection, got %+v", skWrongClass)
	}

	// Learn Swordsman skill 565 (Upper Flash, req_job=1, req_lvl=2) -> level 1, SP 5->4.
	w.handlePlayerAllocSkill(sess, 22, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 565}))
	skOK := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !skOK.OK || skOK.SkillPoints != 4 {
		t.Fatalf("expected skill 565 learned, got %+v", skOK)
	}

	// Verify skill persisted in SQLite and NO phantom skill 999999 exists.
	persisted2, _ := st.GetCharacterByName(sess.Account().ID, "SwordHero")
	if persisted2.Skills[565] != 1 || persisted2.Skills[999999] != 0 || persisted2.SkillPoints != 4 {
		t.Fatalf("unexpected persisted skills: %+v (sp=%d)", persisted2.Skills, persisted2.SkillPoints)
	}
}

func TestCombatRestReviveAndSkillCast(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond, RespawnOverride: 2 * time.Second})
	cA, sessA, snapA := cqEnterPlayer(t, srv, w, "dummy", "dummy", "CasterA", 0, 1) // Swordsman
	cB, sessB, snapB := cqEnterPlayer(t, srv, w, "wk3r", "wk3r", "ObserverB", 0, 2) // Mage

	// Move both players to Map 301 where Scarecrows live.
	w.handleMapChangeV2(sessA, 1, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 301}))
	mapA := cqDecode[protocol.MapChangedResp](t, cA.expectType(protocol.TypeMapChanged, 2*time.Second))
	w.handleMapChangeV2(sessB, 1, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 301}))
	cqDecode[protocol.MapChangedResp](t, cB.expectType(protocol.TypeMapChanged, 2*time.Second))

	room := w.sessionRoom(sessA)
	room.runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		peA.Char.Level = 10
		peA.Char.SkillPoints = 5
		r.syncPlayerDerivedLocked(peA)
		peA.Char.HP = peA.Char.MaxHP / 2
		peA.Char.MP = peA.Char.MaxMP
		_ = r.store.SaveCharacter(peA.Char)

		peB, _ := r.getPlayerBySession(sessB)
		peB.Char.Level = 10
		peB.Char.SkillPoints = 5
		r.syncPlayerDerivedLocked(peB)
		peB.Char.HP = 20
		peB.Char.MP = peB.Char.MaxMP
		_ = r.store.SaveCharacter(peB.Char)
	})
	cA.drain()
	cB.drain()

	// 1. Rest toggle ON -> buff SID 41 applied + accelerated 5s/8s regen.
	w.handlePlayerRest(sessA, 30, cqMustJSON(t, protocol.PlayerRestReq{Resting: true}))
	buffOn := cqDecode[protocol.PlayerBuffUpdate](t, cA.expectType(protocol.TypePlayerBuffUpdate, 2*time.Second))
	if buffOn.Action != "applied" || buffOn.Buff == nil || buffOn.Buff.SkillID != data.RestBuffSkillID {
		t.Fatalf("expected Rest buff applied, got %+v", buffOn)
	}
	cB.expectType(protocol.TypePlayerBuffUpdate, 2*time.Second)

	snapBeforeRegen, _ := room.PlayerSnapshot(snapA.Self.InGameID)
	room.TickAt(time.Now().Add(6 * time.Second))
	snapAfterRegen, _ := room.PlayerSnapshot(snapA.Self.InGameID)
	if snapAfterRegen.Char.HP <= snapBeforeRegen.Char.HP {
		t.Fatalf("expected Rest 5s HP regen to heal player (before=%d, after=%d)", snapBeforeRegen.Char.HP, snapAfterRegen.Char.HP)
	}

	// 2. Anti-spoofing in player.skill: A sends B's InGameID -> silently dropped, ZERO broadcast!
	cA.drain()
	cB.drain()
	w.handlePlayerSkill(sessA, 31, cqMustJSON(t, protocol.PlayerSkill{
		InGameID: snapB.Self.InGameID,
		SkillID:  565,
	}))
	cA.assertNoType(protocol.TypePlayerSkill, 120*time.Millisecond)
	cB.assertNoType(protocol.TypePlayerSkill, 120*time.Millisecond)

	// 3. Unlearned skill rejected (unicast error to caster, NO broadcast to observer).
	w.handlePlayerSkill(sessA, 32, cqMustJSON(t, protocol.PlayerSkill{
		InGameID: snapA.Self.InGameID,
		SkillID:  565,
	}))
	unlearned := cqDecode[protocol.PlayerSkill](t, cA.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if unlearned.Error == "" {
		t.Fatalf("expected error for unlearned skill 565")
	}
	cB.assertNoType(protocol.TypePlayerSkill, 120*time.Millisecond)

	// 4. Learn skill 565 (Upper Flash) and cast it on a Scarecrow mob.
	w.handlePlayerAllocSkill(sessA, 33, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 565}))
	cA.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)

	var mobOID int
	for _, n := range mapA.NPCs {
		if n.IsHostile && n.Alive {
			mobOID = n.ObjectID
			break
		}
	}
	if mobOID == 0 {
		t.Fatalf("expected hostile mob in Map 301")
	}

	cA.drain()
	cB.drain()
	mpBefore := snapAfterRegen.Char.MP
	w.handlePlayerSkill(sessA, 34, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:       snapA.Self.InGameID,
		SkillID:        565,
		SkillLevel:     1,
		Facing:         1,
		TargetObjectID: mobOID,
	}))
	castResp := cqDecode[protocol.PlayerSkill](t, cA.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if castResp.Error != "" || castResp.SkillID != 565 || castResp.MP >= mpBefore {
		t.Fatalf("expected valid skill 565 cast with MP deduction (before=%d), got %+v", mpBefore, castResp)
	}
	obsSkill := cqDecode[protocol.PlayerSkill](t, cB.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if obsSkill.InGameID != snapA.Self.InGameID || obsSkill.SkillID != 565 {
		t.Fatalf("expected observer to receive skill broadcast, got %+v", obsSkill)
	}
	// Rest must have been interrupted by skill cast.
	snapAfterCast, _ := room.PlayerSnapshot(snapA.Self.InGameID)
	for _, b := range snapAfterCast.Buffs {
		if b.SkillID == data.RestBuffSkillID {
			t.Fatalf("expected Rest buff to be interrupted after casting offensive skill")
		}
	}

	// 5. Casting same skill immediately must be rejected by per-skill cooldown.
	w.handlePlayerSkill(sessA, 35, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:       snapA.Self.InGameID,
		SkillID:        565,
		SkillLevel:     1,
		TargetObjectID: mobOID,
	}))
	cdErr := cqDecode[protocol.PlayerSkill](t, cA.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if cdErr.Error == "" {
		t.Fatalf("expected cooldown rejection on rapid recast of skill 565")
	}

	// 6. Healing skill on Mage B (19 Holy Divine, req_job=2, req_lvl=10, hp_recovery=64).
	w.handlePlayerAllocSkill(sessB, 36, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 19}))
	cB.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)
	cB.drain()
	w.handlePlayerSkill(sessB, 37, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:   snapB.Self.InGameID,
		SkillID:    19,
		SkillLevel: 1,
	}))
	healResp := cqDecode[protocol.PlayerSkill](t, cB.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if healResp.Error != "" || healResp.HP <= 20 {
		t.Fatalf("expected Holy Divine to heal Mage B above 20 HP, got %+v", healResp)
	}

	// 7. Revive: alive player rejected; dead player revived authoritatively to RespawnMapID with 100% HP/MP.
	cA.drain()
	w.handlePlayerRevive(sessA, 40, cqMustJSON(t, protocol.PlayerReviveReq{}))
	revAlive := cqDecode[protocol.PlayerRevived](t, cA.expectType(protocol.TypePlayerRevived, 2*time.Second))
	if revAlive.OK || revAlive.Error == "" {
		t.Fatalf("expected alive player revive rejection, got %+v", revAlive)
	}

	_, died := room.ApplyPlayerDamage(snapA.Self.InGameID, 999999)
	if !died {
		t.Fatalf("expected player A to die")
	}
	cA.drain()
	w.handlePlayerRevive(sessA, 41, cqMustJSON(t, protocol.PlayerReviveReq{}))
	revOK := cqDecode[protocol.PlayerRevived](t, cA.expectType(protocol.TypePlayerRevived, 2*time.Second))
	if !revOK.OK || revOK.HP != revOK.MaxHP || revOK.MP != revOK.MaxMP || revOK.MapID != w.ResolveRespawnMapID(301) {
		t.Fatalf("expected authoritative revive to RespawnMapID with full HP/MP, got %+v", revOK)
	}
	revStats := cqDecode[protocol.PlayerStatsUpdateResp](t, cA.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !revStats.OK || revStats.HP != revStats.MaxHP {
		t.Fatalf("expected stats_update after revive, got %+v", revStats)
	}
}

func TestQuestsMultiObjectiveAntiDupeAndTutorialCompat(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond})
	c, sess, snap := cqEnterPlayer(t, srv, w, "dummy", "dummy", "QuestRunner", 0, 1)

	// Move to Map 301 for tutorial quests (Mooke=16, Eddie=17).
	w.handleMapChangeV2(sess, 1, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 301}))
	cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	c.drain()

	// 1. Tutorial Quest 4 compatibility + anti-dupe on 2nd completion.
	w.handleQuestAcceptV2(sess, 10, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 4, NpcID: 16}))
	q4Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q4Acc.Status != "active" || q4Acc.QuestID != 4 {
		t.Fatalf("expected tutorial quest 4 active, got %+v", q4Acc)
	}
	w.handleQuestCompleteV2(sess, 11, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 4, NpcID: 16}))
	q4Done := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q4Done.Status != "completed" || len(q4Done.RewardsGranted.Items) != 1 || q4Done.RewardsGranted.Items[0].ItemID != 4414 {
		t.Fatalf("expected tutorial quest 4 completed with item 4414, got %+v", q4Done)
	}
	c.drain()
	// Second completion attempt must do nothing (anti-dupe).
	w.handleQuestCompleteV2(sess, 12, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 4, NpcID: 16}))
	c.assertNoType(protocol.TypeQuestState, 120*time.Millisecond)

	// 2. Canonical Quest 43 (AvailibleLevel=30) rejected at low level, accepted at Lv 30.
	w.handleQuestAcceptV2(sess, 20, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 43}))
	q43Low := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q43Low.Error == "" {
		t.Fatalf("expected Quest 43 rejected below Lv 30, got %+v", q43Low)
	}

	room := w.sessionRoom(sess)
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 30
		r.syncPlayerDerivedLocked(pe)
		_ = r.store.SaveCharacter(pe.Char)
	})

	// Quest 44 requires QuestIDCondition=43 completed -> rejected before Q43 completed!
	w.handleQuestAcceptV2(sess, 21, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 44}))
	q44Pre := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q44Pre.Error == "" {
		t.Fatalf("expected Quest 44 rejected before prerequisite Quest 43 completed, got %+v", q44Pre)
	}

	// Accept & complete Q43, then accept Q44, then abandon Q44.
	w.handleQuestAcceptV2(sess, 22, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 43}))
	q43Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q43Acc.Error != "" || q43Acc.Status != "active" {
		t.Fatalf("expected Quest 43 active at Lv 30, got %+v", q43Acc)
	}
	w.handleQuestCompleteV2(sess, 23, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 43}))
	q43Done := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q43Done.Error != "" || q43Done.Status != "completed" {
		t.Fatalf("expected Quest 43 completed, got %+v", q43Done)
	}

	// Cannot abandon a completed quest.
	w.handleQuestAbandon(sess, 24, cqMustJSON(t, protocol.QuestAbandonReq{QuestID: 43}))
	q43AbandonErr := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q43AbandonErr.Error == "" {
		t.Fatalf("expected abandoning completed quest 43 to fail")
	}

	// Accept Q44 now that Q43 is completed, then abandon it.
	w.handleQuestAcceptV2(sess, 25, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 44}))
	q44Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q44Acc.Error != "" || q44Acc.Status != "active" {
		t.Fatalf("expected Quest 44 active after Q43 completed, got %+v", q44Acc)
	}
	w.handleQuestAbandon(sess, 26, cqMustJSON(t, protocol.QuestAbandonReq{QuestID: 44}))
	q44Abandon := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q44Abandon.Error != "" || q44Abandon.Status != "abandoned" {
		t.Fatalf("expected Quest 44 abandoned, got %+v", q44Abandon)
	}

	// 3. Multi-objective kill tracking via onMobKilledForQuests (Quest 55: kill 10x mob 127; prereq Q52).
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Quests[52] = &store.StoredQuest{QuestID: 52, Status: "completed", Progress: 1}
		_ = r.store.SaveCharacter(pe.Char)
	})
	w.handleQuestAcceptV2(sess, 30, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 55}))
	q55Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q55Acc.Error != "" || q55Acc.Status != "active" {
		t.Fatalf("expected Quest 55 active, got %+v", q55Acc)
	}

	// Premature completion rejected before killing 10x mob 127.
	w.handleQuestCompleteV2(sess, 31, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 55}))
	q55Early := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q55Early.Error == "" || q55Early.Status != "active" {
		t.Fatalf("expected premature Quest 55 completion rejected, got %+v", q55Early)
	}

	// Spawn 10 mobs of ID 127 and kill them via killMobLocked -> triggers onMobKilledForQuests.
	c.drain()
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		for i := 0; i < 10; i++ {
			oid := r.nextObjectID
			r.nextObjectID++
			mob := &NPCInstance{
				ObjectID:  oid,
				NpcID:     127,
				Name:      "TargetMob127",
				Role:      "mob",
				IsHostile: true,
				Alive:     true,
				Level:     30,
				HP:        1,
				MaxHP:     1,
				Exp:       10,
			}
			r.npcs[oid] = mob
			r.killMobLocked(mob, pe)
		}
	})
	snapAfterKills, _ := room.PlayerSnapshot(snap.Self.InGameID)
	if snapAfterKills.Char.Quests[55].Objectives["mob:127"] != 10 {
		t.Fatalf("expected mob:127 objective == 10, got %+v", snapAfterKills.Char.Quests[55].Objectives)
	}
	c.drain()
	w.handleQuestCompleteV2(sess, 32, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 55}))
	q55Done := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q55Done.Error != "" || q55Done.Status != "completed" {
		t.Fatalf("expected Quest 55 completed after 10 kills, got %+v", q55Done)
	}

	// 4. Multi-objective + ChoiceIndex validation + Inventory space check BEFORE granting + anti-dupe on Quest 7
	// ("To Elgaill": prereq Q5, objectives mob:64 x5 + mob:63 x5, 7 choose items).
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Quests[5] = &store.StoredQuest{QuestID: 5, Status: "completed", Progress: 1}
		_ = r.store.SaveCharacter(pe.Char)
	})
	w.handleQuestAcceptV2(sess, 40, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 7}))
	q7Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q7Acc.Error != "" || q7Acc.Status != "active" || len(q7Acc.Objectives) != 2 {
		t.Fatalf("expected Quest 7 active with 2 objectives, got %+v", q7Acc)
	}

	// Complete both multi-mob objectives (5x mob 64 + 5x mob 63) via killMobLocked.
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		for _, mobID := range []int{64, 63} {
			for i := 0; i < 5; i++ {
				oid := r.nextObjectID
				r.nextObjectID++
				mob := &NPCInstance{
					ObjectID: oid, NpcID: mobID, Name: "MultiObjMob", Role: "mob",
					IsHostile: true, Alive: true, Level: 5, HP: 1, MaxHP: 1, Exp: 5,
				}
				r.npcs[oid] = mob
				r.killMobLocked(mob, pe)
			}
		}
	})
	c.drain()

	// Out-of-bounds ChoiceIndex rejected.
	w.handleQuestCompleteV2(sess, 41, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 7, ChoiceIndex: 99}))
	q7BadIdx := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q7BadIdx.Error == "" || q7BadIdx.Status != "active" {
		t.Fatalf("expected out-of-bounds ChoiceIndex rejected, got %+v", q7BadIdx)
	}

	// Fill all 100 Equip bag slots -> must reject BEFORE completing quest!
	var savedItems []store.ItemInstance
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		savedItems = append([]store.ItemInstance(nil), pe.Char.Items...)
		for slot := 0; slot < cqMaxEquipBagSlots; slot++ {
			if cqFindFreeSlot(pe.Char.Items, store.ContainerEquip, cqMaxEquipBagSlots) < 0 {
				break
			}
			pe.Char.Items = append(pe.Char.Items, store.ItemInstance{
				ItemID:    71,
				Container: store.ContainerEquip,
				Slot:      cqFindFreeSlot(pe.Char.Items, store.ContainerEquip, cqMaxEquipBagSlots),
				Count:     1,
			})
		}
	})
	w.handleQuestCompleteV2(sess, 42, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 7, ChoiceIndex: 2}))
	q7Full := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q7Full.Error == "" || q7Full.Status != "active" {
		t.Fatalf("expected Quest 7 rejected when Equip bag is full, got %+v", q7Full)
	}

	// Restore inventory -> ChoiceIndex=2 (item 151 Short Staff) succeeds!
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Items = savedItems
		pe.Char.SyncLegacyViews()
	})
	c.drain()
	w.handleQuestCompleteV2(sess, 43, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 7, ChoiceIndex: 2}))
	q7OK := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q7OK.Error != "" || q7OK.Status != "completed" || len(q7OK.RewardsGranted.Items) != 1 || q7OK.RewardsGranted.Items[0].ItemID != 151 {
		t.Fatalf("expected Quest 7 completed with chosen item 151, got %+v", q7OK)
	}
	c.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
	c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)

	// Anti-dupe: 2nd completion of Quest 7 MUST be rejected!
	w.handleQuestCompleteV2(sess, 44, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 7, ChoiceIndex: 2}))
	q7Dupe := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q7Dupe.Error == "" {
		t.Fatalf("expected duplicate completion of Quest 7 rejected, got %+v", q7Dupe)
	}

	persisted, _ := st.GetCharacterByName(sess.Account().ID, "QuestRunner")
	if persisted.Quests[7] == nil || persisted.Quests[7].Status != "completed" {
		t.Fatalf("expected Quest 7 persisted as completed in SQLite")
	}
}

func TestJobChangeClassicAndAntiP2W(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond})
	c, sess, _ := cqEnterPlayer(t, srv, w, "dummy", "dummy", "ScoutAce", 0, 4) // Scout (4)

	room := w.sessionRoom(sess)

	// 1. Job4 (27 Sharpshooter) unconditionally blocked (anti-P2W).
	w.handleJobChange(sess, 1, cqMustJSON(t, protocol.JobChangeReq{TargetTier: 4, TargetJobID: 27}))
	j4Err := cqDecode[protocol.JobChangedResp](t, c.expectType(protocol.TypeJobChanged, 2*time.Second))
	if j4Err.OK || j4Err.Error == "" {
		t.Fatalf("expected Job4 blocked, got %+v", j4Err)
	}

	// 2. Job2 before Lv 30 rejected.
	w.handleJobChange(sess, 2, cqMustJSON(t, protocol.JobChangeReq{TargetTier: 2, TargetJobID: 11}))
	j2Low := cqDecode[protocol.JobChangedResp](t, c.expectType(protocol.TypeJobChanged, 2*time.Second))
	if j2Low.OK || j2Low.Error == "" {
		t.Fatalf("expected Job2 below Lv 30 rejected, got %+v", j2Low)
	}

	// Set Lv 30 without finish quest 58 -> still rejected.
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 30
		r.syncPlayerDerivedLocked(pe)
		_ = r.store.SaveCharacter(pe.Char)
	})
	w.handleJobChange(sess, 3, cqMustJSON(t, protocol.JobChangeReq{TargetTier: 2, TargetJobID: 11}))
	j2NoQ := cqDecode[protocol.JobChangedResp](t, c.expectType(protocol.TypeJobChanged, 2*time.Second))
	if j2NoQ.OK || j2NoQ.Error == "" {
		t.Fatalf("expected Job2 without quest 58 rejected, got %+v", j2NoQ)
	}

	// Complete quest 58 -> wrong branch (5 Warrior) rejected, right branch (11 Archer) succeeds!
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Quests[58] = &store.StoredQuest{QuestID: 58, Status: "completed", Progress: 1}
		_ = r.store.SaveCharacter(pe.Char)
	})
	w.handleJobChange(sess, 4, cqMustJSON(t, protocol.JobChangeReq{TargetTier: 2, TargetJobID: 5}))
	j2Wrong := cqDecode[protocol.JobChangedResp](t, c.expectType(protocol.TypeJobChanged, 2*time.Second))
	if j2Wrong.OK {
		t.Fatalf("expected wrong branch Warrior for Scout rejected, got %+v", j2Wrong)
	}

	w.handleJobChange(sess, 5, cqMustJSON(t, protocol.JobChangeReq{TargetTier: 2, TargetJobID: 11}))
	j2OK := cqDecode[protocol.JobChangedResp](t, c.expectType(protocol.TypeJobChanged, 2*time.Second))
	if !j2OK.OK || j2OK.JobTier != 2 || j2OK.JobID != 11 || j2OK.JobName != "Archer" {
		t.Fatalf("expected Job2 Archer advancement, got %+v", j2OK)
	}
	c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)

	// 3. Job3: Lv 60 + quest 516 -> Archer(11) cannot become Gunslinger(19), MUST become Ranger(20)!
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 60
		pe.Char.Quests[516] = &store.StoredQuest{QuestID: 516, Status: "completed", Progress: 1}
		r.syncPlayerDerivedLocked(pe)
		_ = r.store.SaveCharacter(pe.Char)
	})
	w.handleJobChange(sess, 6, cqMustJSON(t, protocol.JobChangeReq{TargetTier: 3, TargetJobID: 19}))
	j3Wrong := cqDecode[protocol.JobChangedResp](t, c.expectType(protocol.TypeJobChanged, 2*time.Second))
	if j3Wrong.OK {
		t.Fatalf("expected Archer(11)->Gunslinger(19) rejected (canonical is 20 Ranger), got %+v", j3Wrong)
	}

	w.handleJobChange(sess, 7, cqMustJSON(t, protocol.JobChangeReq{TargetTier: 3, TargetJobID: 20}))
	j3OK := cqDecode[protocol.JobChangedResp](t, c.expectType(protocol.TypeJobChanged, 2*time.Second))
	if !j3OK.OK || j3OK.JobTier != 3 || j3OK.JobID != 20 || j3OK.JobName != "Ranger" {
		t.Fatalf("expected Job3 Ranger advancement, got %+v", j3OK)
	}
	c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)

	// Verify persistence in SQLite.
	persisted, _ := st.GetCharacterByName(sess.Account().ID, "ScoutAce")
	if persisted.JobTier != 3 || persisted.Job2ID != 11 || persisted.Job3ID != 20 {
		t.Fatalf("expected persisted JobTier=3 Job2=11 Job3=20, got tier=%d j2=%d j3=%d", persisted.JobTier, persisted.Job2ID, persisted.Job3ID)
	}
}

func TestPTMissionsAcceptCompleteAndAntiDupe(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond})
	c, sess, _ := cqEnterPlayer(t, srv, w, "dummy", "dummy", "PTWorker", 0, 1)

	// PT Mission 1 requires Lv 69 -> rejected at Lv 1.
	w.handlePTMissionAccept(sess, 1, cqMustJSON(t, protocol.PTMissionAcceptReq{MissionID: 1}))
	lowResp := cqDecode[protocol.PTMissionUpdateResp](t, c.expectType(protocol.TypePTMissionUpdate, 2*time.Second))
	if lowResp.OK || lowResp.Error == "" {
		t.Fatalf("expected PT mission 1 rejected below Lv 69, got %+v", lowResp)
	}

	room := w.sessionRoom(sess)
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 70
		r.syncPlayerDerivedLocked(pe)
		_ = r.store.SaveCharacter(pe.Char)
	})

	// Accept PT Mission 1.
	w.handlePTMissionAccept(sess, 2, cqMustJSON(t, protocol.PTMissionAcceptReq{MissionID: 1}))
	accResp := cqDecode[protocol.PTMissionUpdateResp](t, c.expectType(protocol.TypePTMissionUpdate, 2*time.Second))
	if !accResp.OK || accResp.Mission == nil || accResp.Mission.Status != "active" {
		t.Fatalf("expected PT mission 1 active, got %+v", accResp)
	}

	// Completing without required pages (5346..5351 x10) fails.
	w.handlePTMissionComplete(sess, 3, cqMustJSON(t, protocol.PTMissionCompleteReq{MissionID: 1}))
	missingResp := cqDecode[protocol.PTMissionUpdateResp](t, c.expectType(protocol.TypePTMissionUpdate, 2*time.Second))
	if missingResp.OK || missingResp.Error == "" {
		t.Fatalf("expected PT mission 1 rejected without required items, got %+v", missingResp)
	}

	// Provide all required items from canonical PTMissionDef(1).
	def, ok := w.gameData.GetPTMission(1)
	if !ok || def == nil {
		t.Fatalf("expected PT mission 1 in catalog")
	}
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		var reqStacks []protocol.ItemStack
		for _, it := range def.ItemsRequired {
			reqStacks = append(reqStacks, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount})
		}
		if err := cqApplyItemChanges(pe.Char, nil, reqStacks, r.gameData); err != nil {
			t.Fatalf("grant PT req items: %v", err)
		}
		_ = r.store.SaveCharacter(pe.Char)
	})

	// Complete PT Mission 1 -> consumes pages, grants reward books + Zed + EXP.
	w.handlePTMissionComplete(sess, 4, cqMustJSON(t, protocol.PTMissionCompleteReq{MissionID: 1}))
	doneResp := cqDecode[protocol.PTMissionUpdateResp](t, c.expectType(protocol.TypePTMissionUpdate, 2*time.Second))
	if !doneResp.OK || doneResp.Mission == nil || doneResp.Mission.Status != "completed" || doneResp.RewardsGranted == nil || doneResp.RewardsGranted.Zed != def.Zed {
		t.Fatalf("expected PT mission 1 completed with rewards, got %+v", doneResp)
	}
	c.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
	c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)

	// Anti-dupe: second completion rejected.
	w.handlePTMissionComplete(sess, 5, cqMustJSON(t, protocol.PTMissionCompleteReq{MissionID: 1}))
	dupeResp := cqDecode[protocol.PTMissionUpdateResp](t, c.expectType(protocol.TypePTMissionUpdate, 2*time.Second))
	if dupeResp.OK || dupeResp.Error == "" {
		t.Fatalf("expected duplicate PT mission 1 completion rejected, got %+v", dupeResp)
	}

	storedList, err := st.ListPTMissions(sess.CharID())
	if err != nil || len(storedList) != 1 || storedList[0].Status != "completed" {
		t.Fatalf("expected PT mission 1 persisted as completed, got %+v (err=%v)", storedList, err)
	}
}

func TestMissionMapsIsolationNoRespawnAndAutoDestroyNoLeak(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond, RespawnOverride: 50 * time.Millisecond})
	cA, sessA, snapA := cqEnterPlayer(t, srv, w, "dummy", "dummy", "SoloA", 0, 1)
	cB, sessB, snapB := cqEnterPlayer(t, srv, w, "wk3r", "wk3r", "SoloB", 0, 2)

	baselineGoroutines := runtime.NumGoroutine()
	mm := w.missionMaps()

	// 1. QuestIDCondition enforced: entering Mission Map 11 requiring Quest 44 fails when player lacks Q44.
	if _, err := mm.EnterMissionMap(sessA, 1, 11, 44); err == nil {
		t.Fatalf("expected Mission Map 11 entry rejected without Quest 44")
	}

	// Give Quest 44 active to both A and B.
	w.sessionRoom(sessA).runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		peA.Char.Quests[44] = &store.StoredQuest{QuestID: 44, Status: "active"}
		peB, _ := r.getPlayerBySession(sessB)
		peB.Char.Quests[44] = &store.StoredQuest{QuestID: 44, Status: "active"}
	})

	// 2. Solo isolation: A and B (partyID=0) get two separate isolated instances!
	instA, err := mm.EnterMissionMap(sessA, 2, 11, 44)
	if err != nil || instA == nil || !instA.IsInstance {
		t.Fatalf("expected solo instance A for Mission Map 11, got room=%v err=%v", instA, err)
	}
	cqDecode[protocol.MapChangedResp](t, cA.expectType(protocol.TypeMapChanged, 2*time.Second))

	instB, err := mm.EnterMissionMap(sessB, 2, 11, 44)
	if err != nil || instB == nil || !instB.IsInstance {
		t.Fatalf("expected solo instance B for Mission Map 11, got room=%v err=%v", instB, err)
	}
	cqDecode[protocol.MapChangedResp](t, cB.expectType(protocol.TypeMapChanged, 2*time.Second))

	if instA == instB || instA.InstanceKey == instB.InstanceKey {
		t.Fatalf("expected solo players to receive distinct instances, got same key=%q", instA.InstanceKey)
	}
	if mm.ActiveInstanceCount() != 2 {
		t.Fatalf("expected 2 active mission instances, got %d", mm.ActiveInstanceCount())
	}

	// 3. Zero mob respawn inside [Mission Map].
	var mobOID int
	instA.runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		oid := r.nextObjectID
		r.nextObjectID++
		mob := &NPCInstance{
			ObjectID:       oid,
			NpcID:          20,
			Name:           "MissionMob",
			Role:           "mob",
			IsHostile:      true,
			Alive:          true,
			Level:          5,
			SpawnX:         150,
			SpawnY:         400,
			X:              150,
			Y:              400,
			HP:             1,
			MaxHP:          1,
			Exp:            10,
			RespawnSeconds: 1,
		}
		r.npcs[oid] = mob
		mobOID = oid
		r.killMobLocked(mob, peA)
	})
	instA.TickAt(time.Now().Add(2 * time.Hour))
	for _, n := range instA.NPCsSnapshot() {
		if n.ObjectID == mobOID && n.Alive {
			t.Fatalf("expected mob inside [Mission Map] to NEVER respawn")
		}
	}

	// 4. Exiting solo instances auto-destroys BOTH rooms and stops their goroutines cleanly.
	keyA, keyB := instA.InstanceKey, instB.InstanceKey
	w.handleMapChangeV2(sessA, 3, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 300}))
	cqDecode[protocol.MapChangedResp](t, cA.expectType(protocol.TypeMapChanged, 2*time.Second))

	w.handleMapChangeV2(sessB, 3, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 300}))
	cqDecode[protocol.MapChangedResp](t, cB.expectType(protocol.TypeMapChanged, 2*time.Second))

	select {
	case <-instA.doneCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("instance A goroutine did not stop after last player left")
	}
	select {
	case <-instB.doneCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("instance B goroutine did not stop after last player left")
	}
	if mm.ActiveInstanceCount() != 0 || mm.HasInstance(keyA) || mm.HasInstance(keyB) {
		t.Fatalf("expected 0 active instances after both solo players exited, got %d", mm.ActiveInstanceCount())
	}

	// 5. Party sharing: A and B in PartyID=77 share ONE single instance; destroying only when last leaves/disconnects!
	room300 := w.Room(300)
	room300.setPlayerParty(sessA, 77)
	room300.setPlayerParty(sessB, 77)

	partyInstA, err := mm.EnterMissionMap(sessA, 4, 11, 44)
	if err != nil {
		t.Fatalf("party member A enter mission map: %v", err)
	}
	cqDecode[protocol.MapChangedResp](t, cA.expectType(protocol.TypeMapChanged, 2*time.Second))

	partyInstB, err := mm.EnterMissionMap(sessB, 4, 11, 44)
	if err != nil {
		t.Fatalf("party member B enter mission map: %v", err)
	}
	mapPartyB := cqDecode[protocol.MapChangedResp](t, cB.expectType(protocol.TypeMapChanged, 2*time.Second))

	if partyInstA != partyInstB {
		t.Fatalf("expected party members to share ONE mission instance, got %q vs %q", partyInstA.InstanceKey, partyInstB.InstanceKey)
	}
	if len(mapPartyB.Players) != 1 || mapPartyB.Players[0].InGameID != snapA.Self.InGameID {
		t.Fatalf("expected B to see teammate A inside shared mission instance, got %+v", mapPartyB.Players)
	}
	partyKey := partyInstA.InstanceKey

	// Member A leaves -> instance stays alive because B is still inside!
	w.handleMapChangeV2(sessA, 5, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 300}))
	cqDecode[protocol.MapChangedResp](t, cA.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !mm.HasInstance(partyKey) || mm.ActiveInstanceCount() != 1 {
		t.Fatalf("expected party instance to remain alive while member B (inGameID=%d) is still inside", snapB.Self.InGameID)
	}

	// Last member B disconnects -> instance automatically destroyed, goroutine stopped cleanly!
	_ = cB.conn.Close()
	<-cB.closed

	select {
	case <-partyInstA.doneCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("party instance goroutine did not stop after last member disconnected")
	}
	if mm.ActiveInstanceCount() != 0 || mm.HasInstance(partyKey) {
		t.Fatalf("expected party instance cleaned up after last member disconnected, active=%d", mm.ActiveInstanceCount())
	}

	// Verify no leaked goroutines (allowing small GC/runtime margin).
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baselineGoroutines+2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := runtime.NumGoroutine(); got > baselineGoroutines+2 {
		t.Fatalf("possible goroutine leak after mission map cleanup: baseline=%d now=%d", baselineGoroutines, got)
	}
}
