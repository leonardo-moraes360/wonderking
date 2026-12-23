package data

import (
	"math/rand"
	"time"

	"wonder-world/server/internal/protocol"
)

// Canonical constants from server_rules_combat.json and server_rules_economy.json.
const (
	MaxLevel        = 141
	EnchantMaxLevel = 10
	RestBuffSkillID = 41

	DefaultBaseSpeed = 2.8
	ThiefBaseSpeed   = 2.9
	DefaultBaseJump  = 14.5

	StandingHPRegenInterval = 25 * time.Second
	StandingMPRegenInterval = 30 * time.Second
	RestingHPRegenInterval  = 5 * time.Second
	RestingMPRegenInterval  = 8 * time.Second
)

// Inventory container IDs (docs/24 §3.1, docs/25 §7.1).
const (
	ContainerEquipped         = 0
	ContainerCosmeticWardrobe = 1 // Legacy CashEquiped: strictly ZERO combat stats (anti-P2W)
	ContainerEquip            = 2
	ContainerEtc              = 3
	ContainerCashForbidden    = 4 // Banned Cash inventory
	ContainerWarehouse        = 5
	ContainerGiftBox          = 6
)

// ItemOption represents an AddOption roll on an equipment instance (IDs 1..10 wired).
type ItemOption struct {
	OptionID int
	Value    int
}

// EquipBonus describes a single equipped item's stat contributions for CalculateDerivedStats.
// Any item with IsCosmetic == true OR Container == ContainerCosmeticWardrobe (1)
// OR Container == ContainerCashForbidden (4) is unconditionally ignored (anti-P2W).
type EquipBonus struct {
	Container    int
	IsCosmetic   bool
	IsRanged     bool
	EnchantLevel int

	// Base primary stat bonuses (fixing wk3r-pi ignoring statStr..statLuk)
	Str  int
	Dex  int
	Int  int
	Vit  int
	Luck int
	Wis  int

	// Combat / secondary stat bonuses
	MinAttack      int
	MaxAttack      int
	PhysicalDamage int
	MagicAttack    int
	PhysDef        int
	HitRate        int // Fixes wk3r-pi never incrementing HitRate from gear
	Evasion        int
	Crit           int
	AddHP          int
	AddMP          int
	ElemDmg        int
	ElemFire       int
	ElemWater      int
	ElemDark       int
	ElemHoly       int
	ElemDef        int
	HPRegenFlat    int
	MPRegenFlat    int
	Speed          float64
	Jump           float64

	// Rolled AddOptions (1..10)
	Options []ItemOption
}

// BuffBonus describes a passive skill or active buff contribution for CalculateDerivedStats.
// Both passives and active buffs use uniform scaling (fixing Player.cs:1932-1933/1958-1959
// double-DEX bug and Player.cs:1956 arbitrary *5f speed multiplier bug).
type BuffBonus struct {
	IsPassive bool

	// Primary stat bonuses (applied to effective stats BEFORE derived formulas)
	Str  int
	Dex  int
	Int  int
	Vit  int
	Luck int
	Wis  int

	// Derived stat bonuses
	Melee      int
	Ranged     int
	MagicPower int
	Hit        int
	Evasion    int
	Crit       int
	PhysDef    int
	MaxHP      int
	MaxMP      int
	ElemDmg    int
	ElemDef    int

	HPRegenFlat int
	MPRegenFlat int
	HPRegenPct  int
	MPRegenPct  int

	Speed float64
	Jump  float64
}

// DerivedStats holds all authoritative derived combat/movement/regen stats for a character.
type DerivedStats struct {
	EffectiveStats protocol.Stats

	MaxHP      int
	MaxMP      int
	Melee      int
	MinMelee   int
	MaxMelee   int
	Ranged     int
	MinRanged  int
	MaxRanged  int
	Hit        int
	MagicPower int
	Evasion    int
	Crit       int
	PhysDef    int
	ElemDmg    int
	ElemDef    int
	Speed      float64
	Jump       float64
	HPRegen    int
	MPRegen    int
}

