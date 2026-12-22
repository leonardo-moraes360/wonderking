package data

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"wonder-world/server/internal/protocol"
)

func TestBaseStatsForClassAll4Classes(t *testing.T) {
	want := map[int]protocol.Stats{
		1: {Str: 13, Dex: 9, Int: 3, Vit: 17, Luck: 5, Wis: 5},  // Swordsman
		2: {Str: 6, Dex: 6, Int: 14, Vit: 15, Luck: 3, Wis: 11}, // Mage
		3: {Str: 7, Dex: 11, Int: 5, Vit: 15, Luck: 9, Wis: 6},  // Thief
		4: {Str: 6, Dex: 13, Int: 8, Vit: 15, Luck: 6, Wis: 7},  // Scout
	}

	for classID, expected := range want {
		got := BaseStatsForClass(classID)
		if got != expected {
			t.Errorf("BaseStatsForClass(%d) = %+v, want %+v", classID, got, expected)
		}
	}

	// Verify Job2/Job3 branches resolve to their canonical Job1 base stats
	// (including verified 11=Archer->20=Ranger and 12=Gunner->19=Gunslinger).
	branchToJob1 := map[int]int{
		5: 1, 6: 1, 13: 1, 14: 1,
		7: 2, 8: 2, 15: 2, 16: 2,
		9: 3, 10: 3, 17: 3, 18: 3,
		11: 4, 12: 4, 19: 4, 20: 4,
	}
	for jobID, job1 := range branchToJob1 {
		if got := ResolveJob1(jobID); got != job1 {
			t.Errorf("ResolveJob1(%d) = %d, want %d", jobID, got, job1)
		}
		if got := BaseStatsForClass(jobID); got != want[job1] {
			t.Errorf("BaseStatsForClass(%d) = %+v, want %+v", jobID, got, want[job1])
		}
	}

	// Invalid and excluded Job4 IDs (21..28) must return 0 / empty stats.
	for _, invalid := range []int{-1, 0, 21, 22, 25, 28, 99} {
		if got := ResolveJob1(invalid); got != 0 {
			t.Errorf("ResolveJob1(%d) = %d, want 0", invalid, got)
		}
		if got := BaseStatsForClass(invalid); got != (protocol.Stats{}) {
			t.Errorf("BaseStatsForClass(%d) = %+v, want zero stats", invalid, got)
		}
	}
}

