package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAllCanonicalCatalogsAndAntiP2W(t *testing.T) {
	gd, err := Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if !gd.RulesLoaded() || !gd.CatalogsLoaded() {
		t.Fatalf("expected RulesLoaded=true and CatalogsLoaded=true, got rules=%v catalogs=%v", gd.RulesLoaded(), gd.CatalogsLoaded())
	}

	// 1. items.json: 5542 total - 149 excluded = 5393 indexed.
	const wantItems = 5542 - 149
	if len(gd.Items) != wantItems {
		t.Fatalf("len(gd.Items) = %d, want %d", len(gd.Items), wantItems)
	}
	// All 149 excluded items must be rejected by GetItem AND flagged by IsExcludedItem.
	for _, exID := range gd.Rules.AntiP2W.ItemsClassification.ExcludedItemIDs {
		if !gd.IsExcludedItem(exID) {
			t.Errorf("IsExcludedItem(%d) = false, want true", exID)
		}
		if it, ok := gd.GetItem(exID); ok || it != nil {
			t.Errorf("GetItem(%d) returned excluded item %+v", exID, it)
		}
	}
	// Converted cosmetics (e.g. 1298 Jeff's Hat, 471 Dark Unicorn mount) MUST have IsCosmetic=true and ZERO combat stats.
	for _, cosID := range []int{1298, 1299, 471, 841} {
		it, ok := gd.GetItem(cosID)
		if !ok || it == nil {
			t.Fatalf("converted cosmetic %d missing from gd.Items", cosID)
		}
		if !it.IsCosmetic || !gd.IsCosmeticItem(cosID) || !it.IsConvertedFair {
			t.Errorf("item %d expected IsCosmetic=true IsConvertedFair=true, got %+v", cosID, it)
		}
		if it.IsCash {
			t.Errorf("converted item %d must have IsCash=false", cosID)
		}
		if it.Stats != (ItemStats{}) || it.Elements != (ItemElements{}) || it.Resistances != (ItemElements{}) {
			t.Errorf("converted cosmetic %d MUST have zero stats, elements & resistances, got stats=%+v elem=%+v res=%+v", cosID, it.Stats, it.Elements, it.Resistances)
		}
		eqBonus := it.ToEquipBonus(ContainerEquipped, 5, []ItemOption{{OptionID: 1, Value: 100}})
		if !eqBonus.IsCosmetic || eqBonus.MinAttack != 0 || eqBonus.PhysDef != 0 {
			t.Errorf("cosmetic ToEquipBonus must yield zero-stats cosmetic bonus, got %+v", eqBonus)
		}
	}
	// Converted pet eggs (e.g. 4874 Queen Spirit, 4990 Pisces Egg) must also have zero stats & valid PetID.
	for _, eggID := range []int{3933, 3947, 4874, 4990} {
		it, ok := gd.GetItem(eggID)
		if !ok {
			t.Fatalf("pet egg %d missing", eggID)
		}
		if it.Stats != (ItemStats{}) || it.Elements != (ItemElements{}) {
			t.Errorf("pet egg %d must have zero combat stats/elements", eggID)
		}
		if pet, ok := gd.GetPetByEggItem(eggID); !ok || pet == nil {
			t.Errorf("GetPetByEggItem(%d) failed", eggID)
		}
	}
	// Check max_stack normalization (>= 1 for every item).
	for id, it := range gd.Items {
		if it.MaxStack < 1 || it.EffectiveMaxStack() < 1 {
			t.Fatalf("item %d has non-positive max_stack: %d", id, it.MaxStack)
		}
		if len(it.ClassReq) >= 4 && it.ClassReq[3] != 0 {
			t.Fatalf("item %d still has non-zero Job4 class_req[3]=%d", id, it.ClassReq[3])
		}
	}
	// Sanitized event boxes (5026, 5027, 5028) must contain zero excluded items.
	for _, boxID := range []int{5026, 5027, 5028} {
		box, ok := gd.GetItem(boxID)
		if !ok || len(box.Contains) == 0 {
			t.Fatalf("sanitized box %d missing or empty contains", boxID)
		}
		for _, c := range box.Contains {
			if gd.IsExcludedItem(c.ItemID) || c.Chance <= 0 {
				t.Errorf("sanitized box %d has bad entry %+v", boxID, c)
			}
		}
	}
	// Regular weapon (75 Sabre [Pre]) checks CanEquip, SellPrice, ToEquipBonus.
	sabre, ok := gd.GetItem(75)
	if !ok {
		t.Fatalf("item 75 Sabre [Pre] missing")
	}
	if okEq, _ := sabre.CanEquip(1, 0, 0, 1, 25); !okEq {
		t.Errorf("Swordsman Lv25 should be able to equip Sabre [Pre]")
	}
	if okEq, _ := sabre.CanEquip(1, 0, 0, 1, 10); okEq {
		t.Errorf("Swordsman Lv10 should NOT equip Lv25 Sabre [Pre]")
	}
	if okEq, _ := sabre.CanEquip(2, 0, 0, 1, 30); okEq {
		t.Errorf("Mage Lv30 should NOT equip Swordsman Sabre [Pre]")
	}
	if sabre.SellPrice() <= 0 {
		t.Errorf("expected positive sell price for Sabre [Pre]")
	}
	eb := sabre.ToEquipBonus(ContainerEquipped, 3, nil)
	if eb.IsCosmetic || eb.MinAttack != 102 || eb.MaxAttack != 108 || eb.EnchantLevel != 3 {
		t.Errorf("unexpected Sabre EquipBonus: %+v", eb)
	}

	// 2. shops.json: exactly 29 merchant shops (8 Warper Wapi + 1 empty Peter excluded).
	if len(gd.Shops) != 29 {
		t.Fatalf("len(gd.Shops) = %d, want 29", len(gd.Shops))
	}
	for _, wapiID := range []int{442, 443, 444, 449, 546, 553, 617, 645, 97} {
		if _, ok := gd.GetShop(wapiID); ok {
			t.Errorf("warper/empty NPC %d must NOT appear in GetShop", wapiID)
		}
	}
	shop9, ok := gd.GetShop(9)
	if !ok || len(shop9.Items) == 0 {
		t.Fatalf("merchant shop 9 (Adell Schmit) missing")
	}
	if li, idx, ok := shop9.FindItem(70); !ok || idx < 0 || li.Cost != 100 {
		t.Errorf("shop 9 FindItem(70) mismatch: ok=%v idx=%d li=%+v", ok, idx, li)
	}

	// 3. skills.json: 724 classic skills, Rest SID 41 verified.
	if len(gd.Skills) != 724 {
		t.Fatalf("len(gd.Skills) = %d, want 724", len(gd.Skills))
	}
	rest, ok := gd.GetSkill(RestBuffSkillID)
	if !ok || rest.Name != "Rest" || rest.Type != 25 || rest.CooldownSec(1) != 1 || rest.DurationSec(1) != 1000 {
		t.Fatalf("skill 41 Rest mismatch: ok=%v sk=%+v", ok, rest)
	}
	if bb := rest.ToBuffBonus(1); bb.HPRegenPct != 5 || bb.MPRegenPct != 5 {
		t.Errorf("skill 41 ToBuffBonus mismatch: %+v", bb)
	}
	// Verify newly extracted binary skill prerequisites (all 3 slots) & item stats/resistances.
	if sk641, ok := gd.GetSkill(641); !ok || len(sk641.Prerequisites) != 3 {
		t.Fatalf("skill 641 Blazing Storm expected 3 binary prerequisites, got ok=%v pre=%+v", ok, sk641)
	}
	if shoes, ok := gd.GetItem(109); !ok || shoes.Stats.Wis != 1 {
		t.Errorf("item 109 Marine Shoes expected Wis=1, got ok=%v stats=%+v", ok, shoes)
	}

	// 4. npcs.json: 652 canonical NPCs/mobs, including Haechi (153) with 20 drops & zero excluded P2W drops.
	if len(gd.CanonicalNPCs) != 652 {
		t.Fatalf("len(gd.CanonicalNPCs) = %d, want 652", len(gd.CanonicalNPCs))
	}
	chups, ok := gd.GetCanonicalNPC(24)
	if !ok || chups.Name != "Chups" || chups.Level != 26 || len(chups.Drops) == 0 {
		t.Fatalf("NPC 24 Chups mismatch: ok=%v n=%+v", ok, chups)
	}
	if okel, ok := gd.GetCanonicalNPC(218); !ok || okel.Def != 110 || okel.Evasion != 150 || okel.MagicEvasion != 53 || okel.Resistances.Fire != 240 || len(okel.SpawnMaps) == 0 {
		t.Fatalf("NPC 218 Okellusha enriched stats/spawns mismatch: ok=%v n=%+v", ok, okel)
	}
	for id, npc := range gd.CanonicalNPCs {
		for _, d := range npc.Drops {
			if gd.IsExcludedItem(d.ItemID) {
				t.Errorf("NPC %d still has excluded P2W drop %d", id, d.ItemID)
			}
		}
	}

	// 5. quests_subsct.json (697), mission_gifts.json (697), pt_missions.json (3).
	if len(gd.CanonicalQuests) != 697 {
		t.Fatalf("len(gd.CanonicalQuests) = %d, want 697", len(gd.CanonicalQuests))
	}
	if q114, ok := gd.GetQuest(114); !ok || len(q114.ItemsRequired) != 1 || len(q114.MonstersRequired) != 1 {
		t.Fatalf("quest 114 multi-objective mismatch: ok=%v q=%+v", ok, q114)
	}
	if len(gd.MissionGifts) != 697 {
		t.Fatalf("len(gd.MissionGifts) = %d, want 697", len(gd.MissionGifts))
	}
	if g212, ok := gd.GetMissionGift(212); !ok || len(g212.FixedItems) != 1 || len(g212.ChooseItems) != 8 {
		t.Fatalf("mission gift 212 mismatch: ok=%v g=%+v", ok, g212)
	}
	if g44, ok := gd.GetMissionGift(44); !ok || g44.MissionMapUnlockID == nil || *g44.MissionMapUnlockID != 11 {
		t.Fatalf("mission gift 44 unlock mismatch: ok=%v g=%+v", ok, g44)
	}
	if len(gd.PTMissions) != 3 {
		t.Fatalf("len(gd.PTMissions) = %d, want 3", len(gd.PTMissions))
	}
	for _, mid := range []int{1, 2, 9} {
		ptm, ok := gd.GetPTMission(mid)
		if !ok || len(ptm.ItemsRequired) == 0 || len(ptm.ItemsReward) == 0 {
			t.Fatalf("PT mission %d missing/incomplete: ok=%v p=%+v", mid, ok, ptm)
		}
	}

	// 6. pets.json (33 pets, evolution chains 10->11->12 and 13->14->15).
	if len(gd.Pets) != 33 {
		t.Fatalf("len(gd.Pets) = %d, want 33", len(gd.Pets))
	}
	p10, ok := gd.GetPet(10)
	if !ok || p10.EvolutionNextID != 11 || p10.MaxSatiety != 100 {
		t.Fatalf("pet 10 mismatch: ok=%v p=%+v", ok, p10)
	}

	// 7. maps_index.json (403 maps) + respawn resolution + MemoryStone whitelist.
	if len(gd.MapsIndex) != 403 {
		t.Fatalf("len(gd.MapsIndex) = %d, want 403", len(gd.MapsIndex))
	}
	if mm1, ok := gd.GetMapMeta(1); !ok || mm1.RespawnMapID != 5 {
		t.Fatalf("map 1 meta mismatch: ok=%v mm=%+v", ok, mm1)
	}
	if mm10, ok := gd.GetMapMeta(10); !ok || !mm10.IsMissionMap {
		t.Fatalf("map 10 must be flagged IsMissionMap=true: ok=%v mm=%+v", ok, mm10)
	}
	if len(gd.Rules.Combat.MissionMaps.AllPortals) != 41 {
		t.Fatalf("expected 41 canonical mission map portals, got %d", len(gd.Rules.Combat.MissionMaps.AllPortals))
	}
	if portals109 := gd.GetMissionPortalsFromMap(109); len(portals109) == 0 || portals109[0].TargetMapID != 10 || portals109[0].QuestIDCondition != 247 {
		t.Fatalf("expected mission portal 109->10 (quest 247), got %+v", portals109)
	}
	if mm999, ok := gd.GetMapMeta(999); !ok || !mm999.IsExcluded {
		t.Fatalf("map 999 must be flagged IsExcluded=true: ok=%v mm=%+v", ok, mm999)
	}
	if got := gd.GetRespawnMapID(300); got != 300 {
		t.Errorf("GetRespawnMapID(300) = %d, want 300", got)
	}
	if got := gd.GetRespawnMapID(35); got != 39 {
		t.Errorf("GetRespawnMapID(35) = %d, want 39 (Francis Town fallback)", got)
	}
	if got := gd.GetRespawnMapID(1); got != 5 {
		t.Errorf("GetRespawnMapID(1) = %d, want 5", got)
	}
	if gd.IsMemoryStoneAllowedMap(999) || gd.IsMemoryStoneAllowedMap(10) || gd.IsMemoryStoneAllowedMap(300) {
		t.Errorf("MemoryStone must deny excluded/mission/tutorial maps")
	}
	if !gd.IsMemoryStoneAllowedMap(39) {
		t.Errorf("MemoryStone should allow Francis Town (39)")
	}

	// 8. Social & Infra rules (party, guild ranks, mining, commerce).
	sr := gd.GetSocialRules()
	if sr == nil || sr.Party.MaxMembers != 4 || sr.Guild.CreationItemID != 1675 || sr.Friends.MaxFriends != 50 {
		t.Fatalf("social rules mismatch: %+v", sr)
	}
	rk4, ok := gd.GetGuildRank(4)
	if !ok || !rk4.HasPermission("expel_lower") || rk4.HasPermission("disband") {
		t.Fatalf("guild rank 4 permissions mismatch: ok=%v rk=%+v", ok, rk4)
	}
	rk5, ok := gd.GetGuildRank(5)
	if !ok || !rk5.HasPermission("disband") {
		t.Fatalf("guild rank 5 permissions mismatch: ok=%v rk=%+v", ok, rk5)
	}
	mr := gd.GetMiningRules()
	if mr == nil || mr.MiningSiteMapID != 890 || mr.PickaxeRules.ClassicPickaxeItemID != 436 || len(mr.Ores) != 16 {
		t.Fatalf("mining rules mismatch: %+v", mr)
	}
}

