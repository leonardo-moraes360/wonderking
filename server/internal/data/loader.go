package data

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	"wonder-world/server/internal/protocol"
)

type walkableFoothold struct {
	minX float64
	maxX float64
	x1   float64
	y1   float64
	invDX float64
	dy   float64
	midY float64
}

// MapData represents a canonical exported map JSON (map_300.json, map_301.json).
type MapData struct {
	MapID        int         `json:"map_id"`
	Name         string      `json:"name"`
	NameEN       string      `json:"name_en"`
	Width        int         `json:"width"`
	Height       int         `json:"height"`
	RespawnMapID int         `json:"respawn_map_id"`
	DefaultSpawn SpawnPoint  `json:"default_spawn"`
	Footholds    []Foothold  `json:"footholds"`
	Portals      []Portal    `json:"portals"`
	Spawns       []MobSpawn  `json:"spawns"`

	walkable []walkableFoothold
}

func (m *MapData) indexFootholds() {
	if m == nil || len(m.Footholds) == 0 {
		return
	}
	w := make([]walkableFoothold, 0, len(m.Footholds))
	for _, fh := range m.Footholds {
		if fh.Kind == "wall" {
			continue
		}
		minX, maxX := fh.X1, fh.X2
		if minX > maxX {
			minX, maxX = maxX, minX
		}
		if maxX <= minX {
			continue
		}
		w = append(w, walkableFoothold{
			minX:  minX,
			maxX:  maxX,
			x1:    fh.X1,
			y1:    fh.Y1,
			invDX: 1.0 / (fh.X2 - fh.X1),
			dy:    fh.Y2 - fh.Y1,
			midY:  (fh.Y1 + fh.Y2) * 0.5,
		})
	}
	m.walkable = w
}

type SpawnPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Foothold struct {
	OriginX      float64 `json:"origin_x"`
	OriginY      float64 `json:"origin_y"`
	IncX         float64 `json:"inc_x"`
	IncY         float64 `json:"inc_y"`
	Direction    string  `json:"direction"`
	DirectionRaw int     `json:"direction_raw"`
	Kind         string  `json:"kind"`
	X1           float64 `json:"x1"`
	Y1           float64 `json:"y1"`
	X2           float64 `json:"x2"`
	Y2           float64 `json:"y2"`
	IsOneWay     bool    `json:"is_one_way"`
}

type Portal struct {
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	W            float64 `json:"w"`
	H            float64 `json:"h"`
	EndID        int     `json:"end_id"`
	QuestCond    int     `json:"quest_cond"`
	Flag         int     `json:"flag"`
	IsMissionMap bool    `json:"is_mission_map"`
	TargetName   string  `json:"target_name"`
}

type MobSpawn struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	W         float64 `json:"w"`
	H         float64 `json:"h"`
	Unk       int     `json:"unk"`
	IsHostile bool    `json:"is_hostile"`
	FootholdY float64 `json:"foothold_y"`
}

// NPCs & Quests from npcs_tutorial.json.
type NPCsTutorialFile struct {
	NPCs   []NPCDef   `json:"npcs"`
	Quests []QuestDef `json:"quests"`
}

type NPCDef struct {
	ID             int      `json:"id"`
	NameEN         string   `json:"name_en"`
	NamePTBR       string   `json:"name_ptbr"`
	Role           string   `json:"role"`
	MapID          int      `json:"map_id"`
	Level          int      `json:"level"`
	HP             int      `json:"hp"`
	MP             int      `json:"mp"`
	Exp            int      `json:"exp"`
	Speed          float64  `json:"speed"`
	GreetingPTBR   string   `json:"greeting_ptbr"`
	DialoguesPTBR  []string `json:"dialogues_ptbr"`
	QuestIDs       []int    `json:"quest_ids"`
	RespawnSeconds int      `json:"respawn_seconds"`
	Sprite         string   `json:"sprite"`
	SpriteIdle     string   `json:"sprite_idle"`
	Portrait       string   `json:"portrait"`
}

