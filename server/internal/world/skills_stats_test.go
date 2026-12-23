package world

import (
	"strings"
	"testing"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func TestSkillsPrereqMaxLevelAndPassiveDerived(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond})
	c, sess, _ := cqEnterPlayer(t, srv, w, "dummy", "dummy", "SkillTreeHero", 0, 1) // Swordsman

	room := w.sessionRoom(sess)
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 15
		pe.Char.SkillPoints = 10
		r.syncPlayerDerivedLocked(pe)
		_ = r.store.SaveCharacter(pe.Char)
	})
	c.drain()

	// 1. Learning 585 (Ruptura de Chamas) without prereq 10 (Espada Flamejante) must fail and preserve SP=10.
	w.handlePlayerAllocSkill(sess, 100, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 585}))
	prereqFail := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if prereqFail.OK || prereqFail.SkillPoints != 10 || prereqFail.Error == "" {
		t.Fatalf("expected prereq rejection for skill 585 preserving SP=10, got %+v", prereqFail)
	}

	// 2. Learn prereq 10 (Espada Flamejante) -> SP 10->9, then 585 (Ruptura de Chamas) -> SP 9->8.
	w.handlePlayerAllocSkill(sess, 101, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 10}))
	ok10 := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !ok10.OK || ok10.SkillPoints != 9 {
		t.Fatalf("expected skill 10 learned (SP=9), got %+v", ok10)
	}

	w.handlePlayerAllocSkill(sess, 102, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 585}))
	ok585 := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !ok585.OK || ok585.SkillPoints != 8 {
		t.Fatalf("expected skill 585 learned after prereq 10 (SP=8), got %+v", ok585)
	}

	// 3. Learning passive 567 (Maestria em Armas) must increase Derived.Melee.
	meleeBefore := ok585.Derived.Melee
	w.handlePlayerAllocSkill(sess, 103, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 567}))
	okPassive := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !okPassive.OK || okPassive.Derived.Melee <= meleeBefore {
		t.Fatalf("expected passive 567 to increase Derived.Melee (before=%d, after=%d), resp=%+v",
			meleeBefore, okPassive.Derived.Melee, okPassive)
	}

	// 4. Max-level enforcement: set skill 10 to its MaxLevel (12) and verify allocation rejected.
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Skills[10] = 12
		pe.Char.SkillPoints = 3
		_ = r.store.SaveCharacterSkills(pe.Char.CharID, pe.Char.Skills)
	})
	w.handlePlayerAllocSkill(sess, 104, cqMustJSON(t, protocol.PlayerAllocSkillReq{SkillID: 10}))
	maxFail := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if maxFail.OK || maxFail.SkillPoints != 3 {
		t.Fatalf("expected max level rejection for skill 10 preserving SP=3, got %+v", maxFail)
	}

	// Verify SQLite persistence of skills 10, 585, 567.
	persisted, ok := st.GetCharacterByName(sess.Account().ID, "SkillTreeHero")
	if !ok || persisted.Skills[10] != 12 || persisted.Skills[585] != 1 || persisted.Skills[567] != 1 {
		t.Fatalf("unexpected persisted skills in SQLite: %+v", persisted.Skills)
	}
}

func TestSkillsStarterLevel1AoEAndBuffBroadcast(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond})
	cA, sessA, snapA := cqEnterPlayer(t, srv, w, "dummy", "dummy", "Lv1Blade", 0, 1) // Swordsman Lv 1, SP 0
	cB, sessB, _ := cqEnterPlayer(t, srv, w, "wk3r", "wk3r", "WatcherMage", 0, 2)

	// Move both to Map 301 (has Scarecrows).
	w.handleMapChangeV2(sessA, 1, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 301}))
	mapA := cqDecode[protocol.MapChangedResp](t, cA.expectType(protocol.TypeMapChanged, 2*time.Second))
	w.handleMapChangeV2(sessB, 1, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 301}))
	cqDecode[protocol.MapChangedResp](t, cB.expectType(protocol.TypeMapChanged, 2*time.Second))

	// Position player A directly in front of the first two Scarecrows so AoE & directional cast hit them.
	room := w.sessionRoom(sessA)
	var mob1X, mob1Y float64
	var mobCount int
	room.runLocked(func(r *MapRoom) {
		for _, inst := range r.npcs {
			if inst.IsHostile && inst.Alive {
				if mobCount == 0 {
					mob1X, mob1Y = inst.X, inst.Y
				} else if mobCount == 1 {
					inst.X = mob1X + 45
					inst.Y = mob1Y
				}
				mobCount++
			}
		}
		peA, _ := r.getPlayerBySession(sessA)
		peA.Char.X = mob1X - 40
		peA.Char.Y = mob1Y
		peA.Facing = 1
	})
	if mobCount < 1 || len(mapA.NPCs) == 0 {
		t.Fatalf("expected hostile mobs in Map 301")
	}

	cA.drain()
	cB.drain()

	// 1. Level-1 character with 0 SP can cast their starter class skill (10 = Espada Flamejante) without target_object_id!
	w.handlePlayerSkill(sessA, 200, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:   snapA.Self.InGameID,
		SkillID:    StarterClassSkillID(1),
		SkillLevel: 1,
		Facing:     1,
	}))
	dmgEv := cqDecode[protocol.MobDamaged](t, cA.expectType(protocol.TypeMobDamaged, 2*time.Second))
	if dmgEv.Damage <= 0 || dmgEv.AttackerInGameID != snapA.Self.InGameID {
		t.Fatalf("expected starter skill 10 auto-target damage, got %+v", dmgEv)
	}
	castEv := cqDecode[protocol.PlayerSkill](t, cA.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if castEv.Error != "" || castEv.SkillID != 10 || castEv.TargetObjectID == 0 {
		t.Fatalf("expected starter skill 10 cast success with resolved target, got %+v", castEv)
	}
	obsEv := cqDecode[protocol.PlayerSkill](t, cB.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if obsEv.SkillID != 10 || obsEv.InGameID != snapA.Self.InGameID {
		t.Fatalf("expected observer to receive starter skill broadcast, got %+v", obsEv)
	}

	// 2. AoE cast: teach 585 (Ruptura de Chamas, maxTargets=3) and verify multiple mobs damaged in one cast.
	room.runLocked(func(r *MapRoom) {
		peA, _ := r.getPlayerBySession(sessA)
		peA.Char.Level = 20
		peA.Char.MP = peA.Char.MaxMP
		peA.Char.Skills[10] = 1
		peA.Char.Skills[585] = 1
		peA.Char.Skills[568] = 1
		peA.Char.Skills[569] = 1
		for _, inst := range r.npcs {
			if inst.IsHostile {
				inst.Alive = true
				inst.HP = 500
				inst.MaxHP = 500
			}
		}
	})
	cA.drain()
	cB.drain()

	w.handlePlayerSkill(sessA, 201, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:   snapA.Self.InGameID,
		SkillID:    585,
		SkillLevel: 1,
		Facing:     1,
	}))
	hitOIDs := map[int]bool{}
	for i := 0; i < min(2, mobCount); i++ {
		d := cqDecode[protocol.MobDamaged](t, cA.expectType(protocol.TypeMobDamaged, 2*time.Second))
		hitOIDs[d.ObjectID] = true
	}
	if mobCount >= 2 && len(hitOIDs) < 2 {
		t.Fatalf("expected AoE skill 585 to hit >=2 distinct mobs, got %v", hitOIDs)
	}
	aoeResp := cqDecode[protocol.PlayerSkill](t, cA.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if aoeResp.Error != "" || aoeResp.SkillID != 585 {
		t.Fatalf("expected AoE skill 585 success, got %+v", aoeResp)
	}

	// 3. Buff skill cast: 568 (Defesa) must emit player.buff_update to both caster and observer with positive TTL.
	cA.drain()
	cB.drain()
	w.handlePlayerSkill(sessA, 202, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:   snapA.Self.InGameID,
		SkillID:    568,
		SkillLevel: 1,
		Facing:     1,
	}))
	buffSelf := cqDecode[protocol.PlayerBuffUpdate](t, cA.expectType(protocol.TypePlayerBuffUpdate, 2*time.Second))
	if buffSelf.Action != "applied" || buffSelf.Buff == nil || buffSelf.Buff.SkillID != 568 || buffSelf.Buff.DurationMs <= 0 {
		t.Fatalf("expected Defesa buff applied with positive duration, got %+v", buffSelf)
	}
	buffObs := cqDecode[protocol.PlayerBuffUpdate](t, cB.expectType(protocol.TypePlayerBuffUpdate, 2*time.Second))
	if buffObs.InGameID != snapA.Self.InGameID || buffObs.Buff == nil || buffObs.Buff.SkillID != 568 {
		t.Fatalf("expected observer to receive Defesa buff broadcast, got %+v", buffObs)
	}
}

func TestParity2010_MageSkill573MultiTargetAndCadence(t *testing.T) {
	// 1. Verify canonical 2010 basic attack cadence for Mage (~930ms interval, ~365ms impact delay).
	mageCad := data.BasicAttackCadenceForClass(2)
	if mageCad.Interval != 930*time.Millisecond || mageCad.ImpactDelay != 365*time.Millisecond {
		t.Fatalf("unexpected Mage basic attack cadence: %+v", mageCad)
	}

	// 2. Verify optional server-side basic-attack cadence enforcement throttles rapid-fire hits.
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond, EnforceAttackCadence: true})
	cMage, sessMage, snapMage := cqEnterPlayer(t, srv, w, "dummy", "dummy", "BoltMage", 0, 2) // Mage

	w.handleMapChangeV2(sessMage, 1, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 301}))
	cqDecode[protocol.MapChangedResp](t, cMage.expectType(protocol.TypeMapChanged, 2*time.Second))

	room := w.sessionRoom(sessMage)
	var oidA, oidB int
	room.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sessMage)
		pe.Char.Level = 2
		pe.Char.Stats = data.BaseStatsForClass(2)
		pe.Char.Stats.Int = 17
		pe.Char.Stats.Wis = 13
		pe.Char.Skills[573] = 2 // Shooting Star Lv 2
		r.syncPlayerDerivedLocked(pe)
		pe.Char.HP = pe.Char.MaxHP
		pe.Char.MP = pe.Char.MaxMP
		pe.Char.X = 1959
		pe.Char.Y = 670
		pe.Facing = 1

		// Place 2 Scarecrows along forward projectile path matching 2010 capture (#0718..#0727: x=2075 & x=2332, y=554).
		placed := 0
		for _, inst := range r.npcs {
			if !inst.IsHostile {
				continue
			}
			if placed == 0 {
				inst.Alive = true
				inst.HP = 500
				inst.MaxHP = 500
				inst.X = 2075
				inst.Y = 554
				oidA = inst.ObjectID
				placed++
			} else if placed == 1 {
				inst.Alive = true
				inst.HP = 500
				inst.MaxHP = 500
				inst.X = 2332
				inst.Y = 554
				oidB = inst.ObjectID
				placed++
			} else {
				inst.Alive = false
				inst.RespawnAt = time.Now().Add(time.Hour)
			}
		}
	})
	if oidA == 0 || oidB == 0 {
		t.Fatalf("expected at least 2 Scarecrows on Map 301")
	}

	cMage.drain()
	// First basic hit succeeds immediately; second immediate hit (< 930ms-80ms) is throttled.
	room.HandleMobDamage(snapMage.Self.InGameID, 10, protocol.MobDamageReq{ObjectID: oidA, SkillID: 0})
	firstHit := cqDecode[protocol.MobDamaged](t, cMage.expectType(protocol.TypeMobDamaged, 2*time.Second))
	if firstHit.ObjectID != oidA || firstHit.Damage <= 0 {
		t.Fatalf("expected first basic hit to land, got %+v", firstHit)
	}
	room.HandleMobDamage(snapMage.Self.InGameID, 11, protocol.MobDamageReq{ObjectID: oidA, SkillID: 0})
	cMage.assertNoType(protocol.TypeMobDamaged, 120*time.Millisecond)

	// 3. Skill 573 (Shooting Star / Estrela Cadente, Lv 2): 2 MP cost, 1000ms cooldown, hits BOTH Scarecrows along path.
	w.handlePlayerSkill(sessMage, 20, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:   snapMage.Self.InGameID,
		SkillID:    573,
		SkillLevel: 2,
		Facing:     1,
	}))
	hitOIDs := map[int]bool{}
	for i := 0; i < 2; i++ {
		d := cqDecode[protocol.MobDamaged](t, cMage.expectType(protocol.TypeMobDamaged, 2*time.Second))
		hitOIDs[d.ObjectID] = true
	}
	if !hitOIDs[oidA] || !hitOIDs[oidB] {
		t.Fatalf("expected Skill 573 to pierce and hit both Scarecrows (%d at x=2075 and %d at x=2332), got %v", oidA, oidB, hitOIDs)
	}
	castResp := cqDecode[protocol.PlayerSkill](t, cMage.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if castResp.Error != "" || castResp.SkillID != 573 || castResp.MP != 76 || castResp.MaxMP != 78 {
		t.Fatalf("expected Skill 573 Lv2 cast success spending 2 MP (78->76), got %+v", castResp)
	}

	// Immediate recast within 1000ms cooldown must be rejected.
	cMage.drain()
	w.handlePlayerSkill(sessMage, 21, cqMustJSON(t, protocol.PlayerSkill{
		InGameID:   snapMage.Self.InGameID,
		SkillID:    573,
		SkillLevel: 2,
		Facing:     1,
	}))
	cdResp := cqDecode[protocol.PlayerSkill](t, cMage.expectType(protocol.TypePlayerSkill, 2*time.Second))
	if cdResp.Error == "" {
		t.Fatalf("expected Skill 573 immediate recast rejected by 1000ms cooldown, got %+v", cdResp)
	}
}