// canonicalClassMultipliers mirrors shared/data/server_rules_combat.json -> derived_stat_formulas.per_job1_multipliers.
var canonicalClassMultipliers = map[int]ClassMultipliers{
	1: {
		ClassName: "Swordsman", HPPerLevel: 20.0, HPPerVit: 5.75, MPPerLevel: 8.0, MPPerWis: 3.4,
		MeleePerStr: 0.4, MeleePerLuk: 0.0, RangedPerDex: 0.0, RangedPerLuk: 0.0,
		HitPerDex: 4.2, MagicPowerPerInt: 0.55, EvasionPerLuk: 1.35, CritPerLuk: 0.25,
		PhysDefPerVit: 0.11, ElemDmgPerMagicPower: 0.4, ElemDefPerMagicPower: 0.1, ElemDefPerWis: 0.045,
	},
	2: {
		ClassName: "Mage", HPPerLevel: 12.0, HPPerVit: 3.45, MPPerLevel: 16.0, MPPerWis: 3.6,
		MeleePerStr: 0.3, MeleePerLuk: 0.0, RangedPerDex: 0.0, RangedPerLuk: 0.0,
		HitPerDex: 6.2, MagicPowerPerInt: 0.85, EvasionPerLuk: 1.35, CritPerLuk: 0.25,
		PhysDefPerVit: 0.04, ElemDmgPerMagicPower: 0.4, ElemDefPerMagicPower: 0.1, ElemDefPerWis: 0.29,
	},
	3: {
		ClassName: "Thief", HPPerLevel: 13.0, HPPerVit: 4.55, MPPerLevel: 12.0, MPPerWis: 3.4,
		MeleePerStr: 0.0, MeleePerLuk: 0.3, RangedPerDex: 0.0, RangedPerLuk: 0.15,
		HitPerDex: 4.2, MagicPowerPerInt: 0.55, EvasionPerLuk: 1.5, CritPerLuk: 0.25,
		PhysDefPerVit: 0.04, ElemDmgPerMagicPower: 0.4, ElemDefPerMagicPower: 0.1, ElemDefPerWis: 0.065,
	},
	4: {
		ClassName: "Scout", HPPerLevel: 12.0, HPPerVit: 4.55, MPPerLevel: 15.0, MPPerWis: 3.5,
		MeleePerStr: 0.0, MeleePerLuk: 0.0, RangedPerDex: 0.25, RangedPerLuk: 0.0,
		HitPerDex: 3.0, MagicPowerPerInt: 0.55, EvasionPerLuk: 1.35, CritPerLuk: 0.25,
		PhysDefPerVit: 0.1, ElemDmgPerMagicPower: 0.4, ElemDefPerMagicPower: 0.1, ElemDefPerWis: 0.055,
	},
}

// canonicalClassMultipliersArr provides O(1) zero-hash array lookup indexed by Job1 (1..4).
var canonicalClassMultipliersArr = [5]ClassMultipliers{
	1: canonicalClassMultipliers[1],
	2: canonicalClassMultipliers[2],
	3: canonicalClassMultipliers[3],
	4: canonicalClassMultipliers[4],
}

