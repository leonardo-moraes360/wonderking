package data

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
)

// --- Canonical Catalog Types (loaded from shared/data/*.json) ---

// ItemStats holds combat/base stats from baseitemdata.dat (items.json).
type ItemStats struct {
	Str            int     `json:"str"`
	Dex            int     `json:"dex"`
	Int            int     `json:"int"`
	Vit            int     `json:"vit"`
	Luk            int     `json:"luk"`
	Wis            int     `json:"wis"`
	Def            int     `json:"def"`
	AddHP          int     `json:"add_hp"`
	AddMP          int     `json:"add_mp"`
	HPRecovery     int     `json:"hp_recovery"`
	MPRecovery     int     `json:"mp_recovery"`
	Speed          float64 `json:"speed"`
	Jump           float64 `json:"jump"`
	Evasion        int     `json:"evasion"`
	HitRate        int     `json:"hit_rate"`
	MagicAtk       int     `json:"magic_atk"`
	Critical       int     `json:"critical"`
	MinAttack      int     `json:"min_attack"`
	MaxAttack      int     `json:"max_attack"`
	PhysicalDamage int     `json:"physical_damage"`
}

// ItemElements holds elemental bonuses from baseitemdata.dat (items.json).
type ItemElements struct {
	Fire  int `json:"fire"`
	Water int `json:"water"`
	Dark  int `json:"dark"`
	Holy  int `json:"holy"`
}

// ItemCraftMaterial represents a single required crafting ingredient.
type ItemCraftMaterial struct {
	ItemID int `json:"item_id"`
	Count  int `json:"count"`
}

// ItemCraftDef holds crafting recipe metadata attached to an item definition.
type ItemCraftDef struct {
	Materials   []ItemCraftMaterial `json:"materials"`
	ResultItem  int                 `json:"result_item"`
	ResultCount int                 `json:"result_count"`
}

// ItemContainEntry holds a single loot-box drop entry with chance percentage.
type ItemContainEntry struct {
	ItemID int     `json:"item_id"`
	Chance float64 `json:"chance"`
}

// ItemIconDef holds inventory atlas icon metadata.
type ItemIconDef struct {
	SheetID  int    `json:"sheet_id"`
	InvX     int    `json:"inv_x"`
	InvY     int    `json:"inv_y"`
	InvW     int    `json:"inv_w"`
	InvH     int    `json:"inv_h"`
	TileRow  int    `json:"tile_row"`
	TileCol  int    `json:"tile_col"`
	TileFile string `json:"tile_file"`
}

// ItemDef is a canonical item record from shared/data/items.json after applying
// anti-P2W exclusions and cosmetic zero-stats sanitization.
type ItemDef struct {
	ID               int                `json:"id"`
	Name             string             `json:"name"`
	Desc             string             `json:"desc"`
	Disabled         bool               `json:"disabled"`
	Type             int                `json:"type"`
	TypeName         string             `json:"type_name"`
	ClassReq         []int              `json:"class_req"`
	SlotNo           int                `json:"slot_no"`
	SlotNo2          int                `json:"slot_no2"`
	IsCash           bool               `json:"is_cash"`
	CashRaw          int                `json:"cash_raw"`
	Price            int                `json:"price"`
	MaxStack         int                `json:"max_stack"`
	LevelReq         int                `json:"level_req"`
	Sex              int                `json:"sex"`
	WeaponKind       int                `json:"weapon_kind"`
	Stats            ItemStats          `json:"stats"`
	Elements         ItemElements       `json:"elements"`
	Resistances      ItemElements       `json:"resistances"`
	MagicID          int                `json:"magic_id"`
	IsArrow          bool               `json:"is_arrow"`
	PetID            *int               `json:"pet_id"`
	InventoryIcon    ItemIconDef        `json:"inventory_icon"`
	Craft            *ItemCraftDef      `json:"craft,omitempty"`
	OptionsAvailable bool               `json:"options_available,omitempty"`
	Options          []int              `json:"options,omitempty"`
	Contains         []ItemContainEntry `json:"contains,omitempty"`

	// Anti-P2W derived flags populated during canonical loading.
	IsCosmetic      bool `json:"-"` // Converted cosmetic/mount/skin with strictly zero combat stats
	IsConvertedFair bool `json:"-"` // Legacy cash item converted to fair gameplay (Zed/quest/drop)
}

// EffectiveMaxStack returns the normalized stack size (>= 1, fixing 872 items with max_stack == 0).
func (it *ItemDef) EffectiveMaxStack() int {
	if it == nil || it.MaxStack <= 0 {
		return 1
	}
	return it.MaxStack
}

// TargetContainer classifies which inventory container this item belongs to
// (never returns ContainerCashForbidden = 4).
func (it *ItemDef) TargetContainer() int {
	if it == nil {
		return ContainerEtc
	}
	if it.IsCosmetic && (it.SlotNo != 0 || it.SlotNo2 != 0) {
		return ContainerCosmeticWardrobe
	}
	if it.Type == 47 || it.SlotNo != 0 || it.SlotNo2 != 0 {
		return ContainerEquip
	}
	return ContainerEtc
}

// IsWeaponEnchantStone reports whether this item is a classic weapon enchant stone (type 50, IDs 1284..1286).
func (it *ItemDef) IsWeaponEnchantStone() bool {
	return it != nil && it.Type == 50
}

// IsArmorEnchantStone reports whether this item is a classic armor enchant stone (type 51, IDs 1287..1289).
func (it *ItemDef) IsArmorEnchantStone() bool {
	return it != nil && it.Type == 51
}

// SellPrice returns the classic NPC sell price per unit (docs/24 §2.2 / Handling.cs:734-787).
func (it *ItemDef) SellPrice() int {
	if it == nil {
		return 0
	}
	if it.SlotNo != 0 || it.SlotNo2 != 0 || it.Type == 47 {
		lvl := float64(it.LevelReq)
		return int(math.Round((lvl*(lvl-1.0)+30.0)/10.0)) * 10
	}
	return 20
}

// CanEquip validates level, gender, and class requirements (Job1..Job3 only; Job4 is ignored/forbidden).
func (it *ItemDef) CanEquip(classID, job2ID, job3ID, gender, level int) (bool, string) {
	if it == nil {
		return false, "item inexistente"
	}
	if it.SlotNo == 0 && it.SlotNo2 == 0 {
		return false, "item não é equipável"
	}
	if it.LevelReq > 0 && level < it.LevelReq {
		return false, fmt.Sprintf("nível mínimo %d necessário", it.LevelReq)
	}
	if it.Sex != 0 && gender != it.Sex {
		return false, "gênero incompatível com o item"
	}
	if len(it.ClassReq) >= 1 {
		req1 := it.ClassReq[0]
		var req2, req3 int
		if len(it.ClassReq) >= 2 {
			req2 = it.ClassReq[1]
		}
		if len(it.ClassReq) >= 3 {
			req3 = it.ClassReq[2]
		}
		if req1 != 0 || req2 != 0 || req3 != 0 {
			job1 := ResolveJob1(classID)
			matched := (req1 != 0 && job1 == req1) ||
				(req2 != 0 && (job2ID == req2 || classID == req2)) ||
				(req3 != 0 && (job3ID == req3 || classID == req3))
			if !matched {
				return false, "classe incompatível com o item"
			}
		}
	}
	return true, ""
}

