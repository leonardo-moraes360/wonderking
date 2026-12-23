package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"wonder-world/server/internal/protocol"
)

// EnvRulesDir overrides automatic discovery of the canonical shared/data rules directory.
const EnvRulesDir = "WK_RULES_DIR"

// Canonical JSON rule filenames in shared/data/.
const (
	FileCombatRules       = "server_rules_combat.json"
	FileEconomyRules      = "server_rules_economy.json"
	FileAntiP2WExclusions = "anti_p2w_exclusions.json"
	FileWarperRoutes      = "warper_routes.json"
	FileSocialInfraRules  = "server_rules_social_infra.json"

	// Canonical data catalog filenames in shared/data/.
	FileItemsCatalog  = "items.json"
	FileShopsCatalog  = "shops.json"
	FileSkillsCatalog = "skills.json"
	FileNPCsCatalog   = "npcs.json"
	FileQuestsCatalog = "quests_subsct.json"
	FileMissionGifts  = "mission_gifts.json"
	FilePTMissions    = "pt_missions.json"
	FilePetsCatalog   = "pets.json"
	FileMapsIndex     = "maps_index.json"
)

// MaxClassicOpcode is the highest classic US-2010 opcode (0..432).
// All KR WK3 opcodes > 432 are unconditionally excluded by anti-P2W policy.
const MaxClassicOpcode = 432

// CanonicalRules aggregates all Wave 1 canonical rule tables loaded from shared/data/
// (or populated from built-in Wave 1 fallbacks when loaded from an isolated test directory).
type CanonicalRules struct {
	Combat      CombatRules
	Economy     EconomyRules
	AntiP2W     AntiP2WExclusions
	Warpers     WarperRoutesFile
	SocialInfra SocialInfraRules

	// Indexed fast-lookup sets built on load/fallback.
	excludedItemSet      map[int]struct{}
	convertedFairItemSet map[int]struct{}
	cosmeticItemSet      map[int]struct{}
	excludedOpcodeSet    map[int]struct{}
	opcodeVetoModes      map[int]string
	excludedMapSet       map[int]struct{}
	excludedJobSet       map[int]struct{}
	missionMapSet          map[int]struct{}
	missionPortalsBySource map[int][]MissionMapPortal
	sanitizedBoxes         map[int]*SanitizedEventBox
	warpersByNPC         map[int]*WarperNPC
	multipliersByJob1    map[int]ClassMultipliers
	job1ByID             map[int]*Job1Node
	job2ByID             map[int]*Job2Node
	job2ParentJob1       map[int]int
	guildRanksByID       map[int]*GuildRankRule
	memoryStoneWhitelist map[int]struct{}
	petEggToPetID        map[int]int
	petEvolutionNext     map[int]int
}

// --- server_rules_combat.json ---

type CombatRules struct {
	Meta                 CombatMeta               `json:"meta"`
	InitialStatsByJob1   []Job1InitialStats       `json:"initial_stats_by_job1"`
	StatAllocation       StatAllocationRules      `json:"stat_allocation_and_levelup"`
	DerivedStatFormulas  DerivedStatFormulasRules `json:"derived_stat_formulas"`
	ExpTable             ExpTableRules            `json:"exp_table"`
	ExpLevelDeltaCurve   ExpDeltaCurveRules       `json:"exp_level_delta_curve"`
	HPMpRegen            RegenRules               `json:"hp_mp_regen"`
	JobTreeClassic       JobTreeRules             `json:"job_tree_classic"`
	HardcodedQuestHooks  []HardcodedQuestHook     `json:"hardcoded_quest_hooks"`
	MissionMaps          MissionMapsRules         `json:"mission_maps"`
}

type CombatMeta struct {
	SchemaVersion string         `json:"schema_version"`
	AntiP2WPolicy map[string]any `json:"anti_p2w_policy"`
}

type Job1StatBlock struct {
	Str int `json:"str"`
	Dex int `json:"dex"`
	Int int `json:"int"`
	Luk int `json:"luk"`
	Vit int `json:"vit"`
	Wis int `json:"wis"`
}

func (b Job1StatBlock) ToProtocolStats() protocol.Stats {
	return protocol.Stats{
		Str:  b.Str,
		Dex:  b.Dex,
		Int:  b.Int,
		Vit:  b.Vit,
		Luck: b.Luk,
		Wis:  b.Wis,
	}
}

type Job1InitialStats struct {
	Job1ID                 int           `json:"job1_id"`
	ClassName              string        `json:"class_name"`
	NameKR                 string        `json:"name_kr"`
	PlayerCS               Job1StatBlock `json:"player_cs"`
	BaseCharStatDataUS2010 Job1StatBlock `json:"basecharacterstatdata_us2010"`
	BaseSpeedDat           float64       `json:"base_speed_dat"`
	BaseJumpDat            float64       `json:"base_jump_dat"`
}

type StatAllocationRules struct {
	BonusStatsPerLevel        int               `json:"bonus_stats_per_level"`
	SkillPointsPerLevel       int               `json:"skill_points_per_level"`
	FullHPMPRestoreOnLevelUp  bool              `json:"full_hp_mp_restore_on_levelup"`
	StatIndexMap              map[string]string `json:"stat_index_map"`
}

type DerivedStatFormulasRules struct {
	SourceRef          string                      `json:"source_ref"`
	PerJob1Multipliers map[string]ClassMultipliers `json:"per_job1_multipliers"`
	CommonConstants    DerivedCommonConstants      `json:"common_constants"`
}

type ClassMultipliers struct {
	ClassName            string  `json:"class_name"`
	HPPerLevel           float64 `json:"hp_per_level"`
	HPPerVit             float64 `json:"hp_per_vit"`
	MPPerLevel           float64 `json:"mp_per_level"`
	MPPerWis             float64 `json:"mp_per_wis"`
	MeleePerStr          float64 `json:"melee_per_str"`
	MeleePerLuk          float64 `json:"melee_per_luk"`
	RangedPerDex         float64 `json:"ranged_per_dex"`
	RangedPerLuk         float64 `json:"ranged_per_luk"`
	HitPerDex            float64 `json:"hit_per_dex"`
	MagicPowerPerInt     float64 `json:"magic_power_per_int"`
	EvasionPerLuk        float64 `json:"evasion_per_luk"`
	CritPerLuk           float64 `json:"crit_per_luk"`
	PhysDefPerVit        float64 `json:"phys_def_per_vit"`
	ElemDmgPerMagicPower float64 `json:"elem_dmg_per_magic_power"`
	ElemDefPerMagicPower float64 `json:"elem_def_per_magic_power"`
	ElemDefPerWis        float64 `json:"elem_def_per_wis"`
}

type DerivedCommonConstants struct {
	BaseSpeed          float64 `json:"base_speed"`
	BaseJump           float64 `json:"base_jump"`
	ThiefSpeedInDat    float64 `json:"thief_speed_in_basecharacterstatdata"`
}

type ExpTableRules struct {
	MaxLevel        int             `json:"max_level"`
	EntryCount      int             `json:"entry_count"`
	LevelCount      int             `json:"level_count"`
	TransitionCount int             `json:"transition_count"`
	Cumulative      []int64         `json:"cumulative"`
	Levels          []ExpLevelEntry `json:"levels"`
}