// canonicalExpTable holds the exact 141 cumulative EXP entries (indices 0..140, Lv 1..141)
// from RoundDataReader.cs:1081-1221 / shared/data/server_rules_combat.json.
var canonicalExpTable = [MaxLevel]int64{
	0, 6, 21, 51, 96, 188, 320, 552, 910, 1448,
	2173, 3008, 4058, 5238, 6758, 8770, 11696, 16506, 24410, 34922,
	46936, 61153, 77966, 97264, 119568, 145194, 174703, 211287, 261273, 322294,
	381953, 443399, 512943, 589023, 673052, 765413, 866441, 976418, 1095574, 1229484,
	1372243, 1519518, 1677199, 1844721, 2025079, 2218173, 2417492, 2623461, 2836792, 3054047,
	3505184, 4016357, 4602219, 5229335, 5878823, 6567059, 7294896, 8063220, 8872941, 9725001,
	10620371, 11560054, 12545086, 13576537, 14655512, 15753979, 16897587, 18087189, 19323662, 20607903,
	21940838, 23323415, 24756609, 26241420, 27778878, 29427624, 31015985, 32653178, 34339925, 36221273,
	37789488, 39388634, 41100418, 42849665, 44619128, 46351291, 48114749, 49909637, 51736128, 53594437,
	55484825, 57407602, 59363130, 61351828, 63375172, 65431403, 67522726, 69649515, 71812519, 74012559,
	76250536, 78527434, 80844318, 83394347, 86130552, 89102766, 92153528, 95285592, 98501875, 101805459,
	105199602, 108687744, 112273516, 115960746, 119753468, 123905230, 128190530, 132615151, 137185181, 141907033,
	146179647, 150292916, 154515564, 158852178, 163307604, 167886973, 172595735, 177329395, 182160627, 187131517,
	192209083, 197356711, 202575931, 208011385, 213602954, 219374115, 225335230, 231497545, 237873264, 244475627,
	254475627,
}

// ResolveJob1 maps any classic Job1..Job3 class ID (1..20) to its base Job1 (1..4).
// Returns 0 for invalid or excluded Job4 IDs (<= 0 or >= 21).
func ResolveJob1(classID int) int {
	switch classID {
	case 1, 5, 6, 13, 14:
		return 1 // Swordsman -> Warrior/Knight -> Berserker/Paladin
	case 2, 7, 8, 15, 16:
		return 2 // Mage -> Priest/Wizard -> Saint/Warlock
	case 3, 9, 10, 17, 18:
		return 3 // Thief -> Rogue/Ninja -> Knave/Assassin
	case 4, 11, 12, 19, 20:
		return 4 // Scout -> Archer(11)/Gunner(12) -> Ranger(20)/Gunslinger(19)
	default:
		return 0
	}
}

// BaseStatsForClass returns the canonical initial stats for a classic class
// (exact match with server_rules_combat.json / Player.cs:1401-1438).
// Returns zero stats for invalid or excluded Job4 class IDs.
func BaseStatsForClass(classID int) protocol.Stats {
	switch ResolveJob1(classID) {
	case 1: // Swordsman
		return protocol.Stats{Str: 13, Dex: 9, Int: 3, Vit: 17, Luck: 5, Wis: 5}
	case 2: // Mage
		return protocol.Stats{Str: 6, Dex: 6, Int: 14, Vit: 15, Luck: 3, Wis: 11}
	case 3: // Thief
		return protocol.Stats{Str: 7, Dex: 11, Int: 5, Vit: 15, Luck: 9, Wis: 6}
	case 4: // Scout
		return protocol.Stats{Str: 6, Dex: 13, Int: 8, Vit: 15, Luck: 6, Wis: 7}
	default:
		return protocol.Stats{}
	}
}

// EnchantStatBonus computes the canonical stat bonus granted by EnchantLevel (+1..+10)
// on an item's base offensive or defensive stat. Strictly monotonic in enchantLevel.
func EnchantStatBonus(baseStat, enchantLevel int) int {
	if baseStat <= 0 || enchantLevel <= 0 {
		return 0
	}
	if enchantLevel > EnchantMaxLevel {
		enchantLevel = EnchantMaxLevel
	}
	bonus := int(float64(baseStat) * 0.05 * float64(enchantLevel))
	if bonus < enchantLevel {
		bonus = enchantLevel
	}
	return bonus
}

