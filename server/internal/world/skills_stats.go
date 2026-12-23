package world

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

type skillPrereqRule struct {
	PrereqSkillID int
	MinLevel      int
}

type skillCombatProfile struct {
	RangePx     float64
	AoERadiusPx float64
	MaxTargets  int
	Radial      bool
	IsBuffOnly  bool
	MinBuffSec  int
}

// classicSkillPrereqs mirrors wonder-world/shared/data/skills_catalog.json (Job 1..2 classic tree; zero Job4).
var classicSkillPrereqs = map[int]skillPrereqRule{
	// Espadachim
	585: {PrereqSkillID: 10, MinLevel: 1},  // Ruptura de Chamas <- Espada Flamejante
	600: {PrereqSkillID: 565, MinLevel: 1}, // Ferrão de Choque <- Corte Ascendente
	597: {PrereqSkillID: 585, MinLevel: 1}, // Queda Esmagadora <- Ruptura de Chamas
	569: {PrereqSkillID: 568, MinLevel: 1}, // Fortalecer <- Defesa
	// Mago
	577: {PrereqSkillID: 6, MinLevel: 1},   // Pilar de Fogo <- Bola de Fogo
	665: {PrereqSkillID: 148, MinLevel: 1}, // Choque Relâmpago <- Chamado do Raio
	578: {PrereqSkillID: 575, MinLevel: 1}, // Sentido Mágico <- Manto Mágico
	// Ladino
	587: {PrereqSkillID: 609, MinLevel: 1}, // Chute Giratório <- Arranhão do Vendaval
	607: {PrereqSkillID: 587, MinLevel: 1}, // Corte do Redemoinho <- Chute Giratório
	581: {PrereqSkillID: 607, MinLevel: 1}, // Ferroada Afiada <- Corte do Redemoinho
	// Batedor
	590: {PrereqSkillID: 121, MinLevel: 1}, // Tiro Triplo <- Disparo Duplo
	592: {PrereqSkillID: 593, MinLevel: 1}, // Martelo de Pedra <- Força do Vento
	617: {PrereqSkillID: 590, MinLevel: 1}, // Tiros Rápidos <- Tiro Triplo
	596: {PrereqSkillID: 617, MinLevel: 1}, // Metralhadora Negra <- Tiros Rápidos
}

// classicSkillProfiles defines authoritative combat geometry (range, AoE, max targets, buff-only)
// matching wonder-world/shared/data/skills_catalog.json.
var classicSkillProfiles = map[int]skillCombatProfile{
	data.RestBuffSkillID: {IsBuffOnly: true, MinBuffSec: 1000},

	// Espadachim
	10:  {RangePx: 125, MaxTargets: 1},
	565: {RangePx: 130, MaxTargets: 1},
	585: {RangePx: 155, AoERadiusPx: 96, MaxTargets: 3},
	600: {RangePx: 170, AoERadiusPx: 64, MaxTargets: 2},
	597: {RangePx: 175, AoERadiusPx: 145, MaxTargets: 4, Radial: true},
	568: {IsBuffOnly: true, MinBuffSec: 10},
	569: {IsBuffOnly: true, MinBuffSec: 75},

	// Mago
	6:   {RangePx: 245, MaxTargets: 1},
	573: {RangePx: 380, AoERadiusPx: 260, MaxTargets: 3}, // Shooting Star / Estrela Cadente (piercing projectile along path, 2010 parity)
	148: {RangePx: 245, AoERadiusPx: 72, MaxTargets: 2},
	577: {RangePx: 225, AoERadiusPx: 120, MaxTargets: 3},
	19:  {RangePx: 245, AoERadiusPx: 84, MaxTargets: 2},
	579: {RangePx: 255, AoERadiusPx: 90, MaxTargets: 2},
	665: {RangePx: 255, AoERadiusPx: 140, MaxTargets: 4},
	575: {IsBuffOnly: true, MinBuffSec: 40},
	578: {IsBuffOnly: true, MinBuffSec: 75},

	// Ladino
	64:  {RangePx: 118, MaxTargets: 1},
	609: {RangePx: 125, MaxTargets: 1},
	25:  {IsBuffOnly: true, MinBuffSec: 20},
	613: {RangePx: 150, AoERadiusPx: 96, MaxTargets: 3},
	587: {RangePx: 135, AoERadiusPx: 64, MaxTargets: 2},
	152: {IsBuffOnly: true, MinBuffSec: 60},
	607: {RangePx: 160, AoERadiusPx: 130, MaxTargets: 4, Radial: true},
	581: {RangePx: 170, AoERadiusPx: 70, MaxTargets: 2},
	582: {RangePx: 215, AoERadiusPx: 110, MaxTargets: 3},

	// Batedor
	87:  {RangePx: 265, MaxTargets: 1},
	121: {RangePx: 265, MaxTargets: 1},
	593: {RangePx: 170, AoERadiusPx: 115, MaxTargets: 3, Radial: true},
	590: {RangePx: 280, AoERadiusPx: 72, MaxTargets: 2},
	592: {RangePx: 215, AoERadiusPx: 125, MaxTargets: 3},
	591: {IsBuffOnly: true, MinBuffSec: 5},
	617: {RangePx: 290, AoERadiusPx: 80, MaxTargets: 3},
	594: {IsBuffOnly: true, MinBuffSec: 75},
	596: {RangePx: 295, AoERadiusPx: 140, MaxTargets: 4},

	// Classic 2nd Job (Lv 30)
	125: {RangePx: 150, AoERadiusPx: 70, MaxTargets: 2},
	248: {IsBuffOnly: true, MinBuffSec: 30},
	11:  {RangePx: 135, AoERadiusPx: 80, MaxTargets: 2},
	161: {RangePx: 160, AoERadiusPx: 95, MaxTargets: 3},
	18:  {IsBuffOnly: true, MinBuffSec: 150},
	112: {IsBuffOnly: true, MinBuffSec: 120},
	15:  {RangePx: 265, AoERadiusPx: 120, MaxTargets: 3},
	17:  {IsBuffOnly: true, MinBuffSec: 10},
	26:  {RangePx: 135, MaxTargets: 1},
	86:  {RangePx: 170, AoERadiusPx: 100, MaxTargets: 3},
	59:  {IsBuffOnly: true, MinBuffSec: 30},
	288: {RangePx: 235, AoERadiusPx: 90, MaxTargets: 3},
	56:  {RangePx: 285, AoERadiusPx: 110, MaxTargets: 3},
	37:  {RangePx: 285, AoERadiusPx: 90, MaxTargets: 2},
	70:  {RangePx: 185, AoERadiusPx: 120, MaxTargets: 3},
	302: {RangePx: 185, AoERadiusPx: 120, MaxTargets: 3},
}