// containsFoldASCII reports whether s contains lowerSub (which must already be lowercase ASCII)
// using case-insensitive ASCII comparison with zero allocations.
func containsFoldASCII(s, lowerSub string) bool {
	n := len(lowerSub)
	if n == 0 {
		return true
	}
	if len(s) < n {
		return false
	}
	limit := len(s) - n
	first := lowerSub[0]
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			cj := s[i+j]
			if cj >= 'A' && cj <= 'Z' {
				cj += 'a' - 'A'
			}
			if cj != lowerSub[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// ToEquipBonus builds an EquipBonus for CalculateDerivedStats.
// Cosmetics always return zeroed stats with IsCosmetic=true.
func (it *ItemDef) ToEquipBonus(container, enchantLevel int, opts []ItemOption) EquipBonus {
	if it == nil || it.IsCosmetic || container == ContainerCosmeticWardrobe || container == ContainerCashForbidden {
		return EquipBonus{
			Container:  container,
			IsCosmetic: true,
		}
	}
	isRanged := it.WeaponKind == 3 || it.WeaponKind == 4 || containsFoldASCII(it.TypeName, "bow") || containsFoldASCII(it.TypeName, "gun")
	return EquipBonus{
		Container:      container,
		IsCosmetic:     false,
		IsRanged:       isRanged,
		EnchantLevel:   enchantLevel,
		Str:            it.Stats.Str,
		Dex:            it.Stats.Dex,
		Int:            it.Stats.Int,
		Vit:            it.Stats.Vit,
		Luck:           it.Stats.Luk,
		Wis:            it.Stats.Wis,
		MinAttack:      it.Stats.MinAttack,
		MaxAttack:      it.Stats.MaxAttack,
		PhysicalDamage: it.Stats.PhysicalDamage,
		MagicAttack:    it.Stats.MagicAtk,
		PhysDef:        it.Stats.Def,
		HitRate:        it.Stats.HitRate,
		Evasion:        it.Stats.Evasion,
		Crit:           it.Stats.Critical,
		AddHP:          it.Stats.AddHP,
		AddMP:          it.Stats.AddMP,
		ElemFire:       it.Elements.Fire,
		ElemWater:      it.Elements.Water,
		ElemDark:       it.Elements.Dark,
		ElemHoly:       it.Elements.Holy,
		HPRegenFlat:    it.Stats.HPRecovery,
		MPRegenFlat:    it.Stats.MPRecovery,
		Speed:          it.Stats.Speed,
		Jump:           it.Stats.Jump,
		Options:        opts,
	}
}

type itemsFileEnvelope struct {
	Items []ItemDef `json:"items"`
}

// --- shops.json ---

// ShopItemDef represents a single item listing inside an NPC merchant shop.
type ShopItemDef struct {
	ItemID   int    `json:"item_id"`
	ItemName string `json:"item_name"`
	Amount   int    `json:"amount"`
	Cost     int    `json:"cost"`
}

// ShopDef represents an NPC merchant shop (excluding the 8 Warper Wapi NPCs and empty shops).
type ShopDef struct {
	NPCID     int           `json:"id"`
	NPCName   string        `json:"npc_name"`
	ItemCount int           `json:"item_count"`
	Items     []ShopItemDef `json:"items"`
}

// FindItem returns the listing matching itemID (or nil if not sold by this merchant).
func (s *ShopDef) FindItem(itemID int) (*ShopItemDef, int, bool) {
	if s == nil {
		return nil, -1, false
	}
	for i := range s.Items {
		if s.Items[i].ItemID == itemID {
			return &s.Items[i], i, true
		}
	}
	return nil, -1, false
}

type shopsFileEnvelope struct {
	Shops []ShopDef `json:"shops"`
}

// --- skills.json ---

// SkillCombatFlags captures combat timing/control flags from basemagicdata.dat.
type SkillCombatFlags struct {
	CannotCastInMidair   bool `json:"cannot_cast_in_midair"`
	SuperarmorDuringCast bool `json:"superarmor_during_cast"`
	InvincibleDuringCast bool `json:"invincible_during_cast"`
	KnockupOrKnockback   bool `json:"knockup_or_knockback"`
	HitstunDuration      int  `json:"hitstun_duration"`
	HitstunDuration2     int  `json:"hitstun_duration2"`
	KnockbackAmount      int  `json:"knockback_amount"`
	KnockbackAmount2     int  `json:"knockback_amount2"`
	KnockupAmount        int  `json:"knockup_amount"`
	SpinIntensity        int  `json:"spin_intensity"`
}

// SkillPrerequisite captures a binary skill-tree prerequisite from basemagicdata.dat (+592..+616).
type SkillPrerequisite struct {
	SkillID       int    `json:"skill_id"`
	SkillName     string `json:"skill_name,omitempty"`
	RequiredLevel int    `json:"required_level"`
}

// SkillDef represents a classic skill record from shared/data/skills.json (req_job <= 20).
type SkillDef struct {
	ID            int                  `json:"id"`
	Name          string               `json:"name"`
	Desc          string               `json:"desc"`
	Type          int                  `json:"type"`
	Unk1          int                  `json:"unk1"`
	IsPassive     bool                 `json:"is_passive"`
	ReqJob        int                  `json:"req_job"`
	ReqItemType   int                  `json:"req_item_type"`
	HitCountType  int                  `json:"hit_count_type"`
	MaxLevel      int                  `json:"max_level"`
	DebuffToGive  int                  `json:"debuff_to_give"`
	Element       string               `json:"element,omitempty"`
	Prerequisites []SkillPrerequisite  `json:"prerequisites,omitempty"`
	CombatFlags   SkillCombatFlags     `json:"combat_flags"`
	LevelScaling  map[string][]float64 `json:"level_scaling"`
}

// ScalingValue returns the level-indexed scaling value (1-based level clamped to available entries).
func (sk *SkillDef) ScalingValue(key string, level int) float64 {
	if sk == nil || sk.LevelScaling == nil {
		return 0
	}
	arr := sk.LevelScaling[key]
	if len(arr) == 0 {
		return 0
	}
	idx := level - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(arr) {
		idx = len(arr) - 1
	}
	return arr[idx]
}

func (sk *SkillDef) MPCost(level int) int        { return int(sk.ScalingValue("mp_cost", level)) }
func (sk *SkillDef) HPCost(level int) int        { return int(sk.ScalingValue("hp_cost", level)) }
func (sk *SkillDef) SPCost(level int) int        { return int(sk.ScalingValue("sp_cost", level)) }
func (sk *SkillDef) CooldownSec(level int) int   { return int(sk.ScalingValue("cooldown", level)) }
func (sk *SkillDef) DurationSec(level int) int   { return int(sk.ScalingValue("duration", level)) }
func (sk *SkillDef) RequiredLevel(level int) int { return int(sk.ScalingValue("required_level", level)) }
func (sk *SkillDef) AttackPowerPct(level int) int {
	return int(sk.ScalingValue("attack_power_pct", level))
}
func (sk *SkillDef) AttackPower1(level int) int { return int(sk.ScalingValue("attack_power1", level)) }
func (sk *SkillDef) MagicDmgPct(level int) int  { return int(sk.ScalingValue("magic_dmg_pct", level)) }

// ToBuffBonus builds a BuffBonus for CalculateDerivedStats at the given skill level.
func (sk *SkillDef) ToBuffBonus(level int) BuffBonus {
	if sk == nil {
		return BuffBonus{}
	}
	return BuffBonus{
		IsPassive:   sk.IsPassive,
		Dex:         int(sk.ScalingValue("dex", level)),
		Int:         int(sk.ScalingValue("int", level)),
		Wis:         int(sk.ScalingValue("wis", level)),
		MaxHP:       int(sk.ScalingValue("hp", level)),
		MaxMP:       int(sk.ScalingValue("mp", level)),
		Crit:        int(sk.ScalingValue("critical", level)),
		Evasion:     int(sk.ScalingValue("evasion_pct", level)),
		PhysDef:     int(sk.ScalingValue("physical_def_pct", level)),
		HPRegenFlat: int(sk.ScalingValue("hp_recovery", level)),
		MPRegenFlat: int(sk.ScalingValue("mp_recovery", level)),
		HPRegenPct:  int(sk.ScalingValue("hp_recovery_pct", level)),
		MPRegenPct:  int(sk.ScalingValue("mp_recovery_pct", level)),
		Speed:       sk.ScalingValue("speed", level),
		Jump:        sk.ScalingValue("jump", level),
	}
}

type skillsFileEnvelope struct {
	Skills []SkillDef `json:"skills"`
}

// --- npcs.json ---

// NPCMoneyDrop holds Zed drop parameters for a mob.
type NPCMoneyDrop struct {
	Min        int `json:"min"`
	Max        int `json:"max"`
	DropChance int `json:"drop_chance"`
}

// NPCDropEntry holds a single item drop table entry for a mob (excluding anti-P2W items).
type NPCDropEntry struct {
	ItemID   int    `json:"item_id"`
	ItemName string `json:"item_name"`
	Chance   int    `json:"chance"`
	Amount   int    `json:"amount"`
}

// NPCSpawnMapEntry records one map where an NPC/monster spawns (aggregated from MopRejenData).
type NPCSpawnMapEntry struct {
	MapID   int    `json:"map_id"`
	MapName string `json:"map_name"`
	Count   int    `json:"count"`
}

// NPCSkillAttackRange holds one elemental/skill attack min-max pair from basenpcstatdata.dat (+68..+100).
type NPCSkillAttackRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// CanonicalNPCDef represents an NPC or mob from shared/data/npcs.json (all 652 US-2010 records).
type CanonicalNPCDef struct {
	ID           int                   `json:"id"`
	Name         string                `json:"name"`
	Text         string                `json:"text"`
	Level        int                   `json:"level"`
	MType        int                   `json:"mtype"`
	KindOfType   int                   `json:"kind_of_type"`
	HP           int                   `json:"hp"`
	MP           int                   `json:"mp"`
	Exp          int                   `json:"exp"`
	Speed        float64               `json:"speed"`
	MinAttack    int                   `json:"min_attack"`
	MaxAttack    int                   `json:"max_attack"`
	Def          int                   `json:"def"`
	Evasion      int                   `json:"evasion"`
	Critical     int                   `json:"critical"`
	MagicEvasion int                   `json:"magic_evasion"`
	Resistances  ItemElements          `json:"resistances"`
	SkillAttack  []NPCSkillAttackRange `json:"skill_attack,omitempty"`
	SkillIDs     []int                 `json:"skill_ids"`
	Money        NPCMoneyDrop          `json:"money"`
	Drops        []NPCDropEntry        `json:"drops"`
	MapID        int                   `json:"map_id"`
	SpawnMaps    []NPCSpawnMapEntry    `json:"spawn_maps,omitempty"`
}

type npcsFileEnvelope struct {
	NPCs []CanonicalNPCDef `json:"npcs"`
}

// --- quests_subsct.json ---

type QuestItemReq struct {
	ItemID int `json:"item_id"`
	Count  int `json:"count"`
}

type QuestMobReq struct {
	MobID int `json:"mob_id"`
	Count int `json:"count"`
}

type QuestRewardEntry struct {
	ItemID int `json:"item_id"`
	Amount int `json:"amount"`
}

type CanonicalQuestRewards struct {
	Zed         int                `json:"zed"`
	Exp         int                `json:"exp"`
	Items       []QuestRewardEntry `json:"items"`
	ChooseItems []int              `json:"choose_items"`
}

// CanonicalQuestDef represents a quest from shared/data/quests_subsct.json (us_2010.quests, 697 quests).
type CanonicalQuestDef struct {
	ID               int                   `json:"id"`
	MapID            int                   `json:"map_id"`
	Name             string                `json:"name"`
	Level            int                   `json:"level"`
	AvailableLevel   int                   `json:"available_level"`
	QuestIDCondition int                   `json:"quest_id_condition"`
	FromNPCID        int                   `json:"from_npc_id"`
	ToNPCID          int                   `json:"to_npc_id"`
	DeliveryQuest    bool                  `json:"delivery_quest"`
	DeliverItemID    int                   `json:"deliver_item_id"`
	ItemsRequired    []QuestItemReq        `json:"items_required"`
	MonstersRequired []QuestMobReq         `json:"monsters_required"`
	PortalID         int                   `json:"portal_id"`
	MaxHits          int                   `json:"max_hits"`
	TimeMin          int                   `json:"time_min"`
	TimeSec          int                   `json:"time_sec"`
	Rewards          CanonicalQuestRewards `json:"rewards"`
	SummaryLines     []string              `json:"summary_lines"`
	Dialogues        []string              `json:"dialogues"`
}

type questsSubSctEnvelope struct {
	US2010 struct {
		Quests []CanonicalQuestDef `json:"quests"`
	} `json:"us_2010"`
}

// --- mission_gifts.json ---

type MissionGiftItem struct {
	ItemID   int    `json:"item_id"`
	ItemName string `json:"item_name"`
	Amount   int    `json:"amount"`
}

// MissionGiftDef represents canonical quest rewards from shared/data/mission_gifts.json (697 entries).
type MissionGiftDef struct {
	QuestID            int               `json:"quest_id"`
	QuestName          string            `json:"quest_name"`
	Zed                int               `json:"zed"`
	Exp                int               `json:"exp"`
	FixedItems         []MissionGiftItem `json:"fixed_items"`
	ChooseItems        []MissionGiftItem `json:"choose_items"`
	MissionMapUnlockID *int              `json:"mission_map_unlock_id"`
}

type missionGiftsEnvelope struct {
	MissionGifts []MissionGiftDef `json:"mission_gifts"`
}

// --- pt_missions.json ---

type PTMissionLevelGate struct {
	MinLevel         int `json:"min_level"`
	RecommendedLevel int `json:"recommended_level"`
	MaxOrTimeParam   int `json:"max_or_time_param"`
	QuestCondition   int `json:"quest_condition"`
}

type PTMissionItem struct {
	ItemID   int    `json:"item_id"`
	ItemName string `json:"item_name"`
	Amount   int    `json:"amount"`
}

// PTMissionDef represents a Part-Time Mission from shared/data/pt_missions.json (IDs 1, 2, 9).
type PTMissionDef struct {
	ID               int                `json:"id"`
	Name             string             `json:"name"`
	MapID            int                `json:"map_id"`
	MapNameCanonical string             `json:"map_name_canonical"`
	FromNPCID        int                `json:"from_npc_id"`
	FromNPCName      string             `json:"from_npc_name"`
	Zed              int                `json:"zed"`
	Exp              int                `json:"exp"`
	LevelGate        PTMissionLevelGate `json:"level_gate"`
	ItemsRequired    []PTMissionItem    `json:"items_required"`
	ItemsReward      []PTMissionItem    `json:"items_reward"`
	Description      string             `json:"description"`
	DialogueLines    []string           `json:"dialogue_lines"`
}

type ptMissionsEnvelope struct {
	US2010PTMissions []PTMissionDef `json:"us_2010_pt_missions"`
	WK3RPTMissions   []PTMissionDef `json:"wk3r_pt_missions"`
}

// --- pets.json ---

// PetDef represents a non-P2W pet from shared/data/pets.json (33 pets, IDs 1..33).
type PetDef struct {
	ID              int     `json:"id"`
	Name            string  `json:"name"`
	Desc            string  `json:"desc"`
	VelX            float64 `json:"vel_x"`
	VelY            float64 `json:"vel_y"`
	RawParamsA      []int   `json:"raw_params_a"`
	RawParamsB      []int   `json:"raw_params_b"`
	RawTail         []int   `json:"raw_tail"`
	MaxSatiety      int     `json:"-"` // Always capped at 100
	EvolutionNextID int     `json:"-"` // Next pet ID in evolution chain (0 if terminal)
}

type petsFileEnvelope struct {
	Pets []PetDef `json:"pets"`
}

// --- maps_index.json ---

type MapMetaCounts struct {
	BGLayers        int `json:"bg_layers"`
	Tiles           int `json:"tiles"`
	Animations      int `json:"animations"`
	Footholds       int `json:"footholds"`
	Spawns          int `json:"spawns"`
	Portals         int `json:"portals"`
	RespawnZones    int `json:"respawn_zones"`
	ExtraPlacements int `json:"extra_placements"`
}

// MapMeta holds metadata for any of the 403 maps in shared/data/maps_index.json.
type MapMeta struct {
	MapID        int           `json:"map_id"`
	Name         string        `json:"name"`
	NameKR       string        `json:"name_kr"`
	Width        int           `json:"width"`
	Height       int           `json:"height"`
	RespawnMapID int           `json:"respawn_map_id"`
	MinimapPicID int           `json:"minimap_pic_id"`
	MapFile      string        `json:"map_file"`
	LegacyFormat bool          `json:"legacy_format"`
	Counts       MapMetaCounts `json:"counts"`

	// Derived convenience flags populated during load.
	IsMissionMap bool `json:"-"`
	IsExcluded   bool `json:"-"`
}

type mapsIndexEnvelope struct {
	Maps []MapMeta `json:"maps"`
}

// --- server_rules_social_infra.json ---

type SocialInfraRules struct {
	Meta             SocialInfraMeta  `json:"meta"`
	Party            PartyRules       `json:"party"`
	PartyForum       PartyForumRules  `json:"party_forum"`
	Guild            GuildRules       `json:"guild"`
	Friends          FriendsRules     `json:"friends"`
	Pets             PetsRules        `json:"pets"`
	PvPRooms         PvPRoomsRules    `json:"pvp_rooms"`
	GvG              GvGRules         `json:"gvg"`
	MemoryStone      MemoryStoneRules `json:"memory_stone"`
	WonderGate       WonderGateRules  `json:"wonder_gate"`
	WonderPuzzle     WonderPuzzleRule `json:"wonder_puzzle"`
	MonsterBook      MonsterBookRules `json:"monster_book"`
}

type SocialInfraMeta struct {
	SchemaVersion string `json:"schema_version"`
	Domain        string `json:"domain"`
	Policy        string `json:"policy"`
	Transport     string `json:"transport"`
}

type PartyRules struct {
	Scope             string            `json:"scope"`
	MaxMembers        int               `json:"max_members"`
	InviteTTLSeconds  int               `json:"invite_ttl_seconds"`
	DropsMethodEnum   map[string]string `json:"drops_method_enum"`
	PaymentMethodEnum map[string]string `json:"payment_method_enum"`
}

type PartyForumRules struct {
	Scope string   `json:"scope"`
	Rules []string `json:"rules"`
}

type GuildRules struct {
	Scope             string          `json:"scope"`
	CreationItemID    int             `json:"creation_item_id"`
	CreationItemName  string          `json:"creation_item_name"`
	MaxNameLength     int             `json:"max_name_length"`
	MaxNoticeLength   int             `json:"max_notice_length"`
	MaxNicknameLength int             `json:"max_nickname_length"`
	MaxMembersCap     int             `json:"max_members_cap"`
	Ranks             []GuildRankRule `json:"ranks"`
}

type GuildRankRule struct {
	Rank        int      `json:"rank"`
	Code        string   `json:"code"`
	KRUIRef     string   `json:"kr_ui_ref"`
	Permissions []string `json:"permissions"`
}

// HasPermission reports whether this guild rank grants permission (e.g. "invite", "expel_lower", "disband").
func (rk *GuildRankRule) HasPermission(perm string) bool {
	if rk == nil {
		return false
	}
	for _, p := range rk.Permissions {
		if p == "all" || p == perm {
			return true
		}
	}
	return false
}

type FriendsRules struct {
	Scope            string `json:"scope"`
	MaxFriends       int    `json:"max_friends"`
	MaxBlocked       int    `json:"max_blocked"`
	InviteTTLSeconds int    `json:"invite_ttl_seconds"`
}

type PetsRules struct {
	Scope             string              `json:"scope"`
	TotalCatalogPets  int                 `json:"total_catalog_pets"`
	PetEggItemsCount  int                 `json:"pet_egg_items_count"`
	PetEggBindings    []PetEggBinding     `json:"pet_egg_bindings"`
	PetFoodItems      []PetFoodItemRule   `json:"pet_food_items"`
	EvolutionChains   []PetEvolutionChain `json:"evolution_chains"`
}

type PetEggBinding struct {
	ItemID           int    `json:"item_id"`
	ItemName         string `json:"item_name"`
	ItemsJSONPetID   int    `json:"items_json_pet_id"`
	Byte860PetIDUS10 int    `json:"byte_860_pet_id_us10"`
}

type PetFoodItemRule struct {
	ItemID         int    `json:"item_id"`
	Name           string `json:"name"`
	MagicID        int    `json:"magic_id"`
	SatietyRestore *int   `json:"satiety_restore"`
	Policy         string `json:"policy"`
}

type PetEvolutionChain struct {
	Line   string              `json:"line"`
	Stages []PetEvolutionStage `json:"stages"`
}

type PetEvolutionStage struct {
	Stage int    `json:"stage"`
	PetID int    `json:"pet_id"`
	Name  string `json:"name"`
}

type PvPRoomsRules struct {
	Scope             string          `json:"scope"`
	Transport         string          `json:"transport"`
	Maps              PvPMapsConfig   `json:"maps"`
	DefaultMaxPlayers int             `json:"default_max_players"`
	AllowedMaxPlayers []int           `json:"allowed_max_players"`
	StateMachine      []string        `json:"state_machine"`
	RanksCount        int             `json:"ranks_count"`
	Ranks             []PvPRankDef    `json:"ranks"`
}

type PvPMapsConfig struct {
	LobbyMapID       int        `json:"lobby_map_id"`
	LobbyMapName     string     `json:"lobby_map_name"`
	LobbySpawn       SpawnPoint `json:"lobby_spawn"`
	WaitingRoomMapID int        `json:"waiting_room_map_id"`
	ArenaMapID       int        `json:"arena_map_id"`
	ArenaMapName     string     `json:"arena_map_name"`
}

type PvPRankDef struct {
	RankID    int    `json:"rank_id"`
	Name      string `json:"name"`
	MinPoints int    `json:"min_points,omitempty"`
}

type GvGStateDef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type GvGRules struct {
	Scope        string        `json:"scope"`
	ArenaMapID   int           `json:"arena_map_id"`
	ArenaMapName string        `json:"arena_map_name"`
	StateMachine []GvGStateDef `json:"state_machine"`
}

type MemoryStoneRules struct {
	Scope              string                   `json:"scope"`
	MaxSavedSlots      int                      `json:"max_saved_slots"`
	MapWhitelistPolicy MemoryStoneWhitelistRule `json:"map_whitelist_policy"`
}

type MemoryStoneWhitelistRule struct {
	WhitelistedCount  int   `json:"whitelisted_count"`
	WhitelistedMapIDs []int `json:"whitelisted_map_ids"`
}

type WonderGateRules struct {
	Scope     string               `json:"scope"`
	BonusMaps []WonderGateBonusMap `json:"bonus_maps"`
}

type WonderGateBonusMap struct {
	MapID      int        `json:"map_id"`
	Name       string     `json:"name"`
	EntrySpawn SpawnPoint `json:"entry_spawn"`
}

type WonderPuzzleReward struct {
	Round    int    `json:"round"`
	ItemID   int    `json:"item_id"`
	ItemName string `json:"item_name"`
	Count    int    `json:"count"`
}

type WonderPuzzleRule struct {
	Scope           string               `json:"scope"`
	MapID           int                  `json:"map_id"`
	MapName         string               `json:"map_name"`
	MaxRounds       int                  `json:"max_rounds,omitempty"`
	MinSolveSeconds int                  `json:"min_solve_seconds,omitempty"`
	Rewards         []WonderPuzzleReward `json:"rewards,omitempty"`
}

type MonsterBookRules struct {
	Scope       string                 `json:"scope"`
	CardCatalog MonsterBookCardCatalog `json:"card_catalog"`
}

type MonsterBookCardCatalog struct {
	TotalMonsterCardItems int                 `json:"total_monster_card_items"`
	Normal3CardSetsCount  int                 `json:"normal_3card_sets_count"`
	Normal3CardSets       []MonsterBookCardSet `json:"normal_3card_sets"`
}

type MonsterBookCardSet struct {
	TransformSkillID int                   `json:"transform_skill_id"`
	SetName          string                `json:"set_name"`
	MobIDConfirmed   *int                  `json:"mob_id_confirmed"`
	MobNameConfirmed string                `json:"mob_name_confirmed"`
	CardItems        []MonsterBookCardItem `json:"card_items"`
}

type MonsterBookCardItem struct {
	Slot   string `json:"slot"`
	ItemID int    `json:"item_id"`
	Name   string `json:"name"`
}

// --- Built-in Fallbacks for isolated TempDir tests ---

func defaultClassicJobTree() JobTreeRules {
	return JobTreeRules{
		MaxTier:      3,
		Job4Excluded: true,
		TierRequirements: JobTierRequirements{
			Tier1: JobTier1Req{MinLevel: 1, Source: "Character creation (Job1 in 1..4)"},
			Tier2: JobTier2Req{
				MinLevel:             30,
				US2010AvailableLevel: 30,
				StartQuestIDs:        []int{43, 52, 57, 59},
				FinishQuestIDs:       []int{44, 55, 58, 64},
			},
			Tier3: JobTier3Req{
				ClassicPolicyMinLevel: 60,
				US2010AvailableLevel:  80,
				StartQuestIDs:         []int{492, 497, 502, 507, 512, 517, 522, 527},
				FinishQuestIDs:        []int{496, 501, 506, 511, 516, 521, 526, 531},
			},
		},
		Classes: []Job1Node{
			{
				JobID: 1, Name: "Swordsman", Tier2StartQuestID: 43, Tier2FinishQuest: 44,
				AdvancesToJob2: []Job2Node{
					{JobID: 5, Name: "Warrior", Tier3StartQuestID: 497, Tier3FinishQuest: 501, AdvancesToJob3: Job3Node{JobID: 13, Name: "Berserker"}},
					{JobID: 6, Name: "Knight", Tier3StartQuestID: 492, Tier3FinishQuest: 496, AdvancesToJob3: Job3Node{JobID: 14, Name: "Paladin"}},
				},
			},
			{
				JobID: 2, Name: "Mage", Tier2StartQuestID: 52, Tier2FinishQuest: 55,
				AdvancesToJob2: []Job2Node{
					{JobID: 7, Name: "Priest", Tier3StartQuestID: 527, Tier3FinishQuest: 531, AdvancesToJob3: Job3Node{JobID: 15, Name: "Saint"}},
					{JobID: 8, Name: "Wizard", Tier3StartQuestID: 522, Tier3FinishQuest: 526, AdvancesToJob3: Job3Node{JobID: 16, Name: "Warlock"}},
				},
			},
			{
				JobID: 3, Name: "Thief", Tier2StartQuestID: 59, Tier2FinishQuest: 64,
				AdvancesToJob2: []Job2Node{
					{JobID: 9, Name: "Rogue", Tier3StartQuestID: 507, Tier3FinishQuest: 511, AdvancesToJob3: Job3Node{JobID: 17, Name: "Knave"}},
					{JobID: 10, Name: "Ninja", Tier3StartQuestID: 502, Tier3FinishQuest: 506, AdvancesToJob3: Job3Node{JobID: 18, Name: "Assassin"}},
				},
			},
			{
				JobID: 4, Name: "Scout", Tier2StartQuestID: 57, Tier2FinishQuest: 58,
				AdvancesToJob2: []Job2Node{
					{JobID: 11, Name: "Archer", Tier3StartQuestID: 512, Tier3FinishQuest: 516, AdvancesToJob3: Job3Node{JobID: 20, Name: "Ranger"}},
					{JobID: 12, Name: "Gunner", Tier3StartQuestID: 517, Tier3FinishQuest: 521, AdvancesToJob3: Job3Node{JobID: 19, Name: "Gunslinger"}},
				},
			},
		},
		ExcludedTier4: []ExcludedJobNode{
			{JobID: 21, JobCSName: "Juggernaut"},
			{JobID: 22, JobCSName: "Temple_Knight"},
			{JobID: 23, JobCSName: "Exorcist"},
			{JobID: 24, JobCSName: "Necromancer"},
			{JobID: 25, JobCSName: "Raider"},
			{JobID: 26, JobCSName: "Nightstalker"},
			{JobID: 27, JobCSName: "Sharpshooter"},
			{JobID: 28, JobCSName: "Beast_Keeper"},
		},
	}
}

func defaultSocialInfraRules() SocialInfraRules {
	return SocialInfraRules{
		Meta: SocialInfraMeta{SchemaVersion: "1.0.0-fallback", Transport: "authoritative_websocket_only"},
		Party: PartyRules{
			Scope:            "ChannelServer",
			MaxMembers:       4,
			InviteTTLSeconds: 30,
			DropsMethodEnum: map[string]string{
				"0": "free_for_all",
				"1": "round_robin_sequential",
				"2": "random_member",
				"3": "leader_only",
			},
			PaymentMethodEnum: map[string]string{
				"0": "equal_split_same_map",
				"1": "picker_takes_all",
			},
		},
		Guild: GuildRules{
			Scope:             "GameServer (World, cross-channel)",
			CreationItemID:    1675,
			CreationItemName:  "Guild Union Stone",
			MaxNameLength:     16,
			MaxNoticeLength:   256,
			MaxNicknameLength: 16,
			MaxMembersCap:     100,
			Ranks: []GuildRankRule{
				{Rank: 1, Code: "member", Permissions: []string{"chat", "view_roster", "leave"}},
				{Rank: 2, Code: "senior", Permissions: []string{"chat", "view_roster", "leave"}},
				{Rank: 3, Code: "elder", Permissions: []string{"chat", "view_roster", "leave", "invite"}},
				{Rank: 4, Code: "vice_master", Permissions: []string{"chat", "view_roster", "leave", "invite", "expel_lower", "change_notice", "change_nickname", "gvg_manage"}},
				{Rank: 5, Code: "master", Permissions: []string{"all", "promote_demote", "transfer_leadership", "upload_emblem", "disband"}},
			},
		},
		Friends: FriendsRules{
			Scope:            "GameServer (World, cross-channel)",
			MaxFriends:       50,
			MaxBlocked:       50,
			InviteTTLSeconds: 60,
		},
		Pets: PetsRules{
			Scope:            "ChannelServer (runtime) + SQL character_pets",
			TotalCatalogPets: 33,
			PetEggItemsCount: 21,
			EvolutionChains: []PetEvolutionChain{
				{Line: "Black Draco", Stages: []PetEvolutionStage{{Stage: 1, PetID: 10, Name: "Black Draco"}, {Stage: 2, PetID: 11, Name: "Black Dracan"}, {Stage: 3, PetID: 12, Name: "Black Drake"}}},
				{Line: "Red Draco", Stages: []PetEvolutionStage{{Stage: 1, PetID: 13, Name: "Red Draco"}, {Stage: 2, PetID: 14, Name: "Red Dracan"}, {Stage: 3, PetID: 15, Name: "Red Drake"}}},
			},
		},
		PvPRooms: PvPRoomsRules{
			Scope:             "ChannelServer",
			Transport:         "authoritative_websocket_only",
			DefaultMaxPlayers: 2,
			AllowedMaxPlayers: []int{2, 4, 6, 8},
			StateMachine:      []string{"Waiting", "Countdown", "InProgress", "Ended", "Closed"},
			Maps: PvPMapsConfig{
				LobbyMapID:       399,
				LobbyMapName:     "Battlefield",
				LobbySpawn:       SpawnPoint{X: 900, Y: 703},
				WaitingRoomMapID: 400,
				ArenaMapID:       989,
				ArenaMapName:     "Farm",
			},
			RanksCount: len(canonicalPvPRanks),
			Ranks:      append([]PvPRankDef(nil), canonicalPvPRanks...),
		},
		GvG: GvGRules{
			Scope:        "GameServer (World)",
			ArenaMapID:   991,
			ArenaMapName: "[Guild War]",
			StateMachine: []GvGStateDef{
				{ID: 1, Name: "Challengable"},
				{ID: 2, Name: "ConsideringChallenge"},
				{ID: 3, Name: "Standby"},
				{ID: 4, Name: "InProgress"},
				{ID: 5, Name: "Ended"},
				{ID: 6, Name: "Cancelled"},
			},
		},
		MemoryStone: MemoryStoneRules{
			Scope:         "ChannelServer",
			MaxSavedSlots: 10,
		},
		WonderGate: WonderGateRules{
			Scope: "ChannelServer",
			BonusMaps: []WonderGateBonusMap{
				{MapID: 903, Name: "[Bonus Map I]", EntrySpawn: SpawnPoint{X: 1002, Y: 1319}},
				{MapID: 904, Name: "[Bonus Map II]", EntrySpawn: SpawnPoint{X: 1002, Y: 1319}},
			},
		},
		WonderPuzzle: defaultWonderPuzzleRule(),
		MonsterBook:  defaultMonsterBookRules(),
	}
}

// --- Immutable Rules + Catalogs Cache (speeds up repeated data.Load in tests under -race) ---

type canonicalBundle struct {
	rules          *CanonicalRules
	items          map[int]*ItemDef
	shops          map[int]*ShopDef
	skills         map[int]*SkillDef
	npcs           map[int]*CanonicalNPCDef
	quests         map[int]*CanonicalQuestDef
	missionGifts   map[int]*MissionGiftDef
	ptMissions     map[int]*PTMissionDef
	pets           map[int]*PetDef
	mapsIndex        map[int]*MapMeta
	petByEggItem     map[int]int
	monsterBookIndex map[int]*MonsterBookMobInfo
	catalogsLoaded   bool
}

var (
	bundleCacheMu sync.RWMutex
	bundleCache   = make(map[string]*canonicalBundle)
)

var trackedCanonicalFiles = []string{
	FileCombatRules,
	FileEconomyRules,
	FileAntiP2WExclusions,
	FileWarperRoutes,
	FileSocialInfraRules,
	FileItemsCatalog,
	FileShopsCatalog,
	FileSkillsCatalog,
	FileNPCsCatalog,
	FileQuestsCatalog,
	FileMissionGifts,
	FilePTMissions,
	FilePetsCatalog,
	FileMapsIndex,
}

func computeRulesDirCacheKey(rulesDir string) string {
	abs, err := filepath.Abs(rulesDir)
	if err != nil {
		abs = filepath.Clean(rulesDir)
	}
	buf := make([]byte, 0, len(abs)+len(trackedCanonicalFiles)*48)
	buf = append(buf, abs...)
	for _, fn := range trackedCanonicalFiles {
		info, err := os.Stat(filepath.Join(abs, fn))
		buf = append(buf, '|')
		buf = append(buf, fn...)
		if err != nil || info.IsDir() {
			buf = append(buf, ":missing"...)
			continue
		}
		buf = append(buf, ':')
		buf = strconv.AppendInt(buf, info.Size(), 10)
		buf = append(buf, ':')
		buf = strconv.AppendInt(buf, info.ModTime().UnixNano(), 10)
	}
	return string(buf)
}

func loadCanonicalBundle(rulesDir string) (*canonicalBundle, error) {
	cacheKey := computeRulesDirCacheKey(rulesDir)
	bundleCacheMu.RLock()
	cached, ok := bundleCache[cacheKey]
	bundleCacheMu.RUnlock()
	if ok {
		return cached, nil
	}

	rules, err := loadCanonicalRules(rulesDir)
	if err != nil {
		return nil, err
	}

	bundle := &canonicalBundle{
		rules:        rules,
		items:        make(map[int]*ItemDef),
		shops:        make(map[int]*ShopDef),
		skills:       make(map[int]*SkillDef),
		npcs:         make(map[int]*CanonicalNPCDef),
		quests:       make(map[int]*CanonicalQuestDef),
		missionGifts: make(map[int]*MissionGiftDef),
		ptMissions:   make(map[int]*PTMissionDef),
		pets:         make(map[int]*PetDef),
		mapsIndex:    make(map[int]*MapMeta),
		petByEggItem: make(map[int]int),
	}

	// Copy pre-indexed egg bindings from social_infra rules first.
	for itemID, petID := range rules.petEggToPetID {
		bundle.petByEggItem[itemID] = petID
	}

	anyCatalog := false

	// 1. items.json (apply anti-P2W exclusions + cosmetic zero-stats sanitization).
	if existsRegularFile(filepath.Join(rulesDir, FileItemsCatalog)) {
		var env itemsFileEnvelope
		if err := readJSON(filepath.Join(rulesDir, FileItemsCatalog), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileItemsCatalog, err)
		}
		anyCatalog = true
		bundle.items = make(map[int]*ItemDef, len(env.Items))
		for i := range env.Items {
			it := env.Items[i]
			if _, excluded := rules.excludedItemSet[it.ID]; excluded {
				continue
			}
			// Normalize max_stack >= 1 (872 items have 0 in baseitemdata.dat).
			if it.MaxStack <= 0 {
				it.MaxStack = 1
			}
			// Strip Job4 slot in class_req (anti-P2W).
			if len(it.ClassReq) >= 4 {
				it.ClassReq[3] = 0
			}
			// Apply fair-gameplay conversion & zero combat stats for cosmetics/converted items.
			if _, converted := rules.convertedFairItemSet[it.ID]; converted {
				it.IsConvertedFair = true
				it.IsCash = false
				it.Stats = ItemStats{}
				it.Elements = ItemElements{}
				it.Resistances = ItemElements{}
			}
			if _, cosmetic := rules.cosmeticItemSet[it.ID]; cosmetic {
				it.IsCosmetic = true
				it.IsCash = false
				it.Stats = ItemStats{}
				it.Elements = ItemElements{}
				it.Resistances = ItemElements{}
			}
			// Sanitize loot-box contains[] (drop noise chance<=0 & excluded items, apply audited boxes 5026..5028).
			if sanitized, ok := rules.sanitizedBoxes[it.ID]; ok {
				clean := make([]ItemContainEntry, 0, len(sanitized.SanitizedContainsNormalized))
				for _, e := range sanitized.SanitizedContainsNormalized {
					if _, ex := rules.excludedItemSet[e.ItemID]; ex {
						continue
					}
					clean = append(clean, ItemContainEntry{
						ItemID: e.ItemID,
						Chance: e.RenormalizedChancePct,
					})
				}
				it.Contains = clean
			} else if len(it.Contains) > 0 {
				clean := make([]ItemContainEntry, 0, len(it.Contains))
				for _, c := range it.Contains {
					if c.Chance <= 0 || c.ItemID <= 0 {
						continue
					}
					if _, ex := rules.excludedItemSet[c.ItemID]; ex {
						continue
					}
					clean = append(clean, c)
				}
				it.Contains = clean
			}
			if it.PetID != nil && *it.PetID > 0 {
				bundle.petByEggItem[it.ID] = *it.PetID
			}
			itCopy := it
			bundle.items[itCopy.ID] = &itCopy
		}
	}

	// 2. shops.json (29 merchant shops; exclude 8 Warper Wapi NPCs and empty shops).
	if existsRegularFile(filepath.Join(rulesDir, FileShopsCatalog)) {
		var env shopsFileEnvelope
		if err := readJSON(filepath.Join(rulesDir, FileShopsCatalog), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileShopsCatalog, err)
		}
		anyCatalog = true
		warperSet := make(map[int]struct{}, len(rules.warpersByNPC)+len(rules.Economy.CommerceAndMail.NPCShop.ExcludedWarperNPCIDs))
		for npcID := range rules.warpersByNPC {
			warperSet[npcID] = struct{}{}
		}
		for _, npcID := range rules.Economy.CommerceAndMail.NPCShop.ExcludedWarperNPCIDs {
			warperSet[npcID] = struct{}{}
		}
		bundle.shops = make(map[int]*ShopDef, 32)
		for i := range env.Shops {
			sh := env.Shops[i]
			if _, isWarper := warperSet[sh.NPCID]; isWarper {
				continue
			}
			if len(sh.Items) == 0 {
				continue
			}
			cleanItems := make([]ShopItemDef, 0, len(sh.Items))
			for _, li := range sh.Items {
				if _, excluded := rules.excludedItemSet[li.ItemID]; excluded {
					continue
				}
				if li.Amount <= 0 {
					li.Amount = 1
				}
				cleanItems = append(cleanItems, li)
			}
			if len(cleanItems) == 0 {
				continue
			}
			sh.Items = cleanItems
			sh.ItemCount = len(cleanItems)
			shCopy := sh
			bundle.shops[shCopy.NPCID] = &shCopy
		}
	}

	// 3. skills.json (all classic skills, rejecting Job4 req_job >= 21).
	if existsRegularFile(filepath.Join(rulesDir, FileSkillsCatalog)) {
		var env skillsFileEnvelope
		if err := readJSON(filepath.Join(rulesDir, FileSkillsCatalog), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileSkillsCatalog, err)
		}
		anyCatalog = true
		bundle.skills = make(map[int]*SkillDef, len(env.Skills))
		for i := range env.Skills {
			sk := env.Skills[i]
			if sk.ReqJob >= 21 {
				continue
			}
			if sk.MaxLevel <= 0 {
				sk.MaxLevel = 1
			}
			skCopy := sk
			bundle.skills[skCopy.ID] = &skCopy
		}
	}

	// 4. npcs.json (all 652 canonical NPCs/mobs, filtering excluded P2W drops).
	if existsRegularFile(filepath.Join(rulesDir, FileNPCsCatalog)) {
		var env npcsFileEnvelope
		if err := readJSON(filepath.Join(rulesDir, FileNPCsCatalog), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileNPCsCatalog, err)
		}
		anyCatalog = true
		bundle.npcs = make(map[int]*CanonicalNPCDef, len(env.NPCs))
		for i := range env.NPCs {
			n := env.NPCs[i]
			if len(n.Drops) > 0 {
				cleanDrops := make([]NPCDropEntry, 0, len(n.Drops))
				for _, d := range n.Drops {
					if d.ItemID <= 0 {
						continue
					}
					if _, excluded := rules.excludedItemSet[d.ItemID]; excluded {
						continue
					}
					cleanDrops = append(cleanDrops, d)
				}
				n.Drops = cleanDrops
			}
			nCopy := n
			bundle.npcs[nCopy.ID] = &nCopy
		}
	}

	// 5. quests_subsct.json (697 canonical US-2010 quests).
	if existsRegularFile(filepath.Join(rulesDir, FileQuestsCatalog)) {
		var env questsSubSctEnvelope
		if err := readJSON(filepath.Join(rulesDir, FileQuestsCatalog), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileQuestsCatalog, err)
		}
		anyCatalog = true
		bundle.quests = make(map[int]*CanonicalQuestDef, len(env.US2010.Quests))
		for i := range env.US2010.Quests {
			q := env.US2010.Quests[i]
			q.Rewards.Items = filterQuestRewardEntries(q.Rewards.Items, rules.excludedItemSet)
			q.Rewards.ChooseItems = filterQuestChooseItemIDs(q.Rewards.ChooseItems, rules.excludedItemSet)
			qCopy := q
			bundle.quests[qCopy.ID] = &qCopy
		}
	}

	// 6. mission_gifts.json (697 canonical mission gifts, filtering excluded P2W items).
	if existsRegularFile(filepath.Join(rulesDir, FileMissionGifts)) {
		var env missionGiftsEnvelope
		if err := readJSON(filepath.Join(rulesDir, FileMissionGifts), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileMissionGifts, err)
		}
		anyCatalog = true
		bundle.missionGifts = make(map[int]*MissionGiftDef, len(env.MissionGifts))
		for i := range env.MissionGifts {
			g := env.MissionGifts[i]
			g.FixedItems = filterMissionGiftItems(g.FixedItems, rules.excludedItemSet)
			g.ChooseItems = filterMissionGiftItems(g.ChooseItems, rules.excludedItemSet)
			gCopy := g
			bundle.missionGifts[gCopy.QuestID] = &gCopy
		}
	}

	// 7. pt_missions.json (Part-Time Missions: prefer playable wk3r level gates, fallback to us_2010).
	if existsRegularFile(filepath.Join(rulesDir, FilePTMissions)) {
		var env ptMissionsEnvelope
		if err := readJSON(filepath.Join(rulesDir, FilePTMissions), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FilePTMissions, err)
		}
		anyCatalog = true
		src := env.WK3RPTMissions
		if len(src) == 0 {
			src = env.US2010PTMissions
		}
		bundle.ptMissions = make(map[int]*PTMissionDef, len(src))
		for i := range src {
			m := src[i]
			mCopy := m
			bundle.ptMissions[mCopy.ID] = &mCopy
		}
	}

	// 8. pets.json (33 non-P2W pets).
	if existsRegularFile(filepath.Join(rulesDir, FilePetsCatalog)) {
		var env petsFileEnvelope
		if err := readJSON(filepath.Join(rulesDir, FilePetsCatalog), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FilePetsCatalog, err)
		}
		anyCatalog = true
		bundle.pets = make(map[int]*PetDef, len(env.Pets))
		for i := range env.Pets {
			p := env.Pets[i]
			p.MaxSatiety = 100
			if nextID, ok := rules.petEvolutionNext[p.ID]; ok {
				p.EvolutionNextID = nextID
			}
			pCopy := p
			bundle.pets[pCopy.ID] = &pCopy
		}
	}

	// 9. maps_index.json (403 map metadata records).
	if existsRegularFile(filepath.Join(rulesDir, FileMapsIndex)) {
		var env mapsIndexEnvelope
		if err := readJSON(filepath.Join(rulesDir, FileMapsIndex), &env); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileMapsIndex, err)
		}
		anyCatalog = true
		bundle.mapsIndex = make(map[int]*MapMeta, len(env.Maps))
		for i := range env.Maps {
			mm := env.Maps[i]
			_, mm.IsMissionMap = rules.missionMapSet[mm.MapID]
			_, mm.IsExcluded = rules.excludedMapSet[mm.MapID]
			mmCopy := mm
			bundle.mapsIndex[mmCopy.MapID] = &mmCopy
		}
	}

	bundle.catalogsLoaded = anyCatalog
	bundle.monsterBookIndex = buildMonsterBookIndex(bundle.npcs, bundle.rules)

	bundleCacheMu.Lock()
	bundleCache[cacheKey] = bundle
	bundleCacheMu.Unlock()

	return bundle, nil
}

func existsRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func filterQuestRewardEntries(in []QuestRewardEntry, excluded map[int]struct{}) []QuestRewardEntry {
	if len(in) == 0 {
		return in
	}
	out := make([]QuestRewardEntry, 0, len(in))
	for _, e := range in {
		if e.ItemID <= 0 {
			continue
		}
		if _, ex := excluded[e.ItemID]; ex {
			continue
		}
		out = append(out, e)
	}
	return out
}

func filterQuestChooseItemIDs(in []int, excluded map[int]struct{}) []int {
	if len(in) == 0 {
		return in
	}
	out := make([]int, 0, len(in))
	for _, id := range in {
		if id <= 0 {
			continue
		}
		if _, ex := excluded[id]; ex {
			continue
		}
		out = append(out, id)
	}
	return out
}

func filterMissionGiftItems(in []MissionGiftItem, excluded map[int]struct{}) []MissionGiftItem {
	if len(in) == 0 {
		return in
	}
	out := make([]MissionGiftItem, 0, len(in))
	for _, e := range in {
		if e.ItemID <= 0 {
			continue
		}
		if _, ex := excluded[e.ItemID]; ex {
			continue
		}
		if e.Amount <= 0 {
			e.Amount = 1
		}
		out = append(out, e)
	}
	return out
}