// CalculateDerivedStats computes all authoritative derived combat, movement and regen stats
// using the canonical per-class multipliers from server_rules_combat.json / docs/23.
//
// Fixes all wk3r-pi CalculateStats bugs:
//  1. Ignores any item in ContainerCosmeticWardrobe (1), ContainerCashForbidden (4), or with IsCosmetic=true (anti-P2W).
//  2. Applies primary stat bonuses (statStr..statLuk) from both gear and buffs BEFORE computing derived stats.
//  3. Adds buff/passive DEX only 1x (never double-added) and uses uniform speed scaling (no arbitrary *5f).
//  4. Applies equipment HitRate, all AddOption 1..10, and EnchantLevel (+1..+10) scaling.
func CalculateDerivedStats(classID, level int, base protocol.Stats, equipBonuses []EquipBonus, buffBonuses []BuffBonus) DerivedStats {
	job1 := ResolveJob1(classID)
	if job1 == 0 {
		job1 = 1
	}
	m := canonicalClassMultipliersArr[job1]

	if level < 1 {
		level = 1
	}
	if level > MaxLevel {
		level = MaxLevel
	}

	// 1. Accumulate effective primary stats (base + non-cosmetic equip + buffs/passives 1x).
	eff := base
	for _, eq := range equipBonuses {
		if isIgnoredEquipBonus(eq) {
			continue
		}
		eff.Str += eq.Str
		eff.Dex += eq.Dex
		eff.Int += eq.Int
		eff.Vit += eq.Vit
		eff.Luck += eq.Luck
		eff.Wis += eq.Wis
	}
	for _, bf := range buffBonuses {
		eff.Str += bf.Str
		eff.Dex += bf.Dex
		eff.Int += bf.Int
		eff.Vit += bf.Vit
		eff.Luck += bf.Luck
		eff.Wis += bf.Wis
	}
	if eff.Str < 0 {
		eff.Str = 0
	}
	if eff.Dex < 0 {
		eff.Dex = 0
	}
	if eff.Int < 0 {
		eff.Int = 0
	}
	if eff.Vit < 0 {
		eff.Vit = 0
	}
	if eff.Luck < 0 {
		eff.Luck = 0
	}
	if eff.Wis < 0 {
		eff.Wis = 0
	}

	// 2. Base derived stats from effective primary stats and class multipliers (docs/23 §4.2).
	baseMaxHP := int(m.HPPerLevel*float64(level) + m.HPPerVit*float64(eff.Vit))
	baseMaxMP := int(m.MPPerLevel*float64(level) + m.MPPerWis*float64(eff.Wis))
	baseMelee := int(m.MeleePerStr*float64(eff.Str) + m.MeleePerLuk*float64(eff.Luck))
	baseRanged := int(m.RangedPerDex*float64(eff.Dex) + m.RangedPerLuk*float64(eff.Luck))
	baseHit := int(m.HitPerDex * float64(eff.Dex))
	baseMagicPower := int(m.MagicPowerPerInt * float64(eff.Int))
	baseEvasion := int(m.EvasionPerLuk * float64(eff.Luck))
	baseCrit := int(m.CritPerLuk * float64(eff.Luck))
	basePhysDef := int(m.PhysDefPerVit * float64(eff.Vit))
	baseElemDmg := int(m.ElemDmgPerMagicPower * float64(baseMagicPower))
	baseElemDef := int(m.ElemDefPerMagicPower*float64(baseMagicPower) + m.ElemDefPerWis*float64(eff.Wis))
	baseHPRegen := int(float64(eff.Vit) + float64(level)*1.2)
	baseMPRegen := int(float64(eff.Wis) + float64(level)*1.2)

	baseSpeed := DefaultBaseSpeed
	if job1 == 3 {
		baseSpeed = ThiefBaseSpeed
	}
	baseJump := DefaultBaseJump

	// 3. Accumulate equipment bonuses (skipping cosmetics), EnchantLevel (+1..+10), and AddOptions 1..10.
	var (
		bonusMaxHP       int
		bonusMaxMP       int
		bonusMeleeMin    int
		bonusMeleeMax    int
		bonusRangedMin   int
		bonusRangedMax   int
		bonusHit         int
		bonusMagicPower  int
		bonusEvasion     int
		bonusCrit        int
		bonusPhysDef     int
		bonusElemDmg     int
		bonusElemDef     int
		bonusHPRegenFlat int
		bonusMPRegenFlat int
		bonusHPRegenPct  int
		bonusMPRegenPct  int
		bonusSpeed       float64
		bonusJump        float64
	)

	for _, eq := range equipBonuses {
		if isIgnoredEquipBonus(eq) {
			continue
		}
		ench := eq.EnchantLevel
		if ench < 0 {
			ench = 0
		} else if ench > EnchantMaxLevel {
			ench = EnchantMaxLevel
		}

		useRanged := eq.IsRanged || job1 == 4

		minAtk := eq.MinAttack + eq.PhysicalDamage
		maxAtk := eq.MaxAttack + eq.PhysicalDamage
		if maxAtk < minAtk {
			maxAtk = minAtk
		}
		minAtk += EnchantStatBonus(minAtk, ench)
		maxAtk += EnchantStatBonus(maxAtk, ench)

		if useRanged {
			bonusRangedMin += minAtk
			bonusRangedMax += maxAtk
		} else {
			bonusMeleeMin += minAtk
			bonusMeleeMax += maxAtk
		}

		bonusMagicPower += eq.MagicAttack + EnchantStatBonus(eq.MagicAttack, ench)
		bonusPhysDef += eq.PhysDef + EnchantStatBonus(eq.PhysDef, ench)
		bonusHit += eq.HitRate
		bonusEvasion += eq.Evasion
		bonusCrit += eq.Crit
		bonusMaxHP += eq.AddHP
		bonusMaxMP += eq.AddMP
		bonusElemDmg += eq.ElemDmg + eq.ElemFire + eq.ElemWater + eq.ElemDark + eq.ElemHoly
		bonusElemDef += eq.ElemDef
		bonusHPRegenFlat += eq.HPRegenFlat
		bonusMPRegenFlat += eq.MPRegenFlat
		bonusSpeed += eq.Speed
		bonusJump += eq.Jump

		// Wire ALL AddOptions 1..10 (docs/24 §3.2, server_rules_economy.json).
		for _, opt := range eq.Options {
			if opt.Value == 0 {
				continue
			}
			switch opt.OptionID {
			case 1: // Physical Attack (Melee or Ranged)
				if useRanged {
					bonusRangedMin += opt.Value
					bonusRangedMax += opt.Value
				} else {
					bonusMeleeMin += opt.Value
					bonusMeleeMax += opt.Value
				}
			case 2: // Magic Attack
				bonusMagicPower += opt.Value
			case 3: // Physical Defense
				bonusPhysDef += opt.Value
			case 4: // Hit
				bonusHit += opt.Value
			case 5: // Evasion
				bonusEvasion += opt.Value
			case 6: // Critical
				bonusCrit += opt.Value
			case 7: // MaxHP
				bonusMaxHP += opt.Value
			case 8: // MaxMP
				bonusMaxMP += opt.Value
			case 9: // HPRegen flat
				bonusHPRegenFlat += opt.Value
			case 10: // MPRegen flat
				bonusMPRegenFlat += opt.Value
			}
		}
	}

	// 4. Accumulate passive skill & active buff bonuses (uniform scale, no *5f speed bug).
	for _, bf := range buffBonuses {
		bonusMeleeMin += bf.Melee
		bonusMeleeMax += bf.Melee
		bonusRangedMin += bf.Ranged
		bonusRangedMax += bf.Ranged
		bonusMagicPower += bf.MagicPower
		bonusHit += bf.Hit
		bonusEvasion += bf.Evasion
		bonusCrit += bf.Crit
		bonusPhysDef += bf.PhysDef
		bonusMaxHP += bf.MaxHP
		bonusMaxMP += bf.MaxMP
		bonusElemDmg += bf.ElemDmg
		bonusElemDef += bf.ElemDef
		bonusHPRegenFlat += bf.HPRegenFlat
		bonusMPRegenFlat += bf.MPRegenFlat
		bonusHPRegenPct += bf.HPRegenPct
		bonusMPRegenPct += bf.MPRegenPct
		bonusSpeed += bf.Speed
		bonusJump += bf.Jump
	}

	// 5. Finalize derived stats with safe lower bounds.
	maxHP := clampMinInt(baseMaxHP+bonusMaxHP, 1)
	maxMP := clampMinInt(baseMaxMP+bonusMaxMP, 0)

	minMelee := clampMinInt(baseMelee+bonusMeleeMin, 0)
	maxMelee := clampMinInt(baseMelee+bonusMeleeMax, minMelee)
	melee := (minMelee + maxMelee) / 2

	minRanged := clampMinInt(baseRanged+bonusRangedMin, 0)
	maxRanged := clampMinInt(baseRanged+bonusRangedMax, minRanged)
	ranged := (minRanged + maxRanged) / 2

	hpMult := 1.0
	if bonusHPRegenPct > 0 {
		hpMult = float64(bonusHPRegenPct)/100.0 + 1.0
	}
	mpMult := 1.0
	if bonusMPRegenPct > 0 {
		mpMult = float64(bonusMPRegenPct)/100.0 + 1.0
	}

	hpRegen := clampMinInt(int(float64(baseHPRegen+bonusHPRegenFlat)*hpMult), 1)
	mpRegen := clampMinInt(int(float64(baseMPRegen+bonusMPRegenFlat)*mpMult), 1)

	speed := baseSpeed + bonusSpeed
	if speed < 0.5 {
		speed = 0.5
	}
	jump := baseJump + bonusJump
	if jump < 1.0 {
		jump = 1.0
	}

	return DerivedStats{
		EffectiveStats: eff,
		MaxHP:          maxHP,
		MaxMP:          maxMP,
		Melee:          melee,
		MinMelee:       minMelee,
		MaxMelee:       maxMelee,
		Ranged:         ranged,
		MinRanged:      minRanged,
		MaxRanged:      maxRanged,
		Hit:            clampMinInt(baseHit+bonusHit, 0),
		MagicPower:     clampMinInt(baseMagicPower+bonusMagicPower, 0),
		Evasion:        clampMinInt(baseEvasion+bonusEvasion, 0),
		Crit:           clampMinInt(baseCrit+bonusCrit, 0),
		PhysDef:        clampMinInt(basePhysDef+bonusPhysDef, 0),
		ElemDmg:        clampMinInt(baseElemDmg+bonusElemDmg, 0),
		ElemDef:        clampMinInt(baseElemDef+bonusElemDef, 0),
		Speed:          speed,
		Jump:           jump,
		HPRegen:        hpRegen,
		MPRegen:        mpRegen,
	}
}