// StarterClassSkillID returns the signature Level-1 active skill usable out of the box
// for each of the 4 canonical classes so freshly created characters can immediately test
// active skills in Tutorial (Map 300-301) and Map 302 before earning their first level-up SP.
func StarterClassSkillID(classID int) int {
	switch data.ResolveJob1(classID) {
	case 1:
		return 10 // Espada Flamejante (Espadachim)
	case 2:
		return 6 // Bola de Fogo (Mago)
	case 3:
		return 64 // Brasa Ardente (Ladino)
	case 4:
		return 87 // Disparo Flamejante (Batedor)
	default:
		return 0
	}
}

func resolveSkillCombatProfile(sk *data.SkillDef, skillLvl int) skillCombatProfile {
	if prof, ok := classicSkillProfiles[sk.ID]; ok {
		return prof
	}
	if sk.DurationSec(skillLvl) > 0 && cqSkillHasNoOffensiveScaling(sk, skillLvl) {
		return skillCombatProfile{IsBuffOnly: true, MinBuffSec: sk.DurationSec(skillLvl)}
	}
	return skillCombatProfile{RangePx: 160, MaxTargets: 1}
}

func cqSkillHasNoOffensiveScaling(sk *data.SkillDef, skillLvl int) bool {
	if sk == nil {
		return true
	}
	return sk.AttackPowerPct(skillLvl) <= 0 &&
		sk.AttackPower1(skillLvl) <= 0 &&
		int(sk.ScalingValue("attack_power2", skillLvl)) <= 0 &&
		sk.MagicDmgPct(skillLvl) <= 0 &&
		int(sk.ScalingValue("fire_dmg_pct3", skillLvl)) <= 0 &&
		int(sk.ScalingValue("water_dmg_pct3", skillLvl)) <= 0 &&
		int(sk.ScalingValue("holy_dmg_pct3", skillLvl)) <= 0 &&
		int(sk.ScalingValue("dark_dmg_pct3", skillLvl)) <= 0
}

// applyLearnedPassiveBonusesLocked folds learned passive skills into pe.Derived so passive
// upgrades immediately reflect in player.stats_update and combat damage.
func applyLearnedPassiveBonusesLocked(pe *PlayerEntity, gd *data.GameData) {
	if pe == nil || pe.Char == nil || gd == nil || len(pe.Char.Skills) == 0 {
		return
	}
	for sid, lv := range pe.Char.Skills {
		if lv <= 0 {
			continue
		}
		sk, ok := gd.GetSkill(sid)
		if !ok || sk == nil || !sk.IsPassive {
			continue
		}
		bonus := sk.ToBuffBonus(lv)
		pe.Derived.EffectiveStats.Dex += bonus.Dex
		pe.Derived.EffectiveStats.Int += bonus.Int
		pe.Derived.EffectiveStats.Wis += bonus.Wis
		pe.Derived.PhysDef += bonus.PhysDef
		pe.Derived.Evasion += bonus.Evasion
		pe.Derived.Crit += bonus.Crit
		pe.Derived.Speed += bonus.Speed
		pe.Derived.Jump += bonus.Jump
		pe.Derived.HPRegen += bonus.HPRegenFlat
		pe.Derived.MPRegen += bonus.MPRegenFlat
		if atkBonus := sk.AttackPowerPct(lv); atkBonus > 0 {
			pe.Derived.Melee += atkBonus
			pe.Derived.MinMelee += atkBonus
			pe.Derived.MaxMelee += atkBonus
			pe.Derived.Ranged += atkBonus
			pe.Derived.MinRanged += atkBonus
			pe.Derived.MaxRanged += atkBonus
		}
		if magBonus := sk.MagicDmgPct(lv); magBonus > 0 {
			pe.Derived.MagicPower += magBonus
		}
		if hitBonus := int(sk.ScalingValue("hit_rating_pct1", lv)); hitBonus > 0 {
			pe.Derived.Hit += hitBonus
		}
	}
}