type QuestDef struct {
	QuestID            int            `json:"quest_id"`
	NameEN             string         `json:"name_en"`
	NamePTBR           string         `json:"name_ptbr"`
	MapID              int            `json:"map_id"`
	GiverNpcID         int            `json:"giver_npc_id"`
	TurninNpcID        int            `json:"turnin_npc_id"`
	SummaryPTBR        string         `json:"summary_ptbr"`
	DialogOfferPTBR    []string       `json:"dialog_offer_ptbr"`
	DialogProgressPTBR []string       `json:"dialog_progress_ptbr"`
	DialogCompletePTBR []string       `json:"dialog_complete_ptbr"`
	Objective          QuestObjective `json:"objective"`
	Rewards            QuestRewards   `json:"rewards"`
}

type QuestObjective struct {
	Type           string `json:"type"`
	NpcID          int    `json:"npc_id"`
	MobID          int    `json:"mob_id"`
	ItemID         int    `json:"item_id"`
	TargetNamePTBR string `json:"target_name_ptbr,omitempty"`
	RequiredCount  int    `json:"required_count"`
}

type QuestRewards struct {
	Zed   int                  `json:"zed"`
	Exp   int                  `json:"exp"`
	Items []QuestRewardItemDef `json:"items"`
}

type QuestRewardItemDef struct {
	ItemID   int    `json:"item_id"`
	Amount   int    `json:"amount"`
	NamePTBR string `json:"name_ptbr"`
}

// Starter items & classes from starter_items.json.
type StarterItemsFile struct {
	Classes          []ClassDef                  `json:"classes"`
	ClothingByGender map[string]GenderClothing   `json:"clothing_by_gender"`
	GMKitItemIDs     []int                       `json:"gm_kit_item_ids"`
}

type ClassDef struct {
	ID              int                  `json:"id"`
	Key             string               `json:"key"`
	NameEN          string               `json:"name_en"`
	NamePTBR        string               `json:"name_ptbr"`
	BaseStats       protocol.Stats       `json:"base_stats"`
	BaseHP          int                  `json:"base_hp"`
	BaseMP          int                  `json:"base_mp"`
	StarterWeaponID int                  `json:"starter_weapon_id"`
	StarterExtras   []protocol.ItemStack `json:"starter_extras"`
	HairIDs         map[string][]int     `json:"hair_ids"`
	FaceIDs         map[string][]int     `json:"face_ids"`
}

type GenderClothing struct {
	GenderID  int   `json:"gender_id"`
	ShirtIDs  []int `json:"shirt_ids"`
	BottomIDs []int `json:"bottom_ids"`
	ShoeIDs   []int `json:"shoe_ids"`
}

// Tutorial steps from tutorial_steps.json.
type TutorialStepsFile struct {
	TotalSteps int            `json:"total_steps"`
	Steps      []TutorialStep `json:"steps"`
}

type TutorialStep struct {
	Step        int    `json:"step"`
	MapID       int    `json:"map_id"`
	TriggerType string `json:"trigger_type"`
	TextEN      string `json:"text_en"`
	TextPTBR    string `json:"text_ptbr"`
}

// DropTablesFile represents shared/data/drop_tables.json (canonical Elgale + field mob drops).
type DropTablesFile struct {
	Mobs []MobDropTableDef `json:"mobs"`
}

type MobDropTableDef struct {
	MobID               int                 `json:"mob_id"`
	NameEN              string              `json:"name_en"`
	NamePTBR            string              `json:"name_ptbr"`
	TutorialDummyNoDrop bool                `json:"tutorial_dummy_no_drop"`
	Zed                 DropTableZedDef     `json:"zed"`
	Drops               []DropTableEntryDef `json:"drops"`
}

type DropTableZedDef struct {
	ItemID    int `json:"item_id"`
	Min       int `json:"min"`
	Max       int `json:"max"`
	ChancePct int `json:"chance_pct"`
}

type DropTableEntryDef struct {
	ItemID    int    `json:"item_id"`
	NamePTBR  string `json:"name_ptbr"`
	Category  string `json:"category"`
	ChancePct int    `json:"chance_pct"`
	MinQty    int    `json:"min_qty"`
	MaxQty    int    `json:"max_qty"`
}

