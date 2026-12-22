package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCanonicalDataAndSnapToFoothold(t *testing.T) {
	gd, err := Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	m300, ok := gd.Maps[300]
	if !ok || len(m300.Footholds) == 0 || len(m300.Portals) == 0 {
		t.Fatalf("map 300 missing or incomplete: %+v", m300)
	}
	m301, ok := gd.Maps[301]
	if !ok || len(m301.Footholds) == 0 || len(m301.Spawns) != 9 {
		t.Fatalf("map 301 missing or incomplete: %+v", m301)
	}

	// Verify SnapToFoothold on every spawn of Map 301 never returns 0,0.
	for _, sp := range m301.Spawns {
		y, left, right := SnapToFoothold(m301, sp.X, sp.Y)
		if y <= 0 || right <= left {
			t.Fatalf("SnapToFoothold failed for spawn %+v: y=%v left=%v right=%v", sp, y, left, right)
		}
	}

	// Verify all 4 classes resolve cleanly for both genders.
	for classID := 1; classID <= 4; classID++ {
		for gender := 1; gender <= 2; gender++ {
			cls, app, eq, inv, err := gd.ResolveStarterKit(classID, gender, 0, 1, 2, 0, false)
			if err != nil {
				t.Fatalf("ResolveStarterKit(%d,%d): %v", classID, gender, err)
			}
			if cls == nil || app.HairID == 0 || app.FaceID == 0 || len(eq) < 5 || len(inv) < 3 {
				t.Fatalf("incomplete starter kit (%d,%d): cls=%v app=%+v eq=%v inv=%v", classID, gender, cls, app, eq, inv)
			}
		}
	}

	// Verify 7 tutorial steps loaded.
	if gd.TotalSteps != 7 || len(gd.TutorialSteps) != 7 {
		t.Fatalf("expected 7 tutorial steps, got total=%d len=%d", gd.TotalSteps, len(gd.TutorialSteps))
	}
}