func TestCalculateDerivedStatsAll4Classes(t *testing.T) {
	tests := []struct {
		name      string
		classID   int
		level     int
		wantHP    int
		wantMP    int
		wantMelee int
		wantRange int
		wantHit   int
		wantMagic int
		wantEva   int
		wantCrit  int
		wantDef   int
		wantEDmg  int
		wantEDef  int
		wantSpd   float64
		wantJump  float64
		wantHPReg int
		wantMPReg int
	}{
		{
			name:      "Swordsman Lv1",
			classID:   1,
			level:     1,
			wantHP:    117, // int(20.0*1 + 5.75*17) = 117.75
			wantMP:    25,  // int(8.0*1 + 3.4*5) = 25.0
			wantMelee: 5,   // int(0.4*13) = 5.2
			wantRange: 0,
			wantHit:   37,  // int(4.2*9) = 37.8
			wantMagic: 1,   // int(0.55*3) = 1.65
			wantEva:   6,   // int(1.35*5) = 6.75
			wantCrit:  1,   // int(0.25*5) = 1.25
			wantDef:   1,   // int(0.11*17) = 1.87
			wantEDmg:  0,   // int(0.4*1) = 0.4
			wantEDef:  0,   // int(0.1*1 + 0.045*5) = 0.325
			wantSpd:   2.8,
			wantJump:  14.5,
			wantHPReg: 18, // int(17 + 1*1.2) = 18.2
			wantMPReg: 6,  // int(5 + 1*1.2) = 6.2
		},
		{
			name:      "Mage Lv1",
			classID:   2,
			level:     1,
			wantHP:    63, // int(12.0*1 + 3.45*15) = 63.75
			wantMP:    55, // int(16.0*1 + 3.6*11) = 55.6
			wantMelee: 1,  // int(0.3*6) = 1.8
			wantRange: 0,
			wantHit:   37, // int(6.2*6) = 37.2
			wantMagic: 11, // int(0.85*14) = 11.9
			wantEva:   4,  // int(1.35*3) = 4.05
			wantCrit:  0,  // int(0.25*3) = 0.75
			wantDef:   0,  // int(0.04*15) = 0.6
			wantEDmg:  4,  // int(0.4*11) = 4.4
			wantEDef:  4,  // int(0.1*11 + 0.29*11) = 4.29
			wantSpd:   2.8,
			wantJump:  14.5,
			wantHPReg: 16, // int(15 + 1*1.2) = 16.2
			wantMPReg: 12, // int(11 + 1*1.2) = 12.2
		},
		{
			name:      "Thief Lv1",
			classID:   3,
			level:     1,
			wantHP:    81, // int(13.0*1 + 4.55*15) = 81.25
			wantMP:    32, // int(12.0*1 + 3.4*6) = 32.4
			wantMelee: 2,  // int(0.3*9) = 2.7
			wantRange: 1,  // int(0.15*9) = 1.35
			wantHit:   46, // int(4.2*11) = 46.2
			wantMagic: 2,  // int(0.55*5) = 2.75
			wantEva:   13, // int(1.5*9) = 13.5
			wantCrit:  2,  // int(0.25*9) = 2.25
			wantDef:   0,  // int(0.04*15) = 0.6
			wantEDmg:  0,  // int(0.4*2) = 0.8
			wantEDef:  0,  // int(0.1*2 + 0.065*6) = 0.59
			wantSpd:   2.9, // Thief speed in basecharacterstatdata.dat
			wantJump:  14.5,
			wantHPReg: 16, // int(15 + 1*1.2) = 16.2
			wantMPReg: 7,  // int(6 + 1*1.2) = 7.2
		},
		{
			name:      "Scout Lv1",
			classID:   4,
			level:     1,
			wantHP:    80, // int(12.0*1 + 4.55*15) = 80.25
			wantMP:    39, // int(15.0*1 + 3.5*7) = 39.5
			wantMelee: 0,
			wantRange: 3,  // int(0.25*13) = 3.25
			wantHit:   39, // int(3.0*13) = 39.0
			wantMagic: 4,  // int(0.55*8) = 4.4
			wantEva:   8,  // int(1.35*6) = 8.1
			wantCrit:  1,  // int(0.25*6) = 1.5
			wantDef:   1,  // int(0.10*15) = 1.5
			wantEDmg:  1,  // int(0.4*4) = 1.6
			wantEDef:  0,  // int(0.1*4 + 0.055*7) = 0.785
			wantSpd:   2.8,
			wantJump:  14.5,
			wantHPReg: 16, // int(15 + 1*1.2) = 16.2
			wantMPReg: 8,  // int(7 + 1*1.2) = 8.2
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := BaseStatsForClass(tc.classID)
			d := CalculateDerivedStats(tc.classID, tc.level, base, nil, nil)
			if d.MaxHP != tc.wantHP {
				t.Errorf("MaxHP = %d, want %d", d.MaxHP, tc.wantHP)
			}
			if d.MaxMP != tc.wantMP {
				t.Errorf("MaxMP = %d, want %d", d.MaxMP, tc.wantMP)
			}
			if d.Melee != tc.wantMelee {
				t.Errorf("Melee = %d, want %d", d.Melee, tc.wantMelee)
			}
			if d.Ranged != tc.wantRange {
				t.Errorf("Ranged = %d, want %d", d.Ranged, tc.wantRange)
			}
			if d.Hit != tc.wantHit {
				t.Errorf("Hit = %d, want %d", d.Hit, tc.wantHit)
			}
			if d.MagicPower != tc.wantMagic {
				t.Errorf("MagicPower = %d, want %d", d.MagicPower, tc.wantMagic)
			}
			if d.Evasion != tc.wantEva {
				t.Errorf("Evasion = %d, want %d", d.Evasion, tc.wantEva)
			}
			if d.Crit != tc.wantCrit {
				t.Errorf("Crit = %d, want %d", d.Crit, tc.wantCrit)
			}
			if d.PhysDef != tc.wantDef {
				t.Errorf("PhysDef = %d, want %d", d.PhysDef, tc.wantDef)
			}
			if d.ElemDmg != tc.wantEDmg {
				t.Errorf("ElemDmg = %d, want %d", d.ElemDmg, tc.wantEDmg)
			}
			if d.ElemDef != tc.wantEDef {
				t.Errorf("ElemDef = %d, want %d", d.ElemDef, tc.wantEDef)
			}
			if d.Speed != tc.wantSpd {
				t.Errorf("Speed = %v, want %v", d.Speed, tc.wantSpd)
			}
			if d.Jump != tc.wantJump {
				t.Errorf("Jump = %v, want %v", d.Jump, tc.wantJump)
			}
			if d.HPRegen != tc.wantHPReg {
				t.Errorf("HPRegen = %d, want %d", d.HPRegen, tc.wantHPReg)
			}
			if d.MPRegen != tc.wantMPReg {
				t.Errorf("MPRegen = %d, want %d", d.MPRegen, tc.wantMPReg)
			}
		})
	}
}