// GameData holds all loaded canonical game data shared with Godot.
type GameData struct {
	Maps          map[int]*MapData
	NPCs          map[int]*NPCDef
	Quests        map[int]*QuestDef
	Classes       map[int]*ClassDef
	Clothing      map[int]GenderClothing
	GMKitItemIDs  []int
	TutorialSteps map[int]*TutorialStep
	TotalSteps    int
	DropTables    map[int]*MobDropTableDef

	// Wave 1+2 canonical rules and catalogs loaded from shared/data/ (or safe built-in fallbacks).
	Rules          *CanonicalRules
	RulesDir       string
	dataDir        string
	rulesLoaded    bool
	catalogsLoaded bool

	// Wave 3 lazy canonical map cache (protected by lazyMapsMu, immutable once cached).
	lazyMapsMu       sync.RWMutex
	lazyMaps         map[int]*MapData
	monsterBookIndex map[int]*MonsterBookMobInfo

	Items           map[int]*ItemDef
	Shops           map[int]*ShopDef
	Skills          map[int]*SkillDef
	CanonicalNPCs   map[int]*CanonicalNPCDef
	CanonicalQuests map[int]*CanonicalQuestDef
	MissionGifts    map[int]*MissionGiftDef
	PTMissions      map[int]*PTMissionDef
	Pets            map[int]*PetDef
	MapsIndex       map[int]*MapMeta
	PetByEggItem    map[int]int
}

type baseDataBundle struct {
	maps          map[int]*MapData
	npcs          map[int]*NPCDef
	quests        map[int]*QuestDef
	classes       map[int]*ClassDef
	clothing      map[int]GenderClothing
	gmKitItemIDs  []int
	tutorialSteps map[int]*TutorialStep
	totalSteps    int
	dropTables    map[int]*MobDropTableDef
}

var (
	baseDataCacheMu sync.RWMutex
	baseDataCache   = make(map[string]*baseDataBundle)
)

func computeBaseDataCacheKey(absDir string, mapFiles []string) string {
	fixedFiles := [5]string{"npcs_tutorial.json", "npcs_elgale.json", "drop_tables.json", "starter_items.json", "tutorial_steps.json"}
	buf := make([]byte, 0, len(absDir)+(len(mapFiles)+5)*48)
	buf = append(buf, absDir...)
	appendStat := func(path, label string) {
		buf = append(buf, '|')
		buf = append(buf, label...)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			buf = append(buf, ":missing"...)
			return
		}
		buf = append(buf, ':')
		buf = strconv.AppendInt(buf, info.Size(), 10)
		buf = append(buf, ':')
		buf = strconv.AppendInt(buf, info.ModTime().UnixNano(), 10)
	}
	for _, mf := range mapFiles {
		appendStat(mf, filepath.Base(mf))
	}
	for _, fn := range fixedFiles {
		appendStat(filepath.Join(absDir, fn), fn)
	}
	return string(buf)
}