func TestParity2010_MageStatAllocationAndTutorialQuests1To3(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: 20 * time.Millisecond})

	// 1. Canonical Map 300/301/302 display names (PT-BR 2010 parity).
	wantNames := map[int]string{
		300: "Tutorial",
		301: "Casa de Mooke",
		302: "Campo de Treinamento",
	}
	for mid, want := range wantNames {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil {
			t.Fatalf("LoadMap(%d) failed: ok=%v err=%v", mid, ok, err)
		}
		if md.Name != want {
			t.Fatalf("map %d name = %q, want %q", mid, md.Name, want)
		}
	}

	// 2. Enter as Lv 1 Mage -> move to Map 301 (Casa de Mooke).
	c, sess, snap := cqEnterPlayer(t, srv, w, "dummy", "dummy", "ElgaleMage", 0, 2)
	if snap.MapName != "Tutorial" {
		t.Fatalf("expected map 300 snapshot MapName=%q, got %q", "Tutorial", snap.MapName)
	}
	w.handleMapChangeV2(sess, 1, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 301}))
	mc301 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc301.MapName != "Casa de Mooke" {
		t.Fatalf("expected map 301 MapName=%q, got %q", "Casa de Mooke", mc301.MapName)
	}
	c.drain()

	// 3. Quest #1 (Mooke 16): instant talk turn-in -> 200 Zed, 4 EXP (4/6 = 66.67%, stays Lv 1).
	w.handleQuestAcceptV2(sess, 10, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 1, NpcID: 16}))
	q1Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q1Acc.Status != "active" {
		t.Fatalf("Q1 accept failed: %+v", q1Acc)
	}
	w.handleQuestCompleteV2(sess, 11, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 1, NpcID: 16}))
	q1Comp := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q1Comp.Status != "completed" || q1Comp.RewardsGranted.Zed != 200 || q1Comp.RewardsGranted.Exp != 4 {
		t.Fatalf("unexpected Q1 completion rewards: %+v", q1Comp)
	}
	q1Exp := cqDecode[protocol.PlayerExp](t, c.expectType(protocol.TypePlayerExp, 2*time.Second))
	if q1Exp.Level != 1 || q1Exp.Exp != 4 || q1Exp.MaxExp != 6 || q1Exp.LeveledUp || q1Exp.Zed != 200 {
		t.Fatalf("expected Lv 1 with 4/6 EXP (66.67%%) and 200 Zed after Q1, got %+v", q1Exp)
	}
	c.drain()

	// 4. Quest #2 (Eddie 17): 3 Scarecrows -> 300 Zed, 4 EXP -> Lv 2 (2/15 = 13.33%), HP 75 / MP 71, +5 BonusStats, 10x 380 + 10x 381.
	w.handleQuestAcceptV2(sess, 12, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 2, NpcID: 17}))
	cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	room301 := w.sessionRoom(sess)
	room301.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Quests[2].Progress = 3
	})
	w.handleQuestCompleteV2(sess, 13, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 2, NpcID: 17}))
	q2Comp := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q2Comp.Status != "completed" || q2Comp.RewardsGranted.Zed != 300 || q2Comp.RewardsGranted.Exp != 4 || len(q2Comp.RewardsGranted.Items) != 2 {
		t.Fatalf("unexpected Q2 completion: %+v", q2Comp)
	}
	q2Exp := cqDecode[protocol.PlayerExp](t, c.expectType(protocol.TypePlayerExp, 2*time.Second))
	if q2Exp.Level != 2 || q2Exp.Exp != 2 || q2Exp.MaxExp != 15 || !q2Exp.LeveledUp || q2Exp.Zed != 500 {
		t.Fatalf("expected Lv 2 (2/15 = 13.33%%) and 500 Zed after Q2, got %+v", q2Exp)
	}
	q2Stats := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if q2Stats.MaxHP != 75 || q2Stats.HP != 75 || q2Stats.MaxMP != 71 || q2Stats.MP != 71 || q2Stats.BonusStats != 5 || q2Stats.SkillPoints != 2 {
		t.Fatalf("expected Lv 2 Mage HP=75/75 MP=71/71 BonusStats=5 SP=2, got %+v", q2Stats)
	}
	c.drain()

	// 5. Stat allocation parity (#0604..#0618): INT 14->17, WIS 11->12->13 => MaxMP 71->75->78 live!
	for i := 0; i < 3; i++ {
		w.handlePlayerAllocStat(sess, 20+i, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: protocol.StatIndexInt, Amount: 1}))
		stInt := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
		if !stInt.OK || stInt.MaxMP != 71 {
			t.Fatalf("INT alloc #%d unexpected: %+v", i+1, stInt)
		}
	}
	w.handlePlayerAllocStat(sess, 23, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: protocol.StatIndexWis, Amount: 1}))
	stWis12 := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !stWis12.OK || stWis12.Stats.Wis != 12 || stWis12.MaxMP != 75 || stWis12.BonusStats != 1 {
		t.Fatalf("expected WIS=12 -> MaxMP=75 live, got %+v", stWis12)
	}
	w.handlePlayerAllocStat(sess, 24, cqMustJSON(t, protocol.PlayerAllocStatReq{StatIndex: protocol.StatIndexWis, Amount: 1}))
	stWis13 := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if !stWis13.OK || stWis13.Stats.Wis != 13 || stWis13.MaxMP != 78 || stWis13.BonusStats != 0 {
		t.Fatalf("expected WIS=13 -> MaxMP=78 live, got %+v", stWis13)
	}
	c.drain()

	// 6. Move to Map 302 (Campo de Treinamento), accept Q3 (Robby 524), buy 1x 4413 from Jena (529, 20 Zed!), complete Q3 -> Lv 3 HP 87 / MP 94 & 4413 consumed cleanly (zero 3883).
	w.handleMapChangeV2(sess, 30, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 302}))
	mc302 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc302.MapName != "Campo de Treinamento" {
		t.Fatalf("expected map 302 MapName=%q, got %q", "Campo de Treinamento", mc302.MapName)
	}
	c.drain()

	w.handleQuestAcceptV2(sess, 31, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 3, NpcID: 524}))
	cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))

	w.handleShopBuy(sess, 32, cqMustJSON(t, protocol.ShopBuyReq{NpcID: 529, ShopIndex: 0, Quantity: 1}))
	buyInv := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !buyInv.OK || buyInv.Zed != 480 {
		t.Fatalf("expected Jena (529) buy 1x 4413 to cost 20 Zed (500->480), got %+v", buyInv)
	}
	q3Prog := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q3Prog.QuestID != 3 || q3Prog.Status != "active" || q3Prog.Progress != 1 || len(q3Prog.Objectives) == 0 || q3Prog.Objectives[0].TargetName == "" {
		t.Fatalf("expected incremental Q3 quest.state on buying 4413, got %+v", q3Prog)
	}

	w.handleQuestCompleteV2(sess, 33, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 3, NpcID: 524}))
	q3Comp := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q3Comp.Status != "completed" {
		t.Fatalf("Q3 complete failed: %+v", q3Comp)
	}
	q3Exp := cqDecode[protocol.PlayerExp](t, c.expectType(protocol.TypePlayerExp, 2*time.Second))
	if q3Exp.Level != 3 || !q3Exp.LeveledUp {
		t.Fatalf("expected Lv 3 after Q3, got %+v", q3Exp)
	}
	q3Inv := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	for _, it := range q3Inv.Items {
		if it.ItemID == 4413 {
			t.Fatalf("expected quest item 4413 consumed on Q3 completion, still found %+v", it)
		}
		if it.ItemID == 3883 {
			t.Fatalf("forbidden wk3r-pi placeholder item 3883 must never be emitted: %+v", it)
		}
	}
	q3Stats := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if q3Stats.Level != 3 || q3Stats.MaxHP != 87 || q3Stats.HP != 87 || q3Stats.MaxMP != 94 || q3Stats.MP != 94 {
		t.Fatalf("expected Lv 3 Mage HP=87/87 MP=94/94 after Q3, got %+v", q3Stats)
	}

	persisted, ok := st.GetCharacterByName(sess.Account().ID, "ElgaleMage")
	if !ok || persisted.Level != 3 || persisted.Stats.Wis != 13 || persisted.MaxHP != 87 || persisted.MaxMP != 94 {
		t.Fatalf("persisted Mage mismatch after Q1-Q3: ok=%v ch=%+v", ok, persisted)
	}
}

func TestParity2010_Map304LeafPumaPatrolPassiveRegenAndQuest5(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Verify Map 304 canonical PT-BR name.
	md304, ok, err := w.gameData.LoadMap(304)
	if err != nil || !ok || md304 == nil || md304.Name != "Arredores de Elgale I" {
		t.Fatalf("expected map 304 name %q, got md=%+v ok=%v err=%v", "Arredores de Elgale I", md304, ok, err)
	}
	if mm, ok := w.gameData.GetMapMeta(304); !ok || mm.Name != "Arredores de Elgale I" {
		t.Fatalf("expected maps_index 304 name %q, got %+v", "Arredores de Elgale I", mm)
	}

	// 2. Enter as Lv.5 Mage (HP 111 / MP 134, WIS=15) and move to Map 304.
	c, sess, _ := cqEnterPlayer(t, srv, w, "dummy", "dummy", "FayMage", 0, 2)
	room304, err := w.getOrCreateRoom(304)
	if err != nil {
		t.Fatalf("getOrCreateRoom(304): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room304, 122, 521); err != nil {
		t.Fatalf("transition to 304: %v", err)
	}
	mc304 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc304.MapName != "Arredores de Elgale I" {
		t.Fatalf("expected map.changed MapName=%q, got %q", "Arredores de Elgale I", mc304.MapName)
	}

	var leafOID int
	room304.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 5
		pe.Char.Stats = data.BaseStatsForClass(2)
		pe.Char.Stats.Wis = 15
		r.syncPlayerDerivedLocked(pe)
		pe.Char.HP = pe.Char.MaxHP
		pe.Char.MP = pe.Char.MaxMP
		// Park player far from mobs first to verify clean patrol cadence.
		pe.Char.X = 122
		pe.Char.Y = 521
		for _, inst := range r.npcs {
			if inst.NpcID == 74 {
				if leafOID == 0 {
					leafOID = inst.ObjectID
					// Keep this single Leaf Puma well inside its foothold so straight patrol doesn't hit a wall on tick 2.
					if inst.FootholdRight-inst.FootholdLeft > 200 {
						mid := (inst.FootholdLeft + inst.FootholdRight) * 0.5
						inst.SpawnX = mid
						inst.X = mid
					}
				} else {
					inst.Alive = false
				}
				if inst.Level != 3 || inst.MaxHP != 85 || inst.RespawnSeconds != 5 || inst.MinAttack != 20 || inst.MaxAttack != 20 {
					t.Errorf("unexpected Leaf Puma 74 stats: lv=%d hp=%d respawn=%d atk=%d..%d",
						inst.Level, inst.MaxHP, inst.RespawnSeconds, inst.MinAttack, inst.MaxAttack)
				}
			} else if inst.IsHostile {
				inst.Alive = false
				inst.RespawnAt = time.Now().Add(time.Hour)
			}
		}
		if leafOID != 0 {
			if leaf := r.npcs[leafOID]; leaf != nil && leaf.FootholdRight > leaf.FootholdLeft {
				leaf.X = (leaf.FootholdLeft + leaf.FootholdRight) / 2
				leaf.SpawnX = leaf.X
			}
		}
	})
	if leafOID == 0 {
		t.Fatalf("expected Leaf Puma (74) spawned on Map 304")
	}

	// 3. Verify 2000ms patrol broadcast cadence (first transition idle->patrol emits immediately; mid-interval suppressed; +2000ms emits).
	c.drain()
	t0 := time.Now().Add(10 * time.Second)
	room304.TickAt(t0)
	firstMove := cqDecode[protocol.MobMove](t, c.expectType(protocol.TypeMobMove, 2*time.Second))
	if firstMove.State != "patrol" {
		t.Fatalf("expected patrol mob.move on initial tick, got %+v", firstMove)
	}
	// Drain remaining initial idle->patrol frames from the other patrolling mobs on Map 304.
	time.Sleep(30 * time.Millisecond)
	c.drain()
	room304.TickAt(t0.Add(500 * time.Millisecond))
	c.assertNoType(protocol.TypeMobMove, 80*time.Millisecond)
	room304.TickAt(t0.Add(2100 * time.Millisecond))
	nextMove := cqDecode[protocol.MobMove](t, c.expectType(protocol.TypeMobMove, 2*time.Second))
	if nextMove.State != "patrol" {
		t.Fatalf("expected patrol mob.move after 2000ms cadence, got %+v", nextMove)
	}

	// 4. Move player next to Leaf Puma 74 -> Leaf Puma deals 20 dmg (111->91) -> passive standing regen pushes live player.stats_update!
	c.drain()
	room304.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		leaf := r.npcs[leafOID]
		pe.Char.X = leaf.X + 10
		pe.Char.Y = leaf.Y
		pe.Char.MP = pe.Char.MaxMP - 10
		pe.LastHPRegenAt = t0.Add(3 * time.Second)
		pe.LastMPRegenAt = t0.Add(3 * time.Second)
		leaf.LastAttackAt = time.Time{}
	})
	tHit := t0.Add(4 * time.Second)
	room304.TickAt(tHit)
	atkEv := cqDecode[protocol.MobAttack](t, c.expectType(protocol.TypeMobAttack, 2*time.Second))
	if atkEv.ObjectID != leafOID || atkEv.Damage != 20 || atkEv.TargetHP != 91 {
		t.Fatalf("expected Leaf Puma 74 to deal 20 dmg (111->91), got %+v", atkEv)
	}

	// Move player safely away from mobs and advance standing HP/MP regen intervals (25s HP, 30s MP).
	room304.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.X = 122
		pe.Char.Y = 521
		r.clearMobTargetsLocked(pe.InGameID)
	})
	c.drain()
	room304.TickAt(t0.Add(3 * time.Second + data.StandingHPRegenInterval + time.Second))
	hpRegenStats := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if hpRegenStats.HP <= 91 {
		t.Fatalf("expected passive standing HP regen to push updated HP > 91, got %+v", hpRegenStats)
	}
	c.drain()
	room304.TickAt(t0.Add(3 * time.Second + data.StandingMPRegenInterval + time.Second))
	mpRegenStats := cqDecode[protocol.PlayerStatsUpdateResp](t, c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if mpRegenStats.MP <= 124 {
		t.Fatalf("expected passive standing MP regen to push updated MP > 124, got %+v", mpRegenStats)
	}

	// 5. Talk to Fay (555) on Map 304 -> offers Q5 (Fay's Small Request), hunt 5 Leaf Pumas (74), complete Q5!
	c.drain()
	room304.HandleNpcTalk(sess.InGameID(), 50, protocol.NpcTalkReq{NpcID: 555})
	fayDlg := cqDecode[protocol.NpcDialogResp](t, c.expectType(protocol.TypeNpcDialog, 2*time.Second))
	foundQ5 := false
	for _, q := range fayDlg.Quests {
		if q.QuestID == 5 && q.CanAccept {
			foundQ5 = true
		}
	}
	if !foundQ5 {
		t.Fatalf("expected Fay (555) dialog on Map 304 to offer Quest #5 (CanAccept=true), got %+v", fayDlg.Quests)
	}

	w.handleQuestAcceptV2(sess, 51, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 5, NpcID: 555}))
	q5Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q5Acc.Status != "active" || q5Acc.Required != 5 {
		t.Fatalf("expected Q5 active with Required=5, got %+v", q5Acc)
	}

	// Kill 5 Leaf Pumas (74) via killMobLocked.
	for k := 0; k < 5; k++ {
		room304.runLocked(func(r *MapRoom) {
			pe, _ := r.getPlayerBySession(sess)
			leaf := r.npcs[leafOID]
			leaf.Alive = true
			leaf.HP = leaf.MaxHP
			r.killMobLocked(leaf, pe)
		})
	}
	c.drain()

	w.handleQuestCompleteV2(sess, 52, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 5, NpcID: 555}))
	q5Comp := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q5Comp.Status != "completed" || q5Comp.RewardsGranted.Zed != 300 || q5Comp.RewardsGranted.Exp != 18 {
		t.Fatalf("unexpected Q5 completion rewards: %+v", q5Comp)
	}
	persisted, ok := st.GetCharacterByName(sess.Account().ID, "FayMage")
	if !ok || persisted.Quests[5] == nil || persisted.Quests[5].Status != "completed" {
		t.Fatalf("expected Q5 persisted completed in SQLite, got %+v", persisted)
	}
}