func TestCalculateDerivedStatsFixesWK3RAndAntiP2W(t *testing.T) {
	base := BaseStatsForClass(1) // Swordsman: 13/9/3/17/5/5
	naked := CalculateDerivedStats(1, 30, base, nil, nil)

	// 1. Anti-P2W: CosmeticWardrobe (container=1), CashForbidden (container=4), and IsCosmetic=true
	// MUST contribute ZERO stats regardless of what stats exist on the item.
	cosmetics := []EquipBonus{
		{
			Container: ContainerCosmeticWardrobe,
			Str:       100, Dex: 100, Int: 100, Vit: 100, Luck: 100, Wis: 100,
			MinAttack: 500, MaxAttack: 500, PhysDef: 500, AddHP: 5000, AddMP: 5000,
			HitRate: 200, Speed: 2.0, EnchantLevel: 10,
			Options: []ItemOption{{OptionID: 1, Value: 999}, {OptionID: 7, Value: 999}},
		},
		{
			Container: ContainerCashForbidden,
			PhysDef:   999, AddHP: 999,
		},
		{
			Container:  ContainerEquipped,
			IsCosmetic: true,
			PhysDef:    500, ElemFire: 100, Speed: 2.0,
		},
	}
	withCosmetics := CalculateDerivedStats(1, 30, base, cosmetics, nil)
	if withCosmetics != naked {
		t.Fatalf("cosmetic items leaked stats!\n got: %+v\nwant: %+v", withCosmetics, naked)
	}

	// 2. Primary stats from equip (statStr..statLuk) + HitRate + EnchantLevel (+1..+10) + ALL AddOption 1..10.
	gear := []EquipBonus{
		{
			Container:    ContainerEquipped,
			EnchantLevel: 10,
			Str:          10, Dex: 10, Int: 10, Vit: 10, Luck: 20, Wis: 10,
			MinAttack:    100, MaxAttack: 120,
			MagicAttack:  40,
			PhysDef:      60,
			HitRate:      25,
			Options: []ItemOption{
				{OptionID: 1, Value: 15},  // Physical Attack
				{OptionID: 2, Value: 20},  // Magic Attack
				{OptionID: 3, Value: 12},  // PhysDef
				{OptionID: 4, Value: 14},  // Hit
				{OptionID: 5, Value: 16},  // Evasion
				{OptionID: 6, Value: 8},   // Crit
				{OptionID: 7, Value: 200}, // MaxHP
				{OptionID: 8, Value: 150}, // MaxMP
				{OptionID: 9, Value: 18},  // HPRegen
				{OptionID: 10, Value: 19}, // MPRegen
			},
		},
	}
	withGear := CalculateDerivedStats(1, 30, base, gear, nil)
	if withGear.EffectiveStats.Str != base.Str+10 || withGear.EffectiveStats.Luck != base.Luck+20 {
		t.Fatalf("effective stats not applied: %+v", withGear.EffectiveStats)
	}
	// Enchant +10 gives +50% on MinAttack(100)->150, MaxAttack(120)->180, MagicAttack(40)->60, PhysDef(60)->90.
	wantBaseMelee := int(0.4 * float64(base.Str+10))
	if withGear.MinMelee != wantBaseMelee+150+15 || withGear.MaxMelee != wantBaseMelee+180+15 {
		t.Errorf("melee mismatch: min=%d max=%d want min=%d max=%d",
			withGear.MinMelee, withGear.MaxMelee, wantBaseMelee+150+15, wantBaseMelee+180+15)
	}
	wantBaseMagic := int(0.55 * float64(base.Int+10))
	if withGear.MagicPower != wantBaseMagic+60+20 {
		t.Errorf("MagicPower = %d, want %d", withGear.MagicPower, wantBaseMagic+60+20)
	}
	wantBaseDef := int(0.11 * float64(base.Vit+10))
	if withGear.PhysDef != wantBaseDef+90+12 {
		t.Errorf("PhysDef = %d, want %d", withGear.PhysDef, wantBaseDef+90+12)
	}
	wantBaseHit := int(4.2 * float64(base.Dex+10))
	if withGear.Hit != wantBaseHit+25+14 {
		t.Errorf("Hit = %d, want %d", withGear.Hit, wantBaseHit+25+14)
	}
	wantBaseEva := int(1.35 * float64(base.Luck+20))
	if withGear.Evasion != wantBaseEva+16 {
		t.Errorf("Evasion = %d, want %d", withGear.Evasion, wantBaseEva+16)
	}
	wantBaseCrit := int(0.25 * float64(base.Luck+20))
	if withGear.Crit != wantBaseCrit+8 {
		t.Errorf("Crit = %d, want %d", withGear.Crit, wantBaseCrit+8)
	}
	wantBaseHP := int(20.0*30 + 5.75*float64(base.Vit+10))
	if withGear.MaxHP != wantBaseHP+200 {
		t.Errorf("MaxHP = %d, want %d", withGear.MaxHP, wantBaseHP+200)
	}
	wantBaseMP := int(8.0*30 + 3.4*float64(base.Wis+10))
	if withGear.MaxMP != wantBaseMP+150 {
		t.Errorf("MaxMP = %d, want %d", withGear.MaxMP, wantBaseMP+150)
	}
	wantBaseHPReg := int(float64(base.Vit+10) + 30*1.2)
	if withGear.HPRegen != wantBaseHPReg+18 {
		t.Errorf("HPRegen = %d, want %d", withGear.HPRegen, wantBaseHPReg+18)
	}
	wantBaseMPReg := int(float64(base.Wis+10) + 30*1.2)
	if withGear.MPRegen != wantBaseMPReg+19 {
		t.Errorf("MPRegen = %d, want %d", withGear.MPRegen, wantBaseMPReg+19)
	}

	// 3. Buffs & passives: DEX added ONLY 1x (never 2x), speed scaling uniform (never *5f).
	passive := BuffBonus{IsPassive: true, Dex: 10, Speed: 0.4}
	active := BuffBonus{IsPassive: false, Dex: 10, Speed: 0.4, HPRegenPct: 100}
	dPassive := CalculateDerivedStats(1, 30, base, nil, []BuffBonus{passive})
	dActive := CalculateDerivedStats(1, 30, base, nil, []BuffBonus{active})

	if dPassive.EffectiveStats.Dex != base.Dex+10 {
		t.Errorf("passive DEX doubled or dropped: got %d, want %d", dPassive.EffectiveStats.Dex, base.Dex+10)
	}
	if dActive.EffectiveStats.Dex != base.Dex+10 {
		t.Errorf("active buff DEX doubled or dropped: got %d, want %d", dActive.EffectiveStats.Dex, base.Dex+10)
	}
	if math.Abs(dPassive.Speed-dActive.Speed) > 1e-9 || math.Abs(dActive.Speed-(DefaultBaseSpeed+0.4)) > 1e-9 {
		t.Errorf("speed scaling mismatch passive=%v active=%v want=%v", dPassive.Speed, dActive.Speed, DefaultBaseSpeed+0.4)
	}
	if dActive.HPRegen != naked.HPRegen*2 {
		t.Errorf("100%% HPRegen buff = %d, want %d", dActive.HPRegen, naked.HPRegen*2)
	}

	// 4. Scout (classID=4) routes weapon & Option 1 to Ranged instead of Melee.
	scoutBase := BaseStatsForClass(4)
	scoutWithBow := CalculateDerivedStats(4, 10, scoutBase, []EquipBonus{
		{MinAttack: 20, MaxAttack: 30, Options: []ItemOption{{OptionID: 1, Value: 5}}},
	}, nil)
	scoutNaked := CalculateDerivedStats(4, 10, scoutBase, nil, nil)
	if scoutWithBow.Melee != scoutNaked.Melee {
		t.Errorf("Scout weapon leaked into Melee: got %d, want %d", scoutWithBow.Melee, scoutNaked.Melee)
	}
	if scoutWithBow.MinRanged != scoutNaked.Ranged+25 || scoutWithBow.MaxRanged != scoutNaked.Ranged+35 {
		t.Errorf("Scout ranged attack mismatch: min=%d max=%d", scoutWithBow.MinRanged, scoutWithBow.MaxRanged)
	}
}