type ExpLevelEntry struct {
	Level           int    `json:"level"`
	CumulativeStart int64  `json:"cumulative_start"`
	CumulativeEnd   *int64 `json:"cumulative_end"`
	ExpToNext       *int64 `json:"exp_to_next"`
	IsMaxLevel      bool   `json:"is_max_level"`
}

type ExpDeltaCurveRules struct {
	RateMultiplier      float64       `json:"rate_multiplier"`
	WK3RRejectedRate    float64       `json:"wk3r_rejected_rate"`
	MinExpIfMobExpGt0   int           `json:"min_exp_if_mob_exp_gt_0"`
	SoloBands           []ExpDeltaBand `json:"solo_bands"`
	PartyRulesCanonical PartyExpRules `json:"party_rules_canonical_fixed"`
}

type ExpDeltaBand struct {
	DeltaMin   *int    `json:"delta_min"`
	DeltaMax   *int    `json:"delta_max"`
	Multiplier float64 `json:"multiplier"`
	Label      string  `json:"label"`
}

type PartyExpRules struct {
	SameMapOnly              bool           `json:"same_map_only"`
	UseIndividualMemberDelta bool           `json:"use_individual_member_delta"`
	KillerBonusMultiplier    float64        `json:"killer_bonus_multiplier"`
	MemberShareByDelta       []ExpDeltaBand `json:"member_share_by_individual_delta"`
}

type RegenRules struct {
	Standing StandingRegenRule `json:"standing"`
	Resting  RestingRegenRule  `json:"resting"`
}

type StandingRegenRule struct {
	HPIntervalSec int `json:"hp_interval_sec"`
	MPIntervalSec int `json:"mp_interval_sec"`
}

type RestingRegenRule struct {
	BuffSkillID   int    `json:"buff_skill_id"`
	BuffSkillName string `json:"buff_skill_name"`
	SkillType     int    `json:"skill_type"`
	HPIntervalSec int    `json:"hp_interval_sec"`
	MPIntervalSec int    `json:"mp_interval_sec"`
}

type JobTreeRules struct {
	MaxTier          int                 `json:"max_tier"`
	Job4Excluded     bool                `json:"job4_excluded"`
	TierRequirements JobTierRequirements `json:"tier_requirements"`
	Classes          []Job1Node          `json:"classes"`
	ExcludedTier4    []ExcludedJobNode   `json:"excluded_tier4_jobs"`
}

type JobTierRequirements struct {
	Tier1 JobTier1Req `json:"tier1"`
	Tier2 JobTier2Req `json:"tier2"`
	Tier3 JobTier3Req `json:"tier3"`
}

type JobTier1Req struct {
	MinLevel int    `json:"min_level"`
	Source   string `json:"source"`
}

type JobTier2Req struct {
	MinLevel             int   `json:"min_level"`
	US2010AvailableLevel int   `json:"us2010_dat_available_level"`
	StartQuestIDs        []int `json:"start_quest_ids"`
	FinishQuestIDs       []int `json:"finish_quest_ids"`
}

type JobTier3Req struct {
	ClassicPolicyMinLevel int   `json:"classic_policy_min_level"`
	US2010AvailableLevel  int   `json:"us2010_dat_available_level"`
	StartQuestIDs         []int `json:"start_quest_ids"`
	FinishQuestIDs        []int `json:"finish_quest_ids"`
}

type Job1Node struct {
	JobID             int        `json:"job_id"`
	Name              string     `json:"name"`
	NameKR            string     `json:"name_kr"`
	Tier2StartQuestID int        `json:"tier2_start_quest_id"`
	Tier2FinishQuest  int        `json:"tier2_finish_quest_id"`
	AdvancesToJob2    []Job2Node `json:"advances_to_job2"`
}

type Job2Node struct {
	JobID             int      `json:"job_id"`
	Name              string   `json:"name"`
	NameKR            string   `json:"name_kr"`
	Tier3StartQuestID int      `json:"tier3_start_quest_id"`
	Tier3FinishQuest  int      `json:"tier3_finish_quest_id"`
	AdvancesToJob3    Job3Node `json:"advances_to_job3"`
}

type Job3Node struct {
	JobID  int    `json:"job_id"`
	Name   string `json:"name"`
	NameKR string `json:"name_kr"`
}

type ExcludedJobNode struct {
	JobID          int    `json:"job_id"`
	JobCSName      string `json:"job_cs_name"`
	NameKR         string `json:"name_kr"`
	ExcludedReason string `json:"excluded_reason"`
}

type HardcodedQuestHook struct {
	QuestID   int    `json:"quest_id"`
	QuestName string `json:"quest_name"`
	Effect    string `json:"effect"`
}

type MissionMapsRules struct {
	ExactMissionMapCount       int                `json:"exact_mission_map_count"`
	MissionMaps                []MissionMapDef    `json:"mission_maps"`
	AdditionalMissionNamedMaps []MissionMapDef    `json:"additional_mission_named_maps"`
	AllMissionPortalsCount     int                `json:"all_is_mission_map_portals_count"`
	AllPortals                 []MissionMapPortal `json:"all_is_mission_map_portals"`
}

type MissionMapPortal struct {
	SourceMapID      int     `json:"source_map_id"`
	SourceMapName    string  `json:"source_map_name"`
	TargetMapID      int     `json:"target_map_id"`
	TargetMapName    string  `json:"target_map_name"`
	QuestIDCondition int     `json:"quest_id_condition"`
	X                float64 `json:"x"`
	Y                float64 `json:"y"`
}

type MissionMapDef struct {
	MapID           int    `json:"map_id"`
	Name            string `json:"name"`
	RespawnMapID    int    `json:"respawn_map_id"`
	RespawnMapName  string `json:"respawn_map_name"`
	SpawnCount      int    `json:"spawn_count"`
	PortalCount     int    `json:"portal_count"`
}

// --- server_rules_economy.json ---

type EconomyRules struct {
	Meta                  EconomyMeta              `json:"meta"`
	InventoryContainers   InventoryContainersRules `json:"inventory_containers"`
	RarityAndOptionSystem RarityAndOptionRules     `json:"rarity_and_option_system"`
	Enchant               EnchantRules             `json:"enchant"`
	Mining                MiningRules              `json:"mining"`
	CommerceAndMail       CommerceAndMailRules     `json:"commerce_and_mail_rules"`
}

type MiningRules struct {
	TickIntervalMs       int                     `json:"tick_interval_ms"`
	MiningSiteMapID      int                     `json:"mining_site_map_id"`
	MiningSiteMapName    string                  `json:"mining_site_map_name"`
	PickaxeRules         MiningPickaxeRules      `json:"pickaxe_rules"`
	OresCount            int                     `json:"ores_count"`
	Ores                 []MiningOreRule         `json:"ores"`
	QuestConditionalDrop MiningQuestCondDropRule `json:"quest_conditional_drop"`
}

type MiningPickaxeRules struct {
	ClassicPickaxeItemID    int    `json:"classic_pickaxe_item_id"`
	ClassicPickaxeName      string `json:"classic_pickaxe_name"`
	ClassicPickaxeVendorZed int    `json:"classic_pickaxe_vendor_price_zed"`
	LegacyCashExcluded      []int  `json:"legacy_cash_pickaxe_excluded"`
	DurabilityPerTick       int    `json:"durability_consumed_per_tick"`
}

