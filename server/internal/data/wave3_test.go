package data

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLoadMapCanonicalAndLazyCache(t *testing.T) {
	gd, err := Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	// Preloaded tutorial maps 300 and 301 must be preserved verbatim.
	m300, ok, err := gd.LoadMap(300)
	if err != nil || !ok || m300 != gd.Maps[300] {
		t.Fatalf("expected LoadMap(300) to preserve preloaded gd.Maps[300], ok=%v err=%v", ok, err)
	}
	m301, ok, err := gd.LoadMap(301)
	if err != nil || !ok || m301 != gd.Maps[301] {
		t.Fatalf("expected LoadMap(301) to preserve preloaded gd.Maps[301], ok=%v err=%v", ok, err)
	}

	// Excluded anti-P2W map 999 (Item Mall) must never load.
	if m999, ok, err := gd.LoadMap(999); err != nil || ok || m999 != nil {
		t.Fatalf("expected excluded map 999 to be rejected, got m=%v ok=%v err=%v", m999, ok, err)
	}

	// Canonical maps from shared/data/maps/map_<id>.json.
	cases := []struct {
		id              int
		wantName        string
		minFootholds    int
		minPortals      int
		minSpawns       int
		wantRespawnMap  int
		wantMissionDest int
	}{
		{id: 303, wantName: "Elgaill Town", minFootholds: 100, minPortals: 5, minSpawns: 10, wantRespawnMap: 303},
		{id: 316, wantName: "Dioraf Bridge", minFootholds: 50, minPortals: 2, minSpawns: 5, wantRespawnMap: 303},
		{id: 890, wantName: "[Mining Site]", minFootholds: 5, minPortals: 1, minSpawns: 1, wantRespawnMap: 303},
		{id: 994, wantName: "Open Market", minFootholds: 20, minPortals: 1, minSpawns: 2, wantRespawnMap: 303},
		{id: 109, wantName: "North Lab 9F", minFootholds: 30, minPortals: 3, minSpawns: 1, wantRespawnMap: 39, wantMissionDest: 10},
		{id: 10, wantName: "[Mission Map]", minFootholds: 50, minPortals: 1, minSpawns: 30, wantRespawnMap: 39},
		{id: 399, wantName: "Battlefield", minFootholds: 50, minPortals: 2, minSpawns: 1, wantRespawnMap: 303},
		{id: 989, wantName: "Farm", minFootholds: 10, minPortals: 1, minSpawns: 0, wantRespawnMap: 303},
		{id: 991, wantName: "[Guild War]", minFootholds: 100, minPortals: 2, minSpawns: 10, wantRespawnMap: 39},
		{id: 998, wantName: "Mini Game", minFootholds: 2, minPortals: 0, minSpawns: 0, wantRespawnMap: 39},
	}

	for _, tc := range cases {
		m, ok, err := gd.LoadMap(tc.id)
		if err != nil || !ok || m == nil {
			t.Fatalf("LoadMap(%d) failed: ok=%v err=%v", tc.id, ok, err)
		}
		if m.MapID != tc.id || m.Name != tc.wantName {
			t.Errorf("map %d: got id=%d name=%q, want name=%q", tc.id, m.MapID, m.Name, tc.wantName)
		}
		if m.Width <= 0 || m.Height <= 0 {
			t.Errorf("map %d: invalid bounds %dx%d", tc.id, m.Width, m.Height)
		}
		if m.RespawnMapID != tc.wantRespawnMap {
			t.Errorf("map %d: got respawn_map_id=%d, want %d", tc.id, m.RespawnMapID, tc.wantRespawnMap)
		}
		if len(m.Footholds) < tc.minFootholds {
			t.Errorf("map %d: got %d footholds, want >= %d", tc.id, len(m.Footholds), tc.minFootholds)
		}
		if len(m.walkable) == 0 {
			t.Errorf("map %d: expected pre-indexed walkable footholds > 0", tc.id)
		}
		if len(m.Portals) < tc.minPortals {
			t.Errorf("map %d: got %d portals, want >= %d", tc.id, len(m.Portals), tc.minPortals)
		}
		if len(m.Spawns) < tc.minSpawns {
			t.Errorf("map %d: got %d spawns, want >= %d", tc.id, len(m.Spawns), tc.minSpawns)
		}
		// Ensure SnapToFoothold works cleanly without collapsing to (0, 0).
		y, l, r := SnapToFoothold(m, m.DefaultSpawn.X, m.DefaultSpawn.Y)
		if y == 0 && m.DefaultSpawn.Y != 0 {
			t.Errorf("map %d: SnapToFoothold collapsed Y to 0", tc.id)
		}
		if r < l {
			t.Errorf("map %d: invalid foothold span [%v, %v]", tc.id, l, r)
		}
		if tc.wantMissionDest > 0 {
			foundMission := false
			for _, p := range m.Portals {
				if p.EndID == tc.wantMissionDest && p.IsMissionMap {
					foundMission = true
					break
				}
			}
			if !foundMission {
				t.Errorf("map %d: expected mission portal to %d", tc.id, tc.wantMissionDest)
			}
		}

		// Second call hits immutable cache and returns identical pointer.
		m2, ok2, err2 := gd.LoadMap(tc.id)
		if err2 != nil || !ok2 || m2 != m {
			t.Fatalf("LoadMap(%d) second call did not hit immutable cache", tc.id)
		}
	}

	// Verify Elgaill Town NPCs vs Mission Map 10 hostile mobs classification.
	m303, _, _ := gd.LoadMap(303)
	for _, sp := range m303.Spawns {
		if sp.ID == 442 && sp.IsHostile {
			t.Errorf("expected Warper Wapi (442) in map 303 to be non-hostile")
		}
	}
	m10, _, _ := gd.LoadMap(10)
	hostileCount := 0
	for _, sp := range m10.Spawns {
		if sp.IsHostile {
			hostileCount++
		}
	}
	if hostileCount == 0 {
		t.Errorf("expected hostile mobs in Mission Map 10")
	}
}