// --- Clean O(1) Catalog & Rules Query Helpers on GameData ---

// CatalogsLoaded reports whether canonical data catalogs (items/shops/skills/npcs/quests/pets/maps_index)
// were loaded from shared/data/.
func (gd *GameData) CatalogsLoaded() bool {
	return gd != nil && gd.catalogsLoaded
}

// GetItem returns the canonical ItemDef for itemID (O(1)).
// Returns (nil, false) for unknown OR anti-P2W excluded items.
func (gd *GameData) GetItem(itemID int) (*ItemDef, bool) {
	if gd == nil || gd.IsExcludedItem(itemID) {
		return nil, false
	}
	it, ok := gd.Items[itemID]
	return it, ok
}

// IsCosmeticItem reports whether itemID is a cosmetic/wardrobe item (strictly zero combat stats).
func (gd *GameData) IsCosmeticItem(itemID int) bool {
	if gd == nil {
		return false
	}
	if it, ok := gd.Items[itemID]; ok {
		return it.IsCosmetic
	}
	if gd.Rules != nil {
		_, ok := gd.Rules.cosmeticItemSet[itemID]
		return ok
	}
	return false
}

// IsConvertedFairItem reports whether itemID was converted from legacy Cash to fair gameplay.
func (gd *GameData) IsConvertedFairItem(itemID int) bool {
	if gd == nil {
		return false
	}
	if it, ok := gd.Items[itemID]; ok {
		return it.IsConvertedFair
	}
	if gd.Rules != nil {
		_, ok := gd.Rules.convertedFairItemSet[itemID]
		return ok
	}
	return false
}