// handlePlayerAllocStat validates stat_index (0..5) and amount against BonusStats,
// updates the base stat, recalculates canonical DerivedStats (excluding cosmetics),
// persists ACID, and emits player.stats_update.
func (w *World) handlePlayerAllocStat(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PlayerAllocStatReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypePlayerAllocStat, "invalid_payload", "Requisição de atributo inválida.")
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		return
	}

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}

		reject := func(msg string) {
			resp := r.buildStatsUpdate(pe)
			resp.OK = false
			resp.Error = msg
			pe.Session.Send(protocol.TypePlayerStatsUpdate, seq, resp)
		}

		if req.StatIndex < protocol.StatIndexStr || req.StatIndex > protocol.StatIndexWis {
			reject(fmt.Sprintf("índice de atributo inválido: %d (use 0..5)", req.StatIndex))
			return
		}

		amount := req.Amount
		if amount == 0 {
			amount = 1
		}
		if amount < 0 {
			reject("quantidade de pontos de atributo inválida")
			return
		}
		if pe.Char.BonusStats <= 0 || amount > pe.Char.BonusStats {
			reject("pontos de atributo insuficientes")
			return
		}

		prevStats := pe.Char.Stats
		prevBonus := pe.Char.BonusStats

		switch req.StatIndex {
		case protocol.StatIndexStr:
			pe.Char.Stats.Str += amount
		case protocol.StatIndexDex:
			pe.Char.Stats.Dex += amount
		case protocol.StatIndexInt:
			pe.Char.Stats.Int += amount
		case protocol.StatIndexVit:
			pe.Char.Stats.Vit += amount
		case protocol.StatIndexLuck:
			pe.Char.Stats.Luck += amount
		case protocol.StatIndexWis:
			pe.Char.Stats.Wis += amount
		}
		pe.Char.BonusStats -= amount
		r.syncPlayerDerivedLocked(pe)
		applyLearnedPassiveBonusesLocked(pe, r.gameData)

		if err := r.store.SaveCharacterProgress(pe.Char); err != nil {
			pe.Char.Stats = prevStats
			pe.Char.BonusStats = prevBonus
			r.syncPlayerDerivedLocked(pe)
			applyLearnedPassiveBonusesLocked(pe, r.gameData)
			reject(fmt.Sprintf("falha ao salvar atributos: %v", err))
			return
		}

		pe.Session.Send(protocol.TypePlayerStatsUpdate, seq, r.buildStatsUpdate(pe))
		if pe.PartyID > 0 && w != nil {
			go w.syncPartyMemberVitals(sess)
		}
	})
}