func TestLoadMapConcurrentRaceSafety(t *testing.T) {
	gd, err := Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	mapIDs := []int{303, 316, 890, 994, 109, 10, 399, 989, 991, 998, 39, 57}
	var wg sync.WaitGroup
	for g := 0; g < 12; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				id := mapIDs[(idx+i)%len(mapIDs)]
				m, ok, err := gd.LoadMap(id)
				if err != nil || !ok || m == nil || m.MapID != id {
					t.Errorf("concurrent LoadMap(%d) failed: ok=%v err=%v", id, ok, err)
					return
				}
				_, _, _ = SnapToFoothold(m, m.DefaultSpawn.X, m.DefaultSpawn.Y)
			}
		}(g)
	}
	wg.Wait()
}

func TestLoadMapIsolatedTempDirFallbackAndCorruptFailFast(t *testing.T) {
	t.Setenv(EnvRulesDir, filepath.Join(t.TempDir(), "nonexistent"))
	tmp := t.TempDir()
	srcDir := filepath.Join("..", "..", "..", "shared", "data")
	for _, fn := range []string{"map_300.json", "map_301.json", "npcs_tutorial.json", "starter_items.json", "tutorial_steps.json"} {
		raw, err := os.ReadFile(filepath.Join(srcDir, fn))
		if err != nil {
			t.Fatalf("read fixture %s: %v", fn, err)
		}
		if err := os.WriteFile(filepath.Join(tmp, fn), raw, 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", fn, err)
		}
	}

	gd, err := Load(tmp)
	if err != nil {
		t.Fatalf("Load TempDir failed: %v", err)
	}

	// Unknown map returns (nil, false, nil) safely.
	if m, ok, err := gd.LoadMap(99999); err != nil || ok || m != nil {
		t.Fatalf("expected unknown map to return (nil, false, nil), got m=%v ok=%v err=%v", m, ok, err)
	}

	// Inject a corrupt map file under tmp/maps/map_777.json -> must fail fast.
	mapsDir := filepath.Join(tmp, "maps")
	if err := os.MkdirAll(mapsDir, 0o755); err != nil {
		t.Fatalf("mkdir maps: %v", err)
	}
	if err := os.WriteFile(filepath.Join(mapsDir, "map_777.json"), []byte(`{corrupt`), 0o644); err != nil {
		t.Fatalf("write corrupt map: %v", err)
	}
	if _, _, err := gd.LoadMap(777); err == nil {
		t.Fatalf("expected corrupt map JSON to return error (fail-fast)")
	}
}