type MiningOreRule struct {
	ItemID        int     `json:"item_id"`
	Name          string  `json:"name"`
	ItemType      int     `json:"item_type"`
	Probability   float64 `json:"probability"`
	Tier          string  `json:"tier"`
	AntiP2WAction string  `json:"anti_p2w_action"`
}

type MiningQuestCondDropRule struct {
	QuestID                int     `json:"quest_id"`
	RequiredQuestProcess   int     `json:"required_quest_process"`
	ItemID                 int     `json:"item_id"`
	Name                   string  `json:"name"`
	Probability            float64 `json:"probability"`
	RequiresNotInInventory bool    `json:"requires_not_already_in_inventory"`
}

type CommerceAndMailRules struct {
	NPCShop            NPCShopCommerceRules    `json:"npc_shop"`
	AuctionHouse       AuctionCommerceRules    `json:"auction_house"`
	PlayerStore        PlayerStoreRules        `json:"player_store"`
	CraftingAndCooking CraftingAndCookingRules `json:"crafting_and_cooking"`
}

type NPCShopCommerceRules struct {
	MerchantShopCount    int   `json:"merchant_shop_count"`
	ExcludedWarperNPCIDs []int `json:"excluded_warper_npc_ids"`
}

type AuctionCommerceRules struct {
	SalesTaxRate            float64 `json:"sales_tax_rate"`
	ListingFeeZed           int     `json:"listing_fee_zed"`
	AuctionStorageMaxItems  int     `json:"auction_storage_max_items"`
	CanonicalExpirationHrs  int     `json:"canonical_expiration_hours"`
	CanonicalMaxPageSize    int     `json:"canonical_max_page_size"`
}

type PlayerStoreRules struct {
	AllowedMapID       int     `json:"allowed_map_id"`
	AllowedMapName     string  `json:"allowed_map_name"`
	SalesTaxRate       float64 `json:"sales_tax_rate"`
	ClassicStallItemID int     `json:"classic_stall_item_id"`
	MaxSlotsDefault    int     `json:"max_slots_default"`
}

type CraftingAndCookingRules struct {
	CraftFeeZed             int     `json:"craft_zed_cost_classic"`
	CookFeeZed              int     `json:"cook_zed_cost_classic"`
	CraftSuccessRate        float64 `json:"craft_success_rate"`
	CookSuccessRate         float64 `json:"cook_success_rate"`
	CraftAppliesRarityEquip bool    `json:"craft_applies_rarity_to_equip"`
}

type EconomyMeta struct {
	SchemaVersion string `json:"schema_version"`
	Generator     string `json:"generator"`
}

type InventoryContainersRules struct {
	SlotsPerBag     int               `json:"slots_per_bag"`
	MaxBags         int               `json:"max_bags_per_expandable_container"`
	Containers      []ContainerDef    `json:"containers"`
	EquipSlotMap    map[string]string `json:"equip_slot_map"`
}

type ContainerDef struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Scope        string `json:"scope"`
	InitialBags  *int   `json:"initial_bags"`
	MaxBags      *int   `json:"max_bags"`
	InitialSlots *int   `json:"initial_slots"`
	MaxSlots     *int   `json:"max_slots"`
	Status       string `json:"status"`
}

type RarityAndOptionRules struct {
	CraftRarityCurve    RarityCurve         `json:"craft_rarity_curve_SetRndValues"`
	MobDropRarityCurve  RarityCurve         `json:"mob_drop_rarity_curve"`
	GetOptionValueTable GetOptionValueRules `json:"getOptionValue_table"`
}

type RarityCurve struct {
	DropTriggerProbability float64          `json:"drop_trigger_probability,omitempty"`
	Tiers                  []RarityTierRule `json:"tiers"`
}

type RarityTierRule struct {
	RareType       int       `json:"rare_type"`
	Label          string    `json:"label"`
	RollMin        int       `json:"roll_min"`
	RollMax        int       `json:"roll_max"`
	Probability    float64   `json:"probability"`
	OptionCount    int       `json:"option_count"`
	TierMultiplier float64   `json:"tier_multiplier"`
	RandomRange    []float64 `json:"random_factor_range"`
}

type GetOptionValueRules struct {
	ScaleFormula      string                           `json:"scale_formula"`
	Option1ByClassNo2 map[string]OptionClassCoeffEntry `json:"option_1_by_classNo2"`
	ByOptionID        map[string]OptionByIDEntry       `json:"by_option_id"`
}

type OptionClassCoeffEntry struct {
	ClassName   string  `json:"class_name"`
	Coefficient float64 `json:"coefficient"`
}

type OptionByIDEntry struct {
	Coefficient json.RawMessage `json:"coefficient"`
	StatEffect  string          `json:"stat_effect"`
}

type EnchantRules struct {
	MaxLevel    int                `json:"max_level"`
	ValidStones EnchantValidStones `json:"valid_stones_classic"`
	Levels      []EnchantLevelRule `json:"levels"`
}

type EnchantValidStones struct {
	WeaponStonesType50 []int `json:"weapon_stones_type_50"`
	ArmorStonesType51  []int `json:"armor_stones_type_51"`
}

type EnchantLevelRule struct {
	CurrentLevel            int                `json:"current_level"`
	RollRangeExclusiveMax   int                `json:"roll_range_exclusive_max"`
	SuccessTotalProbability float64            `json:"success_total_probability"`
	SuccessDeltaProbs       map[string]float64 `json:"success_delta_probabilities"`
	FailTotalProbability    float64            `json:"fail_total_probability"`
	FailSubroll             EnchantFailSubroll `json:"fail_subroll_uniform_3"`
	BreakDestroyProbability float64            `json:"break_destroy_probability"`
}

type EnchantFailSubroll struct {
	Minus1Target int                `json:"minus_1_target"`
	Minus2Target int                `json:"minus_2_target"`
	HoldTarget   int                `json:"hold_target"`
	ResultProbs  map[string]float64 `json:"resulting_level_probabilities"`
}

// --- anti_p2w_exclusions.json ---

type AntiP2WExclusions struct {
	Meta                 AntiP2WMeta                `json:"meta"`
	ForbiddenWK3Features []string                   `json:"forbidden_wk3_directories_and_features"`
	ExcludedMaps         []ExcludedMapDef           `json:"excluded_maps"`
	VetoedOpcodesClassic VetoedClassicOpcodesSection `json:"vetoed_opcodes_classic_le_432"`
	VetoedOpcodesKR      VetoedKROpcodesSection     `json:"vetoed_opcodes_kr_gt_432"`
	ItemsClassification  ItemsClassificationSection `json:"items_classification"`
}

type AntiP2WMeta struct {
	SchemaVersion string `json:"schema_version"`
	PolicySource  string `json:"policy_source"`
}

