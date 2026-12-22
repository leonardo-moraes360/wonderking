package bdd

import (
	"os"
	"path/filepath"
	"testing"
)

func buildRegistry() *Registry {
	reg := NewRegistry()
	registerAuthAndSessionSteps(reg)
	registerWorldAndCombatSteps(reg)
	registerInventoryShopWarperSteps(reg)
	registerSkillsQuestsJobsMissionsSteps(reg)
	registerEconomyP2PSteps(reg)
	registerSocialSteps(reg)
	registerAntiP2WSteps(reg)
	registerWave3CommerceSteps(reg)
	registerWave3PvPExtrasSteps(reg)
	registerWave3MapsRateLimitSteps(reg)
	registerWiringClientServerSteps(reg)
	return reg
}

func TestFeaturesParseAndInventory(t *testing.T) {
	features, err := ParseFeaturesDir("features")
	if err != nil {
		t.Fatalf("ParseFeaturesDir: %v", err)
	}
	if len(features) != 11 {
		t.Fatalf("expected 11 feature files, got %d", len(features))
	}

	activeCount := 0
	pendingCount := 0
	for _, f := range features {
		if len(f.Scenarios) == 0 {
			t.Fatalf("feature %s has 0 scenarios", f.File)
		}
		for _, sc := range f.Scenarios {
			if len(sc.Steps) == 0 {
				t.Fatalf("scenario %q in %s has 0 steps", sc.Name, f.File)
			}
			if sc.HasTag("@pending") {
				pendingCount++
			} else {
				activeCount++
			}
		}
	}
	t.Logf("BDD Inventory: %d features, %d active scenarios, %d @pending scenarios (%d total)",
		len(features), activeCount, pendingCount, activeCount+pendingCount)
}

func TestGherkinParserSupportsOutlineAndTables(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "outline.feature")
	content := `@onda1
Feature: Outline Parser Check

  Background:
    Given setup step

  @smoke
  Scenario Outline: Soma <a_val> e <b_val>
    When executo <a_val> com <b_val>
      | col     |
      | <a_val> |
    Then resultado <res>

    Examples:
      | a_val | b_val | res |
      | 1     | 2     | 3   |
      | 10    | 20    | 30  |
`
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp feature: %v", err)
	}
	feat, err := ParseFeatureFile(tmp)
	if err != nil {
		t.Fatalf("ParseFeatureFile: %v", err)
	}
	if len(feat.Background) != 1 || len(feat.Scenarios) != 2 {
		t.Fatalf("unexpected outline expansion: bg=%d scenarios=%d", len(feat.Background), len(feat.Scenarios))
	}
	if feat.Scenarios[0].Name != "Soma 1 e 2" || !feat.Scenarios[0].HasTag("@onda1") || !feat.Scenarios[0].HasTag("@smoke") {
		t.Fatalf("unexpected scenario[0]: %+v", feat.Scenarios[0])
	}
	if feat.Scenarios[1].Steps[0].Table == nil || feat.Scenarios[1].Steps[0].Table.Rows[0][0] != "10" {
		t.Fatalf("expected placeholder substitution inside DataTable, got %+v", feat.Scenarios[1].Steps[0].Table)
	}
}

func TestBDD(t *testing.T) {
	RunFeaturesDir(t, "features", buildRegistry())
}