func TestExpTableAll141Levels(t *testing.T) {
	if ExpRequiredForLevel(1) != 0 {
		t.Fatalf("Lv1 cumulative = %d, want 0", ExpRequiredForLevel(1))
	}
	if ExpRequiredForLevel(2) != 6 {
		t.Fatalf("Lv2 cumulative = %d, want 6", ExpRequiredForLevel(2))
	}
	if ExpRequiredForLevel(3) != 21 {
		t.Fatalf("Lv3 cumulative = %d, want 21", ExpRequiredForLevel(3))
	}
	if ExpRequiredForLevel(140) != 244475627 {
		t.Fatalf("Lv140 cumulative = %d, want 244475627", ExpRequiredForLevel(140))
	}
	if ExpRequiredForLevel(141) != 254475627 {
		t.Fatalf("Lv141 cumulative = %d, want 254475627", ExpRequiredForLevel(141))
	}

	// Verify NOT placeholder Level*100.
	if ExpForNextLevel(1) != 6 || ExpForNextLevel(2) != 15 || ExpForNextLevel(140) != 10000000 {
		t.Fatalf("unexpected key ExpForNextLevel values: lv1=%d lv2=%d lv140=%d",
			ExpForNextLevel(1), ExpForNextLevel(2), ExpForNextLevel(140))
	}

	// Validate all 140 transitions Lv 1..140 are strictly positive and consistent.
	for lvl := 1; lvl < MaxLevel; lvl++ {
		cur := ExpRequiredForLevel(lvl)
		next := ExpRequiredForLevel(lvl + 1)
		delta := ExpForNextLevel(lvl)
		if delta <= 0 {
			t.Fatalf("Lv %d: ExpForNextLevel = %d, want > 0", lvl, delta)
		}
		if cur+delta != next {
			t.Fatalf("Lv %d: cur(%d) + delta(%d) != next(%d)", lvl, cur, delta, next)
		}
	}

	// Max level cap (Lv 141) and out-of-bounds clamping (never panics).
	if ExpForNextLevel(141) != 0 || ExpForNextLevel(142) != 0 || ExpForNextLevel(0) != 0 || ExpForNextLevel(-5) != 0 {
		t.Fatalf("expected 0 ExpForNextLevel at/beyond bounds")
	}
	if ExpRequiredForLevel(0) != 0 || ExpRequiredForLevel(-10) != 0 {
		t.Fatalf("expected 0 ExpRequiredForLevel for <= 0")
	}
	if ExpRequiredForLevel(142) != ExpRequiredForLevel(141) || ExpRequiredForLevel(999) != ExpRequiredForLevel(141) {
		t.Fatalf("expected clamped ExpRequiredForLevel above 141")
	}
}