func TestLoadCanonicalRulesFromRepoSharedData(t *testing.T) {
	gd, err := Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if !gd.RulesLoaded() {
		t.Fatalf("expected RulesLoaded() == true when loading from repo shared/data")
	}
	if gd.Rules == nil {
		t.Fatalf("expected non-nil gd.Rules")
	}

	// 1. Combat rules: EXPTable (141 entries), multipliers, regen, job tree, 15 mission maps.
	combat := gd.Rules.Combat
	if len(combat.ExpTable.Cumulative) != MaxLevel {
		t.Fatalf("EXPTable len = %d, want %d", len(combat.ExpTable.Cumulative), MaxLevel)
	}
	for i, v := range combat.ExpTable.Cumulative {
		if got := ExpRequiredForLevel(i + 1); got != v {
			t.Fatalf("EXPTable[%d] mismatch: formula=%d json=%d", i, got, v)
		}
	}
	if combat.ExpLevelDeltaCurve.RateMultiplier != 1.0 {
		t.Fatalf("RateMultiplier = %v, want 1.0 (anti-P2W classic rate)", combat.ExpLevelDeltaCurve.RateMultiplier)
	}
	if combat.HPMpRegen.Standing.HPIntervalSec != 25 || combat.HPMpRegen.Standing.MPIntervalSec != 30 {
		t.Fatalf("unexpected standing regen: %+v", combat.HPMpRegen.Standing)
	}
	if combat.HPMpRegen.Resting.BuffSkillID != RestBuffSkillID ||
		combat.HPMpRegen.Resting.HPIntervalSec != 5 ||
		combat.HPMpRegen.Resting.MPIntervalSec != 8 {
		t.Fatalf("unexpected resting regen: %+v", combat.HPMpRegen.Resting)
	}
	if len(combat.InitialStatsByJob1) != 4 {
		t.Fatalf("initial_stats_by_job1 len = %d, want 4", len(combat.InitialStatsByJob1))
	}
	for _, js := range combat.InitialStatsByJob1 {
		if got := BaseStatsForClass(js.Job1ID); got != js.PlayerCS.ToProtocolStats() {
			t.Errorf("BaseStatsForClass(%d) = %+v, JSON player_cs = %+v", js.Job1ID, got, js.PlayerCS.ToProtocolStats())
		}
	}
	for job1 := 1; job1 <= 4; job1++ {
		loaded, ok := gd.Rules.multipliersByJob1[job1]
		if !ok {
			t.Fatalf("missing multipliers for Job1=%d", job1)
		}
		if loaded != canonicalClassMultipliers[job1] {
			t.Errorf("Job1=%d multipliers drift between JSON and formulas.go:\n json: %+v\n code: %+v",
				job1, loaded, canonicalClassMultipliers[job1])
		}
	}
	if combat.JobTreeClassic.MaxTier != 3 || !combat.JobTreeClassic.Job4Excluded {
		t.Fatalf("job tree policy mismatch: max_tier=%d job4_excluded=%v",
			combat.JobTreeClassic.MaxTier, combat.JobTreeClassic.Job4Excluded)
	}
	if len(combat.JobTreeClassic.ExcludedTier4) != 8 {
		t.Fatalf("excluded_tier4_jobs len = %d, want 8", len(combat.JobTreeClassic.ExcludedTier4))
	}
	for jobID := 1; jobID <= 20; jobID++ {
		if gd.IsExcludedJob(jobID) {
			t.Errorf("classic job %d should NOT be excluded", jobID)
		}
	}
	for jobID := 21; jobID <= 28; jobID++ {
		if !gd.IsExcludedJob(jobID) {
			t.Errorf("Job4 %d MUST be excluded", jobID)
		}
	}
	if combat.MissionMaps.ExactMissionMapCount != 15 || len(combat.MissionMaps.MissionMaps) != 15 {
		t.Fatalf("mission maps count = %d (exact=%d), want 15",
			len(combat.MissionMaps.MissionMaps), combat.MissionMaps.ExactMissionMapCount)
	}
	for _, mm := range combat.MissionMaps.MissionMaps {
		if !gd.IsMissionMap(mm.MapID) {
			t.Errorf("mission map %d not indexed", mm.MapID)
		}
	}
	if !gd.IsMissionMap(180) {
		t.Errorf("additional mission map 180 not indexed")
	}

	// 2. Economy rules: Enchant +0..+10, rarity, getOptionValue.
	econ := gd.Rules.Economy
	if econ.Enchant.MaxLevel != 10 || len(econ.Enchant.Levels) != 10 {
		t.Fatalf("enchant rules incomplete: max=%d levels=%d", econ.Enchant.MaxLevel, len(econ.Enchant.Levels))
	}
	if len(econ.RarityAndOptionSystem.CraftRarityCurve.Tiers) != 4 ||
		len(econ.RarityAndOptionSystem.MobDropRarityCurve.Tiers) != 4 {
		t.Fatalf("rarity curves incomplete")
	}

	// 3. Anti-P2W exclusions: excluded items, opcodes, maps, sanitized event boxes.
	if len(gd.Rules.AntiP2W.ItemsClassification.ExcludedItemIDs) != 149 {
		t.Fatalf("excluded_item_ids len = %d, want 149", len(gd.Rules.AntiP2W.ItemsClassification.ExcludedItemIDs))
	}
	for _, id := range []int{4357, 5457, 4479, 3702, 842, 5141, 5142, 5143, 5768, 4352} {
		if !gd.IsExcludedItem(id) {
			t.Errorf("P2W item %d MUST be excluded", id)
		}
	}
	for _, id := range []int{70, 436, 3934, 4125, 5026, 5027, 5028} {
		if gd.IsExcludedItem(id) {
			t.Errorf("fair gameplay item %d should NOT be excluded", id)
		}
	}

	for _, op := range []int{249, 255, 256, 270, 314, 315, 318, 353, 424, 433, 500, 722} {
		if !gd.IsExcludedOpcode(op) {
			t.Errorf("P2W/KR opcode %d MUST be excluded", op)
		}
	}
	if gd.IsExcludedOpcode(61) {
		t.Errorf("local chat opcode 61 should NOT be excluded")
	}
	if gd.OpcodeVetoMode(143) != "partial_tier3_vetoed" {
		t.Errorf("opcode 143 veto mode = %q, want partial_tier3_vetoed", gd.OpcodeVetoMode(143))
	}
	if gd.OpcodeVetoMode(261) != "replace_with_cosmetic_wardrobe" || gd.OpcodeVetoMode(262) != "replace_with_cosmetic_wardrobe" {
		t.Errorf("opcodes 261/262 veto mode mismatch: %q / %q", gd.OpcodeVetoMode(261), gd.OpcodeVetoMode(262))
	}
	if !gd.IsExcludedMap(999) || gd.IsExcludedMap(300) {
		t.Errorf("map exclusion check failed: 999=%v 300=%v", gd.IsExcludedMap(999), gd.IsExcludedMap(300))
	}

	// Sanitized event boxes (5026, 5027, 5028) must exist and contain zero excluded items.
	for _, boxID := range []int{5026, 5027, 5028} {
		box, ok := gd.GetSanitizedEventBox(boxID)
		if !ok || len(box.SanitizedContainsNormalized) == 0 {
			t.Fatalf("sanitized event box %d missing or empty", boxID)
		}
		for _, entry := range box.SanitizedContainsNormalized {
			if gd.IsExcludedItem(entry.ItemID) {
				t.Errorf("sanitized box %d still references excluded item %d", boxID, entry.ItemID)
			}
		}
	}

	// 4. Warper routes: 8 Wapi NPCs, 27 total directed routes.
	if gd.Rules.Warpers.Summary.WarperNPCCount != 8 || gd.Rules.Warpers.Summary.TotalDirectedRoutes != 27 {
		t.Fatalf("warper summary mismatch: %+v", gd.Rules.Warpers.Summary)
	}
	wapi442, ok := gd.GetWarper(442)
	if !ok || wapi442.OriginMapID != 303 || len(wapi442.Routes) != 3 {
		t.Fatalf("warper 442 mismatch: ok=%v w=%+v", ok, wapi442)
	}
}