func TestWave3DataHelpers(t *testing.T) {
	gd, err := Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	// PvP 24 ranks + WebSocket-only transport.
	pvpRules := gd.GetPvPRules()
	if pvpRules == nil || len(pvpRules.Ranks) != 24 || pvpRules.Transport != "authoritative_websocket_only" {
		t.Fatalf("unexpected PvP rules: %+v", pvpRules)
	}
	if r := gd.GetPvPRank(0); r.RankID != 1 || r.Name != "Dualer" {
		t.Fatalf("expected rank 1 Dualer at 0 pts, got %+v", r)
	}
	if r := gd.GetPvPRank(-50); r.RankID != 1 || r.Name != "Dualer" {
		t.Fatalf("expected rank 1 Dualer at negative pts, got %+v", r)
	}
	if r := gd.GetPvPRank(1000); r.RankID != 8 || r.Name != "Veteran2" {
		t.Fatalf("expected rank 8 Veteran2 at 1000 pts, got %+v", r)
	}
	if r := gd.GetPvPRank(99999); r.RankID != 24 || r.Name != "WonderKing" {
		t.Fatalf("expected rank 24 WonderKing at max pts, got %+v", r)
	}
	if ResolvePvPRankLevel(14000) != 24 || ResolvePvPRankLevel(0) != 1 {
		t.Fatalf("ResolvePvPRankLevel mismatch")
	}

	// GvG rules.
	gvgRules := gd.GetGvGRules()
	if gvgRules == nil || gvgRules.ArenaMapID != 991 || len(gvgRules.StateMachine) != 6 {
		t.Fatalf("unexpected GvG rules: %+v", gvgRules)
	}

	// MonsterBook data-driven across CanonicalNPCs (not restricted to Yellow Puma 21).
	puma, ok := gd.GetMonsterBookMob(21)
	if !ok || puma == nil || puma.Name != "Yellow Puma" || puma.CardSet == nil || puma.TransformSkillID != 40 {
		t.Fatalf("expected Yellow Puma (21) with card set & skill 40, got ok=%v %+v", ok, puma)
	}
	smella, ok := gd.GetMonsterBookMob(191)
	if !ok || smella == nil || smella.Name != "Smella" || smella.HP <= 0 {
		t.Fatalf("expected data-driven mob 191 (Smella) in MonsterBook, got ok=%v %+v", ok, smella)
	}
	if _, ok := gd.GetMonsterBookMob(442); ok { // Warper Wapi is a friendly NPC with HP=0
		t.Fatalf("expected friendly NPC 442 (Wapi) not to be a MonsterBook mob")
	}
	if set, slot, ok := gd.GetMonsterBookSetByCardItem(4500); !ok || set.SetName != "Pony" || slot != "A" {
		t.Fatalf("expected card 4500 to resolve to Pony slot A, got ok=%v set=%+v slot=%q", ok, set, slot)
	}

	// Auction House 7% tax.
	auc := gd.GetAuctionRules()
	if auc == nil || auc.SalesTaxRate != 0.07 || auc.CanonicalExpirationHrs != 72 {
		t.Fatalf("unexpected Auction rules: %+v", auc)
	}

	// Player Store map 994, 0% tax.
	if gd.GetPlayerStoreMapID() != 994 {
		t.Fatalf("expected PlayerStoreMapID=994, got %d", gd.GetPlayerStoreMapID())
	}
	ps := gd.GetPlayerStoreRules()
	if ps == nil || ps.AllowedMapID != 994 || ps.SalesTaxRate != 0.0 {
		t.Fatalf("unexpected PlayerStore rules: %+v", ps)
	}

	// WonderPuzzle map 998 with closed reward table (stages 1..5 -> 3999..4003, rejects round 6+).
	wp := gd.GetWonderPuzzleRules()
	if wp == nil || wp.MapID != 998 || wp.MaxRounds != 5 || len(wp.Rewards) != 5 {
		t.Fatalf("unexpected WonderPuzzle rules: %+v", wp)
	}
	if rw, ok := gd.GetWonderPuzzleReward(1); !ok || rw.ItemID != 3999 {
		t.Fatalf("expected stage 1 reward 3999, got ok=%v %+v", ok, rw)
	}
	if rw, ok := gd.GetWonderPuzzleReward(5); !ok || rw.ItemID != 4003 {
		t.Fatalf("expected stage 5 reward 4003, got ok=%v %+v", ok, rw)
	}
	if _, ok := gd.GetWonderPuzzleReward(6); ok {
		t.Fatalf("expected round 6 to be rejected by closed WonderPuzzle reward table")
	}
}