func isIgnoredEquipBonus(eq EquipBonus) bool {
	return eq.IsCosmetic ||
		eq.Container == ContainerCosmeticWardrobe ||
		eq.Container == ContainerCashForbidden
}

func clampMinInt(v, minVal int) int {
	if v < minVal {
		return minVal
	}
	return v
}

// ExpRequiredForLevel returns the cumulative EXP required to reach `level` (1..141)
// using the canonical 141-entry EXPTable (RoundDataReader.cs:1081-1221).
// Clamps safely for level <= 1 (returns 0) and level >= 141 (returns EXPTable[140]).
func ExpRequiredForLevel(level int) int64 {
	if level <= 1 {
		return canonicalExpTable[0]
	}
	if level >= MaxLevel {
		return canonicalExpTable[MaxLevel-1]
	}
	return canonicalExpTable[level-1]
}

// ExpForNextLevel returns the EXP needed to advance from `level` to `level+1`
// (EXPTable[level] - EXPTable[level-1]).
// Returns 0 at or above MaxLevel (141) or for level < 1 (preventing out-of-range panics).
func ExpForNextLevel(level int) int64 {
	if level < 1 || level >= MaxLevel {
		return 0
	}
	return canonicalExpTable[level] - canonicalExpTable[level-1]
}

// soloExpPct returns the classic 1x solo EXP percentage for delta = playerLevel - mobLevel.
func soloExpPct(delta int) int {
	switch {
	case delta >= -14 && delta <= 4:
		return 100
	case delta >= 5 && delta <= 9:
		return 80
	case delta >= 10 && delta <= 14:
		return 50
	default:
		return 20
	}
}