func TestCalcSoloMobExpDeltaBoundaries(t *testing.T) {
	tests := []struct {
		playerLvl int
		mobLvl    int
		baseExp   int
		want      int
	}{
		// Extreme underlevel: delta <= -15 -> 20%
		{1, 20, 100, 20},
		{1, 16, 100, 20}, // delta = -15
		// Full EXP band: delta in [-14..4] -> 100% (1x classic, NEVER x4!)
		{1, 15, 100, 100}, // delta = -14
		{10, 10, 100, 100}, // delta = 0
		{14, 10, 100, 100}, // delta = 4
		// Overlevel mild: delta in [5..9] -> 80%
		{15, 10, 100, 80}, // delta = 5
		{19, 10, 100, 80}, // delta = 9
		// Overlevel heavy: delta in [10..14] -> 50%
		{20, 10, 100, 50}, // delta = 10
		{24, 10, 100, 50}, // delta = 14
		// Overlevel extreme: delta >= 15 -> 20%
		{25, 10, 100, 20}, // delta = 15
		{60, 10, 100, 20}, // delta = 50
		// Minimum floor 1 when baseExp > 0
		{50, 1, 1, 1},
		{50, 1, 4, 1},
		// Non-positive baseExp returns 0
		{10, 10, 0, 0},
		{10, 10, -50, 0},
	}

	for _, tc := range tests {
		got := CalcSoloMobExp(tc.playerLvl, tc.mobLvl, tc.baseExp)
		if got != tc.want {
			t.Errorf("CalcSoloMobExp(p=%d, m=%d, base=%d) [delta=%d] = %d, want %d",
				tc.playerLvl, tc.mobLvl, tc.baseExp, tc.playerLvl-tc.mobLvl, got, tc.want)
		}
	}
}