// handlePlayerAllocSkill validates skill_id in the classic catalog (vetoing Job4 > 20 / P2W),
// SkillPoints, max level, prerequisite skill, and level/class requirements, then persists ACID
// and emits player.stats_update with updated skills + SP.
func (w *World) handlePlayerAllocSkill(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PlayerAllocSkillReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypePlayerAllocSkill, "invalid_payload", "Requisição de skill inválida.")
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		return
	}

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}

		reject := func(msg string) {
			resp := r.buildStatsUpdate(pe)
			resp.OK = false
			resp.Error = msg
			pe.Session.Send(protocol.TypePlayerStatsUpdate, seq, resp)
		}

		if req.SkillID <= 0 {
			reject("skill inválida")
			return
		}
		sk, exists := r.gameData.GetSkill(req.SkillID)
		if !exists || sk == nil {
			reject(fmt.Sprintf("skill %d não encontrada", req.SkillID))
			return
		}
		if sk.ReqJob > 20 || (sk.ReqJob > 0 && r.gameData.IsExcludedJob(sk.ReqJob)) {
			reject("skill bloqueada pela política anti-P2W (Job4)")
			return
		}
		if !cqCanUseSkillJob(pe.Char, sk.ReqJob) {
			reject("classe incompatível com esta skill")
			return
		}

		curLvl := 0
		if pe.Char.Skills != nil {
			curLvl = pe.Char.Skills[req.SkillID]
		}
		maxLvl := sk.MaxLevel
		if maxLvl <= 0 {
			maxLvl = 1
		}
		if curLvl >= maxLvl {
			reject("skill já atingiu o nível máximo")
			return
		}

		// Validate classic skill tree prerequisite (when learning Lv 1).
		if curLvl == 0 {
			if prereq, hasPrereq := classicSkillPrereqs[req.SkillID]; hasPrereq && prereq.PrereqSkillID > 0 {
				prereqLvl := 0
				if pe.Char.Skills != nil {
					prereqLvl = pe.Char.Skills[prereq.PrereqSkillID]
				}
				if prereqLvl < prereq.MinLevel {
					reject(fmt.Sprintf("pré-requisito não atendido: aprenda a habilidade #%d (Nv.%d) primeiro", prereq.PrereqSkillID, prereq.MinLevel))
					return
				}
			}
		}

		nextLvl := curLvl + 1
		reqLvl := sk.RequiredLevel(nextLvl)
		if reqLvl <= 0 && curLvl == 0 {
			reqLvl = sk.RequiredLevel(1)
		}
		if reqLvl > 0 && pe.Char.Level < reqLvl {
			reject(fmt.Sprintf("nível mínimo %d necessário para aprender esta skill", reqLvl))
			return
		}

		spCost := sk.SPCost(nextLvl)
		if spCost <= 0 {
			spCost = 1
		}
		if pe.Char.SkillPoints <= 0 || pe.Char.SkillPoints < spCost {
			reject("pontos de skill (SP) insuficientes")
			return
		}

		if pe.Char.Skills == nil {
			pe.Char.Skills = make(map[int]int)
		}
		prevLvl, hadSkill := pe.Char.Skills[req.SkillID]
		prevSP := pe.Char.SkillPoints

		pe.Char.Skills[req.SkillID] = nextLvl
		pe.Char.SkillPoints -= spCost
		r.syncPlayerDerivedLocked(pe)
		applyLearnedPassiveBonusesLocked(pe, r.gameData)

		if err := r.store.SaveCharacterSkills(pe.Char.CharID, pe.Char.Skills); err != nil {
			if hadSkill {
				pe.Char.Skills[req.SkillID] = prevLvl
			} else {
				delete(pe.Char.Skills, req.SkillID)
			}
			pe.Char.SkillPoints = prevSP
			r.syncPlayerDerivedLocked(pe)
			applyLearnedPassiveBonusesLocked(pe, r.gameData)
			reject(fmt.Sprintf("falha ao salvar skill: %v", err))
			return
		}
		if err := r.store.SaveCharacterProgress(pe.Char); err != nil {
			if hadSkill {
				pe.Char.Skills[req.SkillID] = prevLvl
			} else {
				delete(pe.Char.Skills, req.SkillID)
			}
			pe.Char.SkillPoints = prevSP
			r.syncPlayerDerivedLocked(pe)
			applyLearnedPassiveBonusesLocked(pe, r.gameData)
			_ = r.store.SaveCharacterSkills(pe.Char.CharID, pe.Char.Skills)
			reject(fmt.Sprintf("falha ao salvar progresso da skill: %v", err))
			return
		}

		pe.Session.Send(protocol.TypePlayerStatsUpdate, seq, r.buildStatsUpdate(pe))
		if pe.PartyID > 0 && w != nil {
			go w.syncPartyMemberVitals(sess)
		}
	})
}

// handlePlayerRest toggles the canonical Rest buff (SID 41, accelerating regen to 5s HP / 8s MP)
// inside the MapRoom and emits player.buff_update. Movement/attack/skill/damage interrupt it via interruptRestLocked.
func (w *World) handlePlayerRest(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PlayerRestReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypePlayerRest, "invalid_payload", "Requisição de descanso inválida.")
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		return
	}

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			w.sendError(sess, protocol.TypePlayerRest, "player_dead", "Personagem derrotado não pode descansar.")
			return
		}

		now := time.Now()
		if req.Resting {
			var restBonus data.BuffBonus
			if sk, exists := r.gameData.GetSkill(data.RestBuffSkillID); exists && sk != nil {
				restBonus = sk.ToBuffBonus(1)
			}
			buff := ActiveBuff{
				SkillID:   data.RestBuffSkillID,
				Level:     1,
				Name:      "Rest",
				Bonus:     restBonus,
				AppliedAt: now,
			}
			action := cqUpsertBuffLocked(pe, buff)
			pe.IsSit = true
			pe.State = "sit"
			pe.VX = 0
			pe.VY = 0
			r.syncPlayerDerivedLocked(pe)
			applyLearnedPassiveBonusesLocked(pe, r.gameData)

			bs := protocol.BuffState{
				SkillID: data.RestBuffSkillID,
				Level:   1,
			}
			update := protocol.PlayerBuffUpdate{
				InGameID: pe.InGameID,
				Action:   action,
				Buff:     &bs,
				Buffs:    activeBuffsToProtocol(pe.Buffs, now),
			}
			pe.Session.Send(protocol.TypePlayerBuffUpdate, seq, update)
			r.broadcastExcept(pe.InGameID, protocol.TypePlayerBuffUpdate, update)
			return
		}

		pe.interruptRestLocked()
		if pe.State == "sit" {
			pe.State = "idle"
		}
		r.syncPlayerDerivedLocked(pe)
		applyLearnedPassiveBonusesLocked(pe, r.gameData)

		bs := protocol.BuffState{
			SkillID: data.RestBuffSkillID,
			Level:   1,
		}
		buffs := activeBuffsToProtocol(pe.Buffs, now)
		if buffs == nil {
			buffs = []protocol.BuffState{}
		}
		update := protocol.PlayerBuffUpdate{
			InGameID: pe.InGameID,
			Action:   "cancelled",
			Buff:     &bs,
			Buffs:    buffs,
		}
		pe.Session.Send(protocol.TypePlayerBuffUpdate, seq, update)
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerBuffUpdate, update)
	})
}