func TestParity2010_Maps305To306Quest7MultiObjectiveAndDropDownJump(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Canonical PT-BR names for Maps 305 & 306.
	for mid, want := range map[int]string{
		305: "Arredores de Elgale II",
		306: "Arredores de Elgale III",
	} {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil || md.Name != want {
			t.Fatalf("map %d LoadMap name=%q want=%q (ok=%v err=%v)", mid, md.Name, want, ok, err)
		}
		if mm, ok := w.gameData.GetMapMeta(mid); !ok || mm.Name != want {
			t.Fatalf("map %d MapsIndex name=%q want=%q", mid, mm.Name, want)
		}
	}

	// 2. Enter two players to verify distinct JumpFlag broadcasts (normal=1, drop_down=10001, double_jump=30001).
	cA, sessA, snapA := cqEnterPlayer(t, srv, w, "dummy", "dummy", "JumpHero", 0, 2)
	cB, sessB, _ := cqEnterPlayer(t, srv, w, "wk3r", "wk3r", "JumpWatch", 0, 1)
	_ = sessB
	room300 := w.sessionRoom(sessA)
	cB.drain()

	// Normal jump (v1.0.0 payload without jump_flag -> normalized to jump_flag=1).
	room300.HandleJump(snapA.Self.InGameID, protocol.PlayerJump{X: 300, Y: 500, Facing: 1, DoubleJump: false})
	jNorm := cqDecode[protocol.PlayerJump](t, cB.expectType(protocol.TypePlayerJump, 2*time.Second))
	if jNorm.DropDown || jNorm.DoubleJump || jNorm.JumpFlag != protocol.JumpFlagNormal {
		t.Fatalf("expected normal jump flag=1, got %+v", jNorm)
	}

	// Drop-down jump via drop_down=true -> broadcast has drop_down=true & jump_flag=10001.
	room300.HandleJump(snapA.Self.InGameID, protocol.PlayerJump{X: 310, Y: 520, Facing: 1, DropDown: true})
	jDrop := cqDecode[protocol.PlayerJump](t, cB.expectType(protocol.TypePlayerJump, 2*time.Second))
	if !jDrop.DropDown || jDrop.DoubleJump || jDrop.JumpFlag != protocol.JumpFlagDropDown {
		t.Fatalf("expected drop_down jump flag=10001, got %+v", jDrop)
	}

	// Drop-down jump via jump_flag=10001 -> broadcast normalizes drop_down=true & jump_flag=10001.
	room300.HandleJump(snapA.Self.InGameID, protocol.PlayerJump{X: 320, Y: 540, Facing: -1, JumpFlag: protocol.JumpFlagDropDown})
	jDrop2 := cqDecode[protocol.PlayerJump](t, cB.expectType(protocol.TypePlayerJump, 2*time.Second))
	if !jDrop2.DropDown || jDrop2.DoubleJump || jDrop2.JumpFlag != protocol.JumpFlagDropDown {
		t.Fatalf("expected jump_flag=10001 normalized drop_down=true, got %+v", jDrop2)
	}

	// Double jump via double_jump=true -> broadcast has double_jump=true & jump_flag=30001.
	room300.HandleJump(snapA.Self.InGameID, protocol.PlayerJump{X: 330, Y: 440, Facing: 1, DoubleJump: true})
	jDbl := cqDecode[protocol.PlayerJump](t, cB.expectType(protocol.TypePlayerJump, 2*time.Second))
	if !jDbl.DoubleJump || jDbl.DropDown || jDbl.JumpFlag != protocol.JumpFlagDoubleJump {
		t.Fatalf("expected double_jump flag=30001, got %+v", jDbl)
	}

	// 3. Quest 7 ("To Elgaill" / Para Elgale) multi-objective flow:
	// Prerequisite Q5 completed -> Fay (555) on Map 304 offers Q7 with 2 objectives (5x Red Puma 64 + 5x Blue Puma 63).
	room304, err := w.getOrCreateRoom(304)
	if err != nil {
		t.Fatalf("getOrCreateRoom(304): %v", err)
	}
	if err := w.transitionPlayerToRoom(sessA, room304, 598, 490); err != nil {
		t.Fatalf("transition to 304: %v", err)
	}
	room304.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sessA)
		pe.Char.Level = 5
		if pe.Char.Quests == nil {
			pe.Char.Quests = make(map[int]*store.StoredQuest)
		}
		pe.Char.Quests[5] = &store.StoredQuest{QuestID: 5, Status: "completed", Progress: 5}
		_ = r.store.SaveCharacter(pe.Char)
	})
	cA.drain()

	room304.HandleNpcTalk(sessA.InGameID(), 60, protocol.NpcTalkReq{NpcID: 555})
	fayDlg := cqDecode[protocol.NpcDialogResp](t, cA.expectType(protocol.TypeNpcDialog, 2*time.Second))
	var q7Offer *protocol.NpcQuestOffer
	for i := range fayDlg.Quests {
		if fayDlg.Quests[i].QuestID == 7 {
			q7Offer = &fayDlg.Quests[i]
			break
		}
	}
	if q7Offer == nil || !q7Offer.CanAccept || len(q7Offer.Objectives) != 2 {
		t.Fatalf("expected Fay (555) to offer Quest 7 with 2 objectives, got %+v", q7Offer)
	}
	if q7Offer.Objectives[0].TargetID != 64 || q7Offer.Objectives[0].TargetName != "Puma Vermelho" || q7Offer.Objectives[0].Required != 5 ||
		q7Offer.Objectives[1].TargetID != 63 || q7Offer.Objectives[1].TargetName != "Puma Azul" || q7Offer.Objectives[1].Required != 5 {
		t.Fatalf("unexpected Q7 objective metadata: %+v", q7Offer.Objectives)
	}

	// Accept Q7 -> move to Map 306 (Arredores de Elgale III) -> kill 2 Blue Pumas (63) & 1 Red Puma (64).
	w.handleQuestAcceptV2(sessA, 61, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 7, NpcID: 555}))
	q7Acc := cqDecode[protocol.QuestStateResp](t, cA.expectType(protocol.TypeQuestState, 2*time.Second))
	if q7Acc.Status != "active" || len(q7Acc.Objectives) != 2 || q7Acc.Required != 10 {
		t.Fatalf("expected Q7 active with 2 objectives (total required=10), got %+v", q7Acc)
	}

	room306, err := w.getOrCreateRoom(306)
	if err != nil {
		t.Fatalf("getOrCreateRoom(306): %v", err)
	}
	if err := w.transitionPlayerToRoom(sessA, room306, 17, 1380); err != nil {
		t.Fatalf("transition to 306: %v", err)
	}
	mc306 := cqDecode[protocol.MapChangedResp](t, cA.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc306.MapName != "Arredores de Elgale III" {
		t.Fatalf("expected map 306 name %q, got %q", "Arredores de Elgale III", mc306.MapName)
	}

	var blueOID, redOID int
	room306.runLocked(func(r *MapRoom) {
		for _, inst := range r.npcs {
			if inst.NpcID == 63 && blueOID == 0 {
				blueOID = inst.ObjectID
			} else if inst.NpcID == 64 && redOID == 0 {
				redOID = inst.ObjectID
			}
		}
	})
	if blueOID == 0 || redOID == 0 {
		t.Fatalf("expected both Blue Puma (63) and Red Puma (64) on Map 306, got blue=%d red=%d", blueOID, redOID)
	}

	cA.drain()
	// Kill 2 Blue Pumas (63) and 1 Red Puma (64).
	for k := 0; k < 2; k++ {
		room306.runLocked(func(r *MapRoom) {
			pe, _ := r.getPlayerBySession(sessA)
			b := r.npcs[blueOID]
			b.Alive = true
			b.HP = b.MaxHP
			r.killMobLocked(b, pe)
		})
	}
	room306.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sessA)
		red := r.npcs[redOID]
		red.Alive = true
		red.HP = red.MaxHP
		r.killMobLocked(red, pe)
	})
	// Latest quest.state should show Red Puma 1/5 and Blue Puma 2/5 (total 3/10).
	var lastQ7 protocol.QuestStateResp
	for i := 0; i < 3; i++ {
		lastQ7 = cqDecode[protocol.QuestStateResp](t, cA.expectType(protocol.TypeQuestState, 2*time.Second))
	}
	if lastQ7.QuestID != 7 || lastQ7.Progress != 3 || lastQ7.Required != 10 || len(lastQ7.Objectives) != 2 ||
		lastQ7.Objectives[0].Current != 1 || lastQ7.Objectives[1].Current != 2 {
		t.Fatalf("expected Q7 multi-objective progress Red=1/5 Blue=2/5 (3/10), got %+v", lastQ7)
	}

	// Verify buildQuestProgressList (used in world.snapshot) preserves per-objective array!
	var snapQuests []protocol.QuestProgress
	room306.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sessA)
		snapQuests = r.buildQuestProgressList(pe.Char)
	})
	foundSnapQ7 := false
	for _, qp := range snapQuests {
		if qp.QuestID == 7 {
			foundSnapQ7 = true
			if len(qp.Objectives) != 2 || qp.Objectives[0].TargetName != "Puma Vermelho" || qp.Objectives[0].Current != 1 ||
				qp.Objectives[1].TargetName != "Puma Azul" || qp.Objectives[1].Current != 2 {
				t.Fatalf("expected world.snapshot QuestProgress to include multi-objective array, got %+v", qp)
			}
		}
	}
	if !foundSnapQ7 {
		t.Fatalf("expected Quest 7 in buildQuestProgressList, got %+v", snapQuests)
	}

	// Verify Blue Puma (63) drop table supports 10 Zed drops (min 4..max 12).
	dtBlue := w.gameData.DropTables[63]
	if dtBlue == nil || dtBlue.Zed.Min > 10 || dtBlue.Zed.Max < 10 {
		t.Fatalf("expected Blue Puma (63) drop table to cover 10 Zed drops, got %+v", dtBlue)
	}
}

func TestParity2010_Map303And890SelectableQuestRewardsAndEquipSwapBroadcast(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Canonical PT-BR names for Map 303 ("Vila de Elgale") and Map 890 ("[Mina]").
	for mid, want := range map[int]string{
		303: "Vila de Elgale",
		890: "[Mina]",
	} {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil || md.Name != want {
			t.Fatalf("map %d LoadMap name=%q want=%q (ok=%v err=%v)", mid, md.Name, want, ok, err)
		}
		if mm, ok := w.gameData.GetMapMeta(mid); !ok || mm.Name != want {
			t.Fatalf("map %d MapsIndex name=%q want=%q", mid, mm.Name, want)
		}
	}

	// 2. Enter Map 303 with two players (Mage + Observer) to test Q7 reward_index and weapon swap avatar broadcast.
	cMage, sessMage, snapMage := cqEnterPlayer(t, srv, w, "dummy", "dummy", "TownMage", 0, 2)
	cObs, sessObs, _ := cqEnterPlayer(t, srv, w, "wk3r", "wk3r", "TownWatcher", 0, 1)

	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom(303): %v", err)
	}
	if err := w.transitionPlayerToRoom(sessMage, room303, 500, 1000); err != nil {
		t.Fatalf("transition Mage to 303: %v", err)
	}
	if err := w.transitionPlayerToRoom(sessObs, room303, 520, 1000); err != nil {
		t.Fatalf("transition Observer to 303: %v", err)
	}
	mcMage := cqDecode[protocol.MapChangedResp](t, cMage.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mcMage.MapName != "Vila de Elgale" {
		t.Fatalf("expected map 303 MapName=%q, got %q", "Vila de Elgale", mcMage.MapName)
	}

	// Seed Q5 completed and Q7 active with 5/5 Red Puma (64) + 5/5 Blue Puma (63).
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sessMage)
		pe.Char.Level = 7
		if pe.Char.Quests == nil {
			pe.Char.Quests = make(map[int]*store.StoredQuest)
		}
		pe.Char.Quests[5] = &store.StoredQuest{QuestID: 5, Status: "completed", Progress: 5}
		pe.Char.Quests[7] = &store.StoredQuest{
			QuestID:  7,
			Status:   "active",
			Progress: 10,
			Objectives: map[string]int{
				cqMobObjKey(64): 5,
				cqMobObjKey(63): 5,
			},
		}
		r.syncPlayerDerivedLocked(pe)
		_ = r.store.SaveCharacter(pe.Char)
	})
	cMage.drain()
	cObs.drain()

	// 3. Talk to Chief Draff (13) on Map 303 -> surfaces completable Q7 with reward_zed=500, reward_exp=40, and 7 choice_rewards (index 2 = 151 Short Staff).
	room303.HandleNpcTalk(sessMage.InGameID(), 70, protocol.NpcTalkReq{NpcID: 13})
	draffDlg := cqDecode[protocol.NpcDialogResp](t, cMage.expectType(protocol.TypeNpcDialog, 2*time.Second))
	var q7Offer *protocol.NpcQuestOffer
	foundQ8 := false
	for i := range draffDlg.Quests {
		q := &draffDlg.Quests[i]
		if q.QuestID == 7 {
			q7Offer = q
		}
		if q.QuestID == 8 && q.CanAccept {
			foundQ8 = true
		}
	}
	if q7Offer == nil || !q7Offer.CanComplete || q7Offer.RewardZed != 500 || q7Offer.RewardExp != 40 || len(q7Offer.ChoiceRewards) != 7 {
		t.Fatalf("expected Chief Draff (13) Q7 completable with 500 Zed, 40 EXP, 7 choice_rewards, got %+v", q7Offer)
	}
	if q7Offer.ChoiceRewards[2].ItemID != 151 {
		t.Fatalf("expected Q7 choice_rewards[2] == 151 (Short Staff), got %+v", q7Offer.ChoiceRewards[2])
	}
	if !foundQ8 {
		t.Fatalf("expected Chief Draff (13) to also surface available Quest 8, got %+v", draffDlg.Quests)
	}

	// Verify Chef Tom (12) on Map 303 surfaces canonical quests via QuestsForNPC (e.g. Q13 from #3784).
	room303.HandleNpcTalk(sessMage.InGameID(), 71, protocol.NpcTalkReq{NpcID: 12})
	tomDlg := cqDecode[protocol.NpcDialogResp](t, cMage.expectType(protocol.TypeNpcDialog, 2*time.Second))
	foundQ13 := false
	for _, q := range tomDlg.Quests {
		if q.QuestID == 13 {
			foundQ13 = true
		}
	}
	if !foundQ13 {
		t.Fatalf("expected Chef Tom (12) on Map 303 to surface Quest 13, got %+v", tomDlg.Quests)
	}

	// 4. Reject invalid reward_index (-1 and 99), then accept valid reward_index=2 (Short Staff 151)!
	badNeg := -1
	w.handleQuestCompleteV2(sessMage, 72, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 7, NpcID: 13, RewardIndex: &badNeg}))
	badResp := cqDecode[protocol.QuestStateResp](t, cMage.expectType(protocol.TypeQuestState, 2*time.Second))
	if badResp.Error == "" || badResp.Status != "active" {
		t.Fatalf("expected negative reward_index rejected, got %+v", badResp)
	}

	goodIdx := 2
	w.handleQuestCompleteV2(sessMage, 73, cqMustJSON(t, protocol.QuestCompleteReq{QuestID: 7, NpcID: 13, RewardIndex: &goodIdx}))
	q7Comp := cqDecode[protocol.QuestStateResp](t, cMage.expectType(protocol.TypeQuestState, 2*time.Second))
	if q7Comp.Error != "" || q7Comp.Status != "completed" || q7Comp.RewardsGranted.Zed != 500 || q7Comp.RewardsGranted.Exp != 40 ||
		len(q7Comp.RewardsGranted.Items) != 1 || q7Comp.RewardsGranted.Items[0].ItemID != 151 {
		t.Fatalf("expected Q7 reward_index=2 to grant item 151 + 500 Zed + 40 EXP, got %+v", q7Comp)
	}
	q7Inv := cqDecode[protocol.InventoryUpdateResp](t, cMage.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	var staff151UID int64
	var staff151Slot int
	for _, it := range q7Inv.Items {
		if it.ItemID == 151 && it.Container == store.ContainerEquip {
			staff151UID = it.UID
			staff151Slot = it.Slot
			break
		}
	}
	if staff151UID == 0 {
		t.Fatalf("expected Short Staff 151 in Equip bag after Q7, got %+v", q7Inv.Items)
	}
	beforeStats := cqDecode[protocol.PlayerStatsUpdateResp](t, cMage.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))

	// 5. Equip Short Staff (151) swapping out starter Shabby Staff (150) -> immediate player.stats_update (+1 melee) AND remote player.appear avatar broadcast!
	cMage.drain()
	cObs.drain()
	w.handleInventoryEquip(sessMage, 80, cqMustJSON(t, protocol.InventoryEquipReq{
		UID:           staff151UID,
		FromContainer: store.ContainerEquip,
		FromSlot:      staff151Slot,
		TargetSlot:    3,
	}))
	swapInv := cqDecode[protocol.InventoryUpdateResp](t, cMage.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !swapInv.OK {
		t.Fatalf("weapon swap 150<->151 failed: %+v", swapInv)
	}
	has151Equipped := false
	var staff150UID int64
	var staff150Slot int
	for _, it := range swapInv.Items {
		if it.ItemID == 151 && it.Container == store.ContainerEquipped && it.Slot == 3 {
			has151Equipped = true
		}
		if it.ItemID == 150 && it.Container == store.ContainerEquip && it.Slot == staff151Slot {
			staff150UID = it.UID
			staff150Slot = it.Slot
		}
	}
	if !has151Equipped || staff150UID == 0 {
		t.Fatalf("expected 151 equipped at slot 3 and 150 swapped into bag slot %d, got %+v", staff151Slot, swapInv.Items)
	}

	swapStats := cqDecode[protocol.PlayerStatsUpdateResp](t, cMage.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second))
	if swapStats.Derived.MinMelee != beforeStats.Derived.MinMelee+1 || swapStats.Derived.MaxMelee != beforeStats.Derived.MaxMelee+1 {
		t.Fatalf("expected Short Staff (5..7) vs Shabby Staff (4..6) to increase Melee by +1/+1 (before=%d..%d after=%d..%d)",
			beforeStats.Derived.MinMelee, beforeStats.Derived.MaxMelee, swapStats.Derived.MinMelee, swapStats.Derived.MaxMelee)
	}

	// Observer on Map 303 MUST receive live player.appear with 151 equipped (and NOT 150)!
	obsAppear := cqDecode[protocol.RemotePlayerState](t, cObs.expectType(protocol.TypePlayerAppear, 2*time.Second))
	if obsAppear.InGameID != snapMage.Self.InGameID {
		t.Fatalf("expected player.appear for Mage %d, got %+v", snapMage.Self.InGameID, obsAppear)
	}
	seen151, seen150 := false, false
	for _, eid := range obsAppear.Equipped {
		if eid == 151 {
			seen151 = true
		}
		if eid == 150 {
			seen150 = true
		}
	}
	if !seen151 || seen150 {
		t.Fatalf("expected observer remote avatar Equipped to contain 151 and not 150, got %v", obsAppear.Equipped)
	}

	// Swap back 150 <-> 151 and verify observer receives updated avatar again.
	cObs.drain()
	w.handleInventoryEquip(sessMage, 81, cqMustJSON(t, protocol.InventoryEquipReq{
		UID:           staff150UID,
		FromContainer: store.ContainerEquip,
		FromSlot:      staff150Slot,
		TargetSlot:    3,
	}))
	cMage.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
	cMage.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)
	obsAppearBack := cqDecode[protocol.RemotePlayerState](t, cObs.expectType(protocol.TypePlayerAppear, 2*time.Second))
	seen151, seen150 = false, false
	for _, eid := range obsAppearBack.Equipped {
		if eid == 151 {
			seen151 = true
		}
		if eid == 150 {
			seen150 = true
		}
	}
	if !seen150 || seen151 {
		t.Fatalf("expected observer remote avatar Equipped restored to 150 (not 151), got %v", obsAppearBack.Equipped)
	}
}