func TestCalcPartyMobExpKillerAndMembers(t *testing.T) {
	// Killer bands: solo band (100/80/50/20) + 20% party bonus.
	killerTests := []struct {
		killerLvl int
		mobLvl    int
		baseExp   int
		want      int
	}{
		{1, 16, 100, 40},   // delta = -15 -> 20 + 20
		{1, 15, 100, 120},  // delta = -14 -> 100 + 20
		{10, 10, 100, 120}, // delta = 0   -> 100 + 20
		{14, 10, 100, 120}, // delta = 4   -> 100 + 20
		{15, 10, 100, 100}, // delta = 5   -> 80 + 20
		{19, 10, 100, 100}, // delta = 9   -> 80 + 20
		{20, 10, 100, 70},  // delta = 10  -> 50 + 20 (fixes wk3r-pi dead branch!)
		{24, 10, 100, 70},  // delta = 14  -> 50 + 20
		{25, 10, 100, 40},  // delta = 15  -> 20 + 20
	}
	for _, tc := range killerTests {
		got := CalcPartyMobExp(tc.killerLvl, tc.killerLvl, tc.mobLvl, tc.baseExp, true)
		if got != tc.want {
			t.Errorf("CalcPartyMobExp(killer=%d, mob=%d) = %d, want %d", tc.killerLvl, tc.mobLvl, got, tc.want)
		}
	}

	// Non-killer member uses INDIVIDUAL delta (memberLevel - mobLevel), independent of killerLevel!
	memberTests := []struct {
		killerLvl int
		memberLvl int
		mobLvl    int
		baseExp   int
		want      int
	}{
		{30, 1, 16, 100, 5},   // member delta = -15 -> 5%
		{30, 1, 15, 100, 65},  // member delta = -14 -> 65%
		{30, 10, 10, 100, 65}, // member delta = 0   -> 65% (even though killer is +20 over mob!)
		{30, 14, 10, 100, 65}, // member delta = 4   -> 65%
		{10, 15, 10, 100, 40}, // member delta = 5   -> 40%
		{10, 19, 10, 100, 40}, // member delta = 9   -> 40%
		{10, 20, 10, 100, 30}, // member delta = 10  -> 30%
		{10, 24, 10, 100, 30}, // member delta = 14  -> 30%
		{10, 25, 10, 100, 5},  // member delta = 15  -> 5%
		{10, 50, 1, 1, 1},     // min floor 1
		{10, 10, 10, 0, 0},    // zero baseExp -> 0
	}
	for _, tc := range memberTests {
		got := CalcPartyMobExp(tc.killerLvl, tc.memberLvl, tc.mobLvl, tc.baseExp, false)
		if got != tc.want {
			t.Errorf("CalcPartyMobExp(killer=%d, member=%d, mob=%d) = %d, want %d",
				tc.killerLvl, tc.memberLvl, tc.mobLvl, got, tc.want)
		}
	}
}

