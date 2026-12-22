package data

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	// DefaultPlayerStoreMapID is the canonical Open Market map (docs/24 §4.3).
	DefaultPlayerStoreMapID = 994
	// DefaultAuctionSalesTaxRate is the canonical 7% Auction House sales tax (docs/24 §4.2).
	DefaultAuctionSalesTaxRate = 0.07
)

// canonicalPvPRanks defines the 24 classic Wonder King PvP ranks (PvPLevel.cs: Dualer=1 .. WonderKing=24)
// along with monotonic point thresholds.
var canonicalPvPRanks = []PvPRankDef{
	{RankID: 1, Name: "Dualer", MinPoints: 0},
	{RankID: 2, Name: "Challenger", MinPoints: 100},
	{RankID: 3, Name: "Challenger2", MinPoints: 200},
	{RankID: 4, Name: "Challenger3", MinPoints: 300},
	{RankID: 5, Name: "Challenger4", MinPoints: 450},
	{RankID: 6, Name: "Challenger5", MinPoints: 600},
	{RankID: 7, Name: "Veteran1", MinPoints: 800},
	{RankID: 8, Name: "Veteran2", MinPoints: 1000},
	{RankID: 9, Name: "Veteran3", MinPoints: 1250},
	{RankID: 10, Name: "Veteran4", MinPoints: 1500},
	{RankID: 11, Name: "Veteran5", MinPoints: 1800},
	{RankID: 12, Name: "Gladiator1", MinPoints: 2100},
	{RankID: 13, Name: "Gladiator2", MinPoints: 2500},
	{RankID: 14, Name: "Gladiator3", MinPoints: 2900},
	{RankID: 15, Name: "Gladiator4", MinPoints: 3400},
	{RankID: 16, Name: "Gladiator5", MinPoints: 3900},
	{RankID: 17, Name: "Vanquisher1", MinPoints: 4500},
	{RankID: 18, Name: "Vanquisher2", MinPoints: 5200},
	{RankID: 19, Name: "Vanquisher3", MinPoints: 6000},
	{RankID: 20, Name: "Vanquisher4", MinPoints: 7000},
	{RankID: 21, Name: "Vanquisher5", MinPoints: 8200},
	{RankID: 22, Name: "Hero", MinPoints: 9600},
	{RankID: 23, Name: "Champion", MinPoints: 11500},
	{RankID: 24, Name: "WonderKing", MinPoints: 14000},
}

// canonicalWonderPuzzleRewards defines the closed server-side reward table for WonderPuzzle rounds 1..5
// (abolishing the legacy open `3999 + (round - 1)` item-forging exploit, docs/25 §5.2).
var canonicalWonderPuzzleRewards = []WonderPuzzleReward{
	{Round: 1, ItemID: 3999, ItemName: "Gift Box (Stage 1)", Count: 1},
	{Round: 2, ItemID: 4000, ItemName: "Gift Box (Stage 2)", Count: 1},
	{Round: 3, ItemID: 4001, ItemName: "Gift Box (Stage 3)", Count: 1},
	{Round: 4, ItemID: 4002, ItemName: "Gift Box (Stage 4)", Count: 1},
	{Round: 5, ItemID: 4003, ItemName: "Gift Box (Stage 5)", Count: 1},
}

func defaultWonderPuzzleRule() WonderPuzzleRule {
	return WonderPuzzleRule{
		Scope:           "ChannelServer",
		MapID:           998,
		MapName:         "Mini Game",
		MaxRounds:       len(canonicalWonderPuzzleRewards),
		MinSolveSeconds: 2,
		Rewards:         append([]WonderPuzzleReward(nil), canonicalWonderPuzzleRewards...),
	}
}

func defaultMonsterBookRules() MonsterBookRules {
	pumaMobID := 21
	return MonsterBookRules{
		Scope: "ChannelServer + SQL character_monsterbook",
		CardCatalog: MonsterBookCardCatalog{
			TotalMonsterCardItems: 21,
			Normal3CardSetsCount:  7,
			Normal3CardSets: []MonsterBookCardSet{
				{
					TransformSkillID: 40, SetName: "Puma", MobIDConfirmed: &pumaMobID, MobNameConfirmed: "Yellow Puma",
					CardItems: []MonsterBookCardItem{{Slot: "A", ItemID: 4480, Name: "Puma Card A"}, {Slot: "B", ItemID: 4481, Name: "Puma Card B"}, {Slot: "C", ItemID: 4482, Name: "Puma Card C"}},
				},
				{
					TransformSkillID: 71, SetName: "Pony",
					CardItems: []MonsterBookCardItem{{Slot: "A", ItemID: 4500, Name: "Pony Card A"}, {Slot: "B", ItemID: 4501, Name: "Pony Card B"}, {Slot: "C", ItemID: 4502, Name: "Pony Card C"}},
				},
				{
					TransformSkillID: 69, SetName: "Bees",
					CardItems: []MonsterBookCardItem{{Slot: "A", ItemID: 4503, Name: "Bees Card A"}, {Slot: "B", ItemID: 4504, Name: "Bees Card B"}, {Slot: "C", ItemID: 4505, Name: "Bees Card C"}},
				},
				{
					TransformSkillID: 106, SetName: "Hafen",
					CardItems: []MonsterBookCardItem{{Slot: "A", ItemID: 4518, Name: "Hafen Card A"}, {Slot: "B", ItemID: 4519, Name: "Hafen Card B"}, {Slot: "C", ItemID: 4520, Name: "Hafen Card C"}},
				},
				{
					TransformSkillID: 512, SetName: "Chups",
					CardItems: []MonsterBookCardItem{{Slot: "A", ItemID: 4797, Name: "Chups Card A"}, {Slot: "B", ItemID: 4798, Name: "Chups Card B"}, {Slot: "C", ItemID: 4799, Name: "Chups Card C"}},
				},
				{
					TransformSkillID: 511, SetName: "Mad Woman",
					CardItems: []MonsterBookCardItem{{Slot: "A", ItemID: 4800, Name: "Mad Woman Card A"}, {Slot: "B", ItemID: 4801, Name: "Mad Woman Card B"}, {Slot: "C", ItemID: 4802, Name: "Mad Woman Card C"}},
				},
				{
					TransformSkillID: 355, SetName: "Chubby",
					CardItems: []MonsterBookCardItem{{Slot: "A", ItemID: 4836, Name: "Chubby Card A"}, {Slot: "B", ItemID: 4837, Name: "Chubby Card B"}, {Slot: "C", ItemID: 4838, Name: "Chubby Card C"}},
				},
			},
		},
	}
}