// TestParity2010_Map307BagMoveSwapMiningMessagesAndDozerQuests verifies live-capture
// parity (#4773..#5175 / #50):
//   - Map 307 canonical PT-BR name "Fazenda I" in map_307.json, maps_index.json, and portals pointing to 307.
//   - Bag slot rearrangement (`inventory.move`): empty-slot move, atomic `from_slot <-> to_slot` swap, stack merge, and anti-P2W container 4 rejection.
//   - Mining feedback messages on Map 890 (`[Mina]`): "Picareta necessária" without Pickaxe 436, and "Mineração> <Item> obtido" in `mining.result` + unicast `notice`.
//   - NPC 537 (Dozer) surfaces Q9 (curated) and Q17 (`Mining Guide III` via `QuestsForNPC`) cleanly with prerequisite gating.
func TestParity2010_Map307BagMoveSwapMiningMessagesAndDozerQuests(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Map 307 canonical PT-BR display name "Fazenda I" + linked portals.
	m307, ok, err := w.gameData.LoadMap(307)
	if err != nil || !ok || m307 == nil || m307.Name != "Fazenda I" {
		t.Fatalf("LoadMap(307): ok=%v err=%v map=%+v", ok, err, m307)
	}
	if idx307, ok := w.gameData.GetMapMeta(307); !ok || idx307.Name != "Fazenda I" {
		t.Fatalf("expected MapsIndex[307].Name == 'Fazenda I', got ok=%v entry=%+v", ok, idx307)
	}
	m303, ok, err := w.gameData.LoadMap(303)
	if err != nil || !ok || m303 == nil {
		t.Fatalf("LoadMap(303): ok=%v err=%v", ok, err)
	}
	foundPortal307 := false
	for _, p := range m303.Portals {
		if p.EndID == 307 {
			foundPortal307 = true
			if p.TargetName != "Fazenda I" {
				t.Fatalf("expected Map 303 portal -> 307 target name 'Fazenda I', got %q", p.TargetName)
			}
		}
	}
	if !foundPortal307 {
		t.Fatalf("expected Map 303 to contain portal to Map 307")
	}

	c, sess, snap := cqEnterPlayer(t, srv, w, "dummy", "dummy", "MinerMage", 0, 2)
	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom(303): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room303, 3600, 1400); err != nil {
		t.Fatalf("transitionPlayerToRoom(303): %v", err)
	}
	_ = c.expectType(protocol.TypeMapChanged, 2*time.Second)

	charID := snap.Self.CharID
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 5
		pe.Char.Zed = 500
		pe.Char.Items = []store.ItemInstance{
			{ItemID: 150, Container: store.ContainerEquip, Slot: 0, Count: 1},
			{ItemID: 151, Container: store.ContainerEquip, Slot: 2, Count: 1},
			{ItemID: 380, Container: store.ContainerEtc, Slot: 0, Count: 5},
			{ItemID: 380, Container: store.ContainerEtc, Slot: 3, Count: 3},
		}
		r.syncPlayerDerivedLocked(pe)
		if err := r.store.SaveCharacter(pe.Char); err != nil {
			t.Fatalf("SaveCharacter: %v", err)
		}
		if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok && reloaded != nil {
			pe.Char.Items = reloaded.Items
		}
	})

	// 2. Bag slot rearrangement (`inventory.move`): empty move, atomic swap, stack merge, anti-P2W guard.
	c.drain()
	// 2a. Move item 151 from Equip slot 2 -> empty slot 5.
	w.handleInventoryMove(sess, 10, cqMustJSON(t, protocol.InventoryMoveReq{
		Container: store.ContainerEquip,
		FromSlot:  2,
		ToSlot:    5,
	}))
	mvEmpty := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !mvEmpty.OK || mvEmpty.Reason != "move" {
		t.Fatalf("expected inventory.move to empty slot ok, got %+v", mvEmpty)
	}
	slotOf := func(items []protocol.ItemInstanceState, container, itemID int) (int, int, bool) {
		for _, it := range items {
			if it.Container == container && it.ItemID == itemID {
				return it.Slot, it.Count, true
			}
		}
		return -1, 0, false
	}
	if s151, _, ok := slotOf(mvEmpty.Items, store.ContainerEquip, 151); !ok || s151 != 5 {
		t.Fatalf("expected item 151 moved to Equip slot 5, got ok=%v slot=%d items=%+v", ok, s151, mvEmpty.Items)
	}

	// 2b. Atomic swap between two occupied slots: Equip slot 0 (150) <-> slot 5 (151).
	w.handleInventoryMove(sess, 11, cqMustJSON(t, protocol.InventoryMoveReq{
		Container: store.ContainerEquip,
		FromSlot:  0,
		ToSlot:    5,
	}))
	mvSwap := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !mvSwap.OK || mvSwap.Reason != "move" {
		t.Fatalf("expected atomic inventory.move swap ok, got %+v", mvSwap)
	}
	s150, _, ok150 := slotOf(mvSwap.Items, store.ContainerEquip, 150)
	s151, _, ok151 := slotOf(mvSwap.Items, store.ContainerEquip, 151)
	if !ok150 || !ok151 || s150 != 5 || s151 != 0 {
		t.Fatalf("expected atomic swap 150->5 and 151->0, got 150=%d 151=%d items=%+v", s150, s151, mvSwap.Items)
	}
	// Verify SQLite persistence of swapped slots.
	persisted, ok := st.GetCharacter(charID)
	if !ok || persisted == nil {
		t.Fatalf("GetCharacter(%d) not found", charID)
	}
	p150, p151 := -1, -1
	for _, it := range persisted.Items {
		if it.Container == store.ContainerEquip && it.ItemID == 150 {
			p150 = it.Slot
		}
		if it.Container == store.ContainerEquip && it.ItemID == 151 {
			p151 = it.Slot
		}
	}
	if p150 != 5 || p151 != 0 {
		t.Fatalf("expected swapped slots persisted in SQLite (150@5, 151@0), got 150@%d 151@%d", p150, p151)
	}

	// 2c. Stack merge in ContainerEtc: 380 x5 (slot 0) -> 380 x3 (slot 3) => 380 x8 at slot 3.
	w.handleInventoryMove(sess, 12, cqMustJSON(t, protocol.InventoryMoveReq{
		Container: store.ContainerEtc,
		FromSlot:  0,
		ToSlot:    3,
	}))
	mvMerge := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !mvMerge.OK {
		t.Fatalf("expected stack merge ok, got %+v", mvMerge)
	}
	if s380, cnt380, ok380 := slotOf(mvMerge.Items, store.ContainerEtc, 380); !ok380 || s380 != 3 || cnt380 != 8 {
		t.Fatalf("expected merged 380 x8 at Etc slot 3, got ok=%v slot=%d count=%d items=%+v", ok380, s380, cnt380, mvMerge.Items)
	}

	// 2d. Reject forbidden Cash container (4).
	w.handleInventoryMove(sess, 13, cqMustJSON(t, protocol.InventoryMoveReq{
		Container: data.ContainerCashForbidden,
		FromSlot:  0,
		ToSlot:    1,
	}))
	mvCash := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if mvCash.OK {
		t.Fatalf("expected container 4 (Cash) inventory.move rejected, got %+v", mvCash)
	}

	// 3. Dozer (NPC 537) on Map 303 surfaces Q9 (curated) + Q17 (canonical via QuestsForNPC).
	c.drain()
	room303.HandleNpcTalk(sess.InGameID(), 20, protocol.NpcTalkReq{NpcID: 537})
	dozerDlg := cqDecode[protocol.NpcDialogResp](t, c.expectType(protocol.TypeNpcDialog, 2*time.Second))
	var q9Offer, q17Offer *protocol.NpcQuestOffer
	for i := range dozerDlg.Quests {
		switch dozerDlg.Quests[i].QuestID {
		case 9:
			q9Offer = &dozerDlg.Quests[i]
		case 17:
			q17Offer = &dozerDlg.Quests[i]
		}
	}
	if q9Offer == nil || !q9Offer.CanAccept {
		t.Fatalf("expected Dozer (537) to surface Q9 CanAccept=true, got %+v", dozerDlg.Quests)
	}
	if q17Offer == nil || q17Offer.CanAccept {
		t.Fatalf("expected Dozer (537) to surface Q17 locked (CanAccept=false before Q9 complete), got %+v", dozerDlg.Quests)
	}

	// Mark Q9 completed -> Dozer (537) must now surface Q17 (Mining Guide III) with CanAccept=true.
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		if pe.Char.Quests == nil {
			pe.Char.Quests = make(map[int]*store.StoredQuest)
		}
		pe.Char.Quests[9] = &store.StoredQuest{QuestID: 9, Status: "completed", Progress: 1}
		_ = r.store.SaveCharacter(pe.Char)
	})
	c.drain()
	room303.HandleNpcTalk(sess.InGameID(), 21, protocol.NpcTalkReq{NpcID: 537})
	dozerDlg2 := cqDecode[protocol.NpcDialogResp](t, c.expectType(protocol.TypeNpcDialog, 2*time.Second))
	q17Offer = nil
	for i := range dozerDlg2.Quests {
		if dozerDlg2.Quests[i].QuestID == 17 {
			q17Offer = &dozerDlg2.Quests[i]
		}
	}
	if q17Offer == nil || !q17Offer.CanAccept {
		t.Fatalf("expected Dozer (537) to surface Q17 CanAccept=true after Q9 complete, got %+v", dozerDlg2.Quests)
	}
	// Accept Q17 at Dozer (537) and confirm Chief Draff (13) marks Q17 CanComplete=true.
	w.handleQuestAcceptV2(sess, 22, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 17, NpcID: 537}))
	q17Acc := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q17Acc.Error != "" || q17Acc.Status != "active" {
		t.Fatalf("expected Q17 accept at Dozer (537) active with no error, got %+v", q17Acc)
	}
	c.drain()
	room303.HandleNpcTalk(sess.InGameID(), 23, protocol.NpcTalkReq{NpcID: 13})
	draffDlg := cqDecode[protocol.NpcDialogResp](t, c.expectType(protocol.TypeNpcDialog, 2*time.Second))
	foundQ17Turnin := false
	for _, q := range draffDlg.Quests {
		if q.QuestID == 17 && q.CanComplete {
			foundQ17Turnin = true
		}
	}
	if !foundQ17Turnin {
		t.Fatalf("expected Draff (13) to surface active Q17 CanComplete=true, got %+v", draffDlg.Quests)
	}

	// 4. Mining feedback messages on Map 303 (error) and Map 890 ([Mina]):
	//    - Outside Map 890 -> mentions "[Mina]"
	//    - On Map 890 without pickaxe 436 -> "Picareta necessária"
	//    - On Map 890 with pickaxe 436 -> "Mineração> <Item> obtido" in both `mining.result` and unicast `notice`.
	c.drain()
	w.handleMiningGather(sess, 30, cqMustJSON(t, protocol.MiningGatherReq{Action: "gather"}))
	mineWrongMap := cqDecode[protocol.MiningResultResp](t, c.expectType(protocol.TypeMiningResult, 2*time.Second))
	if mineWrongMap.OK || !strings.Contains(mineWrongMap.Error, "[Mina]") {
		t.Fatalf("expected mining outside 890 error referencing [Mina], got %+v", mineWrongMap)
	}

	// Move player into Map 890 ([Mina]) without pickaxe 436.
	room890, err := w.getOrCreateRoom(890)
	if err != nil {
		t.Fatalf("getOrCreateRoom(890): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room890, 400, 400); err != nil {
		t.Fatalf("transitionPlayerToRoom(890): %v", err)
	}
	mc890 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc890.MapName != "[Mina]" {
		t.Fatalf("expected Map 890 MapName == '[Mina]', got %q", mc890.MapName)
	}
	c.drain()
	w.handleMiningGather(sess, 31, cqMustJSON(t, protocol.MiningGatherReq{Action: "gather"}))
	mineNoPick := cqDecode[protocol.MiningResultResp](t, c.expectType(protocol.TypeMiningResult, 2*time.Second))
	if mineNoPick.OK || mineNoPick.Error != "Picareta necessária" {
		t.Fatalf("expected 'Picareta necessária' without pickaxe 436, got %+v", mineNoPick)
	}

	// Grant classic Pickaxe (436) and mine until at least one ore is gathered.
	room890.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		_, _ = addItemToCharacter(pe.Char, r.gameData, store.ItemInstance{
			ItemID:    protocol.ItemIDPickaxe,
			Container: store.ContainerEtc,
			Count:     1,
		})
		_ = r.store.SaveCharacter(pe.Char)
	})
	var gatheredResp protocol.MiningResultResp
	var gatheredNotice protocol.Notice
	gotOre := false
	for attempt := 0; attempt < 64; attempt++ {
		c.drain()
		w.handleMiningGather(sess, 40+attempt, cqMustJSON(t, protocol.MiningGatherReq{Action: "gather"}))
		res := cqDecode[protocol.MiningResultResp](t, c.expectType(protocol.TypeMiningResult, 2*time.Second))
		if !res.OK || !res.Active {
			t.Fatalf("mining.gather with pickaxe failed on attempt %d: %+v", attempt, res)
		}
		for _, g := range res.Gathered {
			if g.ItemID == 4352 {
				t.Fatalf("anti-P2W violation: excluded Wonder Stone (4352) gathered!")
			}
		}
		if len(res.Gathered) > 0 {
			gatheredResp = res
			_ = c.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
			gatheredNotice = cqDecode[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
			gotOre = true
			break
		}
	}
	if !gotOre {
		t.Fatalf("expected at least one ore gathered across 64 attempts on Map 890 with pickaxe 436")
	}
	if len(gatheredResp.Messages) != len(gatheredResp.Gathered) || gatheredResp.Message == "" {
		t.Fatalf("expected mining.result formatted messages matching gathered count, got %+v", gatheredResp)
	}
	for _, line := range gatheredResp.Messages {
		if !strings.HasPrefix(line, "Mineração> ") || !strings.HasSuffix(line, " obtido") {
			t.Fatalf("expected 'Mineração> <Item> obtido' line, got %q", line)
		}
	}
	if gatheredNotice.Level != "info" || gatheredNotice.Message != gatheredResp.Message || len(gatheredNotice.Lines) != len(gatheredResp.Messages) {
		t.Fatalf("expected unicast info notice mirroring mining messages, got notice=%+v resp=%+v", gatheredNotice, gatheredResp)
	}
}