func TestCalcRegenStandingVsRest(t *testing.T) {
	hpStand, mpStand, hpIntStand, mpIntStand := CalcRegen(10, 20, 15, false)
	if hpStand != 32 || mpStand != 27 {
		t.Errorf("standing amounts = (%d, %d), want (32, 27)", hpStand, mpStand)
	}
	if hpIntStand != 25*time.Second || mpIntStand != 30*time.Second {
		t.Errorf("standing intervals = (%v, %v), want (25s, 30s)", hpIntStand, mpIntStand)
	}

	hpRest, mpRest, hpIntRest, mpIntRest := CalcRegen(10, 20, 15, true)
	if hpRest != hpStand || mpRest != mpStand {
		t.Errorf("resting amounts = (%d, %d), want (%d, %d)", hpRest, mpRest, hpStand, mpStand)
	}
	if hpIntRest != 5*time.Second || mpIntRest != 8*time.Second {
		t.Errorf("resting intervals = (%v, %v), want (5s, 8s)", hpIntRest, mpIntRest)
	}

	// Negative / zero inputs clamp safely to >= 1.
	hpMin, mpMin, _, _ := CalcRegen(0, -10, -10, false)
	if hpMin < 1 || mpMin < 1 {
		t.Errorf("expected min regen >= 1, got (%d, %d)", hpMin, mpMin)
	}
}