func (r *CanonicalRules) enrichWave3Defaults() {
	// Ensure PvP ranks always have all 24 ranks with monotonic MinPoints thresholds.
	if len(r.SocialInfra.PvPRooms.Ranks) != len(canonicalPvPRanks) {
		r.SocialInfra.PvPRooms.Ranks = append([]PvPRankDef(nil), canonicalPvPRanks...)
		r.SocialInfra.PvPRooms.RanksCount = len(canonicalPvPRanks)
	} else {
		for i := range r.SocialInfra.PvPRooms.Ranks {
			if r.SocialInfra.PvPRooms.Ranks[i].MinPoints == 0 && i > 0 {
				r.SocialInfra.PvPRooms.Ranks[i].MinPoints = canonicalPvPRanks[i].MinPoints
			}
			if r.SocialInfra.PvPRooms.Ranks[i].RankID <= 0 {
				r.SocialInfra.PvPRooms.Ranks[i].RankID = canonicalPvPRanks[i].RankID
			}
		}
	}
	if r.SocialInfra.PvPRooms.Transport == "" {
		r.SocialInfra.PvPRooms.Transport = "authoritative_websocket_only"
	}
	if r.SocialInfra.PvPRooms.Maps.LobbyMapID == 0 {
		r.SocialInfra.PvPRooms.Maps = PvPMapsConfig{
			LobbyMapID:       399,
			LobbyMapName:     "Battlefield",
			LobbySpawn:       SpawnPoint{X: 900, Y: 703},
			WaitingRoomMapID: 400,
			ArenaMapID:       989,
			ArenaMapName:     "Farm",
		}
	}

	// Ensure GvG rules always include arena 991 and the full 6-state machine.
	if r.SocialInfra.GvG.ArenaMapID == 0 {
		r.SocialInfra.GvG.ArenaMapID = 991
	}
	if r.SocialInfra.GvG.ArenaMapName == "" {
		r.SocialInfra.GvG.ArenaMapName = "[Guild War]"
	}
	if len(r.SocialInfra.GvG.StateMachine) == 0 {
		r.SocialInfra.GvG.StateMachine = []GvGStateDef{
			{ID: 1, Name: "Challengable"},
			{ID: 2, Name: "ConsideringChallenge"},
			{ID: 3, Name: "Standby"},
			{ID: 4, Name: "InProgress"},
			{ID: 5, Name: "Ended"},
			{ID: 6, Name: "Cancelled"},
		}
	}

	// Ensure WonderPuzzle always carries the closed reward table (stages 1..5).
	if r.SocialInfra.WonderPuzzle.MapID == 0 {
		r.SocialInfra.WonderPuzzle.MapID = 998
	}
	if r.SocialInfra.WonderPuzzle.MapName == "" {
		r.SocialInfra.WonderPuzzle.MapName = "Mini Game"
	}
	if r.SocialInfra.WonderPuzzle.MaxRounds <= 0 {
		r.SocialInfra.WonderPuzzle.MaxRounds = len(canonicalWonderPuzzleRewards)
	}
	if r.SocialInfra.WonderPuzzle.MinSolveSeconds <= 0 {
		r.SocialInfra.WonderPuzzle.MinSolveSeconds = 2
	}
	if len(r.SocialInfra.WonderPuzzle.Rewards) == 0 {
		r.SocialInfra.WonderPuzzle.Rewards = append([]WonderPuzzleReward(nil), canonicalWonderPuzzleRewards...)
	}

	// Ensure MonsterBook card sets are populated even in fallback mode.
	if len(r.SocialInfra.MonsterBook.CardCatalog.Normal3CardSets) == 0 {
		r.SocialInfra.MonsterBook = defaultMonsterBookRules()
	}

	// Ensure Auction & PlayerStore defaults are always valid.
	if r.Economy.CommerceAndMail.AuctionHouse.SalesTaxRate <= 0 {
		r.Economy.CommerceAndMail.AuctionHouse.SalesTaxRate = DefaultAuctionSalesTaxRate
	}
	if r.Economy.CommerceAndMail.AuctionHouse.CanonicalExpirationHrs <= 0 {
		r.Economy.CommerceAndMail.AuctionHouse.CanonicalExpirationHrs = 72
	}
	if r.Economy.CommerceAndMail.AuctionHouse.CanonicalMaxPageSize <= 0 {
		r.Economy.CommerceAndMail.AuctionHouse.CanonicalMaxPageSize = 50
	}
	if r.Economy.CommerceAndMail.AuctionHouse.AuctionStorageMaxItems <= 0 {
		r.Economy.CommerceAndMail.AuctionHouse.AuctionStorageMaxItems = 10
	}
	if r.Economy.CommerceAndMail.PlayerStore.AllowedMapID <= 0 {
		r.Economy.CommerceAndMail.PlayerStore.AllowedMapID = DefaultPlayerStoreMapID
	}
	if r.Economy.CommerceAndMail.PlayerStore.AllowedMapName == "" {
		r.Economy.CommerceAndMail.PlayerStore.AllowedMapName = "Open Market"
	}
	if r.Economy.CommerceAndMail.PlayerStore.MaxSlotsDefault <= 0 {
		r.Economy.CommerceAndMail.PlayerStore.MaxSlotsDefault = 15
	}
}

// --- Lazy Canonical Map Loader (shared/data/maps/map_<id>.json) ---