// TestParity2010_Map310TimedDeliveryQuestExpiryAndMonsterBookCardRegistration verifies #66 (#64 items #2, #5, #6):
//   - Map 310 ("Fazenda II") & Map 308 ("Fazenda II"), linked portals (307/309/311), and NPC 28 ("Fazendeiro").
//   - Timed delivery quest Q77 ("The Sinistry's Force": delivery=true, deliver_item=425, 130s):
//     accept -> additive countdown fields + SQLite expires_at_ms persistence -> tick auto-expire -> clean item cleanup,
//     plus client-initiated quest.abandon cleanup.
//   - Monster Book A/B/C card registration via inventory.use (Puma 4480/4481/4482) + anti-P2W Cash Boss Card 4506 veto.
func TestParity2010_Map310TimedDeliveryQuestExpiryAndMonsterBookCardRegistration(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Map 310 & 308 canonical PT-BR name "Fazenda II" + linked portals + NPC 28 "Fazendeiro".
	for _, mid := range []int{308, 310} {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil || md.Name != "Fazenda II" {
			t.Fatalf("LoadMap(%d) want 'Fazenda II', got ok=%v err=%v map=%+v", mid, ok, err, md)
		}
		if idx, ok := w.gameData.GetMapMeta(mid); !ok || idx.Name != "Fazenda II" {
			t.Fatalf("MapsIndex[%d] want 'Fazenda II', got ok=%v idx=%+v", mid, ok, idx)
		}
	}
	for _, srcMap := range []int{307, 311} {
		md, ok, err := w.gameData.LoadMap(srcMap)
		if err != nil || !ok || md == nil {
			t.Fatalf("LoadMap(%d): ok=%v err=%v", srcMap, ok, err)
		}
		found310 := false
		for _, p := range md.Portals {
			if p.EndID == 310 {
				found310 = true
				if p.TargetName != "Fazenda II" {
					t.Fatalf("expected map %d portal -> 310 TargetName 'Fazenda II', got %q", srcMap, p.TargetName)
				}
			}
		}
		if !found310 {
			t.Fatalf("expected map %d to contain portal -> 310", srcMap)
		}
	}

	c, sess, snap := cqEnterPlayer(t, srv, w, "dummy", "dummy", "TimedHero", 0, 2)
	charID := snap.Self.CharID

	room310, err := w.getOrCreateRoom(310)
	if err != nil {
		t.Fatalf("getOrCreateRoom(310): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room310, 2571, 667); err != nil {
		t.Fatalf("transitionPlayerToRoom(310): %v", err)
	}
	mc310 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc310.MapName != "Fazenda II" {
		t.Fatalf("expected Map 310 MapName 'Fazenda II', got %q", mc310.MapName)
	}
	foundFarmer := false
	for _, n := range mc310.NPCs {
		if n.NpcID == 28 {
			foundFarmer = true
			if n.Name != "Fazendeiro" {
				t.Fatalf("expected NPC 28 Name 'Fazendeiro', got %q", n.Name)
			}
		}
	}
	if !foundFarmer {
		t.Fatalf("expected NPC 28 (Fazendeiro) present on Map 310, got %+v", mc310.NPCs)
	}
	// Farmer (28) surfaces Q10 via QuestsForNPC.
	c.drain()
	room310.HandleNpcTalk(sess.InGameID(), 10, protocol.NpcTalkReq{NpcID: 28})
	farmerDlg := cqDecode[protocol.NpcDialogResp](t, c.expectType(protocol.TypeNpcDialog, 2*time.Second))
	foundQ10 := false
	for _, q := range farmerDlg.Quests {
		if q.QuestID == 10 {
			foundQ10 = true
		}
	}
	if !foundQ10 {
		t.Fatalf("expected Fazendeiro (28) to surface Q10 via QuestsForNPC, got %+v", farmerDlg.Quests)
	}

	// 2. Timed Delivery Quest Q77 ("The Sinistry's Force": delivery=true, deliver_item=425, 2m10s = 130s).
	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom(303): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room303, 500, 1000); err != nil {
		t.Fatalf("transitionPlayerToRoom(303): %v", err)
	}
	_ = c.expectType(protocol.TypeMapChanged, 2*time.Second)

	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 12
		pe.Char.Items = []store.ItemInstance{
			{ItemID: 4480, Container: store.ContainerEtc, Slot: 0, Count: 1},
			{ItemID: 4481, Container: store.ContainerEtc, Slot: 1, Count: 1},
			{ItemID: 4482, Container: store.ContainerEtc, Slot: 2, Count: 1},
			{ItemID: 4506, Container: store.ContainerEtc, Slot: 3, Count: 1}, // Banned Cash Boss Card
		}
		r.syncPlayerDerivedLocked(pe)
		if err := r.store.SaveCharacter(pe.Char); err != nil {
			t.Fatalf("SaveCharacter: %v", err)
		}
		if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
			pe.Char.Items = reloaded.Items
		}
	})

	// Draff (13) surfaces Q77 with is_delivery=true and time_limit_sec=130.
	c.drain()
	room303.HandleNpcTalk(sess.InGameID(), 20, protocol.NpcTalkReq{NpcID: 13})
	draffDlg := cqDecode[protocol.NpcDialogResp](t, c.expectType(protocol.TypeNpcDialog, 2*time.Second))
	var q77Offer *protocol.NpcQuestOffer
	for i := range draffDlg.Quests {
		if draffDlg.Quests[i].QuestID == 77 {
			q77Offer = &draffDlg.Quests[i]
			break
		}
	}
	if q77Offer == nil || !q77Offer.CanAccept || !q77Offer.IsDelivery || q77Offer.TimeLimitSec != 130 {
		t.Fatalf("expected Draff (13) Q77 offer with CanAccept=true, IsDelivery=true, TimeLimitSec=130, got %+v", q77Offer)
	}

	// Accept Q77 -> quest.state carries deadline + inventory.update grants delivery item 425 + SQLite persists expires_at_ms.
	c.drain()
	w.handleQuestAcceptV2(sess, 21, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 77, NpcID: 13}))
	q77State := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q77State.Error != "" || q77State.Status != "active" || !q77State.IsDelivery || q77State.TimeLimitSec != 130 || q77State.ExpiresAtMs <= 0 || q77State.RemainingSec < 125 || q77State.RemainingSec > 130 {
		t.Fatalf("unexpected Q77 accept quest.state: %+v", q77State)
	}
	q77Inv := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !q77Inv.OK || q77Inv.Reason != "quest_accept_delivery" {
		t.Fatalf("expected quest_accept_delivery inventory.update, got %+v", q77Inv)
	}
	persisted, ok := st.GetCharacter(charID)
	if !ok || persisted.Quests[77] == nil || persisted.Quests[77].ExpiresAtMs != q77State.ExpiresAtMs {
		t.Fatalf("expected Q77 expires_at_ms=%d persisted in SQLite, got %+v", q77State.ExpiresAtMs, persisted.Quests[77])
	}

	// Verify buildQuestProgressList carries countdown metadata.
	var progList []protocol.QuestProgress
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		progList = r.buildQuestProgressList(pe.Char)
	})
	foundQ77Prog := false
	for _, qp := range progList {
		if qp.QuestID == 77 {
			foundQ77Prog = true
			if !qp.IsDelivery || qp.TimeLimitSec != 130 || qp.ExpiresAtMs != q77State.ExpiresAtMs || qp.RemainingSec <= 0 {
				t.Fatalf("unexpected Q77 QuestProgress snapshot: %+v", qp)
			}
		}
	}
	if !foundQ77Prog {
		t.Fatalf("expected Q77 in buildQuestProgressList, got %+v", progList)
	}

	// Advance server tick past deadline -> auto-expires Q77, removes item 425, sends quest.state(expired=true) + warn notice + inventory.update.
	c.drain()
	room303.TickAt(time.UnixMilli(q77State.ExpiresAtMs + 1000))
	q77Exp := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q77Exp.QuestID != 77 || q77Exp.Status != "abandoned" || !q77Exp.Expired || !q77Exp.IsDelivery || q77Exp.TimeLimitSec != 130 {
		t.Fatalf("expected Q77 auto-expire quest.state, got %+v", q77Exp)
	}
	expNotice := cqDecode[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if expNotice.Level != "warn" || !strings.Contains(expNotice.Message, "Tempo da missão esgotado") {
		t.Fatalf("expected warn notice on quest expiry, got %+v", expNotice)
	}
	expInv := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !expInv.OK || expInv.Reason != "quest_expired_delivery" {
		t.Fatalf("expected quest_expired_delivery inventory.update, got %+v", expInv)
	}
	for _, it := range expInv.Items {
		if it.ItemID == 425 {
			t.Fatalf("expected delivery item 425 removed on auto-expire, still present: %+v", expInv.Items)
		}
	}
	persistedAfterExp, _ := st.GetCharacter(charID)
	if _, stillHas := persistedAfterExp.Quests[77]; stillHas {
		t.Fatalf("expected Q77 deleted from SQLite after auto-expire")
	}

	// Re-accept Q77 and verify client-initiated quest.abandon also removes item 425 cleanly.
	c.drain()
	w.handleQuestAcceptV2(sess, 22, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 77, NpcID: 13}))
	_ = c.expectType(protocol.TypeQuestState, 2*time.Second)
	_ = c.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
	c.drain()
	w.handleQuestAbandon(sess, 23, cqMustJSON(t, protocol.QuestAbandonReq{QuestID: 77}))
	q77Abandon := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q77Abandon.Status != "abandoned" || q77Abandon.Expired || !q77Abandon.IsDelivery {
		t.Fatalf("unexpected client quest.abandon quest.state: %+v", q77Abandon)
	}
	abandonInv := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !abandonInv.OK || abandonInv.Reason != "quest_abandon_delivery" {
		t.Fatalf("expected quest_abandon_delivery inventory.update, got %+v", abandonInv)
	}
	for _, it := range abandonInv.Items {
		if it.ItemID == 425 {
			t.Fatalf("expected delivery item 425 removed on client quest.abandon, still present: %+v", abandonInv.Items)
		}
	}

	// 3. Monster Book A/B/C card registration from inventory via inventory.use (4480/4481/4482) + Cash Boss Card 4506 veto.
	var lastMB protocol.MonsterBookStateResp
	for slotIdx, cardID := range []int{4480, 4481, 4482} {
		c.drain()
		w.handleInventoryUse(sess, 30+slotIdx, cqMustJSON(t, protocol.InventoryUseReq{
			Container: store.ContainerEtc,
			Slot:      slotIdx,
			ItemID:    cardID,
		}))
		useInv := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
		if !useInv.OK || useInv.Reason != "use" {
			t.Fatalf("inventory.use card %d failed: %+v", cardID, useInv)
		}
		lastMB = cqDecode[protocol.MonsterBookStateResp](t, c.expectType(protocol.TypeMonsterBookState, 2*time.Second))
		if !lastMB.OK || lastMB.Event != "card_registered" {
			t.Fatalf("expected card_registered monsterbook.state for %d, got %+v", cardID, lastMB)
		}
		_ = c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)
	}
	if len(lastMB.RegisteredCards) != 3 || lastMB.PassiveBonus == nil {
		t.Fatalf("expected 3 registered Puma cards and non-nil passive_bonus, got %+v", lastMB)
	}

	// Reject banned legacy Cash Boss Card (4506) cleanly.
	c.drain()
	w.handleInventoryUse(sess, 35, cqMustJSON(t, protocol.InventoryUseReq{
		Container: store.ContainerEtc,
		Slot:      3,
		ItemID:    4506,
	}))
	cashReject := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if cashReject.OK || cashReject.Error == "" {
		t.Fatalf("expected anti-P2W rejection for Cash Boss Card 4506, got %+v", cashReject)
	}
}