func loadBaseDataBundle(dataDir string) (*baseDataBundle, error) {
	absDir, err := filepath.Abs(dataDir)
	if err != nil {
		absDir = filepath.Clean(dataDir)
	}

	// Load all map_*.json files.
	mapFiles, err := filepath.Glob(filepath.Join(absDir, "map_*.json"))
	if err != nil {
		return nil, fmt.Errorf("glob map files: %w", err)
	}
	if len(mapFiles) == 0 {
		return nil, fmt.Errorf("no map_*.json files found in %s", dataDir)
	}
	sort.Strings(mapFiles)

	cacheKey := computeBaseDataCacheKey(absDir, mapFiles)
	baseDataCacheMu.RLock()
	cached, ok := baseDataCache[cacheKey]
	baseDataCacheMu.RUnlock()
	if ok {
		return cached, nil
	}

	bb := &baseDataBundle{
		maps:          make(map[int]*MapData, len(mapFiles)),
		npcs:          make(map[int]*NPCDef),
		quests:        make(map[int]*QuestDef),
		classes:       make(map[int]*ClassDef),
		clothing:      make(map[int]GenderClothing),
		tutorialSteps: make(map[int]*TutorialStep),
		dropTables:    make(map[int]*MobDropTableDef),
	}

	for _, mf := range mapFiles {
		var m MapData
		if err := readJSON(mf, &m); err != nil {
			return nil, fmt.Errorf("load %s: %w", mf, err)
		}
		mc := m
		mc.indexFootholds()
		bb.maps[mc.MapID] = &mc
	}

	// Load npcs_tutorial.json.
	var npcsFile NPCsTutorialFile
	if err := readJSON(filepath.Join(absDir, "npcs_tutorial.json"), &npcsFile); err != nil {
		return nil, fmt.Errorf("load npcs_tutorial.json: %w", err)
	}
	for i := range npcsFile.NPCs {
		n := npcsFile.NPCs[i]
		bb.npcs[n.ID] = &n
	}
	for i := range npcsFile.Quests {
		q := npcsFile.Quests[i]
		bb.quests[q.QuestID] = &q
	}

	// Load optional npcs_elgale.json (non-destructive merge preserving tutorial NPCs/quests).
	var elgaleFile NPCsTutorialFile
	if err := readJSON(filepath.Join(absDir, "npcs_elgale.json"), &elgaleFile); err == nil {
		for i := range elgaleFile.NPCs {
			n := elgaleFile.NPCs[i]
			if _, exists := bb.npcs[n.ID]; !exists {
				bb.npcs[n.ID] = &n
			}
		}
		for i := range elgaleFile.Quests {
			q := elgaleFile.Quests[i]
			if _, exists := bb.quests[q.QuestID]; !exists {
				bb.quests[q.QuestID] = &q
			}
		}
	}

	// Load optional drop_tables.json.
	var dropTablesFile DropTablesFile
	if err := readJSON(filepath.Join(absDir, "drop_tables.json"), &dropTablesFile); err == nil {
		for i := range dropTablesFile.Mobs {
			dt := dropTablesFile.Mobs[i]
			bb.dropTables[dt.MobID] = &dt
		}
	}

	// Load starter_items.json.
	var starterFile StarterItemsFile
	if err := readJSON(filepath.Join(absDir, "starter_items.json"), &starterFile); err != nil {
		return nil, fmt.Errorf("load starter_items.json: %w", err)
	}
	for i := range starterFile.Classes {
		c := starterFile.Classes[i]
		bb.classes[c.ID] = &c
	}
	for _, gc := range starterFile.ClothingByGender {
		bb.clothing[gc.GenderID] = gc
	}
	bb.gmKitItemIDs = append([]int(nil), starterFile.GMKitItemIDs...)

	// Load tutorial_steps.json.
	var tutFile TutorialStepsFile
	if err := readJSON(filepath.Join(absDir, "tutorial_steps.json"), &tutFile); err != nil {
		return nil, fmt.Errorf("load tutorial_steps.json: %w", err)
	}
	bb.totalSteps = tutFile.TotalSteps
	for i := range tutFile.Steps {
		s := tutFile.Steps[i]
		bb.tutorialSteps[s.Step] = &s
	}

	baseDataCacheMu.Lock()
	baseDataCache[cacheKey] = bb
	baseDataCacheMu.Unlock()

	return bb, nil
}

