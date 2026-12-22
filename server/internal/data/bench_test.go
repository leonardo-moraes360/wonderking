package data

import (
	"math/rand"
	"path/filepath"
	"testing"

	"wonder-world/server/internal/protocol"
)

var (
	benchDerivedSink DerivedStats
	benchIntSink     int
	benchFloatSink   float64
	benchBoolSink    bool
	benchDataSink    *GameData
	benchMapSink     *MapData
	benchPvPRankSink PvPRankDef
	benchMobInfoSink *MonsterBookMobInfo
)

func benchSharedDataDir() string {
	return filepath.Join("..", "..", "..", "shared", "data")
}

func BenchmarkCalculateDerivedStats_FullGear(b *testing.B) {
	base := BaseStatsForClass(1)
	base.Str += 60
	base.Dex += 30
	base.Vit += 45
	base.Luck += 20

	equips := []EquipBonus{
		{
			Container:      ContainerEquipped,
			EnchantLevel:   7,
			Str:            12,
			Dex:            6,
			MinAttack:      85,
			MaxAttack:      115,
			PhysicalDamage: 18,
			HitRate:        15,
			Crit:           8,
			Options: []ItemOption{
				{OptionID: 1, Value: 28},
				{OptionID: 4, Value: 12},
				{OptionID: 6, Value: 6},
			},
		},
		{
			Container:    ContainerEquipped,
			EnchantLevel: 5,
			Vit:          10,
			PhysDef:      65,
			AddHP:        220,
			Options: []ItemOption{
				{OptionID: 3, Value: 18},
				{OptionID: 7, Value: 90},
			},
		},
		{
			Container:    ContainerEquipped,
			EnchantLevel: 4,
			Vit:          6,
			PhysDef:      35,
			Evasion:      8,
			Options:      []ItemOption{{OptionID: 5, Value: 10}},
		},
		{
			Container:    ContainerEquipped,
			EnchantLevel: 4,
			Dex:          8,
			PhysDef:      28,
			HitRate:      10,
			Options:      []ItemOption{{OptionID: 9, Value: 12}},
		},
		{
			Container:    ContainerEquipped,
			EnchantLevel: 3,
			Luck:         8,
			PhysDef:      24,
			Speed:        0.35,
			Jump:         1.2,
		},
		{
			Container: ContainerEquipped,
			Str:       5,
			Wis:       6,
			AddMP:     120,
			ElemDef:   15,
			Options:   []ItemOption{{OptionID: 8, Value: 60}, {OptionID: 10, Value: 8}},
		},
		{
			Container: ContainerEquipped,
			Int:       4,
			ElemFire:  12,
			ElemHoly:  8,
			Crit:      5,
		},
		// Cosmetic item in wardrobe (must be ignored by anti-P2W guard).
		{
			Container:  ContainerCosmeticWardrobe,
			IsCosmetic: true,
			Str:        999,
			MinAttack:  999,
			MaxAttack:  999,
		},
	}

	buffs := []BuffBonus{
		{IsPassive: true, Str: 8, Melee: 18, Hit: 10, PhysDef: 12},
		{IsPassive: false, Str: 12, Dex: 8, Crit: 10, Speed: 0.4},
		{IsPassive: false, Vit: 10, MaxHP: 250, HPRegenFlat: 15, HPRegenPct: 25, MPRegenPct: 20},
	}

	b.ReportAllocs()
	b.ResetTimer()
	var sink DerivedStats
	for i := 0; i < b.N; i++ {
		sink = CalculateDerivedStats(5, 45, base, equips, buffs)
	}
	benchDerivedSink = sink
}

func BenchmarkCatalogLookups(b *testing.B) {
	gd, err := Load(benchSharedDataDir())
	if err != nil {
		b.Fatalf("Load failed: %v", err)
	}
	map300 := gd.Maps[300]
	if map300 == nil {
		b.Fatalf("map 300 missing")
	}

	itemIDs := []int{75, 380, 435, 1298, 5026, 4874}
	skillIDs := []int{1, 2, 41, 100}
	npcIDs := []int{1, 20, 22, 100}
	questIDs := []int{1, 4, 44, 55}
	mapIDs := []int{300, 301, 39, 99}

	b.ReportAllocs()
	b.ResetTimer()
	var sum int
	var sumF float64
	var flag bool
	for i := 0; i < b.N; i++ {
		id := itemIDs[i%len(itemIDs)]
		if it, ok := gd.GetItem(id); ok && it != nil {
			sum += it.EffectiveMaxStack()
			if it.ID == 75 {
				eq := it.ToEquipBonus(ContainerEquipped, 5, nil)
				sum += eq.MaxAttack
			}
		}
		flag = gd.IsExcludedItem(id) || gd.IsCosmeticItem(id)
		if sk, ok := gd.GetSkill(skillIDs[i%len(skillIDs)]); ok && sk != nil {
			sum += sk.MPCost(1)
		}
		if npc, ok := gd.GetCanonicalNPC(npcIDs[i%len(npcIDs)]); ok && npc != nil {
			sum += npc.HP
		}
		if q, ok := gd.GetQuest(questIDs[i%len(questIDs)]); ok && q != nil {
			sum += q.ID
		}
		if mm, ok := gd.GetMapMeta(mapIDs[i%len(mapIDs)]); ok && mm != nil {
			sum += mm.RespawnMapID
		}
		y, l, r := SnapToFoothold(map300, float64(150+(i%900)), 500)
		sumF += y + l + r
	}
	benchIntSink = sum
	benchFloatSink = sumF
	benchBoolSink = flag
}