// TestParity2010_WarperMinLevelPTBRAndMonsterCardAnnouncementCounts verifies #73 (#71 items #1–#3):
//   - Map 316 ("Ponte Dioraf") + PT-BR names and min_level (5/8/15 for Wapi 442; 8/0 for Wapi 553) in warper_routes.json & npc.dialog.
//   - Server-side min_level enforcement in warper.use (rejects below min_level with 0 Zed debited; succeeds at/above min_level).
//   - Monster Card registration emits additive card_label/announcement ("Carta Puma A adicionada."),
//     unicast notice ("Anúncio : Carta Puma A adicionada.", level="announcement"), and persisted per-slot card_counts (A/B/C).
func TestParity2010_WarperMinLevelPTBRAndMonsterCardAnnouncementCounts(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Map 316 canonical PT-BR name "Ponte Dioraf" across LoadMap, MapsIndex, and portals.
	m316, ok, err := w.gameData.LoadMap(316)
	if err != nil || !ok || m316 == nil || m316.Name != "Ponte Dioraf" {
		t.Fatalf("LoadMap(316) want 'Ponte Dioraf', got ok=%v err=%v map=%+v", ok, err, m316)
	}
	if idx316, ok := w.gameData.GetMapMeta(316); !ok || idx316.Name != "Ponte Dioraf" {
		t.Fatalf("MapsIndex[316] want 'Ponte Dioraf', got ok=%v idx=%+v", ok, idx316)
	}

	c, sess, _ := cqEnterPlayer(t, srv, w, "dummy", "dummy", "WarpCardHero", 0, 2)
	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom(303): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room303, 500, 1000); err != nil {
		t.Fatalf("transitionPlayerToRoom(303): %v", err)
	}
	_ = c.expectType(protocol.TypeMapChanged, 2*time.Second)

	// Seed Lv.4 with 5000 Zed + 2x Puma Card A (4480) + 1x Puma Card B (4481) + 1x Puma Card C (4482).
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 4
		pe.Char.Zed = 5000
		pe.Char.Items = []store.ItemInstance{
			{ItemID: 4480, Container: store.ContainerEtc, Slot: 0, Count: 2},
			{ItemID: 4481, Container: store.ContainerEtc, Slot: 1, Count: 1},
			{ItemID: 4482, Container: store.ContainerEtc, Slot: 2, Count: 1},
		}
		r.syncPlayerDerivedLocked(pe)
		if err := r.store.SaveCharacter(pe.Char); err != nil {
			t.Fatalf("SaveCharacter: %v", err)
		}
		if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
			pe.Char.Items = reloaded.Items
		}
	})

	// 2. Wapi 442 dialog returns PT-BR names + min_level (5, 8, 15).
	c.drain()
	room303.HandleNpcTalk(sess.InGameID(), 10, protocol.NpcTalkReq{NpcID: 442})
	wapiDlg := cqDecode[protocol.NpcDialogResp](t, c.expectType(protocol.TypeNpcDialog, 2*time.Second))
	if len(wapiDlg.WarperRoutes) != 3 {
		t.Fatalf("expected 3 WarperRoutes for Wapi 442, got %+v", wapiDlg.WarperRoutes)
	}
	wantRoutes := []struct {
		destID   int
		destName string
		cost     int64
		minLvl   int
	}{
		{316, "Ponte Dioraf", 500, 5},
		{323, "Circo Paviola", 560, 8},
		{37, "Docas de Francis I", 2000, 15},
	}
	for i, want := range wantRoutes {
		got := wapiDlg.WarperRoutes[i]
		if got.DestMapID != want.destID || got.DestMapName != want.destName || got.CostZed != want.cost || got.MinLevel != want.minLvl || got.RequiredLevel != want.minLvl {
			t.Fatalf("Wapi 442 route[%d] mismatch: got=%+v want=%+v", i, got, want)
		}
	}

	// 3. Lv.4 player MUST be rejected by warper.use on route 0 (min_level=5) without debiting Zed!
	c.drain()
	w.handleWarperUse(sess, 11, cqMustJSON(t, protocol.WarperUseReq{NpcID: 442, RouteIndex: 0}))
	warpFail := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if warpFail.OK || !strings.Contains(warpFail.Error, "Nível mínimo 5") {
		t.Fatalf("expected Lv.4 warper.use rejected with min level 5 error, got %+v", warpFail)
	}
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		if pe.Char.Zed != 5000 {
			t.Fatalf("expected 0 Zed debited on failed min_level warp, got %d", pe.Char.Zed)
		}
		// Promote to Lv.5 to unlock route 0 (min_level=5), still below route 1 (min_level=8).
		pe.Char.Level = 5
		_ = r.store.SaveCharacter(pe.Char)
	})

	// Lv.5 rejected on route 1 (min_level=8), succeeds on route 0 (min_level=5 -> Map 316 Ponte Dioraf).
	c.drain()
	w.handleWarperUse(sess, 12, cqMustJSON(t, protocol.WarperUseReq{NpcID: 442, RouteIndex: 1}))
	warpFail8 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if warpFail8.OK || !strings.Contains(warpFail8.Error, "Nível mínimo 8") {
		t.Fatalf("expected Lv.5 warper.use route 1 rejected with min level 8, got %+v", warpFail8)
	}

	c.drain()
	w.handleWarperUse(sess, 13, cqMustJSON(t, protocol.WarperUseReq{NpcID: 442, RouteIndex: 0}))
	warpInv := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	warpOK := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !warpOK.OK || warpOK.MapID != 316 || warpOK.MapName != "Ponte Dioraf" || warpInv.Zed != 4500 {
		t.Fatalf("expected Lv.5 warp to 316 (Ponte Dioraf) debiting 500 Zed, got inv=%+v mc=%+v", warpInv, warpOK)
	}

	// On Map 316, Wapi 553 route 0 (Circo Paviola, min_level=8) rejected at Lv.5; route 1 (Vila de Elgale, min_level=0) succeeds!
	c.drain()
	w.handleWarperUse(sess, 14, cqMustJSON(t, protocol.WarperUseReq{NpcID: 553, RouteIndex: 0}))
	warp553Fail := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if warp553Fail.OK || !strings.Contains(warp553Fail.Error, "Nível mínimo 8") {
		t.Fatalf("expected Wapi 553 route 0 rejected at Lv.5, got %+v", warp553Fail)
	}
	c.drain()
	w.handleWarperUse(sess, 15, cqMustJSON(t, protocol.WarperUseReq{NpcID: 553, RouteIndex: 1}))
	_ = c.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
	warpBack := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !warpBack.OK || warpBack.MapID != 303 || warpBack.MapName != "Vila de Elgale" {
		t.Fatalf("expected Wapi 553 return to 303 (Vila de Elgale) at Lv.5, got %+v", warpBack)
	}

	// 4. Monster Card registration announcement + per-slot card_counts (A=2, B=1, C=1).
	steps := []struct {
		slot         int
		cardID       int
		wantSlot     string
		wantLabel    string
		wantAnnounce string
		wantACount   int
	}{
		{0, 4480, "A", "Carta Puma A", "Carta Puma A adicionada.", 1},
		{0, 4480, "A", "Carta Puma A", "Carta Puma A adicionada.", 2},
		{1, 4481, "B", "Carta Puma B", "Carta Puma B adicionada.", 2},
		{2, 4482, "C", "Carta Puma C", "Carta Puma C adicionada.", 2},
	}
	for i, stp := range steps {
		c.drain()
		w.handleInventoryUse(sess, 20+i, cqMustJSON(t, protocol.InventoryUseReq{
			Container: store.ContainerEtc,
			Slot:      stp.slot,
			ItemID:    stp.cardID,
		}))
		_ = c.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
		mb := cqDecode[protocol.MonsterBookStateResp](t, c.expectType(protocol.TypeMonsterBookState, 2*time.Second))
		if !mb.OK || mb.Event != "card_registered" || mb.CardItemID != stp.cardID || mb.CardSlot != stp.wantSlot || mb.CardLabel != stp.wantLabel || mb.Announcement != stp.wantAnnounce {
			t.Fatalf("step %d unexpected monsterbook.state: %+v", i, mb)
		}
		notice := cqDecode[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
		wantNotice := "Anúncio : " + stp.wantAnnounce
		if notice.Level != "announcement" || notice.Message != wantNotice {
			t.Fatalf("step %d expected announcement notice %q, got %+v", i, wantNotice, notice)
		}
		_ = c.expectType(protocol.TypePlayerStatsUpdate, 2*time.Second)

		foundPuma := false
		for _, m := range mb.UnlockedMobs {
			if m.MobID == 21 {
				foundPuma = true
				if m.CardCounts["A"] != stp.wantACount {
					t.Fatalf("step %d expected Puma card_counts[A]=%d, got %+v", i, stp.wantACount, m.CardCounts)
				}
			}
		}
		if !foundPuma {
			t.Fatalf("step %d missing Puma (21) in UnlockedMobs: %+v", i, mb.UnlockedMobs)
		}
	}

	// Query monsterbook.list to confirm persisted card_counts survive cleanly (A=2, B=1, C=1).
	c.drain()
	w.HandleMonsterBookList(sess, 30, nil)
	listed := cqDecode[protocol.MonsterBookStateResp](t, c.expectType(protocol.TypeMonsterBookState, 2*time.Second))
	if !listed.OK || len(listed.UnlockedMobs) == 0 {
		t.Fatalf("monsterbook.list failed: %+v", listed)
	}
	var pumaEntry *protocol.MonsterBookEntry
	for i := range listed.UnlockedMobs {
		if listed.UnlockedMobs[i].MobID == 21 {
			pumaEntry = &listed.UnlockedMobs[i]
		}
	}
	if pumaEntry == nil || pumaEntry.CardCounts["A"] != 2 || pumaEntry.CardCounts["B"] != 1 || pumaEntry.CardCounts["C"] != 1 {
		t.Fatalf("expected persisted Puma card_counts {A:2 B:1 C:1}, got %+v", pumaEntry)
	}
}

// TestParity2010_TownScroll432AndForestOfSpiritsMaps311To313 verifies #85 (#83 items #1–#2):
//   - Canonical PT-BR names for Maps 311 ("Entrada da Floresta dos Espíritos"), 312 ("Floresta dos Espíritos I"),
//     313 ("Floresta dos Espíritos II") across maps/*.json, maps_index.json, and linked portals (310/314/316).
//   - Pergaminho da Cidade (item_id=432) via inventory.use on Map 312:
//     - Rejected when dead (0 scrolls consumed).
//     - Consumes 1 scroll ACID (10 -> 9), emits inventory.update (reason="use") + map.changed to respawn_map_id=303
//       ("Vila de Elgale") with reason="town_scroll" & vfx="town_scroll", preserving 100% HP/MP/EXP (no fake death).
func TestParity2010_TownScroll432AndForestOfSpiritsMaps311To313(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Canonical PT-BR names for Maps 311, 312, 313 + linked portals.
	wantMaps := map[int]string{
		311: "Entrada da Floresta dos Espíritos",
		312: "Floresta dos Espíritos I",
		313: "Floresta dos Espíritos II",
	}
	for mid, want := range wantMaps {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil || md.Name != want {
			t.Fatalf("LoadMap(%d) want %q, got ok=%v err=%v map=%+v", mid, want, ok, err, md)
		}
		if idx, ok := w.gameData.GetMapMeta(mid); !ok || idx.Name != want {
			t.Fatalf("MapsIndex[%d] want %q, got ok=%v idx=%+v", mid, want, ok, idx)
		}
	}
	checkPortal := func(srcMap, destMap int, wantName string) {
		t.Helper()
		md, ok, err := w.gameData.LoadMap(srcMap)
		if err != nil || !ok || md == nil {
			t.Fatalf("LoadMap(%d): ok=%v err=%v", srcMap, ok, err)
		}
		for _, p := range md.Portals {
			if p.EndID == destMap {
				if p.TargetName != wantName {
					t.Fatalf("portal %d->%d want TargetName=%q, got %q", srcMap, destMap, wantName, p.TargetName)
				}
				return
			}
		}
		t.Fatalf("expected portal %d->%d in map_%d.json", srcMap, destMap, srcMap)
	}
	checkPortal(310, 311, "Entrada da Floresta dos Espíritos")
	checkPortal(311, 312, "Floresta dos Espíritos I")
	checkPortal(312, 313, "Floresta dos Espíritos II")
	checkPortal(314, 313, "Floresta dos Espíritos II")
	checkPortal(316, 313, "Floresta dos Espíritos II")

	// 2. Enter Map 312 ("Floresta dos Espíritos I", respawn_map_id=303) with 10x Town Scroll (432) and 123 EXP.
	c, sess, snap := cqEnterPlayer(t, srv, w, "dummy", "dummy", "ScrollHero", 0, 2)
	charID := snap.Self.CharID

	room312, err := w.getOrCreateRoom(312)
	if err != nil {
		t.Fatalf("getOrCreateRoom(312): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room312, 500, 600); err != nil {
		t.Fatalf("transitionPlayerToRoom(312): %v", err)
	}
	mc312 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc312.MapName != "Floresta dos Espíritos I" {
		t.Fatalf("expected Map 312 MapName 'Floresta dos Espíritos I', got %q", mc312.MapName)
	}

	var beforeHP, beforeMP int
	room312.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 14
		pe.Char.Exp = 123
		pe.Char.Items = []store.ItemInstance{
			{ItemID: protocol.ItemIDTownScroll, Container: store.ContainerEtc, Slot: 2, Count: 10},
		}
		r.syncPlayerDerivedLocked(pe)
		beforeHP = pe.Char.HP
		beforeMP = pe.Char.MP
		// First test dead-player guard: must NOT consume scroll.
		pe.Dead = true
		pe.Char.HP = 0
		_ = r.store.SaveCharacter(pe.Char)
		if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
			pe.Char.Items = reloaded.Items
		}
	})

	c.drain()
	w.handleInventoryUse(sess, 40, cqMustJSON(t, protocol.InventoryUseReq{
		Container: store.ContainerEtc,
		Slot:      2,
		ItemID:    protocol.ItemIDTownScroll,
	}))
	deadUse := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if deadUse.OK {
		t.Fatalf("expected dead player Town Scroll use rejected, got %+v", deadUse)
	}

	// Revive player and use Town Scroll (432) -> consumes 10->9 ACID and teleports cleanly to Map 303 ("Vila de Elgale").
	room312.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Dead = false
		pe.Char.HP = beforeHP
		pe.Char.MP = beforeMP
		_ = r.store.SaveCharacter(pe.Char)
	})
	c.drain()
	w.handleInventoryUse(sess, 41, cqMustJSON(t, protocol.InventoryUseReq{
		Container: store.ContainerEtc,
		Slot:      2,
		ItemID:    protocol.ItemIDTownScroll,
	}))
	invUpd := cqDecode[protocol.InventoryUpdateResp](t, c.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	if !invUpd.OK || invUpd.Reason != "use" {
		t.Fatalf("expected Town Scroll inventory.update ok reason=use, got %+v", invUpd)
	}
	scrollCount := 0
	for _, it := range invUpd.Items {
		if it.ItemID == protocol.ItemIDTownScroll {
			scrollCount += it.Count
		}
	}
	if scrollCount != 9 {
		t.Fatalf("expected Town Scroll stack 10->9, got %d (%+v)", scrollCount, invUpd.Items)
	}

	mcTown := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !mcTown.OK || mcTown.FromMapID != 312 || mcTown.MapID != 303 || mcTown.MapName != "Vila de Elgale" || mcTown.Reason != "town_scroll" || mcTown.VFX != "town_scroll" {
		t.Fatalf("unexpected Town Scroll map.changed: %+v", mcTown)
	}

	// Verify SQLite persistence: MapID=303, 9 scrolls remaining, Exp=123 untouched, HP/MP intact (no fake death).
	persisted, ok := st.GetCharacter(charID)
	if !ok || persisted.MapID != 303 || persisted.Exp != 123 || persisted.HP != beforeHP || persisted.MP != beforeMP {
		t.Fatalf("expected clean Town Scroll persistence (map=303 exp=123 hp=%d mp=%d), got %+v", beforeHP, beforeMP, persisted)
	}
}