// handlePlayerRevive invokes World.RevivePlayer authoritatively (destination strictly from RespawnMapID,
// ignoring any client-supplied map_id) and emits player.revived + player.stats_update.
func (w *World) handlePlayerRevive(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PlayerReviveReq
	_ = json.Unmarshal(raw, &req)

	inGameID, _ := sess.InGameState()
	if inGameID <= 0 {
		return
	}

	destMapID, destX, destY, err := w.RevivePlayer(inGameID)
	if err != nil {
		sess.Send(protocol.TypePlayerRevived, seq, protocol.PlayerRevived{
			OK:       false,
			InGameID: inGameID,
			Error:    err.Error(),
		})
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		return
	}
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}
		pe.Session.Send(protocol.TypePlayerRevived, seq, protocol.PlayerRevived{
			OK:       true,
			InGameID: pe.InGameID,
			MapID:    destMapID,
			X:        destX,
			Y:        destY,
			HP:       pe.Char.HP,
			MaxHP:    pe.Char.MaxHP,
			MP:       pe.Char.MP,
			MaxMP:    pe.Char.MaxMP,
		})
		pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))
	})
}

// handlePlayerSkill executes an authoritative skill cast with strict InGameID anti-spoofing,
// learned skill (or starter class skill / Rest) & level verification, per-skill cooldown enforcement,
// MP/HP cost deduction, Rest interruption, single-target or AoE mob damage (calling killMobLocked
// on lethal hit), buff TTL application, healing, and room broadcast.
func (w *World) handlePlayerSkill(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PlayerSkill
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypePlayerSkill, "invalid_payload", "Requisição de skill inválida.")
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		return
	}

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}

		// Strict anti-spoofing: drop silently if client forges another player's InGameID (docs/21 §5.2/§5.5).
		if req.InGameID != 0 && req.InGameID != pe.InGameID {
			log.Printf("[map %d] anti-spoof: dropped player.skill from inGameID=%d claiming inGameID=%d",
				r.mapData.MapID, pe.InGameID, req.InGameID)
			return
		}

		reject := func(msg string) {
			pe.Session.Send(protocol.TypePlayerSkill, seq, protocol.PlayerSkill{
				InGameID:   pe.InGameID,
				SkillID:    req.SkillID,
				SkillLevel: req.SkillLevel,
				Facing:     pe.Facing,
				X:          pe.Char.X,
				Y:          pe.Char.Y,
				HP:         pe.Char.HP,
				MaxHP:      pe.Char.MaxHP,
				MP:         pe.Char.MP,
				MaxMP:      pe.Char.MaxMP,
				Error:      msg,
			})
		}

		if pe.Dead || pe.Char.HP <= 0 {
			reject("personagem derrotado não pode usar skills")
			return
		}

		sk, exists := r.gameData.GetSkill(req.SkillID)
		if !exists || sk == nil {
			reject("skill inexistente")
			return
		}
		if sk.ReqJob > 20 || (sk.ReqJob > 0 && r.gameData.IsExcludedJob(sk.ReqJob)) {
			reject("skill bloqueada pela política anti-P2W")
			return
		}
		if !cqCanUseSkillJob(pe.Char, sk.ReqJob) {
			reject("classe incompatível com esta skill")
			return
		}
		if sk.IsPassive {
			reject("skills passivas não podem ser conjuradas ativamente")
			return
		}

		learnedLvl := 0
		if pe.Char.Skills != nil {
			learnedLvl = pe.Char.Skills[req.SkillID]
		}
		isBasicAllowed := req.SkillID == data.RestBuffSkillID || req.SkillID == StarterClassSkillID(pe.Char.ClassID)
		if learnedLvl <= 0 {
			if !isBasicAllowed {
				reject("skill não aprendida")
				return
			}
			learnedLvl = 1
		}
		if req.SkillLevel > 0 && req.SkillLevel != learnedLvl {
			reject("nível da skill divergente do nível aprendido")
			return
		}
		skillLvl := learnedLvl

		now := time.Now()
		if pe.SkillCooldowns == nil {
			pe.SkillCooldowns = make(map[int]time.Time)
		}
		if cdUntil, hasCD := pe.SkillCooldowns[req.SkillID]; hasCD && now.Before(cdUntil) {
			reject("skill em recarga")
			return
		}

		mpCost := sk.MPCost(skillLvl)
		if mpCost < 0 {
			mpCost = 0
		}
		if mpCost > 0 && pe.Char.MP < mpCost {
			reject("MP insuficiente")
			return
		}

		hpCost := sk.HPCost(skillLvl)
		if hpCost < 0 {
			hpCost = 0
		}
		if hpCost > 0 && pe.Char.HP <= hpCost {
			reject("HP insuficiente")
			return
		}

		// Deduct resources and apply per-skill cooldown.
		pe.Char.MP -= mpCost
		if hpCost > 0 {
			pe.Char.HP -= hpCost
		}
		if cdSec := sk.CooldownSec(skillLvl); cdSec > 0 {
			pe.SkillCooldowns[req.SkillID] = now.Add(time.Duration(cdSec) * time.Second)
		}

		if req.SkillID != data.RestBuffSkillID {
			pe.interruptRestLocked()
		}
		if req.Facing == 1 || req.Facing == -1 {
			pe.Facing = req.Facing
		}

		profile := resolveSkillCombatProfile(sk, skillLvl)

		// 1. Direct healing effects (hp_recovery / mp_recovery).
		if hpHeal := int(sk.ScalingValue("hp_recovery", skillLvl)); hpHeal > 0 {
			pe.Char.HP += hpHeal
			if pe.Char.HP > pe.Char.MaxHP {
				pe.Char.HP = pe.Char.MaxHP
			}
		}
		if mpHeal := int(sk.ScalingValue("mp_recovery", skillLvl)); mpHeal > 0 {
			pe.Char.MP += mpHeal
			if pe.Char.MP > pe.Char.MaxMP {
				pe.Char.MP = pe.Char.MaxMP
			}
		}

		// 2. Buff with TTL (applied when buff-only, Rest, or skill has positive duration + buff effect).
		durSec := sk.DurationSec(skillLvl)
		if durSec <= 0 && profile.IsBuffOnly && profile.MinBuffSec > 0 {
			durSec = profile.MinBuffSec + (skillLvl-1)*2
		}
		if durSec > 0 {
			bonus := cqBuildEnrichedBuffBonus(sk, skillLvl)
			if profile.IsBuffOnly || req.SkillID == data.RestBuffSkillID || (req.TargetObjectID == 0 && cqHasBuffBonus(bonus)) {
				dur := time.Duration(durSec) * time.Second
				buff := ActiveBuff{
					SkillID:   sk.ID,
					Level:     skillLvl,
					Name:      sk.Name,
					Bonus:     bonus,
					AppliedAt: now,
					ExpiresAt: now.Add(dur),
				}
				action := cqUpsertBuffLocked(pe, buff)
				if sk.ID == data.RestBuffSkillID {
					pe.IsSit = true
					pe.State = "sit"
				}
				r.syncPlayerDerivedLocked(pe)
				applyLearnedPassiveBonusesLocked(pe, r.gameData)

				bs := protocol.BuffState{
					SkillID:     sk.ID,
					Level:       skillLvl,
					RemainingMs: dur.Milliseconds(),
					DurationMs:  dur.Milliseconds(),
				}
				r.broadcastAll(protocol.TypePlayerBuffUpdate, protocol.PlayerBuffUpdate{
					InGameID: pe.InGameID,
					Action:   action,
					Buff:     &bs,
					Buffs:    activeBuffsToProtocol(pe.Buffs, now),
				})
			}
		}

		// 3. Mob damage — single-target or AoE (authoritative server-side calculation).
		primaryTargetOID := req.TargetObjectID
		if !profile.IsBuffOnly {
			targets := cqSelectSkillTargetsLocked(r, pe, req.TargetObjectID, profile)
			if primaryTargetOID == 0 && len(targets) > 0 {
				primaryTargetOID = targets[0].ObjectID
			}
			for _, inst := range targets {
				if inst == nil || !inst.IsHostile || !inst.Alive {
					continue
				}
				pe.HitCount++
				dmg, isCrit := cqCalcSkillDamage(pe, sk, skillLvl)
				inst.HP -= dmg
				if inst.HP < 0 {
					inst.HP = 0
				}
				if inst.HP > 0 {
					inst.TargetInGameID = pe.InGameID
				}

				damaged := protocol.MobDamaged{
					ObjectID:         inst.ObjectID,
					MobID:            inst.NpcID,
					AttackerInGameID: pe.InGameID,
					Damage:           dmg,
					HP:               inst.HP,
					MaxHP:            inst.MaxHP,
					IsCrit:           isCrit,
				}
				pe.Session.Send(protocol.TypeMobDamaged, 0, damaged)
				r.broadcastExcept(pe.InGameID, protocol.TypeMobDamaged, damaged)

				if inst.HP == 0 {
					r.killMobLocked(inst, pe)
				}
			}
		}

		_ = r.store.SaveCharacterProgress(pe.Char)

		out := protocol.PlayerSkill{
			InGameID:       pe.InGameID,
			SkillID:        sk.ID,
			SkillLevel:     skillLvl,
			Facing:         pe.Facing,
			X:              pe.Char.X,
			Y:              pe.Char.Y,
			TargetObjectID: primaryTargetOID,
			TargetInGameID: req.TargetInGameID,
			HP:             pe.Char.HP,
			MaxHP:          pe.Char.MaxHP,
			MP:             pe.Char.MP,
			MaxMP:          pe.Char.MaxMP,
		}
		pe.Session.Send(protocol.TypePlayerSkill, seq, out)
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerSkill, out)
		pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))
	})
}

