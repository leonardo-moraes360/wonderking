package world

import (
	"testing"
	"time"

	"wonder-world/server/internal/protocol"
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