// partyMemberExpPct returns the classic 1x party member share percentage for an
// individual member's delta = memberLevel - mobLevel.
func partyMemberExpPct(delta int) int {
	switch {
	case delta >= -14 && delta <= 4:
		return 65
	case delta >= 5 && delta <= 9:
		return 40
	case delta >= 10 && delta <= 14:
		return 30
	default:
		return 5
	}
}

// CalcSoloMobExp calculates classic 1x solo EXP by level delta (playerLevel - mobLevel).
// Bands: [-14..4] 100%, [5..9] 80%, [10..14] 50%, outside 20%; minimum 1 when baseExp > 0.
// Strictly 1x classic (rejects wk3r-pi's artificial x4 multiplier).
func CalcSoloMobExp(playerLevel, mobLevel, baseExp int) int {
	if baseExp <= 0 {
		return 0
	}
	pct := soloExpPct(playerLevel - mobLevel)
	exp := (baseExp * pct) / 100
	if exp < 1 {
		exp = 1
	}
	return exp
}

// CalcPartyMobExp calculates classic 1x party EXP for either the killer or a same-map party member,
// fixing all wk3r-pi bugs (Handling.cs:3954-4002):
//   - Killer uses solo band by (killerLevel - mobLevel) [fixing dead branch 10..14] + 20% party bonus.
//   - Non-killer member uses individual delta (memberLevel - mobLevel) [fixing inverted sign and
//     killer-delta reuse] and receives the actual share (65%/40%/30%/5%) instead of discarded extraEXP.
func CalcPartyMobExp(killerLevel, memberLevel, mobLevel, baseExp int, isKiller bool) int {
	if baseExp <= 0 {
		return 0
	}
	var exp int
	if isKiller {
		delta := killerLevel - mobLevel
		basePart := (baseExp * soloExpPct(delta)) / 100
		partyBonus := (baseExp * 20) / 100
		exp = basePart + partyBonus
	} else {
		delta := memberLevel - mobLevel
		exp = (baseExp * partyMemberExpPct(delta)) / 100
	}
	if exp < 1 {
		exp = 1
	}
	return exp
}