func TestCanChangeJobClassicTreeAndAntiJob4(t *testing.T) {
	gd, err := Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if tree := gd.GetJobTree(); tree == nil || tree.MaxTier != 3 || !tree.Job4Excluded || len(tree.Classes) != 4 {
		t.Fatalf("unexpected job tree: %+v", tree)
	}

	// Valid Job1 -> Job2: Scout (4) -> Archer (11) at Lv 30 with Quest 58 completed.
	if tier, ok, reason := gd.CanChangeJob(4, 1, 0, 0, 30, 11, map[int]bool{58: true}); !ok || tier != 2 {
		t.Fatalf("expected valid Scout->Archer Job2, got tier=%d ok=%v reason=%s", tier, ok, reason)
	}
	// Missing quest 58 must fail.
	if _, ok, _ := gd.CanChangeJob(4, 1, 0, 0, 30, 11, map[int]bool{}); ok {
		t.Fatalf("expected Job2 without finish quest to be rejected")
	}
	// Below level 30 must fail.
	if _, ok, _ := gd.CanChangeJob(4, 1, 0, 0, 29, 11, map[int]bool{58: true}); ok {
		t.Fatalf("expected Job2 below Lv30 to be rejected")
	}
	// Wrong branch (Swordsman -> Archer) must fail.
	if _, ok, _ := gd.CanChangeJob(1, 1, 0, 0, 35, 11, map[int]bool{44: true, 58: true}); ok {
		t.Fatalf("expected cross-class Job2 Swordsman->Archer to be rejected")
	}
	// Valid Job2 -> Job3: Archer (11) -> Ranger (20) at Lv 60 with Quest 516 completed (verifying 11=Archer->20=Ranger fix!).
	if tier, ok, reason := gd.CanChangeJob(4, 2, 11, 0, 60, 20, map[int]bool{516: true}); !ok || tier != 3 {
		t.Fatalf("expected valid Archer(11)->Ranger(20) Job3, got tier=%d ok=%v reason=%s", tier, ok, reason)
	}
	// Valid Job2 -> Job3: Gunner (12) -> Gunslinger (19) at Lv 60 with Quest 521 completed.
	if tier, ok, reason := gd.CanChangeJob(4, 2, 12, 0, 60, 19, map[int]bool{521: true}); !ok || tier != 3 {
		t.Fatalf("expected valid Gunner(12)->Gunslinger(19) Job3, got tier=%d ok=%v reason=%s", tier, ok, reason)
	}
	// Wrong branch: Archer (11) -> Gunslinger (19) must fail.
	if _, ok, _ := gd.CanChangeJob(4, 2, 11, 0, 80, 19, map[int]bool{516: true, 521: true}); ok {
		t.Fatalf("expected Archer(11)->Gunslinger(19) to be rejected")
	}
	// Anti-P2W: Job4 (21..28) MUST ALWAYS be rejected!
	for job4 := 21; job4 <= 28; job4++ {
		if _, ok, _ := gd.CanChangeJob(1, 3, 5, 13, 141, job4, map[int]bool{44: true, 501: true}); ok {
			t.Fatalf("Job4 %d MUST be rejected by anti-P2W policy", job4)
		}
	}
}

func TestLoadFailsFastOnCorruptCatalogJSON(t *testing.T) {
	srcRules := filepath.Join("..", "..", "..", "shared", "data")
	badDir := t.TempDir()
	for _, fn := range []string{FileCombatRules, FileEconomyRules, FileAntiP2WExclusions, FileWarperRoutes} {
		b, err := os.ReadFile(filepath.Join(srcRules, fn))
		if err != nil {
			t.Fatalf("read %s: %v", fn, err)
		}
		if err := os.WriteFile(filepath.Join(badDir, fn), b, 0o644); err != nil {
			t.Fatalf("write %s: %v", fn, err)
		}
	}
	// Inject corrupt items.json.
	if err := os.WriteFile(filepath.Join(badDir, FileItemsCatalog), []byte(`{"items":[{corrupt`), 0o644); err != nil {
		t.Fatalf("write corrupt items.json: %v", err)
	}
	t.Setenv(EnvRulesDir, badDir)

	if _, err := Load(filepath.Join("..", "..", "..", "shared", "data")); err == nil {
		t.Fatalf("expected Load to fail fast on corrupt %s", FileItemsCatalog)
	}
}
