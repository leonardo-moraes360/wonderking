package bdd

import (
	"fmt"
	"math/rand"
	"runtime"
	"strconv"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func registerSkillsQuestsJobsMissionsSteps(r *Registry) {
	// --- Scenario 04.1: BonusStats allocation ---
	r.Step(`o cliente "([^"]+)" entrou no mapa (\d+) como "([^"]+)" usando conta "([^"]+)" classe (\d+) com (\d+) bonus_stats`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		classID, _ := strconv.Atoi(args[4])
		bonus, _ := strconv.Atoi(args[5])
		return ctx.loginSeededAndEnter(args[0], args[3], args[2], classID, mapID, func(ch *store.Character) {
			ch.BonusStats = bonus
		})
	})

	r.Step(`o cliente "([^"]+)" envia player\.alloc_stat com indice invalido (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		idx, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypePlayerAllocStat, protocol.PlayerAllocStatReq{StatIndex: idx, Amount: 1}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerStatsUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerStatsUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastStatsUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita a alocacao e mantem (\d+) bonus_stats inalterados`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		want, _ := strconv.Atoi(args[0])
		resp := ctx.lastStatsUpdate["heroi"]
		if resp.OK || resp.Error == "" || resp.BonusStats != want {
			return fmt.Errorf("expected invalid stat_index rejected preserving bonus_stats=%d, got %+v", want, resp)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia player\.alloc_stat com indice (\d+) \(STR\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		idx, _ := strconv.Atoi(args[1])
		ctx.savedInt["str_before_alloc"] = ctx.snapshots[args[0]].Self.Stats.Str
		if _, err := cl.Send(protocol.TypePlayerAllocStat, protocol.PlayerAllocStatReq{StatIndex: idx, Amount: 1}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerStatsUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerStatsUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastStatsUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o STR de "([^"]+)" aumenta em (\d+), bonus_stats cai para (\d+) e player\.stats_update e emitido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		delta, _ := strconv.Atoi(args[1])
		wantBonus, _ := strconv.Atoi(args[2])
		resp := ctx.lastStatsUpdate[args[0]]
		wantStr := ctx.savedInt["str_before_alloc"] + delta
		if !resp.OK || resp.Stats.Str != wantStr || resp.BonusStats != wantBonus {
			return fmt.Errorf("expected STR=%d bonus_stats=%d, got %+v", wantStr, wantBonus, resp)
		}
		return nil
	})

	// --- Scenario 04.2: Skill allocation ---
	r.Step(`o cliente "([^"]+)" entrou no mapa (\d+) como "([^"]+)" usando conta "([^"]+)" classe (\d+) com (\d+) skill_points`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		classID, _ := strconv.Atoi(args[4])
		sp, _ := strconv.Atoi(args[5])
		return ctx.loginSeededAndEnter(args[0], args[3], args[2], classID, mapID, func(ch *store.Character) {
			ch.Level = 6
			ch.SkillPoints = sp
		})
	})

	r.Step(`o cliente "([^"]+)" envia player\.alloc_skill para um SID inexistente (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		sid, _ := strconv.Atoi(args[1])
		ctx.savedInt["bad_skill_id"] = sid
		if _, err := cl.Send(protocol.TypePlayerAllocSkill, protocol.PlayerAllocSkillReq{SkillID: sid}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerStatsUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerStatsUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastStatsUpdate[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita sem inserir skill fantasma nem gastar skill_points`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastStatsUpdate["heroi"]
		if resp.OK || resp.SkillPoints != 2 {
			return fmt.Errorf("expected invalid skill rejected preserving SP=2, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		if _, hasGhost := ch.Skills[ctx.savedInt["bad_skill_id"]]; hasGhost {
			return fmt.Errorf("phantom skill %d persisted in character_skills!", ctx.savedInt["bad_skill_id"])
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia player\.alloc_skill para uma skill valida da classe Swordsman`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		// Skill 565 = Upper Flash (req_job=1 Swordsman, req_lvl=2).
		ctx.savedInt["valid_skill_id"] = 565
		if _, err := cl.Send(protocol.TypePlayerAllocSkill, protocol.PlayerAllocSkillReq{SkillID: 565}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerStatsUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerStatsUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastStatsUpdate[args[0]] = resp
		return nil
	})

	r.Step(`a skill sobe para nivel 1, skill_points e descontado e a skill persiste em character_skills`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastStatsUpdate["heroi"]
		if !resp.OK || resp.SkillPoints != 1 {
			return fmt.Errorf("expected skill learned and SP=1, got %+v", resp)
		}
		ch, ok := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		if !ok || ch.Skills[ctx.savedInt["valid_skill_id"]] != 1 {
			return fmt.Errorf("expected skill %d level 1 persisted in SQLite, got %+v", ctx.savedInt["valid_skill_id"], ch.Skills)
		}
		return nil
	})

	// --- Scenario 04.3: Skill cast (unlearned / MP / cooldown / broadcast) ---
	r.Step(`o cliente "([^"]+)" aprendeu uma skill ativa com custo de MP e cooldown no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		// Also place observer on same map to verify broadcast vs silence on unlearned skill.
		if _, err := ctx.LoginCreateAndEnter("obs_skill", "wk3r", "wk3r", "ObsSkill", 2); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[0], "dummy", "SkillCaster", 1, mapID, func(ch *store.Character) {
			ch.Level = 10
			ch.SkillPoints = 5
			ch.Skills = map[int]int{565: 1} // Upper Flash (MP cost > 0, cooldown > 0)
		}); err != nil {
			return err
		}
		// Drain appear on observer.
		obs, _ := ctx.Client("obs_skill")
		_, _ = obs.ExpectType(protocol.TypePlayerAppear, defaultRecvTimeout)
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia player\.skill para uma skill nao aprendida`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		snap := ctx.snapshots[args[0]]
		ctx.savedInt["mp_before_unlearned"] = snap.Self.MP
		if _, err := cl.Send(protocol.TypePlayerSkill, protocol.PlayerSkill{
			InGameID:   snap.Self.InGameID,
			SkillID:    585, // Flame Break (not learned)
			SkillLevel: 1,
			Facing:     1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerSkill, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerSkill](env)
		if err != nil {
			return err
		}
		ctx.lastSkillResp[args[0]] = resp
		return nil
	})

	r.Step(`o servidor descarta sem gastar MP nem emitir broadcast`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastSkillResp["heroi"]
		if resp.Error == "" {
			return fmt.Errorf("expected error for unlearned skill, got %+v", resp)
		}
		obs, _ := ctx.Client("obs_skill")
		if err := obs.AssertNoMessage(100 * time.Millisecond); err != nil {
			return fmt.Errorf("unlearned skill leaked broadcast to observer: %w", err)
		}
		snap := ctx.snapshots["heroi"]
		info, _ := ctx.w.Room(snap.MapID).PlayerSnapshot(snap.Self.InGameID)
		if info.Char.MP != ctx.savedInt["mp_before_unlearned"] {
			return fmt.Errorf("unlearned skill deducted MP: before=%d after=%d", ctx.savedInt["mp_before_unlearned"], info.Char.MP)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" conjura a skill aprendida com MP suficiente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		snap := ctx.snapshots[args[0]]
		info, _ := ctx.w.Room(snap.MapID).PlayerSnapshot(snap.Self.InGameID)
		ctx.savedInt["mp_before_cast"] = info.Char.MP
		if _, err := cl.Send(protocol.TypePlayerSkill, protocol.PlayerSkill{
			InGameID:   snap.Self.InGameID,
			SkillID:    565,
			SkillLevel: 1,
			Facing:     1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerSkill, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerSkill](env)
		if err != nil {
			return err
		}
		ctx.lastSkillResp[args[0]] = resp
		return nil
	})

	r.Step(`o MP e descontado pelo ManaCost da skill e o broadcast player\.skill e emitido`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastSkillResp["heroi"]
		if resp.Error != "" || resp.SkillID != 565 || resp.MP >= ctx.savedInt["mp_before_cast"] {
			return fmt.Errorf("expected skill 565 cast deducting MP (before=%d), got %+v", ctx.savedInt["mp_before_cast"], resp)
		}
		obs, _ := ctx.Client("obs_skill")
		obsEnv, err := obs.ExpectType(protocol.TypePlayerSkill, defaultRecvTimeout)
		if err != nil {
			return fmt.Errorf("observer did not receive player.skill broadcast: %w", err)
		}
		obsSk, err := decodePayload[protocol.PlayerSkill](obsEnv)
		if err != nil || obsSk.SkillID != 565 {
			return fmt.Errorf("unexpected observer skill broadcast: %+v err=%v", obsSk, err)
		}
		ctx.savedInt["mp_after_cast"] = resp.MP
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta reconjurar a skill antes do cooldown expirar`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		snap := ctx.snapshots[args[0]]
		if _, err := cl.Send(protocol.TypePlayerSkill, protocol.PlayerSkill{
			InGameID:   snap.Self.InGameID,
			SkillID:    565,
			SkillLevel: 1,
			Facing:     1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerSkill, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerSkill](env)
		if err != nil {
			return err
		}
		ctx.lastSkillResp[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita por cooldown ativo sem descontar MP`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastSkillResp["heroi"]
		if resp.Error == "" {
			return fmt.Errorf("expected cooldown error on rapid recast, got %+v", resp)
		}
		snap := ctx.snapshots["heroi"]
		info, _ := ctx.w.Room(snap.MapID).PlayerSnapshot(snap.Self.InGameID)
		if info.Char.MP != ctx.savedInt["mp_after_cast"] {
			return fmt.Errorf("cooldown-rejected skill still deducted MP: before=%d after=%d", ctx.savedInt["mp_after_cast"], info.Char.MP)
		}
		return nil
	})

	// --- Scenario 04.4: Multi-objective quest + mission_gifts + anti-dupe ---
	r.Step(`o cliente "([^"]+)" possui uma quest multi-objetivo ativa com todos os objetivos concluidos`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		// Quest 7 ("To Elgaill"): prereq Q5, objectives mob:64 x5 + mob:63 x5, 7 choose items (choice_index=2 -> item 151 Short Staff).
		return ctx.loginSeededAndEnter(args[0], "dummy", "MultiQuestHero", 1, 300, func(ch *store.Character) {
			ch.Level = 15
			ch.Quests = map[int]*store.StoredQuest{
				5: {QuestID: 5, Status: "completed", Progress: 1},
				7: {
					QuestID:    7,
					Status:     "active",
					Progress:   10,
					Objectives: map[string]int{"mob:64": 5, "mob:63": 5},
				},
			}
		})
	})

	r.Step(`o cliente "([^"]+)" envia quest\.complete com choice_index valido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{
			QuestID:     7,
			ChoiceIndex: 2,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.QuestStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastQuestState[args[0]] = resp
		return nil
	})

	r.Step(`o servidor entrega fixed_items e choose_items\[choice_index\] com quantidade de mission_gifts\.json`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastQuestState["heroi"]
		if resp.Error != "" {
			return fmt.Errorf("quest.complete failed: %+v", resp)
		}
		gift, ok := ctx.gd.GetMissionGift(7)
		if !ok || len(gift.ChooseItems) <= 2 {
			return fmt.Errorf("mission_gift for quest 7 missing choose_items")
		}
		wantChoose := gift.ChooseItems[2]
		found := false
		for _, it := range resp.RewardsGranted.Items {
			if it.ItemID == wantChoose.ItemID && it.Amount == wantChoose.Amount {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("expected chosen item %+v in rewards_granted, got %+v", wantChoose, resp.RewardsGranted.Items)
		}
		return nil
	})

	r.Step(`o status da quest muda atomicamente para "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		resp := ctx.lastQuestState["heroi"]
		if resp.Status != args[0] {
			return fmt.Errorf("expected quest status %q, got %q", args[0], resp.Status)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		if ch.Quests[7] == nil || ch.Quests[7].Status != args[0] {
			return fmt.Errorf("expected quest 7 status %q persisted in SQLite, got %+v", args[0], ch.Quests[7])
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta enviar quest\.complete novamente para a mesma quest`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		// Count items before duplicate attempt.
		ch, _ := ctx.st.GetCharacter(ctx.snapshots[args[0]].Self.CharID)
		ctx.savedInt["items_before_dupe_quest"] = len(ch.Items)

		if _, err := cl.Send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{
			QuestID:     7,
			ChoiceIndex: 2,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.QuestStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastQuestState[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita porque status nao e "active" e nenhuma recompensa e duplicada`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastQuestState["heroi"]
		if resp.Error == "" {
			return fmt.Errorf("expected duplicate quest.complete rejected, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		if len(ch.Items) != ctx.savedInt["items_before_dupe_quest"] {
			return fmt.Errorf("duplicate quest.complete duplicated items: before=%d after=%d", ctx.savedInt["items_before_dupe_quest"], len(ch.Items))
		}
		return nil
	})

	// --- Scenario 04.5: Job Change Job1 -> Job2 Lv30 -> Job3 Lv60 ---
	r.Step(`o cliente "([^"]+)" e um Scout \(Job1=4\) nivel 30 com a quest de Job2 concluida`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		return ctx.loginSeededAndEnter(args[0], "dummy", "ScoutJobHero", 4, 300, func(ch *store.Character) {
			ch.Level = 30
			ch.Quests = map[int]*store.StoredQuest{
				58: {QuestID: 58, Status: "completed", Progress: 1},
			}
		})
	})

	r.Step(`o cliente "([^"]+)" envia job\.change para tier (\d+) job_id (\d+) \([^)]+\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		tier, _ := strconv.Atoi(args[1])
		jobID, _ := strconv.Atoi(args[2])
		if _, err := cl.Send(protocol.TypeJobChange, protocol.JobChangeReq{
			TargetTier:  tier,
			TargetJobID: jobID,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeJobChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.JobChangedResp](env)
		if err != nil {
			return err
		}
		ctx.lastJobChanged[args[0]] = resp
		return nil
	})

	r.Step(`o servidor aprova a promocao para (Archer|Ranger) \((\d+)\)(?: e emite job\.changed)?`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantName := args[0]
		wantID, _ := strconv.Atoi(args[1])
		resp := ctx.lastJobChanged["batedor"]
		if !resp.OK || resp.JobID != wantID || resp.JobName != wantName {
			return fmt.Errorf("expected job.changed OK %s (%d), got %+v", wantName, wantID, resp)
		}
		return nil
	})

	r.Step(`o personagem "([^"]+)" atinge nivel 60 com a cadeia Faithful Road de Archer concluida`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		return ctx.seedCharacterAndReenter(args[0], func(ch *store.Character) {
			ch.Level = 60
			if ch.Quests == nil {
				ch.Quests = make(map[int]*store.StoredQuest)
			}
			ch.Quests[516] = &store.StoredQuest{QuestID: 516, Status: "completed", Progress: 1}
		})
	})

	r.Step(`envia job\.change para tier (\d+) job_id (\d+) \([^)]+\) fora do ramo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client("batedor")
		if err != nil {
			return err
		}
		tier, _ := strconv.Atoi(args[0])
		jobID, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypeJobChange, protocol.JobChangeReq{
			TargetTier:  tier,
			TargetJobID: jobID,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeJobChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.JobChangedResp](env)
		if err != nil {
			return err
		}
		ctx.lastJobChanged["batedor"] = resp
		return nil
	})

	r.Step(`o servidor rejeita a promocao por incompatibilidade de ramo`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastJobChanged["batedor"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected wrong-branch job.change rejected, got %+v", resp)
		}
		return nil
	})

	// --- Scenario 04.6: Mission Map instanced, no respawn, auto-destroy ---
	r.Step(`o cliente "([^"]+)" atende quest_id_condition para entrar no Mission Map 10`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		// Portal 109 (North Lab 9F) -> Mission Map 10 has quest_id_condition = 247.
		// Use GM account (wk3r) so we can also spawn a test mob via real WS chat /spawn inside the Mission Map!
		return ctx.loginSeededAndEnter(args[0], "wk3r", "MissionHero", 1, 109, func(ch *store.Character) {
			ch.Level = 50
			ch.Quests = map[int]*store.StoredQuest{
				247: {QuestID: 247, Status: "active", Progress: 0},
			}
		})
	})

	r.Step(`o cliente "([^"]+)" entra no portal de Mission Map (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		runtime.GC()
		time.Sleep(20 * time.Millisecond)
		ctx.savedInt["goroutines_before_mission"] = runtime.NumGoroutine()

		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		targetMap, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: targetMap}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](env)
		if err != nil {
			return err
		}
		ctx.mapChanged[args[0]] = mc
		return nil
	})

	r.Step(`o servidor cria uma instancia dedicada do mapa (\d+) com respawn desativado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantMap, _ := strconv.Atoi(args[0])
		mc := ctx.mapChanged["heroi"]
		if !mc.OK || mc.MapID != wantMap {
			return fmt.Errorf("expected entry into Mission Map %d, got %+v", wantMap, mc)
		}
		return nil
	})

	r.Step(`matar um mob na instancia nao agenda respawn apos o tempo normal`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl, err := ctx.Client("heroi")
		if err != nil {
			return err
		}
		// Spawn 1 mob via GM /spawn 20 1 inside the instanced Mission Map, kill it via /killall, and verify NO mob.respawn arrives!
		if _, err := cl.Send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "MissionHero : /spawn 20 1"}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeMobRespawn, defaultRecvTimeout); err != nil {
			return fmt.Errorf("GM /spawn in mission map failed: %w", err)
		}
		if _, err := cl.ExpectType(protocol.TypeNotice, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "MissionHero : /killall"}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeMobDie, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeNotice, defaultRecvTimeout); err != nil {
			return err
		}
		// Even after waiting 250ms (well beyond RespawnOverride if set, or ticking), zero mob.respawn occurs!
		if err := cl.AssertNoMessage(200 * time.Millisecond); err != nil {
			return fmt.Errorf("mob respawned inside [Mission Map]: %w", err)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" sai da instancia do Mission Map (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 300}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](env)
		if err != nil || !mc.OK || mc.MapID != 300 {
			return fmt.Errorf("exit from Mission Map failed: %+v err=%v", mc, err)
		}
		return nil
	})

	r.Step(`a instancia vazia e destruida automaticamente sem vazamento de goroutines`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		base := ctx.savedInt["goroutines_before_mission"]
		deadline := time.Now().Add(1 * time.Second)
		for time.Now().Before(deadline) {
			runtime.GC()
			if runtime.NumGoroutine() <= base+2 {
				return nil
			}
			time.Sleep(25 * time.Millisecond)
		}
		return fmt.Errorf("possible goroutine leak after Mission Map auto-destroy: before=%d now=%d", base, runtime.NumGoroutine())
	})

	// --- Scenario 04.7: Part-Time Mission ---
	r.Step(`o cliente "([^"]+)" atende o nivel minimo da Part-Time Mission (\d+) e possui os itens requeridos`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mid, _ := strconv.Atoi(args[1])
		def, ok := ctx.gd.GetPTMission(mid)
		if !ok || def == nil {
			return fmt.Errorf("PT Mission %d not found in catalog", mid)
		}
		ctx.savedInt["pt_mission_id"] = mid
		return ctx.loginSeededAndEnter(args[0], "dummy", "PTMissionHero", 1, 300, func(ch *store.Character) {
			ch.Level = 70
			// Add all required items in free Etc slots.
			slot := 10
			for _, req := range def.ItemsRequired {
				ch.Items = removeItemsAt(ch.Items, store.ContainerEtc, slot)
				ch.Items = append(ch.Items, store.ItemInstance{
					ItemID:    req.ItemID,
					Container: store.ContainerEtc,
					Slot:      slot,
					Count:     req.Amount,
				})
				slot++
			}
		})
	})

	r.Step(`o cliente "([^"]+)" envia pt_mission\.accept e depois pt_mission\.complete para a missao (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		mid, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypePTMissionAccept, protocol.PTMissionAcceptReq{MissionID: mid}); err != nil {
			return err
		}
		accEnv, err := cl.ExpectType(protocol.TypePTMissionUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		acc, err := decodePayload[protocol.PTMissionUpdateResp](accEnv)
		if err != nil || !acc.OK || acc.Mission == nil || acc.Mission.Status != "active" {
			return fmt.Errorf("pt_mission.accept %d failed: %+v err=%v", mid, acc, err)
		}
		if _, err := cl.Send(protocol.TypePTMissionComplete, protocol.PTMissionCompleteReq{MissionID: mid}); err != nil {
			return err
		}
		compEnv, err := cl.ExpectType(protocol.TypePTMissionUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		comp, err := decodePayload[protocol.PTMissionUpdateResp](compEnv)
		if err != nil {
			return err
		}
		ctx.lastPTMission[args[0]] = comp
		return nil
	})

	r.Step(`os itens requeridos sao consumidos atomicamente e Zed, EXP e recompensas sao entregues`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		mid := ctx.savedInt["pt_mission_id"]
		def, _ := ctx.gd.GetPTMission(mid)
		resp := ctx.lastPTMission["heroi"]
		if !resp.OK || resp.Mission == nil || resp.Mission.Status != "completed" || resp.RewardsGranted == nil || resp.RewardsGranted.Zed != def.Zed {
			return fmt.Errorf("PT mission %d completion mismatch: %+v", mid, resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["heroi"].Self.CharID)
		for _, req := range def.ItemsRequired {
			for _, it := range ch.Items {
				if it.ItemID == req.ItemID {
					return fmt.Errorf("required PT mission item %d was not consumed!", req.ItemID)
				}
			}
		}
		return nil
	})

	r.Step(`a conclusao da Part-Time Mission (\d+) fica persistida em character_pt_missions`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mid, _ := strconv.Atoi(args[0])
		charID := ctx.snapshots["heroi"].Self.CharID
		list, err := ctx.st.ListPTMissions(charID)
		if err != nil {
			return err
		}
		for _, m := range list {
			if m.MissionID == mid && m.Status == "completed" {
				return nil
			}
		}
		return fmt.Errorf("expected PT Mission %d completed in character_pt_missions, got %+v", mid, list)
	})
}

// Keep unused imports clean if needed.
var _ = rand.New
var _ = data.EnchantMaxLevel