// CalcRegen computes the HP/MP recovery amounts and tick intervals.
// Standing: 25s HP / 30s MP. Resting (Rest buff SID 41): 5s HP / 8s MP.
func CalcRegen(level, vit, wis int, resting bool) (hpAmt, mpAmt int, hpInterval, mpInterval time.Duration) {
	if level < 1 {
		level = 1
	}
	if vit < 0 {
		vit = 0
	}
	if wis < 0 {
		wis = 0
	}

	hpAmt = clampMinInt(int(float64(vit)+float64(level)*1.2), 1)
	mpAmt = clampMinInt(int(float64(wis)+float64(level)*1.2), 1)

	if resting {
		return hpAmt, mpAmt, RestingHPRegenInterval, RestingMPRegenInterval
	}
	return hpAmt, mpAmt, StandingHPRegenInterval, StandingMPRegenInterval
}

// RollEnchant executes a canonical weapon/armor enchant roll for currentLevel in [0..9]
// following server_rules_economy.json -> enchant:
//   - Rejects currentLevel < 0 or currentLevel >= 10 (returns 0, false).
//   - Evaluates break (b == 4, 20% at level >= 5) BEFORE clamping gain to (10 - currentLevel),
//     fixing Handling.cs:4981's premature clamp at +7..+9.
//   - On failure downgrade (-1 / -2 / hold), clamps new level >= 0 (anti-underflow guard,
//     fixing uint8 wraparound to 254/255 at +0/+1).
func RollEnchant(currentLevel int, r *rand.Rand) (delta int, broken bool) {
	if currentLevel < 0 || currentLevel >= EnchantMaxLevel {
		return 0, false
	}
	if r == nil {
		r = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	rollMax := 4
	if currentLevel >= 5 {
		rollMax = 5
	}
	b := r.Intn(rollMax)

	// Break check BEFORE clamping to (10 - currentLevel).
	if b == 4 {
		return 0, true
	}

	// Failure branch: uniform 1/3 among (-1, -2, hold) with anti-underflow clamp >= 0.
	if b == 0 {
		var penalty int
		switch r.Intn(3) {
		case 0:
			penalty = 1
		case 1:
			penalty = 2
		default:
			penalty = 0
		}
		newLevel := currentLevel - penalty
		if newLevel < 0 {
			newLevel = 0
		}
		return newLevel - currentLevel, false
	}

	// Success branch (+1, +2, +3), clamped to max +10.
	gain := b
	maxGain := EnchantMaxLevel - currentLevel
	if gain > maxGain {
		gain = maxGain
	}
	return gain, false
}

// GetOptionValue computes the canonical option scaling base value (Item.cs:159-185,
// server_rules_economy.json -> rarity_and_option_system.getOptionValue_table).
func GetOptionValue(levelReq, classNo2, optID int) float64 {
	if levelReq <= 0 {
		return 0
	}
	scale := float64(levelReq) / 130.0
	var coeff float64
	switch optID {
	case 1:
		switch classNo2 {
		case 5: // Warrior
			coeff = 910.0
		case 12: // Gunner
			coeff = 700.0
		case 11: // Archer
			coeff = 600.0
		default:
			coeff = 550.0
		}
	case 2:
		coeff = 800.0
	case 3:
		coeff = 50.0
	case 4:
		coeff = 80.0
	case 5:
		coeff = 65.0
	case 6:
		coeff = 45.0
	case 7, 8:
		coeff = 1000.0
	case 9, 10:
		coeff = 150.0
	default:
		coeff = 2000.0
	}
	return coeff * scale
}

// BasicAttackCadence defines canonical 2010 client basic-attack timing per Job1 class.
// Measured from 2010 client capture (interactive-20261222-153209):
// Mage basic attack fires every ~930ms (922-950ms) with impact landing ~365ms after cast start.
type BasicAttackCadence struct {
	Interval    time.Duration
	ImpactDelay time.Duration
	JitterGrace time.Duration
}

// BasicAttackCadenceForClass returns the canonical basic-attack cadence for a classic Job1..Job3 class.
func BasicAttackCadenceForClass(classID int) BasicAttackCadence {
	switch ResolveJob1(classID) {
	case 2: // Mage (staff bolt: ~930ms cadence, ~365ms cast-to-impact)
		return BasicAttackCadence{
			Interval:    930 * time.Millisecond,
			ImpactDelay: 365 * time.Millisecond,
			JitterGrace: 80 * time.Millisecond,
		}
	case 3: // Thief (fast dagger/claw swing)
		return BasicAttackCadence{
			Interval:    520 * time.Millisecond,
			ImpactDelay: 200 * time.Millisecond,
			JitterGrace: 60 * time.Millisecond,
		}
	case 4: // Scout (bow/gun shot)
		return BasicAttackCadence{
			Interval:    760 * time.Millisecond,
			ImpactDelay: 280 * time.Millisecond,
			JitterGrace: 70 * time.Millisecond,
		}
	default: // Swordsman (melee slash)
		return BasicAttackCadence{
			Interval:    650 * time.Millisecond,
			ImpactDelay: 240 * time.Millisecond,
			JitterGrace: 70 * time.Millisecond,
		}
	}
}