// TestParity2010_Maps317To323AndQuestProgressObjectivesOnKillAndPickup verifies #94 (#92 items #1–#2):
//   - Canonical PT-BR names for Maps 317..323 (317="Colina de Elgale I" .. 320="Colina de Elgale IV",
//     321 & 322="Colina de Elgale V", 323="Circo Paviola") + linked portals.
//   - Incremental quest.state notifications with objectives[].target_name & updated counts on BOTH:
//     - Gather item drop pickup (canonical Q78 Neutralizer Craft I, looting Hermit's Leaf 758 -> 1/10 -> 2/10).
//     - Mob kills (both curated kill quest Q2 Yellow Puma AND canonical kill quest Q5 Leaf Puma).
func TestParity2010_Maps317To323AndQuestProgressObjectivesOnKillAndPickup(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Canonical PT-BR names for Maps 317..323 + linked portals.
	wantMaps := map[int]string{
		317: "Colina de Elgale I",
		318: "Colina de Elgale II",
		319: "Colina de Elgale III",
		320: "Colina de Elgale IV",
		321: "Colina de Elgale V",
		322: "Colina de Elgale V",
		323: "Circo Paviola",
	}
	for mid, want := range wantMaps {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil || md.Name != want {
			t.Fatalf("LoadMap(%d) want %q, got ok=%v err=%v map=%+v", mid, want, ok, err, md)
		}
		if idx, ok := w.gameData.GetMapMeta(mid); !ok || idx.Name != want {
			t.Fatalf("MapsIndex[%d] want %q, got ok=%v idx=%+v", mid, want, ok, idx)
		}
	}
	checkPortal := func(srcMap, destMap int, wantName string) {
		t.Helper()
		md, ok, err := w.gameData.LoadMap(srcMap)
		if err != nil || !ok || md == nil {
			t.Fatalf("LoadMap(%d): ok=%v err=%v", srcMap, ok, err)
		}
		for _, p := range md.Portals {
			if p.EndID == destMap {
				if p.TargetName != wantName {
					t.Fatalf("portal %d->%d want TargetName=%q, got %q", srcMap, destMap, wantName, p.TargetName)
				}
				return
			}
		}
		t.Fatalf("expected portal %d->%d in map_%d.json", srcMap, destMap, srcMap)
	}
	checkPortal(316, 317, "Colina de Elgale I")
	checkPortal(320, 322, "Colina de Elgale V")
	checkPortal(322, 323, "Circo Paviola")
	checkPortal(324, 323, "Circo Paviola")

	// 2. Enter Map 317 ("Colina de Elgale I") with active Q78 (Neutralizer Craft I: 10x Hermit's Leaf 758, 20x 4933)
	//    and active Q5 (canonical kill Leaf Puma 74) and active Q2 (curated kill Yellow Puma 21).
	c, sess, snap := cqEnterPlayer(t, srv, w, "dummy", "dummy", "HillQuestHero", 0, 2)
	room317, err := w.getOrCreateRoom(317)
	if err != nil {
		t.Fatalf("getOrCreateRoom(317): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room317, 500, 600); err != nil {
		t.Fatalf("transitionPlayerToRoom(317): %v", err)
	}
	mc317 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if mc317.MapName != "Colina de Elgale I" {
		t.Fatalf("expected Map 317 MapName 'Colina de Elgale I', got %q", mc317.MapName)
	}

	room317.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 15
		if pe.Char.Quests == nil {
			pe.Char.Quests = make(map[int]*store.StoredQuest)
		}
		pe.Char.Quests[78] = &store.StoredQuest{QuestID: 78, Status: "active", Progress: 0, Objectives: map[string]int{}}
		pe.Char.Quests[5] = &store.StoredQuest{QuestID: 5, Status: "active", Progress: 0, Objectives: map[string]int{}}
		pe.Char.Quests[3021] = &store.StoredQuest{QuestID: 3021, Status: "active", Progress: 0}
		_ = r.store.SaveCharacter(pe.Char)
	})

	// 2a. Looting Hermit's Leaf (758) via drop.pickup emits incremental quest.state for Q78 with TargetName + Current=1, then Current=2!
	for wantCur := 1; wantCur <= 2; wantCur++ {
		c.drain()
		drop, err := room317.SpawnMobDrop(snap.Self.InGameID, 758, 1, 505, 600, time.Now())
		if err != nil || drop == nil {
			t.Fatalf("SpawnMobDrop(758): err=%v", err)
		}
		w.handleDropPickup(sess, 50+wantCur, cqMustJSON(t, protocol.DropPickupReq{ObjectID: drop.ObjectID}))
		_ = c.expectType(protocol.TypeDropPickup, 2*time.Second)
		_ = c.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
		qs := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
		if qs.QuestID != 78 || qs.Name != "Neutralizer Craft I" || qs.Status != "active" {
			t.Fatalf("expected incremental Q78 quest.state on drop.pickup, got %+v", qs)
		}
		foundLeaf := false
		for _, obj := range qs.Objectives {
			if obj.Kind == "item" && obj.TargetID == 758 {
				foundLeaf = true
				if obj.TargetName == "" || obj.Current != wantCur || obj.Required != 10 {
					t.Fatalf("expected Q78 item 758 objective with target_name and %d/10, got %+v", wantCur, obj)
				}
			}
		}
		if !foundLeaf {
			t.Fatalf("expected Q78 objectives to include item 758, got %+v", qs.Objectives)
		}
	}

	// 2b. Killing a canonical target mob (Leaf Puma 74 -> Q5) AND curated target mob (Yellow Puma 21 -> Q2)
	//     BOTH emit quest.state with populated objectives[].target_name and incremented current count!
	killTargetAndExpect := func(mobID, wantQuestID int) {
		t.Helper()
		c.drain()
		var mobOID int
		room317.runLocked(func(r *MapRoom) {
			pe, _ := r.getPlayerBySession(sess)
			mobOID = 900000 + mobID
			inst := &NPCInstance{
				ObjectID:  mobOID,
				NpcID:     mobID,
				Name:      cqResolveObjectiveName(r.gameData, "mob", mobID),
				Role:      "mob",
				IsHostile: true,
				Alive:     true,
				HP:        1,
				MaxHP:     1,
				X:         pe.Char.X,
				Y:         pe.Char.Y,
			}
			r.npcs[mobOID] = inst
			r.killMobLocked(inst, pe)
		})
		qs := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
		if qs.QuestID != wantQuestID || len(qs.Objectives) == 0 {
			t.Fatalf("expected quest.state for Q%d with objectives on killing mob %d, got %+v", wantQuestID, mobID, qs)
		}
		if qs.Objectives[0].Kind != "mob" || qs.Objectives[0].TargetID != mobID || qs.Objectives[0].TargetName == "" || qs.Objectives[0].Current != 1 {
			t.Fatalf("expected Q%d mob objective with non-empty TargetName and Current=1, got %+v", wantQuestID, qs.Objectives[0])
		}
	}
	killTargetAndExpect(74, 5)
	killTargetAndExpect(21, 3021)
}

// TestParity2010_MissionMapPTBRQuest80AndBlackMagicStone276TargetFlags verifies #106 (#104 items #2–#3):
//   - All 15 "[Mapa de Missão]" maps (incl. 41, 45, 10) translated to PT-BR across maps/*.json, maps_index.json, and linked portals.
//   - Mission quest Q80 (Neutralizer Craft III: portal_id=41, time_min=5 -> 300s) exposes additive is_mission=true,
//     mission_map_id=41, time_limit_sec=300, expires_at_ms & remaining_sec across npc.dialog, quest.state, and QuestProgress.
//   - Entering Mission Map 41 ("[Mapa de Missão]") returns MapName="[Mapa de Missão]", MapMeta.IsMissionMap=true,
//     and Black Magic Stone (mob_id=276) with is_mission_target=true, hide_level=true, level=0, is_hostile=true, max_hp=12568
//     (while standard Yellow Easter mob_id=22 has is_mission_target=false, hide_level=false, level>0).
func TestParity2010_MissionMapPTBRQuest80AndBlackMagicStone276TargetFlags(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Canonical PT-BR "[Mapa de Missão]" across LoadMap, MapsIndex, and Map 319 portals -> 41/45.
	for _, mid := range []int{10, 41, 45} {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil || md.Name != "[Mapa de Missão]" {
			t.Fatalf("LoadMap(%d) want '[Mapa de Missão]', got ok=%v err=%v map=%+v", mid, ok, err, md)
		}
		if idx, ok := w.gameData.GetMapMeta(mid); !ok || idx.Name != "[Mapa de Missão]" || !idx.IsMissionMap {
			t.Fatalf("MapsIndex[%d] want '[Mapa de Missão]' IsMissionMap=true, got ok=%v idx=%+v", mid, ok, idx)
		}
	}
	m319, ok, err := w.gameData.LoadMap(319)
	if err != nil || !ok || m319 == nil {
		t.Fatalf("LoadMap(319): ok=%v err=%v", ok, err)
	}
	found41, found45 := false, false
	for _, p := range m319.Portals {
		if p.EndID == 41 {
			found41 = true
			if p.TargetName != "[Mapa de Missão]" {
				t.Fatalf("expected map 319 portal -> 41 TargetName '[Mapa de Missão]', got %q", p.TargetName)
			}
		}
		if p.EndID == 45 {
			found45 = true
			if p.TargetName != "[Mapa de Missão]" {
				t.Fatalf("expected map 319 portal -> 45 TargetName '[Mapa de Missão]', got %q", p.TargetName)
			}
		}
	}
	if !found41 || !found45 {
		t.Fatalf("expected map 319 portals -> 41 & 45, got %+v", m319.Portals)
	}

	// 2. Accept timed mission quest Q80 (Neutralizer Craft III: from=259, portal_id=41, 5m=300s) and verify wire metadata.
	c, sess, _ := cqEnterPlayer(t, srv, w, "dummy", "dummy", "MissionHero", 0, 2)
	room319, err := w.getOrCreateRoom(319)
	if err != nil {
		t.Fatalf("getOrCreateRoom(319): %v", err)
	}
	if err := w.transitionPlayerToRoom(sess, room319, 500, 600); err != nil {
		t.Fatalf("transitionPlayerToRoom(319): %v", err)
	}
	_ = c.expectType(protocol.TypeMapChanged, 2*time.Second)

	room319.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		pe.Char.Level = 16
		if pe.Char.Quests == nil {
			pe.Char.Quests = make(map[int]*store.StoredQuest)
		}
		pe.Char.Quests[79] = &store.StoredQuest{QuestID: 79, Status: "completed", Progress: 1}
		_ = r.store.SaveCharacter(pe.Char)
	})

	c.drain()
	w.handleQuestAcceptV2(sess, 60, cqMustJSON(t, protocol.QuestAcceptReq{QuestID: 80, NpcID: 259}))
	q80State := cqDecode[protocol.QuestStateResp](t, c.expectType(protocol.TypeQuestState, 2*time.Second))
	if q80State.Error != "" || q80State.Status != "active" || !q80State.IsMission || q80State.MissionMapID != 41 || q80State.TimeLimitSec != 300 || q80State.ExpiresAtMs <= 0 || q80State.RemainingSec < 295 || q80State.RemainingSec > 300 {
		t.Fatalf("unexpected Q80 mission quest.state: %+v", q80State)
	}

	var progList []protocol.QuestProgress
	room319.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sess)
		progList = r.buildQuestProgressList(pe.Char)
	})
	foundQ80 := false
	for _, qp := range progList {
		if qp.QuestID == 80 {
			foundQ80 = true
			if !qp.IsMission || qp.MissionMapID != 41 || qp.TimeLimitSec != 300 || qp.ExpiresAtMs != q80State.ExpiresAtMs || qp.RemainingSec <= 0 {
				t.Fatalf("unexpected Q80 QuestProgress: %+v", qp)
			}
		}
	}
	if !foundQ80 {
		t.Fatalf("expected Q80 in buildQuestProgressList, got %+v", progList)
	}

	// 3. Enter instanced Mission Map 41 via map.change -> verify "[Mapa de Missão]", IsMissionMap=true,
	//    Black Magic Stone (276) is_mission_target=true & hide_level=true, Yellow Easter (22) normal.
	c.drain()
	w.handleMapChangeV2(sess, 61, cqMustJSON(t, protocol.MapChangeReq{TargetMapID: 41}))
	mc41 := cqDecode[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !mc41.OK || mc41.MapID != 41 || mc41.MapName != "[Mapa de Missão]" || mc41.MapMeta == nil || !mc41.MapMeta.IsMissionMap {
		t.Fatalf("unexpected Mission Map 41 map.changed: ok=%v map=%d name=%q meta=%+v", mc41.OK, mc41.MapID, mc41.MapName, mc41.MapMeta)
	}
	foundStone, foundEaster := false, false
	for _, n := range mc41.NPCs {
		switch n.MobID {
		case 276:
			foundStone = true
			if !n.IsMissionTarget || !n.HideLevel || n.Level != 0 || !n.IsHostile || n.Role != "mob" || n.MaxHP != 12568 {
				t.Fatalf("unexpected Black Magic Stone (276) state: %+v", n)
			}
		case 22:
			foundEaster = true
			if n.IsMissionTarget || n.HideLevel || n.Level <= 0 {
				t.Fatalf("unexpected Yellow Easter (22) state: %+v", n)
			}
		}
	}
	if !foundStone || !foundEaster {
		t.Fatalf("expected both Black Magic Stone (276) and Yellow Easter (22) on Map 41, got stone=%v easter=%v", foundStone, foundEaster)
	}
}