func TestRollEnchantAntiUnderflowAndProbabilities(t *testing.T) {
	// Invalid / capped levels never modify or break.
	rng := rand.New(rand.NewSource(42))
	for _, lvl := range []int{-1, 10, 11, 255} {
		if d, br := RollEnchant(lvl, rng); d != 0 || br {
			t.Fatalf("RollEnchant(%d) = (%d, %v), want (0, false)", lvl, d, br)
		}
	}

	const trials = 100000
	for lvl := 0; lvl < EnchantMaxLevel; lvl++ {
		r := rand.New(rand.NewSource(int64(1000 + lvl)))
		var succ, fail, broken int
		deltaCounts := map[int]int{}

		for i := 0; i < trials; i++ {
			delta, isBroken := RollEnchant(lvl, r)
			if isBroken {
				broken++
				if delta != 0 {
					t.Fatalf("lvl +%d: broken roll returned non-zero delta %d", lvl, delta)
				}
				continue
			}

			newLvl := lvl + delta
			// Anti-underflow & max cap invariants (fixes wk3r-pi uint8 wraparound to 254/255!).
			if newLvl < 0 || newLvl > EnchantMaxLevel {
				t.Fatalf("lvl +%d: invalid newLvl=%d (delta=%d)", lvl, newLvl, delta)
			}
			if delta > 0 {
				succ++
			} else {
				fail++
			}
			deltaCounts[delta]++
		}

		succRate := float64(succ) / trials
		failRate := float64(fail) / trials
		breakRate := float64(broken) / trials

		if lvl < 5 {
			if broken != 0 {
				t.Errorf("lvl +%d: expected 0 breaks, got %d", lvl, broken)
			}
			if math.Abs(succRate-0.75) > 0.01 {
				t.Errorf("lvl +%d: succRate = %.4f, want ~0.75", lvl, succRate)
			}
			if math.Abs(failRate-0.25) > 0.01 {
				t.Errorf("lvl +%d: failRate = %.4f, want ~0.25", lvl, failRate)
			}
		} else {
			// Verify 20% break for ALL +5..+9 (specifically proves +7/+8/+9 clamp bug is fixed!).
			if math.Abs(breakRate-0.20) > 0.01 {
				t.Errorf("lvl +%d: breakRate = %.4f, want ~0.20", lvl, breakRate)
			}
			if math.Abs(succRate-0.60) > 0.01 {
				t.Errorf("lvl +%d: succRate = %.4f, want ~0.60", lvl, succRate)
			}
			if math.Abs(failRate-0.20) > 0.01 {
				t.Errorf("lvl +%d: failRate = %.4f, want ~0.20", lvl, failRate)
			}
		}

		// Verify +0 fail always yields delta == 0 (never negative) and +1 fail yields -1 (~16.67%) or 0 (~8.33%).
		if lvl == 0 {
			if deltaCounts[-1] != 0 || deltaCounts[-2] != 0 {
				t.Errorf("lvl +0 underflowed: deltaCounts=%v", deltaCounts)
			}
		}
		if lvl == 1 {
			if deltaCounts[-2] != 0 {
				t.Errorf("lvl +1 underflowed with -2: deltaCounts=%v", deltaCounts)
			}
			m1Rate := float64(deltaCounts[-1]) / trials
			if math.Abs(m1Rate-1.0/6.0) > 0.01 {
				t.Errorf("lvl +1 delta=-1 rate = %.4f, want ~0.1667", m1Rate)
			}
		}
		if lvl == 8 {
			p2Rate := float64(deltaCounts[2]) / trials
			if math.Abs(p2Rate-0.40) > 0.01 {
				t.Errorf("lvl +8 delta=+2 rate = %.4f, want ~0.40", p2Rate)
			}
		}
		if lvl == 9 {
			p1Rate := float64(deltaCounts[1]) / trials
			if math.Abs(p1Rate-0.60) > 0.01 {
				t.Errorf("lvl +9 delta=+1 rate = %.4f, want ~0.60", p1Rate)
			}
		}
	}
}

func TestGetOptionValue(t *testing.T) {
	if got := GetOptionValue(130, 5, 1); math.Abs(got-910.0) > 1e-6 {
		t.Errorf("Warrior opt1 @130 = %v, want 910", got)
	}
	if got := GetOptionValue(130, 12, 1); math.Abs(got-700.0) > 1e-6 {
		t.Errorf("Gunner opt1 @130 = %v, want 700", got)
	}
	if got := GetOptionValue(130, 11, 1); math.Abs(got-600.0) > 1e-6 {
		t.Errorf("Archer opt1 @130 = %v, want 600", got)
	}
	if got := GetOptionValue(130, 6, 1); math.Abs(got-550.0) > 1e-6 {
		t.Errorf("Knight opt1 @130 = %v, want 550", got)
	}
	if got := GetOptionValue(65, 0, 7); math.Abs(got-500.0) > 1e-6 {
		t.Errorf("opt7 MaxHP @65 = %v, want 500", got)
	}
	if got := GetOptionValue(130, 0, 12); math.Abs(got-2000.0) > 1e-6 {
		t.Errorf("opt12 default @130 = %v, want 2000", got)
	}
	if got := GetOptionValue(0, 5, 1); got != 0 {
		t.Errorf("levelReq 0 = %v, want 0", got)
	}
}