// GetShop returns the merchant ShopDef for npcID (O(1)).
// Warper Wapi NPCs and empty shops are never returned here (use GetWarper instead).
func (gd *GameData) GetShop(npcID int) (*ShopDef, bool) {
	if gd == nil {
		return nil, false
	}
	sh, ok := gd.Shops[npcID]
	return sh, ok
}

// GetSkill returns the canonical SkillDef for skillID (O(1)).
func (gd *GameData) GetSkill(skillID int) (*SkillDef, bool) {
	if gd == nil {
		return nil, false
	}
	sk, ok := gd.Skills[skillID]
	return sk, ok
}

// GetCanonicalNPC returns the canonical NPC/mob definition from shared/data/npcs.json (O(1)).
func (gd *GameData) GetCanonicalNPC(npcID int) (*CanonicalNPCDef, bool) {
	if gd == nil {
		return nil, false
	}
	n, ok := gd.CanonicalNPCs[npcID]
	return n, ok
}

// GetQuest returns the canonical quest definition from shared/data/quests_subsct.json (O(1)).
func (gd *GameData) GetQuest(questID int) (*CanonicalQuestDef, bool) {
	if gd == nil {
		return nil, false
	}
	q, ok := gd.CanonicalQuests[questID]
	return q, ok
}

// QuestsForNPC returns all canonical quests from quests_subsct.json where npcID is giver (FromNPCID)
// or turn-in (ToNPCID), sorted deterministically by QuestID.
func (gd *GameData) QuestsForNPC(npcID int) []*CanonicalQuestDef {
	if gd == nil || npcID <= 0 || len(gd.CanonicalQuests) == 0 {
		return nil
	}
	var out []*CanonicalQuestDef
	for _, cq := range gd.CanonicalQuests {
		if cq != nil && (cq.FromNPCID == npcID || cq.ToNPCID == npcID) {
			out = append(out, cq)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// GetMissionGift returns the canonical MissionGiftDef for questID from shared/data/mission_gifts.json (O(1)).
func (gd *GameData) GetMissionGift(questID int) (*MissionGiftDef, bool) {
	if gd == nil {
		return nil, false
	}
	g, ok := gd.MissionGifts[questID]
	return g, ok
}

// GetPTMission returns the Part-Time Mission definition for missionID from shared/data/pt_missions.json (O(1)).
func (gd *GameData) GetPTMission(missionID int) (*PTMissionDef, bool) {
	if gd == nil {
		return nil, false
	}
	m, ok := gd.PTMissions[missionID]
	return m, ok
}

// GetPet returns the canonical non-P2W PetDef for petID (1..33) (O(1)).
func (gd *GameData) GetPet(petID int) (*PetDef, bool) {
	if gd == nil {
		return nil, false
	}
	p, ok := gd.Pets[petID]
	return p, ok
}

// GetPetByEggItem resolves a Pet Egg itemID (e.g. 3933..4999) to its PetDef (O(1)).
func (gd *GameData) GetPetByEggItem(eggItemID int) (*PetDef, bool) {
	if gd == nil || gd.IsExcludedItem(eggItemID) {
		return nil, false
	}
	petID, ok := gd.PetByEggItem[eggItemID]
	if !ok || petID <= 0 {
		return nil, false
	}
	return gd.GetPet(petID)
}

// GetMapMeta returns metadata for mapID from maps_index.json (O(1)),
// falling back to loaded gd.Maps[mapID] in isolated TempDir environments.
func (gd *GameData) GetMapMeta(mapID int) (*MapMeta, bool) {
	if gd == nil {
		return nil, false
	}
	if mm, ok := gd.MapsIndex[mapID]; ok {
		return mm, true
	}
	if m, ok := gd.Maps[mapID]; ok {
		return &MapMeta{
			MapID:        m.MapID,
			Name:         m.NameEN,
			Width:        m.Width,
			Height:       m.Height,
			RespawnMapID: m.RespawnMapID,
			IsMissionMap: gd.IsMissionMap(m.MapID),
			IsExcluded:   gd.IsExcludedMap(m.MapID),
		}, true
	}
	return nil, false
}

// GetRespawnMapID resolves the authoritative safe respawn map for mapID,
// applying fallbacks for maps with respawn_map_id == 0 (300 Tutorial -> 300, 35 -> 39)
// and never returning an excluded map.
func (gd *GameData) GetRespawnMapID(mapID int) int {
	if gd != nil {
		if mm, ok := gd.GetMapMeta(mapID); ok && mm.RespawnMapID > 0 && !gd.IsExcludedMap(mm.RespawnMapID) {
			return mm.RespawnMapID
		}
	}
	if mapID >= 300 && mapID <= 302 {
		return 300
	}
	return 39 // Francis Town canonical fallback (docs/23 §4.6)
}

// GetJobTree returns the canonical classic job tree (Job1 -> Job2 -> Job3, Job4 excluded).
func (gd *GameData) GetJobTree() *JobTreeRules {
	if gd == nil || gd.Rules == nil {
		return nil
	}
	return &gd.Rules.Combat.JobTreeClassic
}

// CanChangeJob validates a classic job advancement strictly against the canonical job tree:
//   - Rejects Job4 (targetJobID >= 21) and invalid job IDs unconditionally (anti-P2W).
//   - Job1 -> Job2 (targetJobID in 5..12): requires currentJobTier==1, currentJob2ID==0,
//     level >= 30, valid Job1->Job2 branch, and tier2 finish quest completed (44/55/58/64).
//   - Job2 -> Job3 (targetJobID in 13..20): requires currentJobTier==2, currentJob2ID!=0,
//     currentJob3ID==0, level >= 60 (classic policy), exact Job2->Job3 branch
//     (11=Archer->20=Ranger, 12=Gunner->19=Gunslinger), and tier3 finish quest completed (496..531).
//
// Returns (nextTier, allowed, reason).
func (gd *GameData) CanChangeJob(
	currentJob1, currentJobTier, currentJob2ID, currentJob3ID, level, targetJobID int,
	completedQuests map[int]bool,
) (int, bool, string) {
	if gd == nil || gd.Rules == nil {
		return 0, false, "regras de classe indisponíveis"
	}
	if targetJobID >= 21 || gd.IsExcludedJob(targetJobID) {
		return 0, false, "Job4 (fourthjob) é proibido pela política anti-P2W"
	}
	if targetJobID <= 4 {
		return 0, false, "classe alvo inválida para avanço de job"
	}

	tree := &gd.Rules.Combat.JobTreeClassic

	// Tier 2 advancement (5..12)
	if j2, isTier2 := gd.Rules.job2ByID[targetJobID]; isTier2 {
		if currentJobTier != 1 || currentJob2ID != 0 {
			return 0, false, "personagem já realizou a mudança para Job2"
		}
		parentJob1 := gd.Rules.job2ParentJob1[targetJobID]
		if parentJob1 != currentJob1 {
			return 0, false, fmt.Sprintf("classe alvo %d (%s) não pertence à árvore do Job1 %d", targetJobID, j2.Name, currentJob1)
		}
		minLvl := tree.TierRequirements.Tier2.MinLevel
		if minLvl <= 0 {
			minLvl = 30
		}
		if level < minLvl {
			return 0, false, fmt.Sprintf("nível mínimo %d necessário para Job2", minLvl)
		}
		j1 := gd.Rules.job1ByID[currentJob1]
		if j1 != nil && j1.Tier2FinishQuest > 0 && !completedQuests[j1.Tier2FinishQuest] {
			return 0, false, fmt.Sprintf("quest obrigatória %d de mudança de Job2 não concluída", j1.Tier2FinishQuest)
		}
		return 2, true, ""
	}

	// Tier 3 advancement (13..20)
	if currentJobTier != 2 || currentJob2ID == 0 || currentJob3ID != 0 {
		return 0, false, "personagem precisa estar em Job2 (sem Job3) para avançar a Job3"
	}
	j2, ok := gd.Rules.job2ByID[currentJob2ID]
	if !ok {
		return 0, false, fmt.Sprintf("Job2 atual inválido: %d", currentJob2ID)
	}
	if j2.AdvancesToJob3.JobID != targetJobID {
		return 0, false, fmt.Sprintf("Job2 %d (%s) só pode avançar para Job3 %d (%s)", j2.JobID, j2.Name, j2.AdvancesToJob3.JobID, j2.AdvancesToJob3.Name)
	}
	minLvl := tree.TierRequirements.Tier3.ClassicPolicyMinLevel
	if minLvl <= 0 {
		minLvl = 60
	}
	if level < minLvl {
		return 0, false, fmt.Sprintf("nível mínimo %d necessário para Job3", minLvl)
	}
	if j2.Tier3FinishQuest > 0 && !completedQuests[j2.Tier3FinishQuest] {
		return 0, false, fmt.Sprintf("quest obrigatória %d de mudança de Job3 não concluída", j2.Tier3FinishQuest)
	}
	return 3, true, ""
}

// GetSocialRules returns the canonical social & infra rules (party, guild, friends, pets, pvp, gvg, memory_stone).
func (gd *GameData) GetSocialRules() *SocialInfraRules {
	if gd == nil || gd.Rules == nil {
		return nil
	}
	return &gd.Rules.SocialInfra
}

// GetGuildRank returns the guild rank definition (1..5) and its RBAC permissions.
func (gd *GameData) GetGuildRank(rank int) (*GuildRankRule, bool) {
	if gd == nil || gd.Rules == nil {
		return nil, false
	}
	rk, ok := gd.Rules.guildRanksByID[rank]
	return rk, ok
}

// IsMemoryStoneAllowedMap reports whether mapID is in the canonical MemoryStone safe-map whitelist.
func (gd *GameData) IsMemoryStoneAllowedMap(mapID int) bool {
	if gd == nil || gd.Rules == nil || gd.IsExcludedMap(mapID) || gd.IsMissionMap(mapID) {
		return false
	}
	_, ok := gd.Rules.memoryStoneWhitelist[mapID]
	return ok
}

// GetMiningRules returns the canonical mining site/pickaxe/ore drop rules.
func (gd *GameData) GetMiningRules() *MiningRules {
	if gd == nil || gd.Rules == nil {
		return nil
	}
	return &gd.Rules.Economy.Mining
}