// Load reads all canonical JSON files from dataDir.
func Load(dataDir string) (*GameData, error) {
	bb, err := loadBaseDataBundle(dataDir)
	if err != nil {
		return nil, err
	}

	gd := &GameData{
		Maps:          bb.maps,
		NPCs:          bb.npcs,
		Quests:        bb.quests,
		Classes:       bb.classes,
		Clothing:      bb.clothing,
		GMKitItemIDs:  bb.gmKitItemIDs,
		TutorialSteps: bb.tutorialSteps,
		TotalSteps:    bb.totalSteps,
		DropTables:    bb.dropTables,
		dataDir:       dataDir,
		lazyMaps:      make(map[int]*MapData),
	}

	// Auto-locate and load canonical rules + catalogs (shared/data/server_rules_*.json,
	// anti_p2w_exclusions.json, warper_routes.json, items/shops/skills/npcs/quests/gifts/pt_missions/pets/maps_index).
	// Falls back safely to built-in Wave 1 tables when running against an isolated test directory.
	if rulesDir, ok := locateRulesDir(dataDir); ok {
		bundle, err := loadCanonicalBundle(rulesDir)
		if err != nil {
			return nil, fmt.Errorf("load canonical rules from %s: %w", rulesDir, err)
		}
		gd.Rules = bundle.rules
		gd.RulesDir = rulesDir
		gd.rulesLoaded = true
		gd.catalogsLoaded = bundle.catalogsLoaded
		gd.Items = bundle.items
		gd.Shops = bundle.shops
		gd.Skills = bundle.skills
		gd.CanonicalNPCs = bundle.npcs
		gd.CanonicalQuests = bundle.quests
		gd.MissionGifts = bundle.missionGifts
		gd.PTMissions = bundle.ptMissions
		gd.Pets = bundle.pets
		gd.MapsIndex = bundle.mapsIndex
		gd.PetByEggItem = bundle.petByEggItem
		gd.monsterBookIndex = bundle.monsterBookIndex
	} else {
		gd.Rules = defaultWave1Rules()
		gd.rulesLoaded = false
		gd.catalogsLoaded = false
		gd.Items = make(map[int]*ItemDef)
		gd.Shops = make(map[int]*ShopDef)
		gd.Skills = make(map[int]*SkillDef)
		gd.CanonicalNPCs = make(map[int]*CanonicalNPCDef)
		gd.CanonicalQuests = make(map[int]*CanonicalQuestDef)
		gd.MissionGifts = make(map[int]*MissionGiftDef)
		gd.PTMissions = make(map[int]*PTMissionDef)
		gd.Pets = make(map[int]*PetDef)
		gd.MapsIndex = make(map[int]*MapMeta)
		gd.PetByEggItem = make(map[int]int)
	}

	return gd, nil
}