func TestLoadFallbackInIsolatedTempDir(t *testing.T) {
	t.Setenv(EnvRulesDir, "")

	srcDir := filepath.Join("..", "..", "..", "shared", "data")
	tmpDir := t.TempDir()
	for _, name := range []string{
		"map_300.json",
		"map_301.json",
		"npcs_tutorial.json",
		"starter_items.json",
		"tutorial_steps.json",
	} {
		b, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(tmpDir, name), b, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	gd, err := Load(tmpDir)
	if err != nil {
		t.Fatalf("Load(isolated TempDir) failed: %v", err)
	}
	if gd.RulesLoaded() {
		t.Fatalf("expected RulesLoaded() == false in isolated TempDir")
	}

	// Built-in Wave 1 fallbacks must still enforce all anti-P2W and canonical rules.
	for _, id := range []int{4357, 5457, 4479, 3702, 842} {
		if !gd.IsExcludedItem(id) {
			t.Errorf("fallback IsExcludedItem(%d) = false, want true", id)
		}
	}
	if !gd.IsExcludedOpcode(255) || !gd.IsExcludedOpcode(433) || gd.IsExcludedOpcode(61) {
		t.Errorf("fallback opcode exclusions failed")
	}
	if !gd.IsExcludedJob(21) || gd.IsExcludedJob(1) {
		t.Errorf("fallback job exclusions failed")
	}
	if !gd.IsMissionMap(10) || !gd.IsMissionMap(180) {
		t.Errorf("fallback mission maps failed")
	}
	if _, ok := gd.GetWarper(442); !ok {
		t.Errorf("fallback warper 442 missing")
	}
	if _, ok := gd.GetSanitizedEventBox(5026); !ok {
		t.Errorf("fallback sanitized event box 5026 missing")
	}
}

func TestLoadWithEnvRulesDirOverride(t *testing.T) {
	rulesDir := filepath.Join("..", "..", "..", "shared", "data")
	t.Setenv(EnvRulesDir, rulesDir)

	srcDir := filepath.Join("..", "..", "..", "shared", "data")
	tmpDir := t.TempDir()
	for _, name := range []string{
		"map_300.json",
		"npcs_tutorial.json",
		"starter_items.json",
		"tutorial_steps.json",
	} {
		b, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(tmpDir, name), b, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	gd, err := Load(tmpDir)
	if err != nil {
		t.Fatalf("Load with WK_RULES_DIR failed: %v", err)
	}
	if !gd.RulesLoaded() {
		t.Fatalf("expected RulesLoaded() == true with WK_RULES_DIR set")
	}
}

func TestLoadFailsFastOnCorruptRulesJSON(t *testing.T) {
	badRulesDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(badRulesDir, FileCombatRules), []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("write corrupt combat rules: %v", err)
	}
	t.Setenv(EnvRulesDir, badRulesDir)

	if _, err := Load(filepath.Join("..", "..", "..", "shared", "data")); err == nil {
		t.Fatalf("expected Load to fail on corrupt %s", FileCombatRules)
	}
}