type ExcludedMapDef struct {
	MapID  int    `json:"map_id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type VetoedClassicOpcodesSection struct {
	TotalEntries           int                   `json:"total_entries"`
	FullVetoCount          int                   `json:"full_veto_count"`
	PartialOrReplacedCount int                   `json:"partial_or_replaced_count"`
	Opcodes                []VetoedClassicOpcode `json:"opcodes"`
}

type VetoedClassicOpcode struct {
	Opcode   int    `json:"opcode"`
	Name     string `json:"name"`
	Category string `json:"category"`
	VetoMode string `json:"veto_mode"`
	Reason   string `json:"reason"`
}

type VetoedKROpcodesSection struct {
	Policy    string `json:"policy"`
	Count     int    `json:"count"`
	MinOpcode int    `json:"min_opcode"`
	MaxOpcode int    `json:"max_opcode"`
	Opcodes   []int  `json:"opcodes"`
}

type ItemsClassificationSection struct {
	Counts                     map[string]int             `json:"counts"`
	ExcludedItemIDs            []int                      `json:"excluded_item_ids"`
	ConvertedToFairGameplayIDs []int                      `json:"converted_to_fair_gameplay_ids"`
	ConvertedByCategoryIDs     map[string][]int           `json:"converted_to_fair_gameplay_by_category_ids"`
	ItemBoxSanitization        ItemBoxSanitizationSection `json:"item_box_contains_sanitization"`
}

type ItemBoxSanitizationSection struct {
	Policy                    string                     `json:"policy"`
	ExcludedTaintedEventBoxes []ExcludedTaintedEventBox  `json:"excluded_tainted_event_boxes"`
	SanitizedEventBoxes       []SanitizedEventBox        `json:"sanitized_event_boxes"`
}

type ExcludedTaintedEventBox struct {
	BoxItemID      int    `json:"box_item_id"`
	BoxName        string `json:"box_name"`
	Action         string `json:"action"`
	TaintedItemIDs []int  `json:"tainted_item_ids"`
}

type SanitizedEventBox struct {
	BoxItemID                   int                       `json:"box_item_id"`
	BoxName                     string                    `json:"box_name"`
	BoxTypeName                 string                    `json:"box_type_name"`
	RemovedExcludedEntries      []SanitizedBoxDropEntry   `json:"removed_excluded_entries"`
	SanitizedContainsNormalized []SanitizedBoxDropEntry   `json:"sanitized_contains_renormalized"`
}

type SanitizedBoxDropEntry struct {
	ItemID                int     `json:"item_id"`
	ItemName              string  `json:"item_name"`
	OriginalChance        float64 `json:"original_chance"`
	RenormalizedChancePct float64 `json:"renormalized_chance_pct,omitempty"`
}

// --- warper_routes.json ---

type WarperRoutesFile struct {
	Summary    WarperSummary     `json:"summary"`
	Warpers    []WarperNPC       `json:"warpers"`
	RoutesFlat []WarperRouteFlat `json:"routes_flat"`
}

type WarperSummary struct {
	WarperNPCCount      int `json:"warper_npc_count"`
	TotalDirectedRoutes int `json:"total_directed_routes"`
}

type WarperNPC struct {
	NPCID         int           `json:"npc_id"`
	NPCName       string        `json:"npc_name"`
	OriginMapID   int           `json:"origin_map_id"`
	OriginMapName string        `json:"origin_map_name"`
	RouteCount    int           `json:"route_count"`
	Routes        []WarperRoute `json:"routes"`
}

type WarperRoute struct {
	RouteIndex     int    `json:"route_index"`
	DestMapID      int    `json:"dest_map_id"`
	DestMapName    string `json:"dest_map_name"`
	CostZed        int    `json:"cost_zed"`
	MinLevel       int    `json:"min_level,omitempty"`
	RawAmountField int    `json:"raw_amount_field"`
}

type WarperRouteFlat struct {
	NPCID         int    `json:"npc_id"`
	NPCName       string `json:"npc_name"`
	OriginMapID   int    `json:"origin_map_id"`
	OriginMapName string `json:"origin_map_name"`
	RouteIndex    int    `json:"route_index"`
	DestMapID     int    `json:"dest_map_id"`
	DestMapName   string `json:"dest_map_name"`
	CostZed       int    `json:"cost_zed"`
	MinLevel      int    `json:"min_level,omitempty"`
}

// locateRulesDir resolves the canonical shared/data rules directory.
// Search order:
//  1. WK_RULES_DIR env var (if set)
//  2. dataDir itself
//  3. filepath.Join(dataDir, "..", "..", "shared", "data")
//  4. filepath.Join(dataDir, "..", "..", "..", "shared", "data")
//  5. Ancestors of abs(dataDir) up to 4 levels looking for <ancestor>/shared/data
func locateRulesDir(dataDir string) (string, bool) {
	if envDir := os.Getenv(EnvRulesDir); envDir != "" {
		if hasCombatRulesFile(envDir) {
			return envDir, true
		}
		return "", false
	}

	candidates := []string{
		dataDir,
		filepath.Join(dataDir, "..", "..", "shared", "data"),
		filepath.Join(dataDir, "..", "..", "..", "shared", "data"),
	}

	if abs, err := filepath.Abs(dataDir); err == nil {
		cur := abs
		for depth := 0; depth < 5; depth++ {
			candidates = append(candidates, filepath.Join(cur, "shared", "data"))
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	for _, cand := range candidates {
		clean := filepath.Clean(cand)
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		if hasCombatRulesFile(clean) {
			return clean, true
		}
	}
	return "", false
}

func hasCombatRulesFile(dir string) bool {
	if dir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, FileCombatRules))
	return err == nil && !info.IsDir()
}

// loadCanonicalRules loads all 4 canonical rule JSON files from rulesDir and builds indexes.
func loadCanonicalRules(rulesDir string) (*CanonicalRules, error) {
	rules := &CanonicalRules{}

	if err := readJSON(filepath.Join(rulesDir, FileCombatRules), &rules.Combat); err != nil {
		return nil, fmt.Errorf("load %s: %w", FileCombatRules, err)
	}
	if err := readJSON(filepath.Join(rulesDir, FileEconomyRules), &rules.Economy); err != nil {
		return nil, fmt.Errorf("load %s: %w", FileEconomyRules, err)
	}
	if err := readJSON(filepath.Join(rulesDir, FileAntiP2WExclusions), &rules.AntiP2W); err != nil {
		return nil, fmt.Errorf("load %s: %w", FileAntiP2WExclusions, err)
	}
	if err := readJSON(filepath.Join(rulesDir, FileWarperRoutes), &rules.Warpers); err != nil {
		return nil, fmt.Errorf("load %s: %w", FileWarperRoutes, err)
	}

	socialPath := filepath.Join(rulesDir, FileSocialInfraRules)
	if info, err := os.Stat(socialPath); err == nil && !info.IsDir() {
		if err := readJSON(socialPath, &rules.SocialInfra); err != nil {
			return nil, fmt.Errorf("load %s: %w", FileSocialInfraRules, err)
		}
	} else {
		rules.SocialInfra = defaultSocialInfraRules()
	}

	rules.buildIndexes()
	return rules, nil
}

func (r *CanonicalRules) buildIndexes() {
	r.excludedItemSet = make(map[int]struct{}, len(r.AntiP2W.ItemsClassification.ExcludedItemIDs))
	for _, id := range r.AntiP2W.ItemsClassification.ExcludedItemIDs {
		r.excludedItemSet[id] = struct{}{}
	}
	for _, box := range r.AntiP2W.ItemsClassification.ItemBoxSanitization.ExcludedTaintedEventBoxes {
		r.excludedItemSet[box.BoxItemID] = struct{}{}
	}

	r.convertedFairItemSet = make(map[int]struct{}, len(r.AntiP2W.ItemsClassification.ConvertedToFairGameplayIDs))
	for _, id := range r.AntiP2W.ItemsClassification.ConvertedToFairGameplayIDs {
		r.convertedFairItemSet[id] = struct{}{}
	}
	r.cosmeticItemSet = make(map[int]struct{})
	for _, cat := range []string{"cosmetic_zero_stats_no_expiry", "cosmetic_mount_equalized", "player_store_cosmetic_skin"} {
		for _, id := range r.AntiP2W.ItemsClassification.ConvertedByCategoryIDs[cat] {
			r.cosmeticItemSet[id] = struct{}{}
			r.convertedFairItemSet[id] = struct{}{}
		}
	}

	r.excludedOpcodeSet = make(map[int]struct{}, len(r.AntiP2W.VetoedOpcodesClassic.Opcodes)+len(r.AntiP2W.VetoedOpcodesKR.Opcodes))
	r.opcodeVetoModes = make(map[int]string, len(r.AntiP2W.VetoedOpcodesClassic.Opcodes))
	for _, op := range r.AntiP2W.VetoedOpcodesClassic.Opcodes {
		r.opcodeVetoModes[op.Opcode] = op.VetoMode
		if op.VetoMode == "full" {
			r.excludedOpcodeSet[op.Opcode] = struct{}{}
		}
	}
	for _, op := range r.AntiP2W.VetoedOpcodesKR.Opcodes {
		r.excludedOpcodeSet[op] = struct{}{}
	}

	r.excludedMapSet = make(map[int]struct{}, len(r.AntiP2W.ExcludedMaps))
	for _, m := range r.AntiP2W.ExcludedMaps {
		r.excludedMapSet[m.MapID] = struct{}{}
	}

	r.excludedJobSet = make(map[int]struct{}, len(r.Combat.JobTreeClassic.ExcludedTier4))
	for _, j := range r.Combat.JobTreeClassic.ExcludedTier4 {
		r.excludedJobSet[j.JobID] = struct{}{}
	}

	r.missionMapSet = make(map[int]struct{}, len(r.Combat.MissionMaps.MissionMaps)+len(r.Combat.MissionMaps.AdditionalMissionNamedMaps))
	for _, m := range r.Combat.MissionMaps.MissionMaps {
		r.missionMapSet[m.MapID] = struct{}{}
	}
	for _, m := range r.Combat.MissionMaps.AdditionalMissionNamedMaps {
		r.missionMapSet[m.MapID] = struct{}{}
	}
	r.missionPortalsBySource = make(map[int][]MissionMapPortal, len(r.Combat.MissionMaps.AllPortals))
	for _, p := range r.Combat.MissionMaps.AllPortals {
		r.missionPortalsBySource[p.SourceMapID] = append(r.missionPortalsBySource[p.SourceMapID], p)
	}

	r.sanitizedBoxes = make(map[int]*SanitizedEventBox, len(r.AntiP2W.ItemsClassification.ItemBoxSanitization.SanitizedEventBoxes))
	for i := range r.AntiP2W.ItemsClassification.ItemBoxSanitization.SanitizedEventBoxes {
		b := r.AntiP2W.ItemsClassification.ItemBoxSanitization.SanitizedEventBoxes[i]
		r.sanitizedBoxes[b.BoxItemID] = &b
	}

	r.warpersByNPC = make(map[int]*WarperNPC, len(r.Warpers.Warpers))
	for i := range r.Warpers.Warpers {
		w := r.Warpers.Warpers[i]
		r.warpersByNPC[w.NPCID] = &w
	}

	r.multipliersByJob1 = make(map[int]ClassMultipliers, 4)
	for k, mult := range r.Combat.DerivedStatFormulas.PerJob1Multipliers {
		switch k {
		case "1":
			r.multipliersByJob1[1] = mult
		case "2":
			r.multipliersByJob1[2] = mult
		case "3":
			r.multipliersByJob1[3] = mult
		case "4":
			r.multipliersByJob1[4] = mult
		}
	}

	r.job1ByID = make(map[int]*Job1Node, len(r.Combat.JobTreeClassic.Classes))
	r.job2ByID = make(map[int]*Job2Node, 8)
	r.job2ParentJob1 = make(map[int]int, 8)
	for i := range r.Combat.JobTreeClassic.Classes {
		j1 := &r.Combat.JobTreeClassic.Classes[i]
		r.job1ByID[j1.JobID] = j1
		for j := range j1.AdvancesToJob2 {
			j2 := &j1.AdvancesToJob2[j]
			r.job2ByID[j2.JobID] = j2
			r.job2ParentJob1[j2.JobID] = j1.JobID
		}
	}

	r.guildRanksByID = make(map[int]*GuildRankRule, len(r.SocialInfra.Guild.Ranks))
	for i := range r.SocialInfra.Guild.Ranks {
		rk := &r.SocialInfra.Guild.Ranks[i]
		r.guildRanksByID[rk.Rank] = rk
	}

	r.memoryStoneWhitelist = make(map[int]struct{}, len(r.SocialInfra.MemoryStone.MapWhitelistPolicy.WhitelistedMapIDs))
	for _, mid := range r.SocialInfra.MemoryStone.MapWhitelistPolicy.WhitelistedMapIDs {
		r.memoryStoneWhitelist[mid] = struct{}{}
	}

	r.petEggToPetID = make(map[int]int, len(r.SocialInfra.Pets.PetEggBindings))
	for _, b := range r.SocialInfra.Pets.PetEggBindings {
		petID := b.ItemsJSONPetID
		if petID <= 0 {
			petID = b.Byte860PetIDUS10
		}
		if b.ItemID > 0 && petID > 0 {
			r.petEggToPetID[b.ItemID] = petID
		}
	}

	r.petEvolutionNext = make(map[int]int)
	for _, chain := range r.SocialInfra.Pets.EvolutionChains {
		for i := 0; i+1 < len(chain.Stages); i++ {
			r.petEvolutionNext[chain.Stages[i].PetID] = chain.Stages[i+1].PetID
		}
	}

	r.enrichWave3Defaults()
}

// defaultWave1Rules constructs a complete built-in fallback rule set matching the
// canonical Wave 1 JSON tables so isolated test TempDirs without shared/data still run safely.
func defaultWave1Rules() *CanonicalRules {
	expCopy := append([]int64(nil), canonicalExpTable[:]...)
	levels := make([]ExpLevelEntry, len(expCopy))
	for i := range expCopy {
		lvl := i + 1
		entry := ExpLevelEntry{
			Level:           lvl,
			CumulativeStart: expCopy[i],
			IsMaxLevel:      lvl == MaxLevel,
		}
		if i+1 < len(expCopy) {
			end := expCopy[i+1]
			next := end - expCopy[i]
			entry.CumulativeEnd = &end
			entry.ExpToNext = &next
		}
		levels[i] = entry
	}

	r := &CanonicalRules{
		Combat: CombatRules{
			Meta: CombatMeta{SchemaVersion: "1.0.0-fallback"},
			InitialStatsByJob1: []Job1InitialStats{
				{Job1ID: 1, ClassName: "Swordsman", PlayerCS: Job1StatBlock{Str: 13, Dex: 9, Int: 3, Luk: 5, Vit: 17, Wis: 5}, BaseSpeedDat: 2.8, BaseJumpDat: 14.5},
				{Job1ID: 2, ClassName: "Mage", PlayerCS: Job1StatBlock{Str: 6, Dex: 6, Int: 14, Luk: 3, Vit: 15, Wis: 11}, BaseSpeedDat: 2.8, BaseJumpDat: 14.5},
				{Job1ID: 3, ClassName: "Thief", PlayerCS: Job1StatBlock{Str: 7, Dex: 11, Int: 5, Luk: 9, Vit: 15, Wis: 6}, BaseSpeedDat: 2.9, BaseJumpDat: 14.5},
				{Job1ID: 4, ClassName: "Scout", PlayerCS: Job1StatBlock{Str: 6, Dex: 13, Int: 8, Luk: 6, Vit: 15, Wis: 7}, BaseSpeedDat: 2.8, BaseJumpDat: 14.5},
			},
			StatAllocation: StatAllocationRules{
				BonusStatsPerLevel:       5,
				SkillPointsPerLevel:      2,
				FullHPMPRestoreOnLevelUp: true,
				StatIndexMap:             map[string]string{"0": "str", "1": "dex", "2": "int", "3": "vit", "4": "luk", "5": "wis"},
			},
			DerivedStatFormulas: DerivedStatFormulasRules{
				PerJob1Multipliers: map[string]ClassMultipliers{
					"1": canonicalClassMultipliers[1],
					"2": canonicalClassMultipliers[2],
					"3": canonicalClassMultipliers[3],
					"4": canonicalClassMultipliers[4],
				},
				CommonConstants: DerivedCommonConstants{
					BaseSpeed:       DefaultBaseSpeed,
					BaseJump:        DefaultBaseJump,
					ThiefSpeedInDat: ThiefBaseSpeed,
				},
			},
			ExpTable: ExpTableRules{
				MaxLevel:        MaxLevel,
				EntryCount:      len(expCopy),
				LevelCount:      len(expCopy),
				TransitionCount: len(expCopy) - 1,
				Cumulative:      expCopy,
				Levels:          levels,
			},
			ExpLevelDeltaCurve: ExpDeltaCurveRules{
				RateMultiplier:    1.0,
				WK3RRejectedRate:  4.0,
				MinExpIfMobExpGt0: 1,
				PartyRulesCanonical: PartyExpRules{
					SameMapOnly:              true,
					UseIndividualMemberDelta: true,
					KillerBonusMultiplier:    0.2,
				},
			},
			HPMpRegen: RegenRules{
				Standing: StandingRegenRule{HPIntervalSec: 25, MPIntervalSec: 30},
				Resting:  RestingRegenRule{BuffSkillID: RestBuffSkillID, BuffSkillName: "Rest", SkillType: 25, HPIntervalSec: 5, MPIntervalSec: 8},
			},
			JobTreeClassic: defaultClassicJobTree(),
			MissionMaps: MissionMapsRules{
				ExactMissionMapCount: 15,
				MissionMaps: []MissionMapDef{
					{MapID: 10, Name: "[Mapa de Missão]"}, {MapID: 11, Name: "[Mapa de Missão]"},
					{MapID: 16, Name: "[Mapa de Missão]"}, {MapID: 17, Name: "[Mapa de Missão]"},
					{MapID: 27, Name: "[Mapa de Missão]"}, {MapID: 41, Name: "[Mapa de Missão]"},
					{MapID: 45, Name: "[Mapa de Missão]"}, {MapID: 46, Name: "[Mapa de Missão]"},
					{MapID: 47, Name: "[Mapa de Missão]"}, {MapID: 141, Name: "[Mapa de Missão]"},
					{MapID: 148, Name: "[Mapa de Missão]"}, {MapID: 149, Name: "[Mapa de Missão]"},
					{MapID: 181, Name: "[Mapa de Missão]"}, {MapID: 182, Name: "[Mapa de Missão]"},
					{MapID: 183, Name: "[Mapa de Missão]"},
				},
				AdditionalMissionNamedMaps: []MissionMapDef{
					{MapID: 180, Name: "[Mission]"},
				},
			},
		},
		Economy: EconomyRules{
			Meta: EconomyMeta{SchemaVersion: "1.0.0-fallback"},
			Enchant: EnchantRules{
				MaxLevel: EnchantMaxLevel,
				ValidStones: EnchantValidStones{
					WeaponStonesType50: []int{1284, 1285, 1286},
					ArmorStonesType51:  []int{1287, 1288, 1289},
				},
			},
			CommerceAndMail: CommerceAndMailRules{
				AuctionHouse: AuctionCommerceRules{
					SalesTaxRate:           0.07,
					ListingFeeZed:          0,
					AuctionStorageMaxItems: 10,
					CanonicalExpirationHrs: 72,
					CanonicalMaxPageSize:   50,
				},
				PlayerStore: PlayerStoreRules{
					AllowedMapID:       994,
					AllowedMapName:     "Open Market",
					SalesTaxRate:       0.0,
					ClassicStallItemID: 1458,
					MaxSlotsDefault:    15,
				},
				CraftingAndCooking: CraftingAndCookingRules{
					CraftFeeZed:             10000,
					CookFeeZed:              0,
					CraftSuccessRate:        1.0,
					CookSuccessRate:         1.0,
					CraftAppliesRarityEquip: true,
				},
			},
		},
		AntiP2W: AntiP2WExclusions{
			Meta: AntiP2WMeta{SchemaVersion: "1.0.0-fallback"},
			ExcludedMaps: []ExcludedMapDef{
				{MapID: 999, Name: "Item Mall", Reason: "Cash Shop map (anti-P2W)."},
			},
			VetoedOpcodesClassic: VetoedClassicOpcodesSection{
				TotalEntries:           28,
				FullVetoCount:          25,
				PartialOrReplacedCount: 3,
				Opcodes:                defaultClassicVetoedOpcodes(),
			},
			ItemsClassification: ItemsClassificationSection{
				ExcludedItemIDs: append([]int(nil), canonicalExcludedItemIDs...),
				ItemBoxSanitization: ItemBoxSanitizationSection{
					ExcludedTaintedEventBoxes: []ExcludedTaintedEventBox{
						{BoxItemID: 842, BoxName: "Lotto", Action: "exclude_box", TaintedItemIDs: []int{4360, 4763, 4764}},
						{BoxItemID: 5141, BoxName: "2nd Anniv. Gift Box Lv.1", Action: "exclude_box"},
						{BoxItemID: 5142, BoxName: "2nd Anniv. Gift Box Lv.2", Action: "exclude_box"},
						{BoxItemID: 5143, BoxName: "2nd Anniv. Gift Box Lv.3", Action: "exclude_box"},
						{BoxItemID: 5768, BoxName: "KR Pepero Box", Action: "exclude_box"},
					},
					SanitizedEventBoxes: []SanitizedEventBox{
						{
							BoxItemID:   5026,
							BoxName:     "Gift Box",
							BoxTypeName: "Event_Gift",
							SanitizedContainsNormalized: []SanitizedBoxDropEntry{
								{ItemID: 452, ItemName: "Strawberry", OriginalChance: 30, RenormalizedChancePct: 33.3333},
								{ItemID: 388, ItemName: "Grape", OriginalChance: 30, RenormalizedChancePct: 33.3333},
								{ItemID: 387, ItemName: "Apple", OriginalChance: 30, RenormalizedChancePct: 33.3333},
							},
						},
						{
							BoxItemID:   5027,
							BoxName:     "Gift Box [Pre]",
							BoxTypeName: "Event_Gift",
							SanitizedContainsNormalized: []SanitizedBoxDropEntry{
								{ItemID: 4497, ItemName: "Strawberry Cake", OriginalChance: 30, RenormalizedChancePct: 31.5789},
								{ItemID: 4496, ItemName: "Raisin Scone", OriginalChance: 30, RenormalizedChancePct: 31.5789},
								{ItemID: 560, ItemName: "Apple Pie", OriginalChance: 30, RenormalizedChancePct: 31.5789},
								{ItemID: 4125, ItemName: "Teleport Stone [M]", OriginalChance: 5, RenormalizedChancePct: 5.2632},
							},
						},
						{
							BoxItemID:   5028,
							BoxName:     "Shining Gift Box",
							BoxTypeName: "Event_Gift",
							SanitizedContainsNormalized: []SanitizedBoxDropEntry{
								{ItemID: 4125, ItemName: "Teleport Stone [M]", OriginalChance: 30, RenormalizedChancePct: 49.1803},
								{ItemID: 3934, ItemName: "Pet Food", OriginalChance: 30, RenormalizedChancePct: 49.1803},
								{ItemID: 4424, ItemName: "Old Box", OriginalChance: 1, RenormalizedChancePct: 1.6393},
							},
						},
					},
				},
			},
		},
		Warpers:     defaultWarperRoutes(),
		SocialInfra: defaultSocialInfraRules(),
	}

	r.buildIndexes()
	return r
}

func defaultClassicVetoedOpcodes() []VetoedClassicOpcode {
	return []VetoedClassicOpcode{
		{Opcode: 249, Name: "Attendance", VetoMode: "full"},
		{Opcode: 255, Name: "Cash_BuyItem", VetoMode: "full"},
		{Opcode: 256, Name: "Cash_GiftItem", VetoMode: "full"},
		{Opcode: 261, Name: "Cash_Equip", VetoMode: "replace_with_cosmetic_wardrobe"},
		{Opcode: 262, Name: "Cash_UnEquip", VetoMode: "replace_with_cosmetic_wardrobe"},
		{Opcode: 263, Name: "Cash_Inventory", VetoMode: "full"},
		{Opcode: 264, Name: "Cash_Open_Package", VetoMode: "full"},
		{Opcode: 266, Name: "Cash_ItemExpiration1", VetoMode: "full"},
		{Opcode: 267, Name: "Cash_ItemExpiration2", VetoMode: "full"},
		{Opcode: 268, Name: "Cash_ItemUse", VetoMode: "full"},
		{Opcode: 270, Name: "Server_Microphone_Message", VetoMode: "full"},
		{Opcode: 273, Name: "Cash_Move", VetoMode: "full"},
		{Opcode: 274, Name: "Cashshop_Enter", VetoMode: "full"},
		{Opcode: 276, Name: "Cashshop_Check_Gift_Recipient_Exists", VetoMode: "full"},
		{Opcode: 277, Name: "CashItemExpirationNotice", VetoMode: "full"},
		{Opcode: 279, Name: "DisplayPCSignOnTopOfHead", VetoMode: "full"},
		{Opcode: 314, Name: "CashShop_Use_Coupon", VetoMode: "full"},
		{Opcode: 315, Name: "CashShop_Info", VetoMode: "full"},
		{Opcode: 318, Name: "Attraction", VetoMode: "full"},
		{Opcode: 320, Name: "Give_Fame", VetoMode: "full"},
		{Opcode: 321, Name: "Update_Fame", VetoMode: "full"},
		{Opcode: 322, Name: "ReceiveFame", VetoMode: "full"},
		{Opcode: 346, Name: "Raffle_Appear", VetoMode: "full"},
		{Opcode: 347, Name: "SpinRaffle", VetoMode: "full"},
		{Opcode: 353, Name: "Wonderstone_Use", VetoMode: "full"},
		{Opcode: 396, Name: "Raffle_Or_Event_Item_Exchange", VetoMode: "full"},
		{Opcode: 424, Name: "Bozer_Item_Exchange", VetoMode: "full"},
		{Opcode: 143, Name: "Job_Change_ID", VetoMode: "partial_tier3_vetoed"},
	}
}

func defaultWarperRoutes() WarperRoutesFile {
	return WarperRoutesFile{
		Summary: WarperSummary{WarperNPCCount: 8, TotalDirectedRoutes: 27},
		Warpers: []WarperNPC{
			{NPCID: 442, NPCName: "Wapi", OriginMapID: 303, OriginMapName: "Vila de Elgale", RouteCount: 3, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 316, DestMapName: "Ponte Dioraf", CostZed: 500, MinLevel: 5},
				{RouteIndex: 1, DestMapID: 323, DestMapName: "Circo Paviola", CostZed: 560, MinLevel: 8},
				{RouteIndex: 2, DestMapID: 37, DestMapName: "Docas de Francis I", CostZed: 2000, MinLevel: 15},
			}},
			{NPCID: 443, NPCName: "Wapi", OriginMapID: 39, OriginMapName: "Francis Town", RouteCount: 4, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 37, DestMapName: "Docas de Francis I", CostZed: 3000},
				{RouteIndex: 1, DestMapID: 385, DestMapName: "WonderPlus", CostZed: 7000},
				{RouteIndex: 2, DestMapID: 99, DestMapName: "Abeldras Temple", CostZed: 5000},
				{RouteIndex: 3, DestMapID: 57, DestMapName: "Hellen Town", CostZed: 10000},
			}},
			{NPCID: 444, NPCName: "Wapi", OriginMapID: 57, OriginMapName: "Hellen Town", RouteCount: 5, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 39, DestMapName: "Francis Town", CostZed: 10000},
				{RouteIndex: 1, DestMapID: 385, DestMapName: "WonderPlus", CostZed: 10000},
				{RouteIndex: 2, DestMapID: 197, DestMapName: "Nagpha Swamp", CostZed: 16200},
				{RouteIndex: 3, DestMapID: 222, DestMapName: "Yafkun Campsite", CostZed: 18000},
				{RouteIndex: 4, DestMapID: 179, DestMapName: "Entrance To Moles Mine", CostZed: 21000},
			}},
			{NPCID: 449, NPCName: "Wapi", OriginMapID: 222, OriginMapName: "Yafkun Campsite", RouteCount: 1, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 57, DestMapName: "Hellen Town", CostZed: 20000},
			}},
			{NPCID: 546, NPCName: "Wapi", OriginMapID: 323, OriginMapName: "Circo Paviola", RouteCount: 5, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 303, DestMapName: "Vila de Elgale", CostZed: 800},
				{RouteIndex: 1, DestMapID: 316, DestMapName: "Ponte Dioraf", CostZed: 500, MinLevel: 5},
				{RouteIndex: 2, DestMapID: 350, DestMapName: "Beehive Entrance", CostZed: 1000},
				{RouteIndex: 3, DestMapID: 332, DestMapName: "Wind Altar", CostZed: 1500},
				{RouteIndex: 4, DestMapID: 335, DestMapName: "Elgaill Dock", CostZed: 2000},
			}},
			{NPCID: 553, NPCName: "Wapi", OriginMapID: 316, OriginMapName: "Ponte Dioraf", RouteCount: 2, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 323, DestMapName: "Circo Paviola", CostZed: 800, MinLevel: 8},
				{RouteIndex: 1, DestMapID: 303, DestMapName: "Vila de Elgale", CostZed: 500},
			}},
			{NPCID: 617, NPCName: "Wapi", OriginMapID: 37, OriginMapName: "Docas de Francis I", RouteCount: 3, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 39, DestMapName: "Francis Town", CostZed: 3000},
				{RouteIndex: 1, DestMapID: 385, DestMapName: "WonderPlus", CostZed: 3000},
				{RouteIndex: 2, DestMapID: 303, DestMapName: "Vila de Elgale", CostZed: 2000},
			}},
			{NPCID: 645, NPCName: "Wapi", OriginMapID: 385, OriginMapName: "WonderPlus", RouteCount: 4, Routes: []WarperRoute{
				{RouteIndex: 0, DestMapID: 37, DestMapName: "Docas de Francis I", CostZed: 3000},
				{RouteIndex: 1, DestMapID: 117, DestMapName: "Entrance To North Lab", CostZed: 5000},
				{RouteIndex: 2, DestMapID: 39, DestMapName: "Francis Town", CostZed: 7000},
				{RouteIndex: 3, DestMapID: 57, DestMapName: "Hellen Town", CostZed: 10000},
			}},
		},
	}
}

// canonicalExcludedItemIDs mirrors shared/data/anti_p2w_exclusions.json (149 IDs) for fallback safety.
var canonicalExcludedItemIDs = []int{
	842, 1508, 1652, 1660, 3612, 3701, 3702, 3703, 3704, 3708, 3709, 3781,
	4004, 4005, 4006, 4010, 4011, 4016, 4024, 4030, 4037, 4044, 4049, 4055,
	4060, 4061, 4062, 4063, 4064, 4065, 4066, 4067, 4068, 4069, 4070, 4071,
	4072, 4073, 4074, 4082, 4083, 4084, 4085, 4086, 4091, 4124, 4150, 4151,
	4152, 4153, 4154, 4155, 4156, 4216, 4218, 4256, 4285, 4286, 4297, 4329,
	4330, 4348, 4349, 4351, 4352, 4356, 4357, 4360, 4361, 4362, 4363, 4364,
	4439, 4475, 4478, 4479, 4524, 4705, 4706, 4712, 4720, 4721, 4730, 4731,
	4740, 4763, 4764, 4768, 4769, 4770, 4771, 4772, 4773, 4774, 4775, 4776,
	4777, 4778, 4779, 4784, 4786, 4788, 4790, 4909, 4914, 4919, 4977, 5011,
	5033, 5038, 5043, 5083, 5084, 5085, 5086, 5098, 5099, 5100, 5104, 5105,
	5106, 5107, 5108, 5109, 5110, 5111, 5112, 5113, 5114, 5131, 5132, 5133,
	5137, 5141, 5142, 5143, 5160, 5210, 5211, 5212, 5213, 5214, 5314, 5381,
	5457, 5565, 5768, 5773, 5802,
}

// --- Safe helper methods on GameData ---

// RulesLoaded reports whether canonical rule JSONs were loaded from disk
// (false when GameData fell back to built-in Wave 1 tables).
func (gd *GameData) RulesLoaded() bool {
	return gd != nil && gd.rulesLoaded
}

// IsExcludedItem reports whether itemID is forbidden by anti-P2W exclusions.
func (gd *GameData) IsExcludedItem(itemID int) bool {
	if gd == nil || gd.Rules == nil {
		return false
	}
	_, excluded := gd.Rules.excludedItemSet[itemID]
	return excluded
}

// IsExcludedOpcode reports whether a legacy opcode is completely vetoed by anti-P2W policy
// (all 25 full-veto classic opcodes <= 432 and all KR WK3 opcodes > 432).
func (gd *GameData) IsExcludedOpcode(opcode int) bool {
	if opcode > MaxClassicOpcode {
		return true
	}
	if gd == nil || gd.Rules == nil {
		return false
	}
	_, excluded := gd.Rules.excludedOpcodeSet[opcode]
	return excluded
}

// OpcodeVetoMode returns the veto policy string for an opcode ("full",
// "replace_with_cosmetic_wardrobe", "partial_tier3_vetoed", or "" if allowed).
func (gd *GameData) OpcodeVetoMode(opcode int) string {
	if opcode > MaxClassicOpcode {
		return "full"
	}
	if gd == nil || gd.Rules == nil {
		return ""
	}
	return gd.Rules.opcodeVetoModes[opcode]
}

// IsExcludedMap reports whether mapID is banned (e.g. 999 Item Mall).
func (gd *GameData) IsExcludedMap(mapID int) bool {
	if gd == nil || gd.Rules == nil {
		return mapID == 999
	}
	_, excluded := gd.Rules.excludedMapSet[mapID]
	return excluded
}

// IsExcludedJob reports whether jobID is banned (Job4 / fourthjob IDs 21..28 or out of classic 1..20 range).
func (gd *GameData) IsExcludedJob(jobID int) bool {
	if jobID <= 0 || jobID >= 21 {
		return true
	}
	if gd == nil || gd.Rules == nil {
		return false
	}
	_, excluded := gd.Rules.excludedJobSet[jobID]
	return excluded
}

// IsMissionMap reports whether mapID is one of the 15 "[Mission Map]" (or 180 "[Mission]") instances.
func (gd *GameData) IsMissionMap(mapID int) bool {
	if gd == nil || gd.Rules == nil {
		return false
	}
	_, ok := gd.Rules.missionMapSet[mapID]
	return ok
}

// GetMissionPortalsFromMap returns all canonical is_mission_map portals departing from sourceMapID.
func (gd *GameData) GetMissionPortalsFromMap(sourceMapID int) []MissionMapPortal {
	if gd == nil || gd.Rules == nil {
		return nil
	}
	return gd.Rules.missionPortalsBySource[sourceMapID]
}

// GetWarper returns the canonical Wapi warper definition for npcID.
func (gd *GameData) GetWarper(npcID int) (*WarperNPC, bool) {
	if gd == nil || gd.Rules == nil {
		return nil, false
	}
	w, ok := gd.Rules.warpersByNPC[npcID]
	return w, ok
}

// GetSanitizedEventBox returns the sanitized contains table for an audited Event_Gift box (5026..5028).
func (gd *GameData) GetSanitizedEventBox(boxItemID int) (*SanitizedEventBox, bool) {
	if gd == nil || gd.Rules == nil {
		return nil, false
	}
	b, ok := gd.Rules.sanitizedBoxes[boxItemID]
	return b, ok
}