// TestParity2010_Maps336To338AndPlayerOptionsSocialRefusals verifies #118 (#116 items #1–#3):
//   - Maps 336..338 canonical PT-BR names ("Floresta Contaminada I..III") + linked portals (322/336/337/338).
//   - `player.options` (Game_Options op 74): clamps bgm_level/sfx_level into 0..5, echoes ok=true,
//     and enforces live refusal flags across whisper, party invite, friend invite, P2P trade, and mail.
func TestParity2010_Maps336To338AndPlayerOptionsSocialRefusals(t *testing.T) {
	srv, w, _ := cqSetupWorld(t, Options{TickInterval: time.Hour})

	// 1. Maps 336..338 canonical PT-BR names + linked portals.
	wantMaps := map[int]string{
		336: "Floresta Contaminada I",
		337: "Floresta Contaminada II",
		338: "Floresta Contaminada III",
	}
	for mid, want := range wantMaps {
		md, ok, err := w.gameData.LoadMap(mid)
		if err != nil || !ok || md == nil || md.Name != want {
			t.Fatalf("LoadMap(%d) want %q, got ok=%v err=%v map=%+v", mid, want, ok, err, md)
		}
		if idx, ok := w.gameData.GetMapMeta(mid); !ok || idx.Name != want {
			t.Fatalf("MapsIndex[%d] want %q, got ok=%v idx=%+v", mid, want, ok, idx)
		}
	}
	m322, ok, err := w.gameData.LoadMap(322)
	if err != nil || !ok || m322 == nil {
		t.Fatalf("LoadMap(322): ok=%v err=%v", ok, err)
	}
	found336 := false
	for _, p := range m322.Portals {
		if p.EndID == 336 {
			found336 = true
			if p.TargetName != "Floresta Contaminada I" {
				t.Fatalf("expected Map 322 portal -> 336 TargetName 'Floresta Contaminada I', got %q", p.TargetName)
			}
		}
	}
	if !found336 {
		t.Fatalf("expected Map 322 portal -> 336")
	}

	// 2. Two players on Map 303: Player B enables all 7 refusal flags + out-of-range audio levels (-1, 9 -> clamped 0, 5).
	cA, sessA, _ := cqEnterPlayer(t, srv, w, "dummy", "dummy", "OptAlice", 0, 2)
	cB, sessB, snapB := cqEnterPlayer(t, srv, w, "wk3r", "wk3r", "OptBob", 0, 1)

	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom(303): %v", err)
	}
	_ = w.transitionPlayerToRoom(sessA, room303, 500, 1000)
	_ = w.transitionPlayerToRoom(sessB, room303, 520, 1000)
	_ = cA.expectType(protocol.TypeMapChanged, 2*time.Second)
	_ = cB.expectType(protocol.TypeMapChanged, 2*time.Second)

	cB.drain()
	w.handlePlayerOptions(sessB, 10, cqMustJSON(t, protocol.PlayerOptions{
		BgmLevel:         -1,
		SfxLevel:         9,
		RefuseWhisper:    true,
		RefuseParty:      true,
		RefuseFriend:     true,
		RefuseTrade:      true,
		RefuseQuestAlert: true,
		RefuseMail:       true,
		RefusePvP:        true,
	}))
	optAck := cqDecode[protocol.PlayerOptions](t, cB.expectType(protocol.TypePlayerOptions, 2*time.Second))
	if optAck.OK == nil || !*optAck.OK || optAck.BgmLevel != 0 || optAck.SfxLevel != 5 || !optAck.RefuseWhisper || !optAck.RefuseParty || !optAck.RefuseFriend || !optAck.RefuseTrade || !optAck.RefuseMail || !optAck.RefusePvP {
		t.Fatalf("unexpected player.options ack: %+v", optAck)
	}

	// 3. Enforce all 5 live social refusal checks from Alice -> Bob!
	cA.drain()
	w.handleChatWhisper(sessA, 11, cqMustJSON(t, protocol.ChatWhisper{ToName: "OptBob", Message: "oi"}))
	whispReject := cqDecode[protocol.ChatWhisper](t, cA.expectType(protocol.TypeChatWhisper, 2*time.Second))
	if whispReject.OK == nil || *whispReject.OK || !strings.Contains(whispReject.Error, "sussurros") {
		t.Fatalf("expected whisper refused, got %+v", whispReject)
	}

	w.handlePartyInvite(sessA, 12, cqMustJSON(t, protocol.PartyInviteReq{TargetInGameID: snapB.Self.InGameID}))
	partyReject := cqDecode[protocol.PartyStateResp](t, cA.expectType(protocol.TypePartyState, 2*time.Second))
	if partyReject.OK || !strings.Contains(partyReject.Error, "grupo") {
		t.Fatalf("expected party invite refused, got %+v", partyReject)
	}

	w.handleFriendInvite(sessA, 13, cqMustJSON(t, protocol.FriendInviteReq{TargetName: "OptBob"}))
	friendReject := cqDecode[protocol.FriendStateResp](t, cA.expectType(protocol.TypeFriendState, 2*time.Second))
	if friendReject.OK || !strings.Contains(friendReject.Error, "amizade") {
		t.Fatalf("expected friend invite refused, got %+v", friendReject)
	}

	w.handleTradeRequest(sessA, 14, cqMustJSON(t, protocol.TradeRequestReq{TargetInGameID: snapB.Self.InGameID}))
	tradeReject := cqDecode[protocol.TradeStateResp](t, cA.expectType(protocol.TypeTradeState, 2*time.Second))
	if tradeReject.OK || !strings.Contains(tradeReject.Error, "troca") {
		t.Fatalf("expected trade request refused, got %+v", tradeReject)
	}

	w.handleMailSend(sessA, 15, cqMustJSON(t, protocol.MailSendReq{ToName: "OptBob", Subject: "Hi", Body: "Test"}))
	mailReject := cqDecode[protocol.MailStateResp](t, cA.expectType(protocol.TypeMailState, 2*time.Second))
	if mailReject.OK || !strings.Contains(mailReject.Error, "mensagens") {
		t.Fatalf("expected mail send refused, got %+v", mailReject)
	}

	// 4. Clearing refusals restores whisper delivery immediately!
	cB.drain()
	w.handlePlayerOptions(sessB, 16, cqMustJSON(t, protocol.PlayerOptions{BgmLevel: 4, SfxLevel: 4}))
	optClear := cqDecode[protocol.PlayerOptions](t, cB.expectType(protocol.TypePlayerOptions, 2*time.Second))
	if optClear.OK == nil || !*optClear.OK || optClear.BgmLevel != 4 || optClear.SfxLevel != 4 || optClear.RefuseWhisper {
		t.Fatalf("unexpected cleared player.options ack: %+v", optClear)
	}
	cA.drain()
	cB.drain()
	w.handleChatWhisper(sessA, 17, cqMustJSON(t, protocol.ChatWhisper{ToName: "OptBob", Message: "agora sim"}))
	whispOK := cqDecode[protocol.ChatWhisper](t, cA.expectType(protocol.TypeChatWhisper, 2*time.Second))
	whispRecv := cqDecode[protocol.ChatWhisper](t, cB.expectType(protocol.TypeChatWhisper, 2*time.Second))
	if whispOK.OK == nil || !*whispOK.OK || whispRecv.Message != "agora sim" {
		t.Fatalf("expected whisper delivered after clearing refusal: ok=%+v recv=%+v", whispOK, whispRecv)
	}
}

// TestParity2010_PlayerRestartToCharSelectAndChannelLifecycle verifies #126 (`player.restart` op 73):
//   - StateInGame -> StateLobby ("char_select"): saves character ACID, broadcasts player.leave to observer,
//     cancels active P2P trade, preserves channel load, replies char.list echoing seq, and allows immediate
//     char.select + world.enter re-entry on the same WebSocket.
//   - StateInGame -> StateLobby ("channel"): leaves room (player.leave), decrements channel load & clears
//     channel, replies channel.list echoing seq, and allows channel.select + char.select + world.enter.
func TestParity2010_PlayerRestartToCharSelectAndChannelLifecycle(t *testing.T) {
	srv, w, st := cqSetupWorld(t, Options{TickInterval: time.Hour})

	cA, sessA, snapA := cqEnterPlayer(t, srv, w, "dummy", "dummy", "RestartHero", 0, 2)
	cObs, sessObs, snapObs := cqEnterPlayer(t, srv, w, "wk3r", "wk3r", "RestartWatcher", 0, 1)

	room303, err := w.getOrCreateRoom(303)
	if err != nil {
		t.Fatalf("getOrCreateRoom(303): %v", err)
	}
	_ = w.transitionPlayerToRoom(sessA, room303, 500, 1000)
	_ = w.transitionPlayerToRoom(sessObs, room303, 520, 1000)
	_ = cA.expectType(protocol.TypeMapChanged, 2*time.Second)
	_ = cObs.expectType(protocol.TypeMapChanged, 2*time.Second)

	// Modify Zed in-memory and open a P2P trade to verify restart saves ACID and cancels active trade.
	room303.runLocked(func(r *MapRoom) {
		pe, _ := r.getPlayerBySession(sessA)
		pe.Char.Zed = 4321
	})
	w.handleTradeRequest(sessA, 5, cqMustJSON(t, protocol.TradeRequestReq{TargetInGameID: snapObs.Self.InGameID}))
	_ = cA.expectType(protocol.TypeTradeState, 2*time.Second)
	_ = cObs.expectType(protocol.TypeTradeState, 2*time.Second)

	// 1. player.restart {"target": "char_select"} -> cancels trade, broadcasts player.leave, saves Zed=4321,
	//    transitions to StateLobby keeping channel, and replies char.list echoing seq=77.
	cA.drain()
	cObs.drain()
	w.dispatch(sessA, protocol.Envelope{
		Type:    protocol.TypePlayerRestart,
		Seq:     77,
		Payload: cqMustJSON(t, protocol.PlayerRestartReq{Target: "char_select"}),
	})
	charListEnv := cA.expectType(protocol.TypeCharList, 2*time.Second)
	if charListEnv.Seq != 77 {
		t.Fatalf("expected char.list seq=77, got %d", charListEnv.Seq)
	}
	charList := cqDecode[protocol.CharListResp](t, charListEnv)
	if len(charList.Characters) == 0 {
		t.Fatalf("expected characters in char.list after player.restart, got %+v", charList)
	}
	if sessA.State() != StateLobby || sessA.InGameID() != 0 {
		t.Fatalf("expected StateLobby & InGameID=0 after restart, got state=%v igid=%d", sessA.State(), sessA.InGameID())
	}
	if wID, chID := sessA.Channel(); wID == 0 || chID == 0 {
		t.Fatalf("expected channel preserved on target=char_select, got (%d,%d)", wID, chID)
	}
	// Observer sees player.leave for RestartHero and cancelled trade!
	leaveEv := cqDecode[protocol.PlayerLeave](t, cObs.expectType(protocol.TypePlayerLeave, 2*time.Second))
	if leaveEv.InGameID != snapA.Self.InGameID {
		t.Fatalf("expected player.leave for inGameID=%d, got %+v", snapA.Self.InGameID, leaveEv)
	}
	persisted, ok := st.GetCharacter(snapA.Self.CharID)
	if !ok || persisted.Zed != 4321 {
		t.Fatalf("expected Zed=4321 saved ACID on player.restart, got %+v", persisted)
	}
	if w.tradeManager().IsCharTrading(snapA.Self.CharID) || w.tradeManager().IsCharTrading(snapObs.Self.CharID) {
		t.Fatalf("expected active trade cancelled on player.restart")
	}

	// Out-of-state check: player.restart in StateLobby must be rejected (notice warn).
	cA.drain()
	w.dispatch(sessA, protocol.Envelope{
		Type:    protocol.TypePlayerRestart,
		Seq:     78,
		Payload: cqMustJSON(t, protocol.PlayerRestartReq{Target: "char_select"}),
	})
	_ = cA.expectType(protocol.TypeNotice, 2*time.Second)

	// Re-enter world immediately on the SAME WebSocket via char.select + world.enter!
	cA.drain()
	w.dispatch(sessA, protocol.Envelope{
		Type:    protocol.TypeCharSelect,
		Seq:     79,
		Payload: cqMustJSON(t, protocol.CharSelectReq{Slot: 0, Name: "RestartHero"}),
	})
	selResp := cqDecode[protocol.CharSelectedResp](t, cA.expectType(protocol.TypeCharSelected, 2*time.Second))
	if !selResp.OK || selResp.Name != "RestartHero" {
		t.Fatalf("re-select after player.restart failed: %+v", selResp)
	}
	w.dispatch(sessA, protocol.Envelope{
		Type:    protocol.TypeWorldEnter,
		Seq:     80,
		Payload: cqMustJSON(t, protocol.WorldEnterReq{CharName: "RestartHero"}),
	})
	reSnap := cqDecode[protocol.WorldSnapshot](t, cA.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	if reSnap.Self.Name != "RestartHero" || sessA.State() != StateInGame {
		t.Fatalf("re-enter world after player.restart failed: snap=%+v state=%v", reSnap.Self, sessA.State())
	}

	// 2. player.restart {"target": "channel"} -> leaves room, decrements channel load, clears channel,
	//    transitions to StateLobby, and replies channel.list echoing seq=81.
	cA.drain()
	w.dispatch(sessA, protocol.Envelope{
		Type:    protocol.TypePlayerRestart,
		Seq:     81,
		Payload: cqMustJSON(t, protocol.PlayerRestartReq{Target: "channel"}),
	})
	chanListEnv := cA.expectType(protocol.TypeChannelList, 2*time.Second)
	if chanListEnv.Seq != 81 {
		t.Fatalf("expected channel.list seq=81, got %d", chanListEnv.Seq)
	}
	chanList := cqDecode[protocol.ChannelListResp](t, chanListEnv)
	if len(chanList.Servers) == 0 {
		t.Fatalf("expected non-empty channel.list after player.restart(channel)")
	}
	if sessA.State() != StateLobby {
		t.Fatalf("expected StateLobby after player.restart(channel), got %v", sessA.State())
	}
	if wID, chID := sessA.Channel(); wID != 0 || chID != 0 {
		t.Fatalf("expected channel cleared on target=channel, got (%d,%d)", wID, chID)
	}
	// Verify immediate channel.select works on the same WS!
	w.dispatch(sessA, protocol.Envelope{
		Type:    protocol.TypeChannelSelect,
		Seq:     82,
		Payload: cqMustJSON(t, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 2}),
	})
	chSel := cqDecode[protocol.ChannelSelectedResp](t, cA.expectType(protocol.TypeChannelSelected, 2*time.Second))
	if chSel.ChannelID != 2 || chSel.ChannelLabel != "CH.A - 02" {
		t.Fatalf("expected channel re-select CH.A - 02 after restart(channel), got %+v", chSel)
	}
}