func cqSelectSkillTargetsLocked(r *MapRoom, pe *PlayerEntity, reqTargetOID int, prof skillCombatProfile) []*NPCInstance {
	maxTargets := prof.MaxTargets
	if maxTargets <= 0 {
		maxTargets = 1
	}
	rangePx := prof.RangePx
	if rangePx <= 0 {
		rangePx = 150
	}
	aoeRadius := prof.AoERadiusPx
	if aoeRadius <= 0 {
		aoeRadius = rangePx
	}

	selected := make([]*NPCInstance, 0, maxTargets)
	seen := make(map[int]struct{}, maxTargets)

	var anchorX, anchorY float64
	hasAnchor := false
	if reqTargetOID > 0 {
		if inst, ok := r.npcs[reqTargetOID]; ok && inst != nil && inst.IsHostile && inst.Alive {
			selected = append(selected, inst)
			seen[inst.ObjectID] = struct{}{}
			anchorX, anchorY = inst.X, inst.Y
			hasAnchor = true
		}
	}

	if len(selected) >= maxTargets {
		return selected
	}

	type cand struct {
		inst *NPCInstance
		dist float64
	}
	cands := make([]cand, 0, len(r.npcs))
	facing := float64(pe.Facing)
	if facing == 0 {
		facing = 1
	}

	for _, inst := range r.npcs {
		if inst == nil || !inst.IsHostile || !inst.Alive {
			continue
		}
		if _, dup := seen[inst.ObjectID]; dup {
			continue
		}
		if hasAnchor {
			dx := inst.X - anchorX
			dy := inst.Y - anchorY
			if math.Abs(dy) <= 130 && math.Abs(dx) <= aoeRadius {
				cands = append(cands, cand{inst: inst, dist: math.Hypot(dx, dy)})
			}
			continue
		}
		dx := inst.X - pe.Char.X
		dy := inst.Y - pe.Char.Y
		if math.Abs(dy) > 140 {
			continue
		}
		if prof.Radial {
			if math.Abs(dx) <= aoeRadius {
				cands = append(cands, cand{inst: inst, dist: math.Hypot(dx, dy)})
			}
		} else {
			fwd := dx * facing
			if fwd >= -36 && fwd <= rangePx {
				cands = append(cands, cand{inst: inst, dist: math.Hypot(dx, dy)})
			}
		}
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].dist == cands[j].dist {
			return cands[i].inst.ObjectID < cands[j].inst.ObjectID
		}
		return cands[i].dist < cands[j].dist
	})

	for _, c := range cands {
		if len(selected) >= maxTargets {
			break
		}
		selected = append(selected, c.inst)
	}
	return selected
}