func BenchmarkRollEnchant(b *testing.B) {
	rng := rand.New(rand.NewSource(42))
	b.ReportAllocs()
	b.ResetTimer()
	var sum int
	var broke bool
	for i := 0; i < b.N; i++ {
		delta, brk := RollEnchant(i%EnchantMaxLevel, rng)
		sum += delta
		broke = brk
	}
	benchIntSink = sum
	benchBoolSink = broke
}

func BenchmarkDataLoadWarm(b *testing.B) {
	dir := benchSharedDataDir()
	// Warm the immutable bundle cache before timing.
	if _, err := Load(dir); err != nil {
		b.Fatalf("warmup Load failed: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	var gd *GameData
	for i := 0; i < b.N; i++ {
		var err error
		gd, err = Load(dir)
		if err != nil {
			b.Fatalf("Load failed: %v", err)
		}
	}
	benchDataSink = gd
}

// Compile-time check that protocol.Stats is used cleanly.
var _ = protocol.Stats{}

func BenchmarkLoadMap_RealMapCached(b *testing.B) {
	gd, err := Load(benchSharedDataDir())
	if err != nil {
		b.Fatalf("Load failed: %v", err)
	}
	// All IDs are real lazy-loaded canonical maps from shared/data/maps/ (not preloaded in gd.Maps).
	mapIDs := []int{316, 994, 989, 991, 399, 10, 109, 890}
	for _, id := range mapIDs {
		if _, pre := gd.Maps[id]; pre {
			b.Fatalf("map %d unexpectedly preloaded in gd.Maps", id)
		}
		m, ok, err := gd.LoadMap(id)
		if err != nil || !ok || m == nil {
			b.Fatalf("warmup LoadMap(%d) failed: ok=%v err=%v", id, ok, err)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	var sink *MapData
	for i := 0; i < b.N; i++ {
		m, ok, err := gd.LoadMap(mapIDs[i%len(mapIDs)])
		if err != nil || !ok {
			b.Fatalf("LoadMap cached failed: ok=%v err=%v", ok, err)
		}
		sink = m
	}
	benchMapSink = sink
}

func BenchmarkLoadMap_RealMapCold(b *testing.B) {
	gd, err := Load(benchSharedDataDir())
	if err != nil {
		b.Fatalf("Load failed: %v", err)
	}
	// Real canonical map 316 (Dioraf Bridge, ~71KB JSON, lazy-loaded from shared/data/maps/map_316.json).
	const coldMapID = 316
	if _, pre := gd.Maps[coldMapID]; pre {
		b.Fatalf("map %d unexpectedly preloaded in gd.Maps", coldMapID)
	}
	if m, ok, err := gd.LoadMap(coldMapID); err != nil || !ok || m == nil || len(m.Footholds) < 50 {
		b.Fatalf("preflight LoadMap(%d) failed: ok=%v err=%v m=%v", coldMapID, ok, err, m)
	}

	b.ReportAllocs()
	b.ResetTimer()
	var sink *MapData
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		gd.lazyMapsMu.Lock()
		delete(gd.lazyMaps, coldMapID)
		gd.lazyMapsMu.Unlock()
		canonicalMapFileCacheMu.Lock()
		clear(canonicalMapFileCache)
		canonicalMapFileCacheMu.Unlock()
		b.StartTimer()

		m, ok, err := gd.LoadMap(coldMapID)
		if err != nil || !ok {
			b.Fatalf("LoadMap(%d) cold failed: ok=%v err=%v", coldMapID, ok, err)
		}
		sink = m
	}
	benchMapSink = sink
}

func BenchmarkGetPvPRank(b *testing.B) {
	gd, err := Load(benchSharedDataDir())
	if err != nil {
		b.Fatalf("Load failed: %v", err)
	}
	points := []int{0, 150, 500, 1000, 2200, 4500, 8200, 11500, 14500}

	b.ReportAllocs()
	b.ResetTimer()
	var sink PvPRankDef
	for i := 0; i < b.N; i++ {
		sink = gd.GetPvPRank(points[i%len(points)])
	}
	benchPvPRankSink = sink
}

func BenchmarkGetMonsterBookMob(b *testing.B) {
	gd, err := Load(benchSharedDataDir())
	if err != nil {
		b.Fatalf("Load failed: %v", err)
	}
	// Mix of confirmed card-set mob (21 Yellow Puma), data-driven mobs (22, 191, 100), and friendly NPC (442).
	mobIDs := []int{21, 22, 191, 100, 20, 442}

	b.ReportAllocs()
	b.ResetTimer()
	var sink *MonsterBookMobInfo
	var okSink bool
	for i := 0; i < b.N; i++ {
		info, ok := gd.GetMonsterBookMob(mobIDs[i%len(mobIDs)])
		sink = info
		okSink = ok
	}
	benchMobInfoSink = sink
	benchBoolSink = okSink
}