func readJSON(path string, dst any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

// ResolveStarterKit validates class/gender/appearance indices and builds the canonical
// appearance, equipped item list, and starting inventory stacks.
func (gd *GameData) ResolveStarterKit(classID, gender, hairIdx, faceIdx, shirtIdx, bottomIdx int, isGM bool) (
	*ClassDef, protocol.Appearance, []int, []protocol.ItemStack, error,
) {
	cls, ok := gd.Classes[classID]
	if !ok {
		return nil, protocol.Appearance{}, nil, nil, fmt.Errorf("classe inválida: %d", classID)
	}
	genderKey := ""
	switch gender {
	case 1:
		genderKey = "male"
	case 2:
		genderKey = "female"
	default:
		return nil, protocol.Appearance{}, nil, nil, fmt.Errorf("gênero inválido: %d", gender)
	}

	hairList := cls.HairIDs[genderKey]
	faceList := cls.FaceIDs[genderKey]
	cloth, ok := gd.Clothing[gender]
	if !ok || len(hairList) == 0 || len(faceList) == 0 || len(cloth.ShirtIDs) == 0 || len(cloth.BottomIDs) == 0 {
		return nil, protocol.Appearance{}, nil, nil, fmt.Errorf("dados de aparência incompletos para classe %d gênero %d", classID, gender)
	}

	clamp := func(idx, n int) int {
		if idx < 0 {
			return 0
		}
		if idx >= n {
			return n - 1
		}
		return idx
	}

	hairID := hairList[clamp(hairIdx, len(hairList))]
	faceID := faceList[clamp(faceIdx, len(faceList))]
	shirtID := cloth.ShirtIDs[clamp(shirtIdx, len(cloth.ShirtIDs))]
	bottomID := cloth.BottomIDs[clamp(bottomIdx, len(cloth.BottomIDs))]

	app := protocol.Appearance{
		HairID:   hairID,
		FaceID:   faceID,
		ShirtID:  shirtID,
		BottomID: bottomID,
	}

	equipped := []int{shirtID, bottomID, cls.StarterWeaponID, hairID, faceID}
	if isGM {
		equipped = append(equipped, gd.GMKitItemIDs...)
	}

	inv := []protocol.ItemStack{
		{ItemID: shirtID, Amount: 1},
		{ItemID: bottomID, Amount: 1},
		{ItemID: cls.StarterWeaponID, Amount: 1},
	}
	for _, ex := range cls.StarterExtras {
		inv = append(inv, ex)
	}

	return cls, app, equipped, inv, nil
}

// SnapToFoothold finds the nearest walkable floor/slope foothold for (x, y) on map m.
// It NEVER collapses to (0, 0) (avoiding wk3r's GetNearestFootHold exact-Y bug, docs/21 §8.6).
func SnapToFoothold(m *MapData, x, y float64) (snappedY, left, right float64) {
	if m == nil || len(m.Footholds) == 0 {
		return y, math.Max(0, x-100), x + 100
	}

	if len(m.walkable) > 0 {
		bestDist := math.Inf(1)
		foundCovering := false
		for i := range m.walkable {
			fh := &m.walkable[i]
			if x >= fh.minX && x <= fh.maxX {
				t := (x - fh.x1) * fh.invDX
				fhY := fh.y1 + t*fh.dy
				dist := math.Abs(fhY - y)
				if !foundCovering || dist < bestDist {
					foundCovering = true
					bestDist = dist
					snappedY = fhY
					left = fh.minX
					right = fh.maxX
				}
			}
		}
		if foundCovering {
			return snappedY, left, right
		}
		bestScore := math.Inf(1)
		for i := range m.walkable {
			fh := &m.walkable[i]
			dx := 0.0
			if x < fh.minX {
				dx = fh.minX - x
			} else if x > fh.maxX {
				dx = x - fh.maxX
			}
			score := dx*2.0 + math.Abs(fh.midY-y)
			if score < bestScore {
				bestScore = score
				snappedY = fh.midY
				left = fh.minX
				right = fh.maxX
			}
		}
		if math.IsInf(bestScore, 1) {
			return y, math.Max(0, x-100), x + 100
		}
		return snappedY, left, right
	}

	bestDist := math.Inf(1)
	foundCovering := false

	// First pass: footholds whose horizontal span covers x.
	for _, fh := range m.Footholds {
		if fh.Kind == "wall" {
			continue
		}
		minX := math.Min(fh.X1, fh.X2)
		maxX := math.Max(fh.X1, fh.X2)
		if maxX <= minX {
			continue
		}
		if x >= minX && x <= maxX {
			t := (x - fh.X1) / (fh.X2 - fh.X1)
			fhY := fh.Y1 + t*(fh.Y2-fh.Y1)
			dist := math.Abs(fhY - y)
			// Prefer footholds at or below y when equally close, else nearest vertically.
			if !foundCovering || dist < bestDist {
				foundCovering = true
				bestDist = dist
				snappedY = fhY
				left = minX
				right = maxX
			}
		}
	}
	if foundCovering {
		return snappedY, left, right
	}

	// Fallback: nearest non-wall foothold by horizontal distance.
	bestScore := math.Inf(1)
	for _, fh := range m.Footholds {
		if fh.Kind == "wall" {
			continue
		}
		minX := math.Min(fh.X1, fh.X2)
		maxX := math.Max(fh.X1, fh.X2)
		if maxX <= minX {
			continue
		}
		dx := 0.0
		if x < minX {
			dx = minX - x
		} else if x > maxX {
			dx = x - maxX
		}
		midY := (fh.Y1 + fh.Y2) / 2.0
		score := dx*2.0 + math.Abs(midY-y)
		if score < bestScore {
			bestScore = score
			snappedY = midY
			left = minX
			right = maxX
		}
	}
	if math.IsInf(bestScore, 1) {
		return y, math.Max(0, x-100), x + 100
	}
	return snappedY, left, right
}