func cqBuildEnrichedBuffBonus(sk *data.SkillDef, skillLvl int) data.BuffBonus {
	b := sk.ToBuffBonus(skillLvl)
	valPct := int(sk.ScalingValue("affected_value_pct", skillLvl))
	switch sk.ID {
	case 568: // Defesa (Guard)
		if b.PhysDef == 0 {
			b.PhysDef = 12 + skillLvl*4
		}
	case 569: // Fortalecer (Power Up)
		if b.Str == 0 {
			b.Str = 4 + skillLvl*2
		}
		if b.MaxHP == 0 {
			b.MaxHP = maxInt(25+skillLvl*10, valPct*3)
		}
	case 575: // Manto Mágico (Magic Shield)
		if b.PhysDef == 0 {
			b.PhysDef = 10 + skillLvl*3
		}
	case 578: // Sentido Mágico (Mind Break)
		if b.MaxMP == 0 {
			b.MaxMP = maxInt(30+skillLvl*12, valPct*3)
		}
	case 25: // Ocultação (Hide)
		if b.Evasion == 0 {
			b.Evasion = 15 + skillLvl*4
		}
	case 152: // Taxa Crítica Aumentada (Critical Boost)
		if b.Crit == 0 {
			b.Crit = 8 + skillLvl*3
		}
	case 591: // Passo para Trás (Backstep)
		if b.Evasion == 0 {
			b.Evasion = 18 + skillLvl*5
		}
	case 594: // Alma do Atirador de Elite (Soul of Order)
		if b.Dex == 0 {
			b.Dex = 4 + skillLvl*2
		}
		if b.Crit == 0 {
			b.Crit = 6 + skillLvl*2
		}
	}
	return b
}