type rawFootholdJSON struct {
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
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

type rawPortalJSON struct {
	X                float64 `json:"x"`
	Y                float64 `json:"y"`
	W                float64 `json:"w"`
	H                float64 `json:"h"`
	Flag             int     `json:"flag"`
	EndID            int     `json:"end_id"`
	TargetMapID      int     `json:"target_map_id"`
	TargetMapName    string  `json:"target_map_name"`
	TargetName       string  `json:"target_name"`
	QuestCond        int     `json:"quest_cond"`
	QuestIDCondition int     `json:"quest_id_condition"`
	IsMissionMap     bool    `json:"is_mission_map"`
}

type rawSpawnJSON struct {
	ID        int     `json:"id"`
	MobID     int     `json:"mob_id"`
	Name      string  `json:"name"`
	MobName   string  `json:"mob_name"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	W         float64 `json:"w"`
	H         float64 `json:"h"`
	Unk       int     `json:"unk"`
	Unk1      int     `json:"unk1"`
	IsHostile *bool   `json:"is_hostile"`
	FootholdY float64 `json:"foothold_y"`
}

type rawRespawnZoneJSON struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type rawCanonicalMapFile struct {
	MapID  int    `json:"map_id"`
	Name   string `json:"name"`
	NameEN string `json:"name_en"`
	NameKR string `json:"name_kr"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Header *struct {
		HdrMapID     int `json:"hdr_map_id"`
		Width        int `json:"width"`
		Height       int `json:"height"`
		RespawnMapID int `json:"respawn_map_id"`
	} `json:"header"`
	RespawnMapID int                  `json:"respawn_map_id"`
	DefaultSpawn *SpawnPoint          `json:"default_spawn"`
	Footholds    []rawFootholdJSON    `json:"footholds"`
	Portals      []rawPortalJSON      `json:"portals"`
	Spawns       []rawSpawnJSON       `json:"spawns"`
	RespawnZones []rawRespawnZoneJSON `json:"respawn_zones"`
}

var (
	canonicalMapFileCacheMu sync.RWMutex
	canonicalMapFileCache   = make(map[string]*MapData)
	mapReadBufPool          = sync.Pool{
		New: func() any {
			b := make([]byte, 0, 128*1024)
			return &b
		},
	}
)

// LoadMap loads a canonical map on demand with thread-safe immutable caching:
//   - Rejects invalid or anti-P2W excluded maps (e.g. map 999 Item Mall) returning (nil, false, nil).
//   - Preserves preloaded curated maps in gd.Maps (e.g. map_300.json, map_301.json from wonder-world/shared/data/).
//   - Lazily loads real map JSON from shared/data/maps/map_<id>.json (or <id>.json), classifies & pre-indexes
//     walkable footholds for fast SnapToFoothold, snaps spawns & default spawn, and merges canonical
//     [Mission Map] portals from GetMissionPortalsFromMap(mapID).
//   - Falls back safely to MapsIndex metadata synthesis in isolated TempDir environments without shared/data/maps/.
func (gd *GameData) LoadMap(mapID int) (*MapData, bool, error) {
	if gd == nil || mapID <= 0 || gd.IsExcludedMap(mapID) {
		return nil, false, nil
	}

	// 1. Preserve preloaded maps (e.g. map_300, map_301) with lock-free O(1) lookup.
	if m, ok := gd.Maps[mapID]; ok && m != nil {
		return m, true, nil
	}

	// 2. Check per-GameData lazy cache.
	gd.lazyMapsMu.RLock()
	if cached, ok := gd.lazyMaps[mapID]; ok && cached != nil {
		gd.lazyMapsMu.RUnlock()
		return cached, true, nil
	}
	gd.lazyMapsMu.RUnlock()

	// 3. Locate map JSON file on disk (shared/data/maps/map_<id>.json or <id>.json).
	if mapPath, info, found := gd.findCanonicalMapFile(mapID); found {
		absPath, err := filepath.Abs(mapPath)
		if err != nil {
			absPath = filepath.Clean(mapPath)
		}
		cacheKey := buildMapFileCacheKey(absPath, info.Size(), info.ModTime().UnixNano(), gd.RulesDir)

		canonicalMapFileCacheMu.RLock()
		globalCached, ok := canonicalMapFileCache[cacheKey]
		canonicalMapFileCacheMu.RUnlock()
		if ok && globalCached != nil {
			gd.storeLazyMap(mapID, globalCached)
			return globalCached, true, nil
		}

		loaded, err := gd.parseCanonicalMapFile(absPath, info.Size(), mapID)
		if err != nil {
			return nil, false, err
		}

		canonicalMapFileCacheMu.Lock()
		canonicalMapFileCache[cacheKey] = loaded
		canonicalMapFileCacheMu.Unlock()

		gd.storeLazyMap(mapID, loaded)
		return loaded, true, nil
	}

	// 4. Safe TempDir fallback: synthesize from MapsIndex metadata if present.
	if meta, ok := gd.GetMapMeta(mapID); ok && meta != nil && !meta.IsExcluded {
		synthesized := gd.synthesizeFallbackMap(meta)
		gd.storeLazyMap(mapID, synthesized)
		return synthesized, true, nil
	}

	return nil, false, nil
}

func (gd *GameData) storeLazyMap(mapID int, m *MapData) {
	gd.lazyMapsMu.Lock()
	if gd.lazyMaps == nil {
		gd.lazyMaps = make(map[int]*MapData)
	}
	gd.lazyMaps[mapID] = m
	gd.lazyMapsMu.Unlock()
}

func (gd *GameData) findCanonicalMapFile(mapID int) (string, os.FileInfo, bool) {
	var dirs [2]string
	nDirs := 0
	if gd.RulesDir != "" {
		dirs[nDirs] = gd.RulesDir
		nDirs++
	}
	if gd.dataDir != "" && (nDirs == 0 || gd.dataDir != dirs[0]) {
		dirs[nDirs] = gd.dataDir
		nDirs++
	}

	var buf [320]byte
	for i := 0; i < nDirs; i++ {
		base := dirs[i]
		// Check <dir>/maps/map_<id>.json first (canonical layout).
		p := buf[:0]
		p = append(p, base...)
		if len(p) > 0 && p[len(p)-1] != os.PathSeparator {
			p = append(p, os.PathSeparator)
		}
		p = append(p, "maps"...)
		p = append(p, os.PathSeparator)
		prefixLen := len(p)

		p = append(p, "map_"...)
		p = strconv.AppendInt(p, int64(mapID), 10)
		p = append(p, ".json"...)
		path1 := string(p)
		if info, err := os.Stat(path1); err == nil && !info.IsDir() {
			return path1, info, true
		}

		// Fallback: <dir>/maps/<id>.json.
		p = p[:prefixLen]
		p = strconv.AppendInt(p, int64(mapID), 10)
		p = append(p, ".json"...)
		path2 := string(p)
		if info, err := os.Stat(path2); err == nil && !info.IsDir() {
			return path2, info, true
		}
	}
	return "", nil, false
}

func readFilePooled(path string, sizeHint int64) ([]byte, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	bp := mapReadBufPool.Get().(*[]byte)
	buf := *bp
	if sizeHint > 0 {
		need := int(sizeHint)
		if cap(buf) < need {
			buf = make([]byte, need)
		} else {
			buf = buf[:need]
		}
		n, err := io.ReadFull(f, buf)
		if err == nil {
			// Check if file grew past sizeHint.
			var extra [1]byte
			en, _ := f.Read(extra[:])
			if en == 0 {
				*bp = buf
				return buf[:n], func() { mapReadBufPool.Put(bp) }, nil
			}
			buf = append(buf[:n], extra[0])
			rest, rerr := io.ReadAll(f)
			if rerr != nil {
				mapReadBufPool.Put(bp)
				return nil, nil, rerr
			}
			buf = append(buf, rest...)
			*bp = buf
			return buf, func() { mapReadBufPool.Put(bp) }, nil
		}
		if err == io.ErrUnexpectedEOF || err == io.EOF {
			*bp = buf
			return buf[:n], func() { mapReadBufPool.Put(bp) }, nil
		}
		mapReadBufPool.Put(bp)
		return nil, nil, err
	}

	raw, err := io.ReadAll(f)
	mapReadBufPool.Put(bp)
	if err != nil {
		return nil, nil, err
	}
	return raw, func() {}, nil
}

func skipJSONWS(data []byte, i int) int {
	for i < len(data) {
		switch data[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

func scanJSONStringEnd(data []byte, i int) (int, error) {
	if i >= len(data) || data[i] != '"' {
		return 0, fmt.Errorf("expected '\"' at offset %d", i)
	}
	i++
	for i < len(data) {
		c := data[i]
		if c == '"' {
			return i + 1, nil
		}
		if c == '\\' {
			i += 2
			if i > len(data) {
				return 0, fmt.Errorf("unterminated escape sequence")
			}
			continue
		}
		if c < 0x20 {
			return 0, fmt.Errorf("invalid control byte in string")
		}
		i++
	}
	return 0, fmt.Errorf("unterminated JSON string")
}

func scanJSONValueEnd(data []byte, i int) (int, error) {
	i = skipJSONWS(data, i)
	if i >= len(data) {
		return 0, fmt.Errorf("unexpected EOF while scanning JSON value")
	}
	switch data[i] {
	case '"':
		return scanJSONStringEnd(data, i)
	case '{', '[':
		depth := 0
		for i < len(data) {
			switch data[i] {
			case '"':
				var err error
				i, err = scanJSONStringEnd(data, i)
				if err != nil {
					return 0, err
				}
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return i + 1, nil
				}
				if depth < 0 {
					return 0, fmt.Errorf("unbalanced closing delimiter at %d", i)
				}
			}
			i++
		}
		return 0, fmt.Errorf("unterminated JSON container")
	default:
		start := i
		for i < len(data) {
			switch data[i] {
			case ',', '}', ']', ' ', '\t', '\n', '\r':
				if i == start {
					return 0, fmt.Errorf("empty JSON primitive at %d", i)
				}
				return i, nil
			}
			i++
		}
		if i == start {
			return 0, fmt.Errorf("empty JSON primitive at EOF")
		}
		return i, nil
	}
}

// parseCanonicalMapJSONFast parses only the gameplay-relevant top-level fields of a canonical map JSON,
// fast-skipping heavy client rendering arrays (tiles, tiles2, animations, animations2, background_tiles, etc.)
// while pre-sizing slices to eliminate reflect.growslice churn and failing fast on corrupt JSON.
func parseCanonicalMapJSONFast(data []byte, raw *rawCanonicalMapFile) error {
	i := skipJSONWS(data, 0)
	if i >= len(data) || data[i] != '{' {
		return fmt.Errorf("expected top-level JSON object")
	}
	i = skipJSONWS(data, i+1)
	if i < len(data) && data[i] == '}' {
		i = skipJSONWS(data, i+1)
		if i != len(data) {
			return fmt.Errorf("trailing bytes after JSON object")
		}
		return nil
	}

	for {
		i = skipJSONWS(data, i)
		if i >= len(data) || data[i] != '"' {
			return fmt.Errorf("expected object key string at offset %d", i)
		}
		keyStart := i + 1
		keyEndQuote, err := scanJSONStringEnd(data, i)
		if err != nil {
			return err
		}
		keyBytes := data[keyStart : keyEndQuote-1]

		i = skipJSONWS(data, keyEndQuote)
		if i >= len(data) || data[i] != ':' {
			return fmt.Errorf("expected ':' after key %q at offset %d", string(keyBytes), i)
		}
		valStart := skipJSONWS(data, i+1)
		valEnd, err := scanJSONValueEnd(data, valStart)
		if err != nil {
			return err
		}
		val := data[valStart:valEnd]

		switch string(keyBytes) {
		case "map_id":
			if err := json.Unmarshal(val, &raw.MapID); err != nil {
				return err
			}
		case "name":
			if err := json.Unmarshal(val, &raw.Name); err != nil {
				return err
			}
		case "name_en":
			if err := json.Unmarshal(val, &raw.NameEN); err != nil {
				return err
			}
		case "name_kr":
			if err := json.Unmarshal(val, &raw.NameKR); err != nil {
				return err
			}
		case "width":
			if err := json.Unmarshal(val, &raw.Width); err != nil {
				return err
			}
		case "height":
			if err := json.Unmarshal(val, &raw.Height); err != nil {
				return err
			}
		case "header":
			if err := json.Unmarshal(val, &raw.Header); err != nil {
				return err
			}
		case "respawn_map_id":
			if err := json.Unmarshal(val, &raw.RespawnMapID); err != nil {
				return err
			}
		case "default_spawn":
			if err := json.Unmarshal(val, &raw.DefaultSpawn); err != nil {
				return err
			}
		case "footholds":
			if n := bytes.Count(val, []byte("{")); n > 0 {
				raw.Footholds = make([]rawFootholdJSON, 0, n)
			}
			if err := json.Unmarshal(val, &raw.Footholds); err != nil {
				return err
			}
		case "portals":
			if n := bytes.Count(val, []byte("{")); n > 0 {
				raw.Portals = make([]rawPortalJSON, 0, n)
			}
			if err := json.Unmarshal(val, &raw.Portals); err != nil {
				return err
			}
		case "spawns":
			if n := bytes.Count(val, []byte("{")); n > 0 {
				raw.Spawns = make([]rawSpawnJSON, 0, n)
			}
			if err := json.Unmarshal(val, &raw.Spawns); err != nil {
				return err
			}
		case "respawn_zones":
			if n := bytes.Count(val, []byte("{")); n > 0 {
				raw.RespawnZones = make([]rawRespawnZoneJSON, 0, n)
			}
			if err := json.Unmarshal(val, &raw.RespawnZones); err != nil {
				return err
			}
		}

		i = skipJSONWS(data, valEnd)
		if i >= len(data) {
			return fmt.Errorf("unexpected EOF inside JSON object")
		}
		if data[i] == ',' {
			i++
			continue
		}
		if data[i] == '}' {
			i = skipJSONWS(data, i+1)
			if i != len(data) {
				return fmt.Errorf("trailing bytes after JSON object")
			}
			return nil
		}
		return fmt.Errorf("expected ',' or '}' at offset %d", i)
	}
}

func buildMapFileCacheKey(absPath string, size, mtimeNano int64, rulesDir string) string {
	buf := make([]byte, 0, len(absPath)+len(rulesDir)+48)
	buf = append(buf, absPath...)
	buf = append(buf, '|')
	buf = strconv.AppendInt(buf, size, 10)
	buf = append(buf, '|')
	buf = strconv.AppendInt(buf, mtimeNano, 10)
	buf = append(buf, '|')
	buf = append(buf, rulesDir...)
	return string(buf)
}

func (gd *GameData) parseCanonicalMapFile(path string, fileSize int64, expectedMapID int) (*MapData, error) {
	rawBytes, release, err := readFilePooled(path, fileSize)
	if err != nil {
		return nil, fmt.Errorf("load canonical map %d (%s): %w", expectedMapID, path, err)
	}
	var raw rawCanonicalMapFile
	parseErr := parseCanonicalMapJSONFast(rawBytes, &raw)
	release()
	if parseErr != nil {
		return nil, fmt.Errorf("load canonical map %d (%s): %w", expectedMapID, path, parseErr)
	}

	mapID := raw.MapID
	if mapID <= 0 {
		mapID = expectedMapID
	}

	width := raw.Width
	height := raw.Height
	respawnMapID := raw.RespawnMapID
	if raw.Header != nil {
		if raw.Header.Width > 0 {
			width = raw.Header.Width
		}
		if raw.Header.Height > 0 {
			height = raw.Header.Height
		}
		if raw.Header.RespawnMapID > 0 || respawnMapID == 0 {
			respawnMapID = raw.Header.RespawnMapID
		}
	}
	if meta, ok := gd.MapsIndex[mapID]; ok && meta != nil {
		if width <= 0 && meta.Width > 0 {
			width = meta.Width
		}
		if height <= 0 && meta.Height > 0 {
			height = meta.Height
		}
		if respawnMapID <= 0 && meta.RespawnMapID > 0 {
			respawnMapID = meta.RespawnMapID
		}
		if raw.Name == "" && meta.Name != "" {
			raw.Name = meta.Name
		}
	}
	if width <= 0 {
		width = 2400
	}
	if height <= 0 {
		height = 900
	}

	name := strings.TrimSpace(raw.Name)
	nameEN := strings.TrimSpace(raw.NameEN)
	if nameEN == "" {
		nameEN = name
	}
	if name == "" {
		name = fmt.Sprintf("Map %d", mapID)
		nameEN = name
	}

	// Build and classify footholds matching wonder-world/tools/export_data.py geometry.
	footholds := make([]Foothold, 0, len(raw.Footholds))
	needsClassify := false
	for _, rfh := range raw.Footholds {
		ox := rfh.OriginX
		oy := rfh.OriginY
		if ox == 0 && oy == 0 && (rfh.X != 0 || rfh.Y != 0) {
			ox = rfh.X
			oy = rfh.Y
		}
		fh := Foothold{
			OriginX:      ox,
			OriginY:      oy,
			IncX:         rfh.IncX,
			IncY:         rfh.IncY,
			Direction:    rfh.Direction,
			DirectionRaw: rfh.DirectionRaw,
			Kind:         rfh.Kind,
			X1:           rfh.X1,
			Y1:           rfh.Y1,
			X2:           rfh.X2,
			Y2:           rfh.Y2,
			IsOneWay:     rfh.IsOneWay,
		}
		if fh.Kind == "" {
			needsClassify = true
		}
		footholds = append(footholds, fh)
	}
	if needsClassify {
		classifyRawFootholds(footholds)
	}

	md := &MapData{
		MapID:        mapID,
		Name:         name,
		NameEN:       nameEN,
		Width:        width,
		Height:       height,
		RespawnMapID: respawnMapID,
		Footholds:    footholds,
	}
	md.indexFootholds()

	// Convert portals (filtering anti-P2W excluded targets like map 999).
	portals := make([]Portal, 0, len(raw.Portals))
	for _, rp := range raw.Portals {
		endID := rp.EndID
		if endID <= 0 {
			endID = rp.TargetMapID
		}
		if endID <= 0 || gd.IsExcludedMap(endID) {
			continue
		}
		questCond := rp.QuestCond
		if questCond == 0 {
			questCond = rp.QuestIDCondition
		}
		targetName := rp.TargetName
		if targetName == "" {
			targetName = rp.TargetMapName
		}
		portals = append(portals, Portal{
			X:            rp.X,
			Y:            rp.Y,
			W:            rp.W,
			H:            rp.H,
			EndID:        endID,
			QuestCond:    questCond,
			Flag:         rp.Flag,
			IsMissionMap: rp.IsMissionMap || gd.IsMissionMap(endID),
			TargetName:   targetName,
		})
	}
	md.Portals = gd.mergeMissionPortals(mapID, portals)

	// Convert NPC/mob spawns and snap each spawn to its real foothold.
	spawns := make([]MobSpawn, 0, len(raw.Spawns))
	for _, rsp := range raw.Spawns {
		mobID := rsp.ID
		if mobID <= 0 {
			mobID = rsp.MobID
		}
		if mobID <= 0 {
			continue
		}
		mobName := rsp.Name
		if mobName == "" {
			mobName = rsp.MobName
		}
		unk := rsp.Unk
		if unk == 0 {
			unk = rsp.Unk1
		}
		isHostile := false
		if rsp.IsHostile != nil {
			isHostile = *rsp.IsHostile
		} else {
			isHostile = gd.isHostileSpawn(mobID, unk)
		}
		footY := rsp.FootholdY
		if footY == 0 {
			footY, _, _ = SnapToFoothold(md, rsp.X, rsp.Y+rsp.H)
		}
		spawns = append(spawns, MobSpawn{
			ID:        mobID,
			Name:      mobName,
			X:         rsp.X,
			Y:         rsp.Y,
			W:         rsp.W,
			H:         rsp.H,
			Unk:       unk,
			IsHostile: isHostile,
			FootholdY: footY,
		})
	}
	md.Spawns = spawns

	// Compute deterministic default spawn point snapped to a walkable foothold.
	if raw.DefaultSpawn != nil && (raw.DefaultSpawn.X != 0 || raw.DefaultSpawn.Y != 0) {
		md.DefaultSpawn = *raw.DefaultSpawn
	} else if len(raw.RespawnZones) > 0 {
		rz := raw.RespawnZones[0]
		defX := rz.X + rz.W*0.5
		defY, _, _ := SnapToFoothold(md, defX, rz.Y+rz.H)
		md.DefaultSpawn = SpawnPoint{X: defX, Y: defY}
	} else if len(md.Portals) > 0 {
		p := md.Portals[0]
		defX := p.X + p.W*0.5
		defY, _, _ := SnapToFoothold(md, defX, p.Y+p.H)
		md.DefaultSpawn = SpawnPoint{X: defX, Y: defY}
	} else {
		defX := math.Min(150.0, float64(width)*0.5)
		defY, _, _ := SnapToFoothold(md, defX, float64(height)*0.5)
		md.DefaultSpawn = SpawnPoint{X: defX, Y: defY}
	}

	return md, nil
}

func (gd *GameData) synthesizeFallbackMap(meta *MapMeta) *MapData {
	w := meta.Width
	if w <= 0 {
		w = 2400
	}
	h := meta.Height
	if h <= 0 {
		h = 900
	}
	floorY := 600.0
	if float64(h) < floorY {
		floorY = float64(h) * 0.75
	}
	name := meta.Name
	if name == "" {
		name = fmt.Sprintf("Map %d", meta.MapID)
	}
	md := &MapData{
		MapID:        meta.MapID,
		Name:         name,
		NameEN:       name,
		Width:        w,
		Height:       h,
		RespawnMapID: meta.RespawnMapID,
		DefaultSpawn: SpawnPoint{X: 200, Y: floorY},
		Footholds: []Foothold{
			{
				OriginX:      0,
				OriginY:      floorY,
				IncX:         float64(w),
				IncY:         20,
				Direction:    "tl_to_tr",
				DirectionRaw: 3,
				Kind:         "floor",
				X1:           0,
				Y1:           floorY,
				X2:           float64(w),
				Y2:           floorY,
			},
		},
	}
	md.indexFootholds()
	md.Portals = gd.mergeMissionPortals(meta.MapID, nil)
	return md
}

func (gd *GameData) mergeMissionPortals(sourceMapID int, existing []Portal) []Portal {
	mpList := gd.GetMissionPortalsFromMap(sourceMapID)
	if len(mpList) == 0 {
		return existing
	}
	out := existing
	for _, mp := range mpList {
		if mp.TargetMapID <= 0 || gd.IsExcludedMap(mp.TargetMapID) {
			continue
		}
		matched := false
		for i := range out {
			if out[i].EndID == mp.TargetMapID && (out[i].QuestCond == mp.QuestIDCondition || out[i].QuestCond == 0) {
				out[i].IsMissionMap = true
				if out[i].QuestCond == 0 && mp.QuestIDCondition > 0 {
					out[i].QuestCond = mp.QuestIDCondition
				}
				if out[i].TargetName == "" {
					out[i].TargetName = mp.TargetMapName
				}
				matched = true
				break
			}
		}
		if !matched {
			out = append(out, Portal{
				X:            mp.X,
				Y:            mp.Y,
				W:            120,
				H:            140,
				EndID:        mp.TargetMapID,
				QuestCond:    mp.QuestIDCondition,
				Flag:         1,
				IsMissionMap: true,
				TargetName:   mp.TargetMapName,
			})
		}
	}
	return out
}

func (gd *GameData) isHostileSpawn(mobID, unk int) bool {
	if cdef, ok := gd.GetCanonicalNPC(mobID); ok && cdef != nil {
		if cdef.KindOfType == 0 || cdef.KindOfType == 1 {
			return true
		}
		if cdef.HP > 0 && (cdef.MaxAttack > 0 || cdef.Exp > 0 || unk > 0) {
			return true
		}
		return false
	}
	return unk > 0
}

// classifyRawFootholds applies the exact foothold endpoint & kind classification from wonder-world/tools/export_data.py.
func classifyRawFootholds(fhs []Foothold) {
	for i := range fhs {
		fh := &fhs[i]
		ox, oy, ix, iy := fh.OriginX, fh.OriginY, fh.IncX, fh.IncY
		dRaw := fh.DirectionRaw

		switch {
		case dRaw == 6:
			fh.Kind = "ceiling"
			fh.Direction = "ceiling"
			fh.X1, fh.Y1, fh.X2, fh.Y2 = ox, oy, ox+ix, oy
			fh.IsOneWay = false
		case ix <= 12 && iy > 40:
			fh.Kind = "wall"
			fh.X1, fh.Y1, fh.X2, fh.Y2 = ox, oy, ox+ix, oy+iy
			fh.IsOneWay = false
		case dRaw == 1:
			fh.Kind = "slope"
			fh.X1, fh.Y1, fh.X2, fh.Y2 = ox, oy+iy, ox+ix, oy
			fh.IsOneWay = false
		case dRaw == 2:
			fh.Kind = "slope"
			fh.X1, fh.Y1, fh.X2, fh.Y2 = ox, oy, ox+ix, oy+iy
			fh.IsOneWay = false
		default:
			fh.Kind = "floor"
			fh.X1, fh.Y1, fh.X2, fh.Y2 = ox, oy, ox+ix, oy
		}
	}

	// Mark horizontal floors as one-way if another horizontal floor overlaps in X (>=60px) strictly below (>20px).
	var floor3IdxBuf [128]int
	floor3Idx := floor3IdxBuf[:0]
	for i := range fhs {
		if fhs[i].DirectionRaw == 3 {
			floor3Idx = append(floor3Idx, i)
		}
	}
	for _, i := range floor3Idx {
		fh := &fhs[i]
		if fh.Kind != "floor" {
			continue
		}
		ox, oy, ix := fh.OriginX, fh.OriginY, fh.IncX
		for _, j := range floor3Idx {
			if i == j {
				continue
			}
			other := &fhs[j]
			if other.OriginY > oy+20 {
				overlap := math.Min(ox+ix, other.OriginX+other.IncX) - math.Max(ox, other.OriginX)
				if overlap >= 60 {
					fh.IsOneWay = true
					break
				}
			}
		}
	}
}

// --- Wave 3 Data Helpers on GameData ---

// ResolvePvPRankLevel maps cumulative PvP points to the canonical rank level [1..24].
func ResolvePvPRankLevel(points int) int {
	if points <= 0 {
		return 1
	}
	lo, hi := 0, len(canonicalPvPRanks)-1
	for lo < hi {
		mid := (lo + hi + 1) >> 1
		if points >= canonicalPvPRanks[mid].MinPoints {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return canonicalPvPRanks[lo].RankID
}

// GetPvPRank resolves cumulative PvP points to the corresponding PvPRankDef (1=Dualer .. 24=WonderKing).
func (gd *GameData) GetPvPRank(points int) PvPRankDef {
	ranks := canonicalPvPRanks
	if gd != nil && gd.Rules != nil && len(gd.Rules.SocialInfra.PvPRooms.Ranks) > 0 {
		ranks = gd.Rules.SocialInfra.PvPRooms.Ranks
	}
	if points <= 0 || len(ranks) == 1 {
		return ranks[0]
	}
	lo, hi := 0, len(ranks)-1
	for lo < hi {
		mid := (lo + hi + 1) >> 1
		if points >= ranks[mid].MinPoints {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return ranks[lo]
}

// GetPvPRules returns the canonical authoritative-WebSocket PvP rooms rules (24 ranks, zero UDP 11050).
func (gd *GameData) GetPvPRules() *PvPRoomsRules {
	if gd == nil || gd.Rules == nil {
		fallback := defaultSocialInfraRules()
		return &fallback.PvPRooms
	}
	return &gd.Rules.SocialInfra.PvPRooms
}

// GetGvGRules returns the canonical World-scoped GvG rules (arena 991, 6-state machine).
func (gd *GameData) GetGvGRules() *GvGRules {
	if gd == nil || gd.Rules == nil {
		fallback := defaultSocialInfraRules()
		return &fallback.GvG
	}
	return &gd.Rules.SocialInfra.GvG
}

// MonsterBookMobInfo describes a data-driven MonsterBook entry derived from CanonicalNPCs and MonsterBookRules.
type MonsterBookMobInfo struct {
	MobID            int                 `json:"mob_id"`
	Name             string              `json:"name"`
	Level            int                 `json:"level"`
	HP               int                 `json:"hp"`
	Exp              int                 `json:"exp"`
	MapID            int                 `json:"map_id"`
	KindOfType       int                 `json:"kind_of_type"`
	TransformSkillID int                 `json:"transform_skill_id,omitempty"`
	CardSet          *MonsterBookCardSet `json:"card_set,omitempty"`
}

// buildMonsterBookIndex precomputes immutable MonsterBookMobInfo records for all eligible
// CanonicalNPCs and confirmed card sets once when building the cached canonicalBundle.
func buildMonsterBookIndex(npcs map[int]*CanonicalNPCDef, rules *CanonicalRules) map[int]*MonsterBookMobInfo {
	var sets []MonsterBookCardSet
	if rules != nil {
		sets = rules.SocialInfra.MonsterBook.CardCatalog.Normal3CardSets
	}
	lowerSetNames := make([]string, len(sets))
	confirmedByMob := make(map[int]*MonsterBookCardSet, len(sets))
	for i := range sets {
		lowerSetNames[i] = strings.ToLower(sets[i].SetName)
		if sets[i].MobIDConfirmed != nil {
			cp := sets[i]
			confirmedByMob[*sets[i].MobIDConfirmed] = &cp
		}
	}

	idx := make(map[int]*MonsterBookMobInfo, len(npcs))
	for mobID, npc := range npcs {
		if npc == nil || mobID <= 0 {
			continue
		}
		matchedSet := confirmedByMob[mobID]
		if !(npc.KindOfType == 0 || npc.KindOfType == 1 || npc.HP > 0 || matchedSet != nil) {
			continue
		}
		info := &MonsterBookMobInfo{
			MobID:      npc.ID,
			Name:       npc.Name,
			Level:      npc.Level,
			HP:         npc.HP,
			Exp:        npc.Exp,
			MapID:      npc.MapID,
			KindOfType: npc.KindOfType,
		}
		if matchedSet != nil {
			info.CardSet = matchedSet
			info.TransformSkillID = matchedSet.TransformSkillID
		} else {
			for i := range sets {
				if lowerSetNames[i] != "" && containsFoldASCII(npc.Name, lowerSetNames[i]) {
					cp := sets[i]
					info.CardSet = &cp
					info.TransformSkillID = cp.TransformSkillID
					break
				}
			}
		}
		idx[mobID] = info
	}

	for mobID, matchedSet := range confirmedByMob {
		if _, exists := idx[mobID]; exists {
			continue
		}
		idx[mobID] = &MonsterBookMobInfo{
			MobID:            mobID,
			Name:             matchedSet.MobNameConfirmed,
			Level:            1,
			HP:               35,
			Exp:              1,
			TransformSkillID: matchedSet.TransformSkillID,
			CardSet:          matchedSet,
		}
	}
	return idx
}

// GetMonsterBookMob returns data-driven MonsterBook metadata for any mobID from CanonicalNPCs
// (not hardcoded to Yellow Puma 21), enriching with its MonsterBookCardSet when applicable.
func (gd *GameData) GetMonsterBookMob(mobID int) (*MonsterBookMobInfo, bool) {
	if gd == nil || mobID <= 0 {
		return nil, false
	}

	if gd.monsterBookIndex != nil {
		if info, ok := gd.monsterBookIndex[mobID]; ok {
			return info, true
		}
		if _, inCanon := gd.CanonicalNPCs[mobID]; inCanon {
			return nil, false
		}
	}

	var matchedSet *MonsterBookCardSet
	if gd.Rules != nil {
		sets := gd.Rules.SocialInfra.MonsterBook.CardCatalog.Normal3CardSets
		for i := range sets {
			if sets[i].MobIDConfirmed != nil && *sets[i].MobIDConfirmed == mobID {
				cp := sets[i]
				matchedSet = &cp
				break
			}
		}
	}

	if gd.monsterBookIndex == nil {
		if npc, ok := gd.GetCanonicalNPC(mobID); ok && npc != nil {
			// Accept regular mobs (kind 0), bosses (kind 1), attackable objects with HP > 0, or confirmed card-set mobs.
			if npc.KindOfType == 0 || npc.KindOfType == 1 || npc.HP > 0 || matchedSet != nil {
				info := &MonsterBookMobInfo{
					MobID:      npc.ID,
					Name:       npc.Name,
					Level:      npc.Level,
					HP:         npc.HP,
					Exp:        npc.Exp,
					MapID:      npc.MapID,
					KindOfType: npc.KindOfType,
				}
				if matchedSet != nil {
					info.CardSet = matchedSet
					info.TransformSkillID = matchedSet.TransformSkillID
				} else if gd.Rules != nil {
					sets := gd.Rules.SocialInfra.MonsterBook.CardCatalog.Normal3CardSets
					for i := range sets {
						if sets[i].SetName != "" && containsFoldASCII(npc.Name, strings.ToLower(sets[i].SetName)) {
							cp := sets[i]
							info.CardSet = &cp
							info.TransformSkillID = cp.TransformSkillID
							break
						}
					}
				}
				return info, true
			}
			return nil, false
		}
	}

	// Isolated TempDir fallback: check tutorial NPCs (e.g. Scarecrow 20) and confirmed card sets (e.g. Yellow Puma 21).
	if npc, ok := gd.NPCs[mobID]; ok && npc != nil && npc.HP > 0 {
		name := npc.NameEN
		if name == "" {
			name = npc.NamePTBR
		}
		return &MonsterBookMobInfo{
			MobID: npc.ID,
			Name:  name,
			Level: npc.Level,
			HP:    npc.HP,
			Exp:   npc.Exp,
			MapID: npc.MapID,
		}, true
	}
	if matchedSet != nil {
		return &MonsterBookMobInfo{
			MobID:            mobID,
			Name:             matchedSet.MobNameConfirmed,
			Level:            1,
			HP:               35,
			Exp:              1,
			TransformSkillID: matchedSet.TransformSkillID,
			CardSet:          matchedSet,
		}, true
	}

	return nil, false
}

// GetMonsterBookRules returns the canonical MonsterBook card catalog and rules.
func (gd *GameData) GetMonsterBookRules() *MonsterBookRules {
	if gd == nil || gd.Rules == nil {
		fallback := defaultMonsterBookRules()
		return &fallback
	}
	return &gd.Rules.SocialInfra.MonsterBook
}

// GetMonsterBookSetByCardItem resolves a classic Monster Card itemID (4480..4838) to its 3-card set and slot ("A"|"B"|"C").
func (gd *GameData) GetMonsterBookSetByCardItem(itemID int) (*MonsterBookCardSet, string, bool) {
	if gd == nil || itemID <= 0 || gd.IsExcludedItem(itemID) {
		return nil, "", false
	}
	rules := gd.GetMonsterBookRules()
	for i := range rules.CardCatalog.Normal3CardSets {
		set := &rules.CardCatalog.Normal3CardSets[i]
		for _, ci := range set.CardItems {
			if ci.ItemID == itemID {
				cp := *set
				return &cp, ci.Slot, true
			}
		}
	}
	return nil, "", false
}

// GetAuctionRules returns the canonical Auction House rules (7% sales tax, 72h expiry, pagination limits).
func (gd *GameData) GetAuctionRules() *AuctionCommerceRules {
	if gd == nil || gd.Rules == nil {
		return &AuctionCommerceRules{
			SalesTaxRate:           DefaultAuctionSalesTaxRate,
			ListingFeeZed:          0,
			AuctionStorageMaxItems: 10,
			CanonicalExpirationHrs: 72,
			CanonicalMaxPageSize:   50,
		}
	}
	return &gd.Rules.Economy.CommerceAndMail.AuctionHouse
}

// GetPlayerStoreMapID returns the exclusive canonical map ID allowed for Player Stores (994 Open Market).
func (gd *GameData) GetPlayerStoreMapID() int {
	if gd != nil && gd.Rules != nil && gd.Rules.Economy.CommerceAndMail.PlayerStore.AllowedMapID > 0 {
		return gd.Rules.Economy.CommerceAndMail.PlayerStore.AllowedMapID
	}
	return DefaultPlayerStoreMapID
}

// GetPlayerStoreRules returns the canonical Player Store rules (map 994, 0% tax, 15 slots default).
func (gd *GameData) GetPlayerStoreRules() *PlayerStoreRules {
	if gd == nil || gd.Rules == nil {
		return &PlayerStoreRules{
			AllowedMapID:       DefaultPlayerStoreMapID,
			AllowedMapName:     "Open Market",
			SalesTaxRate:       0.0,
			ClassicStallItemID: 1458,
			MaxSlotsDefault:    15,
		}
	}
	return &gd.Rules.Economy.CommerceAndMail.PlayerStore
}

// GetWonderPuzzleRules returns the canonical WonderPuzzle rules (map 998 + closed 5-stage reward table).
func (gd *GameData) GetWonderPuzzleRules() *WonderPuzzleRule {
	if gd == nil || gd.Rules == nil {
		fallback := defaultWonderPuzzleRule()
		return &fallback
	}
	return &gd.Rules.SocialInfra.WonderPuzzle
}

// GetWonderPuzzleReward returns the closed-table reward for a verified completed round (1..MaxRounds).
func (gd *GameData) GetWonderPuzzleReward(round int) (WonderPuzzleReward, bool) {
	rules := gd.GetWonderPuzzleRules()
	if round < 1 || round > rules.MaxRounds {
		return WonderPuzzleReward{}, false
	}
	for _, rw := range rules.Rewards {
		if rw.Round == round {
			return rw, true
		}
	}
	return WonderPuzzleReward{}, false
}