func cqCanUseSkillJob(ch *store.Character, reqJob int) bool {
	if reqJob <= 0 {
		return true
	}
	if reqJob >= 21 {
		return false
	}
	job1 := data.ResolveJob1(ch.ClassID)
	switch {
	case reqJob <= 4:
		return job1 == reqJob
	case reqJob <= 12:
		return ch.Job2ID == reqJob
	default:
		return ch.Job3ID == reqJob
	}
}

func cqUpsertBuffLocked(pe *PlayerEntity, buff ActiveBuff) string {
	for i := range pe.Buffs {
		if pe.Buffs[i].SkillID == buff.SkillID {
			pe.Buffs[i] = buff
			return "refreshed"
		}
	}
	pe.Buffs = append(pe.Buffs, buff)
	return "applied"
}

func cqHasBuffBonus(b data.BuffBonus) bool {
	return b.Str != 0 || b.Dex != 0 || b.Int != 0 || b.Vit != 0 || b.Luck != 0 || b.Wis != 0 ||
		b.Melee != 0 || b.Ranged != 0 || b.MagicPower != 0 || b.Hit != 0 || b.Evasion != 0 ||
		b.Crit != 0 || b.PhysDef != 0 || b.MaxHP != 0 || b.MaxMP != 0 || b.ElemDmg != 0 ||
		b.ElemDef != 0 || b.HPRegenFlat != 0 || b.MPRegenFlat != 0 || b.HPRegenPct != 0 ||
		b.MPRegenPct != 0 || b.Speed != 0 || b.Jump != 0
}

func cqCalcSkillDamage(pe *PlayerEntity, sk *data.SkillDef, skillLvl int) (int, bool) {
	derived := pe.Derived
	if derived.MaxHP == 0 {
		derived = data.CalculateDerivedStats(pe.Char.ClassID, pe.Char.Level, pe.Char.Stats, collectEquipBonuses(pe.Char, pe.gameData), pe.collectBuffBonuses())
		pe.Derived = derived
	}

	// Determine primary offensive stat (magic/elemental vs ranged vs melee).
	magicPct := maxInt(
		sk.MagicDmgPct(skillLvl),
		int(sk.ScalingValue("fire_dmg_pct3", skillLvl)),
		int(sk.ScalingValue("water_dmg_pct3", skillLvl)),
		int(sk.ScalingValue("holy_dmg_pct3", skillLvl)),
		int(sk.ScalingValue("dark_dmg_pct3", skillLvl)),
		int(sk.ScalingValue("fire_dmg_pct2", skillLvl)),
		int(sk.ScalingValue("water_dmg_pct2", skillLvl)),
		int(sk.ScalingValue("holy_dmg_pct2", skillLvl)),
		int(sk.ScalingValue("dark_dmg_pct2", skillLvl)),
		int(sk.ScalingValue("fire_dmg_pct1", skillLvl)),
		int(sk.ScalingValue("water_dmg_pct1", skillLvl)),
		int(sk.ScalingValue("holy_dmg_pct1", skillLvl)),
		int(sk.ScalingValue("dark_dmg_pct1", skillLvl)),
	)
	physPct := maxInt(
		sk.AttackPowerPct(skillLvl),
		int(sk.ScalingValue("attack_power2", skillLvl)),
		sk.AttackPower1(skillLvl),
	)

	var baseOffense int
	job1 := data.ResolveJob1(pe.Char.ClassID)
	switch {
	case magicPct > 0 && physPct == 0:
		baseOffense = derived.MagicPower + derived.ElemDmg
	case job1 == 2:
		baseOffense = derived.MagicPower
	case job1 == 4:
		baseOffense = derived.Ranged
	default:
		baseOffense = derived.Melee
	}

	baseDmg := 10 + baseOffense
	if baseDmg < 1 {
		baseDmg = 1
	}

	scalePct := maxInt(physPct, magicPct)
	dmg := baseDmg
	if scalePct >= 100 {
		dmg = (baseDmg * scalePct) / 100
	} else if scalePct > 0 {
		dmg = baseDmg + (baseDmg*scalePct)/100
	}
	if dmg < baseDmg {
		dmg = baseDmg
	}

	isCrit := pe.HitCount%5 == 0
	if isCrit {
		dmg = (dmg * 3) / 2
	}
	return dmg, isCrit
}

func maxInt(vals ...int) int {
	best := 0
	for _, v := range vals {
		if v > best {
			best = v
		}
	}
	return best
}
