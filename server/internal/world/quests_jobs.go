package world

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	cqMaxEquipBagSlots = 100
	cqMaxEtcBagSlots   = 100
)

// initCombatQuestHooks registers the canonical multi-objective quest kill hook on World.
func (w *World) initCombatQuestHooks() {
	if w == nil {
		return
	}
	w.setQuestKillHook(w.onMobKilledForQuests)
}

// handleQuestAcceptV2 accepts either a tutorial quest (preserving 100% v1.0.0 Godot compatibility)
// or any canonical quest from shared/data/quests_subsct.json (validating AvailableLevel and QuestIDCondition).
func (w *World) handleQuestAcceptV2(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.QuestAcceptReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypeQuestAccept, "invalid_payload", "Requisição de quest inválida.")
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		return
	}

	// Preserve 100% compatibility with v1.0.0 tutorial quests (npcs_tutorial.json: 1, 2, 4, etc.).
	if _, isTutorial := w.gameData.Quests[req.QuestID]; isTutorial {
		inGameID, _ := sess.InGameState()
		room.HandleQuestAccept(inGameID, seq, req)
		return
	}

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}
		if pe.Char.Quests == nil {
			pe.Char.Quests = make(map[int]*store.StoredQuest)
		}

		reject := func(status, msg string) {
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        req.QuestID,
				Status:         status,
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				Error:          msg,
			})
		}

		cq, exists := r.gameData.GetQuest(req.QuestID)
		if !exists || cq == nil {
			reject("available", fmt.Sprintf("quest %d não encontrada", req.QuestID))
			return
		}

		if req.NpcID > 0 && cq.FromNPCID > 0 && cq.FromNPCID != req.NpcID {
			reject("available", "NPC incorreto para aceitar esta quest")
			return
		}

		if sq, already := pe.Char.Quests[req.QuestID]; already {
			if sq.Status == "completed" {
				reject("completed", "quest já concluída")
				return
			}
			now := time.Now()
			limitSec := cqTimeLimitSec(cq)
			objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        cq.ID,
				Name:           cq.Name,
				Status:         sq.Status,
				Progress:       prog,
				Required:       reqTotal,
				Objectives:     objs,
				IsDelivery:     cq.DeliveryQuest,
				IsMission:      cq.PortalID > 0,
				MissionMapID:   cq.PortalID,
				TimeLimitSec:   limitSec,
				ExpiresAtMs:    sq.ExpiresAtMs,
				RemainingSec:   cqRemainingSec(sq.ExpiresAtMs, now),
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
			})
			return
		}

		if cq.AvailableLevel > 0 && pe.Char.Level < cq.AvailableLevel {
			reject("available", fmt.Sprintf("nível mínimo %d necessário para aceitar esta quest", cq.AvailableLevel))
			return
		}

		if cq.QuestIDCondition > 0 {
			prereq, has := pe.Char.Quests[cq.QuestIDCondition]
			if !has || prereq.Status != "completed" {
				reject("available", fmt.Sprintf("quest pré-requisito %d não concluída", cq.QuestIDCondition))
				return
			}
		}

		backup := pe.Char.Clone()

		objectives := make(map[string]int)
		for _, m := range cq.MonstersRequired {
			if m.MobID > 0 && m.Count > 0 {
				objectives[cqMobObjKey(m.MobID)] = 0
			}
		}
		for _, it := range cq.ItemsRequired {
			if it.ItemID > 0 && it.Count > 0 {
				have := cqCountCharItem(pe.Char, it.ItemID)
				if have > it.Count {
					have = it.Count
				}
				objectives[cqItemObjKey(it.ItemID)] = have
			}
		}

		// Delivery quests grant the delivery item on accept (unless excluded by anti-P2W).
		var grantedDelivery []protocol.ItemStack
		if cq.DeliveryQuest && cq.DeliverItemID > 0 && !r.gameData.IsExcludedItem(cq.DeliverItemID) {
			deliveryStack := protocol.ItemStack{ItemID: cq.DeliverItemID, Amount: 1}
			if !cqCanFitItemChanges(pe.Char, nil, []protocol.ItemStack{deliveryStack}, r.gameData) {
				reject("available", "espaço insuficiente no inventário para item de entrega")
				return
			}
			if err := cqApplyItemChanges(pe.Char, nil, []protocol.ItemStack{deliveryStack}, r.gameData); err != nil {
				pe.Char = backup
				reject("available", err.Error())
				return
			}
			objectives[cqDeliverObjKey(cq.DeliverItemID)] = 1
			grantedDelivery = append(grantedDelivery, deliveryStack)
		}

		now := time.Now()
		limitSec := cqTimeLimitSec(cq)
		var expiresAtMs int64
		if limitSec > 0 {
			expiresAtMs = now.Add(time.Duration(limitSec) * time.Second).UnixMilli()
		}
		sq := &store.StoredQuest{
			QuestID:     cq.ID,
			Status:      "active",
			Objectives:  objectives,
			ExpiresAtMs: expiresAtMs,
		}
		objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
		sq.Progress = prog
		pe.Char.Quests[cq.ID] = sq

		if err := r.store.SaveCharacter(pe.Char); err != nil {
			pe.Char = backup
			r.syncPlayerDerivedLocked(pe)
			reject("available", fmt.Sprintf("falha ao salvar quest: %v", err))
			return
		}
		if len(grantedDelivery) > 0 {
			if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
				pe.Char.Items = reloaded.Items
				pe.Char.SyncLegacyViews()
			}
		}

		pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
			QuestID:        cq.ID,
			Name:           cq.Name,
			Status:         sq.Status,
			Progress:       prog,
			Required:       reqTotal,
			Objectives:     objs,
			IsDelivery:     cq.DeliveryQuest,
			IsMission:      cq.PortalID > 0,
			MissionMapID:   cq.PortalID,
			TimeLimitSec:   limitSec,
			ExpiresAtMs:    expiresAtMs,
			RemainingSec:   cqRemainingSec(expiresAtMs, now),
			RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
		})
		if len(grantedDelivery) > 0 {
			invResp := r.buildInventoryUpdate(pe.Char)
			invResp.Reason = "quest_accept_delivery"
			invResp.GrantedItems = grantedDelivery
			pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
		}
	})
}

// handleQuestAbandon cancels an active quest (never completed quests), persists ACID, and sends quest.state.
func (w *World) handleQuestAbandon(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.QuestAbandonReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypeQuestAbandon, "invalid_payload", "Requisição de abandono de quest inválida.")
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

		sq, has := pe.Char.Quests[req.QuestID]
		if !has || sq == nil {
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        req.QuestID,
				Status:         "available",
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				Error:          "quest não está ativa",
			})
			return
		}
		if sq.Status == "completed" {
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        req.QuestID,
				Status:         "completed",
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				Error:          "não é possível abandonar uma quest concluída",
			})
			return
		}

		backup := pe.Char.Clone()
		delete(pe.Char.Quests, req.QuestID)

		var (
			name            string
			isDelivery      bool
			isMission       bool
			missionMapID    int
			timeLimitSec    int
			removedDelivery bool
		)
		if qdef, ok := r.gameData.Quests[req.QuestID]; ok && qdef != nil {
			name = qdef.NamePTBR
		} else if cq, ok := r.gameData.GetQuest(req.QuestID); ok && cq != nil {
			name = cq.Name
			isDelivery = cq.DeliveryQuest
			isMission = cq.PortalID > 0
			missionMapID = cq.PortalID
			timeLimitSec = cqTimeLimitSec(cq)
			removedDelivery = cqRemoveDeliveryItemLocked(pe.Char, r.gameData, cq)
		}

		if err := r.store.SaveCharacter(pe.Char); err != nil {
			pe.Char = backup
			r.syncPlayerDerivedLocked(pe)
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        req.QuestID,
				Status:         sq.Status,
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				Error:          fmt.Sprintf("falha ao abandonar quest: %v", err),
			})
			return
		}
		if removedDelivery {
			if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
				pe.Char.Items = reloaded.Items
				pe.Char.SyncLegacyViews()
			}
		}

		pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
			QuestID:        req.QuestID,
			Name:           name,
			Status:         "abandoned",
			Progress:       0,
			Required:       0,
			IsDelivery:     isDelivery,
			IsMission:      isMission,
			MissionMapID:   missionMapID,
			TimeLimitSec:   timeLimitSec,
			RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
		})
		if removedDelivery {
			invResp := r.buildInventoryUpdate(pe.Char)
			invResp.Reason = "quest_abandon_delivery"
			pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
		}
	})
}

// handleQuestCompleteV2 completes either a tutorial quest (preserving 100% Godot v1.0.0 compatibility)
// or a canonical multi-objective quest with strict status == "active" anti-dupe guard, ChoiceIndex validation,
// pre-flight inventory space check, anti-P2W reward filtering, and ACID persistence.
func (w *World) handleQuestCompleteV2(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.QuestCompleteReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypeQuestComplete, "invalid_payload", "Requisição de conclusão de quest inválida.")
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		return
	}

	// Tutorial quests (1, 2, 4, etc. in npcs_tutorial.json): preserve 100% compatibility
	// while ensuring normalized Items + Inventory stay synchronized and sending inventory/stats updates.
	if qdef, isTutorial := w.gameData.Quests[req.QuestID]; isTutorial {
		room.runLocked(func(r *MapRoom) {
			pe, ok := r.getPlayerBySession(sess)
			if !ok || pe.Char == nil {
				return
			}
			if req.NpcID > 0 && qdef.TurninNpcID != req.NpcID {
				return
			}
			if !r.hasNPC(qdef.TurninNpcID) {
				return
			}
			sq, has := pe.Char.Quests[req.QuestID]
			if !has || sq == nil || sq.Status != "active" {
				return
			}
			required := qdef.Objective.RequiredCount
			if required <= 0 {
				required = 1
			}
			curProgress := effectiveTutorialQuestProgress(qdef, sq, pe.Char)
			if qdef.Objective.Type != "talk" && qdef.Objective.Type != "tutorial_confirm" && curProgress < required {
				pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
					QuestID:        qdef.QuestID,
					Name:           qdef.NamePTBR,
					Status:         sq.Status,
					Progress:       curProgress,
					Required:       required,
					RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				})
				return
			}

			var consumeStacks []protocol.ItemStack
			if qdef.Objective.Type == "collect_item" && qdef.Objective.ItemID > 0 {
				consumeStacks = append(consumeStacks, protocol.ItemStack{
					ItemID: qdef.Objective.ItemID,
					Amount: required,
				})
			}

			var rewardStacks []protocol.ItemStack
			for _, it := range qdef.Rewards.Items {
				if r.gameData != nil && r.gameData.IsExcludedItem(it.ItemID) {
					log.Printf("[map %d] anti-p2w: skipped excluded reward item %d in quest %d", r.mapData.MapID, it.ItemID, qdef.QuestID)
					continue
				}
				if it.ItemID > 0 && it.Amount > 0 {
					rewardStacks = append(rewardStacks, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount})
				}
			}

			if (len(consumeStacks) > 0 || len(rewardStacks) > 0) && !cqCanFitItemChanges(pe.Char, consumeStacks, rewardStacks, r.gameData) {
				pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
					QuestID:        qdef.QuestID,
					Name:           qdef.NamePTBR,
					Status:         sq.Status,
					Progress:       sq.Progress,
					Required:       required,
					RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
					Error:          "espaço insuficiente no inventário",
				})
				return
			}

			backup := pe.Char.Clone()
			sq.Status = "completed"
			sq.Progress = required

			if len(consumeStacks) > 0 || len(rewardStacks) > 0 {
				if err := cqApplyItemChanges(pe.Char, consumeStacks, rewardStacks, r.gameData); err != nil {
					pe.Char = backup
					r.syncPlayerDerivedLocked(pe)
					pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
						QuestID:        qdef.QuestID,
						Name:           qdef.NamePTBR,
						Status:         "active",
						Progress:       backup.Quests[req.QuestID].Progress,
						Required:       required,
						RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
						Error:          err.Error(),
					})
					return
				}
			}
			pe.Char.Zed = cqAddZedClamped(pe.Char.Zed, qdef.Rewards.Zed)
			leveledUp := applyExp(pe, qdef.Rewards.Exp)

			if err := r.store.SaveCharacter(pe.Char); err != nil {
				pe.Char = backup
				r.syncPlayerDerivedLocked(pe)
				return
			}
			if len(consumeStacks) > 0 || len(rewardStacks) > 0 {
				if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
					pe.Char.Items = reloaded.Items
					pe.Char.SyncLegacyViews()
				}
			}

			grantedOut := rewardStacks
			if grantedOut == nil {
				grantedOut = []protocol.ItemStack{}
			}
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:  qdef.QuestID,
				Name:     qdef.NamePTBR,
				Status:   "completed",
				Progress: required,
				Required: required,
				RewardsGranted: protocol.RewardsGranted{
					Zed:   qdef.Rewards.Zed,
					Exp:   qdef.Rewards.Exp,
					Items: grantedOut,
				},
			})
			if qdef.Rewards.Exp > 0 || qdef.Rewards.Zed > 0 {
				pe.Session.Send(protocol.TypePlayerExp, 0, protocol.PlayerExp{
					Gained:    qdef.Rewards.Exp,
					Exp:       pe.Char.Exp,
					MaxExp:    pe.Char.MaxExp,
					Level:     pe.Char.Level,
					LeveledUp: leveledUp,
					Zed:       pe.Char.Zed,
				})
			}
			if len(consumeStacks) > 0 || len(rewardStacks) > 0 {
				invResp := r.buildInventoryUpdate(pe.Char)
				invResp.Reason = "quest_complete"
				invResp.GrantedItems = grantedOut
				pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
			}
			pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))
		})
		return
	}

	// Canonical multi-objective quests (quests_subsct.json + mission_gifts.json).
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}

		reject := func(status, name, msg string) {
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        req.QuestID,
				Name:           name,
				Status:         status,
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				Error:          msg,
			})
		}

		cq, exists := r.gameData.GetQuest(req.QuestID)
		if !exists || cq == nil {
			reject("available", "", fmt.Sprintf("quest %d não encontrada", req.QuestID))
			return
		}

		if req.NpcID > 0 && cq.ToNPCID > 0 && cq.ToNPCID != req.NpcID {
			reject("active", cq.Name, "NPC incorreto para concluir esta quest")
			return
		}

		// Strict anti-dupe guard: quest MUST exist and have status == "active".
		sq, has := pe.Char.Quests[req.QuestID]
		if !has || sq == nil {
			reject("available", cq.Name, "quest não foi aceita")
			return
		}
		if sq.Status != "active" {
			reject(sq.Status, cq.Name, "quest não está ativa para entrega")
			return
		}
		if sq.ExpiresAtMs > 0 && time.Now().UnixMilli() >= sq.ExpiresAtMs {
			backupExp := pe.Char.Clone()
			delete(pe.Char.Quests, cq.ID)
			removedDel := cqRemoveDeliveryItemLocked(pe.Char, r.gameData, cq)
			if err := r.store.SaveCharacter(pe.Char); err != nil {
				pe.Char = backupExp
				r.syncPlayerDerivedLocked(pe)
			} else if removedDel {
				if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
					pe.Char.Items = reloaded.Items
					pe.Char.SyncLegacyViews()
				}
				invResp := r.buildInventoryUpdate(pe.Char)
				invResp.Reason = "quest_expired_delivery"
				pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
			}
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        cq.ID,
				Name:           cq.Name,
				Status:         "abandoned",
				IsDelivery:     cq.DeliveryQuest,
				IsMission:      cq.PortalID > 0,
				MissionMapID:   cq.PortalID,
				TimeLimitSec:   cqTimeLimitSec(cq),
				Expired:        true,
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				Error:          "tempo da missão esgotado",
			})
			return
		}

		// Verify all mob kill objectives.
		for _, m := range cq.MonstersRequired {
			if m.MobID <= 0 || m.Count <= 0 {
				continue
			}
			cur := 0
			if sq.Objectives != nil {
				cur = sq.Objectives[cqMobObjKey(m.MobID)]
			}
			if cur < m.Count {
				objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
				pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
					QuestID:        cq.ID,
					Name:           cq.Name,
					Status:         sq.Status,
					Progress:       prog,
					Required:       reqTotal,
					Objectives:     objs,
					RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
					Error:          "objetivos de caça ainda não concluídos",
				})
				return
			}
		}

		// Verify all item collection objectives and delivery item.
		var itemsToConsume []protocol.ItemStack
		for _, it := range cq.ItemsRequired {
			if it.ItemID <= 0 || it.Count <= 0 {
				continue
			}
			if cqCountCharItem(pe.Char, it.ItemID) < it.Count {
				objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
				pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
					QuestID:        cq.ID,
					Name:           cq.Name,
					Status:         sq.Status,
					Progress:       prog,
					Required:       reqTotal,
					Objectives:     objs,
					RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
					Error:          "itens necessários para a quest insuficientes",
				})
				return
			}
			itemsToConsume = append(itemsToConsume, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Count})
		}
		if cq.DeliveryQuest && cq.DeliverItemID > 0 && !r.gameData.IsExcludedItem(cq.DeliverItemID) {
			if cqCountCharItem(pe.Char, cq.DeliverItemID) < 1 {
				objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
				pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
					QuestID:        cq.ID,
					Name:           cq.Name,
					Status:         sq.Status,
					Progress:       prog,
					Required:       reqTotal,
					Objectives:     objs,
					RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
					Error:          "item de entrega obrigatório ausente",
				})
				return
			}
			itemsToConsume = append(itemsToConsume, protocol.ItemStack{ItemID: cq.DeliverItemID, Amount: 1})
		}

		// Resolve rewards from MissionGiftData (preferred) or quest rewards fallback, enforcing anti-P2W veto.
		rewardZed, rewardExp, fixedItems, chooseItems := cqResolveQuestRewards(r.gameData, cq)
		var itemsToGrant []protocol.ItemStack
		itemsToGrant = append(itemsToGrant, fixedItems...)

		if len(chooseItems) > 0 {
			choiceIdx := req.ResolvedChoiceIndex()
			if choiceIdx < 0 || choiceIdx >= len(chooseItems) {
				reject("active", cq.Name, fmt.Sprintf("índice de escolha de recompensa inválido: %d", choiceIdx))
				return
			}
			itemsToGrant = append(itemsToGrant, chooseItems[choiceIdx])
		}

		// Pre-flight inventory space check BEFORE mutating character state or granting anything.
		if !cqCanFitItemChanges(pe.Char, itemsToConsume, itemsToGrant, r.gameData) {
			reject("active", cq.Name, "espaço insuficiente no inventário para receber as recompensas")
			return
		}

		backup := pe.Char.Clone()

		if err := cqApplyItemChanges(pe.Char, itemsToConsume, itemsToGrant, r.gameData); err != nil {
			pe.Char = backup
			r.syncPlayerDerivedLocked(pe)
			reject("active", cq.Name, err.Error())
			return
		}

		objs, _, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
		for i := range objs {
			objs[i].Current = objs[i].Required
		}
		sq.Status = "completed"
		sq.Progress = reqTotal
		sq.ExpiresAtMs = 0

		pe.Char.Zed = cqAddZedClamped(pe.Char.Zed, rewardZed)
		leveledUp := applyExp(pe, rewardExp)

		if err := r.store.SaveCharacter(pe.Char); err != nil {
			pe.Char = backup
			r.syncPlayerDerivedLocked(pe)
			reject("active", cq.Name, fmt.Sprintf("falha ao salvar conclusão da quest: %v", err))
			return
		}
		if len(itemsToConsume) > 0 || len(itemsToGrant) > 0 {
			if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
				pe.Char.Items = reloaded.Items
				pe.Char.SyncLegacyViews()
			}
		}

		grantedOut := itemsToGrant
		if grantedOut == nil {
			grantedOut = []protocol.ItemStack{}
		}
		pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
			QuestID:    cq.ID,
			Name:       cq.Name,
			Status:     "completed",
			Progress:   reqTotal,
			Required:   reqTotal,
			Objectives: objs,
			RewardsGranted: protocol.RewardsGranted{
				Zed:   rewardZed,
				Exp:   rewardExp,
				Items: grantedOut,
			},
		})

		invResp := r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "quest_complete"
		invResp.GrantedItems = grantedOut
		pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
		pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))

		if rewardExp > 0 || rewardZed > 0 {
			pe.Session.Send(protocol.TypePlayerExp, 0, protocol.PlayerExp{
				Gained:    rewardExp,
				Exp:       pe.Char.Exp,
				MaxExp:    pe.Char.MaxExp,
				Level:     pe.Char.Level,
				LeveledUp: leveledUp,
				Zed:       pe.Char.Zed,
			})
		}
	})
}

// onMobKilledForQuests is invoked by MapRoom.killMobLocked (on the room goroutine)
// to update multi-objective canonical quests targeting the killed mob.
func (w *World) onMobKilledForQuests(r *MapRoom, killer *PlayerEntity, mob *NPCInstance) {
	if r == nil || killer == nil || killer.Char == nil || mob == nil || r.gameData == nil {
		return
	}

	var updated []protocol.QuestStateResp
	for qid, sq := range killer.Char.Quests {
		if sq == nil || sq.Status != "active" {
			continue
		}
		// Skip tutorial quests already incremented by MapRoom.killMobLocked.
		if _, isTutorial := r.gameData.Quests[qid]; isTutorial {
			continue
		}
		cq, ok := r.gameData.GetQuest(qid)
		if !ok || cq == nil || len(cq.MonstersRequired) == 0 {
			continue
		}

		changed := false
		for _, m := range cq.MonstersRequired {
			if m.MobID != mob.NpcID || m.Count <= 0 {
				continue
			}
			if sq.Objectives == nil {
				sq.Objectives = make(map[string]int)
			}
			key := cqMobObjKey(m.MobID)
			if sq.Objectives[key] < m.Count {
				sq.Objectives[key]++
				changed = true
			}
		}

		if changed {
			objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, killer.Char)
			sq.Progress = prog
			updated = append(updated, protocol.QuestStateResp{
				QuestID:        cq.ID,
				Name:           cq.Name,
				Status:         sq.Status,
				Progress:       prog,
				Required:       reqTotal,
				Objectives:     objs,
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
			})
		}
	}

	if len(updated) > 0 {
		sort.Slice(updated, func(i, j int) bool { return updated[i].QuestID < updated[j].QuestID })
		_ = r.store.SaveCharacter(killer.Char)
		for _, qs := range updated {
			killer.Session.Send(protocol.TypeQuestState, 0, qs)
		}
	}
}

// buildCuratedQuestObjectives produces a single-element QuestObjectiveProgress slice with a
// resolved target_name for curated tutorial/Elgale quests (kill_mob, collect_item, talk).
func buildCuratedQuestObjectives(gd *data.GameData, qdef *data.QuestDef, current, required int) []protocol.QuestObjectiveProgress {
	if qdef == nil {
		return nil
	}
	if required <= 0 {
		required = 1
	}
	if current > required {
		current = required
	}
	switch qdef.Objective.Type {
	case "kill_mob":
		name := qdef.Objective.TargetNamePTBR
		if name == "" {
			name = cqResolveObjectiveName(gd, "mob", qdef.Objective.MobID)
		}
		return []protocol.QuestObjectiveProgress{{
			Kind:       "mob",
			TargetID:   qdef.Objective.MobID,
			TargetName: name,
			Current:    current,
			Required:   required,
		}}
	case "collect_item":
		name := qdef.Objective.TargetNamePTBR
		if name == "" {
			name = cqResolveObjectiveName(gd, "item", qdef.Objective.ItemID)
		}
		return []protocol.QuestObjectiveProgress{{
			Kind:       "item",
			TargetID:   qdef.Objective.ItemID,
			TargetName: name,
			Current:    current,
			Required:   required,
		}}
	default:
		targetNPC := qdef.Objective.NpcID
		if targetNPC <= 0 {
			targetNPC = qdef.TurninNpcID
		}
		name := qdef.Objective.TargetNamePTBR
		if name == "" {
			name = cqResolveObjectiveName(gd, "talk", targetNPC)
		}
		return []protocol.QuestObjectiveProgress{{
			Kind:       "talk",
			TargetID:   targetNPC,
			TargetName: name,
			Current:    current,
			Required:   required,
		}}
	}
}

// collectQuestItemUpdatesLocked checks all active quests on pe after gaining one or more items
// (drop pickup, mining gather, shop purchase), updates stored objective progress, persists ACID
// when changed, and returns sorted QuestStateResp packets carrying objectives[].target_name.
func collectQuestItemUpdatesLocked(r *MapRoom, pe *PlayerEntity, itemIDs ...int) []protocol.QuestStateResp {
	if r == nil || pe == nil || pe.Char == nil || r.gameData == nil || len(pe.Char.Quests) == 0 || len(itemIDs) == 0 {
		return nil
	}
	gained := make(map[int]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		if id > 0 {
			gained[id] = struct{}{}
		}
	}
	if len(gained) == 0 {
		return nil
	}

	now := time.Now()
	var updates []protocol.QuestStateResp
	for qid, sq := range pe.Char.Quests {
		if sq == nil || sq.Status != "active" {
			continue
		}
		if qdef, ok := r.gameData.Quests[qid]; ok && qdef != nil {
			if qdef.Objective.Type != "collect_item" {
				continue
			}
			if _, hit := gained[qdef.Objective.ItemID]; !hit {
				continue
			}
			req := qdef.Objective.RequiredCount
			if req <= 0 {
				req = 1
			}
			cur := effectiveTutorialQuestProgress(qdef, sq, pe.Char)
			if cur != sq.Progress {
				sq.Progress = cur
				updates = append(updates, protocol.QuestStateResp{
					QuestID:        qdef.QuestID,
					Name:           qdef.NamePTBR,
					Status:         sq.Status,
					Progress:       cur,
					Required:       req,
					Objectives:     buildCuratedQuestObjectives(r.gameData, qdef, cur, req),
					RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
				})
			}
			continue
		}

		cq, ok := r.gameData.GetQuest(qid)
		if !ok || cq == nil || len(cq.ItemsRequired) == 0 {
			continue
		}
		matched := false
		changed := false
		for _, it := range cq.ItemsRequired {
			if _, hit := gained[it.ItemID]; !hit || it.Count <= 0 {
				continue
			}
			matched = true
			if sq.Objectives == nil {
				sq.Objectives = make(map[string]int)
			}
			cur := cqCountCharItem(pe.Char, it.ItemID)
			if cur > it.Count {
				cur = it.Count
			}
			key := cqItemObjKey(it.ItemID)
			if sq.Objectives[key] != cur {
				sq.Objectives[key] = cur
				changed = true
			}
		}
		if matched && changed {
			objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
			sq.Progress = prog
			updates = append(updates, protocol.QuestStateResp{
				QuestID:        cq.ID,
				Name:           cq.Name,
				Status:         sq.Status,
				Progress:       prog,
				Required:       reqTotal,
				Objectives:     objs,
				IsDelivery:     cq.DeliveryQuest,
				IsMission:      cq.PortalID > 0,
				MissionMapID:   cq.PortalID,
				TimeLimitSec:   cqTimeLimitSec(cq),
				ExpiresAtMs:    sq.ExpiresAtMs,
				RemainingSec:   cqRemainingSec(sq.ExpiresAtMs, now),
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
			})
		}
	}

	if len(updates) > 0 {
		sort.Slice(updates, func(i, j int) bool { return updates[i].QuestID < updates[j].QuestID })
		_ = r.store.SaveCharacter(pe.Char)
	}
	return updates
}

// handleJobChange validates classic Job1 -> Job2 (Lv30) -> Job3 (Lv60) transitions strictly via
// gd.CanChangeJob (blocking Job4 21..28), persists ACID, and emits job.changed + player.stats_update.
func (w *World) handleJobChange(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.JobChangeReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypeJobChange, "invalid_payload", "Requisição de mudança de classe inválida.")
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
			curTier := pe.Char.JobTier
			if curTier <= 0 {
				curTier = 1
			}
			pe.Session.Send(protocol.TypeJobChanged, seq, protocol.JobChangedResp{
				OK:       false,
				InGameID: pe.InGameID,
				ClassID:  pe.Char.ClassID,
				JobTier:  curTier,
				JobID:    effectiveJobID(pe.Char),
				Error:    msg,
			})
		}

		// Anti-P2W hard block on Job4 (tier >= 4 or job_id >= 21).
		if req.TargetTier >= 4 || req.TargetJobID >= 21 || r.gameData.IsExcludedJob(req.TargetJobID) {
			reject("Job4 (fourthjob) é proibido pela política anti-P2W")
			return
		}

		completed := make(map[int]bool, len(pe.Char.Quests))
		for qid, sq := range pe.Char.Quests {
			if sq != nil && sq.Status == "completed" {
				completed[qid] = true
			}
		}

		curTier := pe.Char.JobTier
		if curTier <= 0 {
			curTier = 1
		}
		job1 := data.ResolveJob1(pe.Char.ClassID)
		nextTier, allowed, reason := r.gameData.CanChangeJob(
			job1,
			curTier,
			pe.Char.Job2ID,
			pe.Char.Job3ID,
			pe.Char.Level,
			req.TargetJobID,
			completed,
		)
		if !allowed {
			reject(reason)
			return
		}
		if req.TargetTier > 0 && req.TargetTier != nextTier {
			reject(fmt.Sprintf("tier alvo %d incompatível com a classe %d (tier %d)", req.TargetTier, req.TargetJobID, nextTier))
			return
		}

		prevTier := pe.Char.JobTier
		prevJob2 := pe.Char.Job2ID
		prevJob3 := pe.Char.Job3ID

		pe.Char.JobTier = nextTier
		if nextTier == 2 {
			pe.Char.Job2ID = req.TargetJobID
		} else if nextTier == 3 {
			pe.Char.Job3ID = req.TargetJobID
		}
		r.syncPlayerDerivedLocked(pe)

		if err := r.store.SaveCharacter(pe.Char); err != nil {
			pe.Char.JobTier = prevTier
			pe.Char.Job2ID = prevJob2
			pe.Char.Job3ID = prevJob3
			r.syncPlayerDerivedLocked(pe)
			reject(fmt.Sprintf("falha ao salvar mudança de classe: %v", err))
			return
		}

		jobName := cqResolveJobName(r.gameData, req.TargetJobID)
		pe.Session.Send(protocol.TypeJobChanged, seq, protocol.JobChangedResp{
			OK:       true,
			InGameID: pe.InGameID,
			ClassID:  pe.Char.ClassID,
			JobTier:  pe.Char.JobTier,
			JobID:    effectiveJobID(pe.Char),
			JobName:  jobName,
		})
		pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))
	})
}

// handlePTMissionAccept accepts a Part-Time Mission (IDs 1, 2, 9 from pt_missions.json),
// validates level/quest prerequisites, persists ACID via store.UpsertPTMission, and sends pt_mission.update.
func (w *World) handlePTMissionAccept(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PTMissionAcceptReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypePTMissionAccept, "invalid_payload", "Requisição de missão de meio período inválida.")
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
			pe.Session.Send(protocol.TypePTMissionUpdate, seq, protocol.PTMissionUpdateResp{
				OK:    false,
				Error: msg,
			})
		}

		def, exists := r.gameData.GetPTMission(req.MissionID)
		if !exists || def == nil {
			reject(fmt.Sprintf("missão de meio período %d não encontrada", req.MissionID))
			return
		}
		if req.NpcID > 0 && def.FromNPCID > 0 && req.NpcID != def.FromNPCID {
			reject("NPC incorreto para esta missão de meio período")
			return
		}
		if def.LevelGate.MinLevel > 0 && pe.Char.Level < def.LevelGate.MinLevel {
			reject(fmt.Sprintf("nível mínimo %d necessário para esta missão", def.LevelGate.MinLevel))
			return
		}
		if def.LevelGate.QuestCondition > 0 {
			prereq, has := pe.Char.Quests[def.LevelGate.QuestCondition]
			if !has || prereq.Status != "completed" {
				reject(fmt.Sprintf("quest pré-requisito %d não concluída", def.LevelGate.QuestCondition))
				return
			}
		}

		existing, err := r.store.ListPTMissions(pe.Char.CharID)
		if err != nil {
			reject(fmt.Sprintf("falha ao consultar missões: %v", err))
			return
		}
		for _, m := range existing {
			if m.MissionID == def.ID {
				if m.Status == "active" {
					reject("missão de meio período já está ativa")
					return
				}
				if m.Status == "completed" {
					reject("missão de meio período já foi concluída")
					return
				}
			}
		}

		if err := r.store.UpsertPTMission(store.StoredPTMission{
			CharID:    pe.Char.CharID,
			MissionID: def.ID,
			Status:    "active",
			Progress:  0,
		}); err != nil {
			reject(fmt.Sprintf("falha ao aceitar missão: %v", err))
			return
		}

		all, _ := r.store.ListPTMissions(pe.Char.CharID)
		entries := cqPTMissionsToProtocol(all, r.gameData)
		entry := protocol.PTMissionEntry{
			MissionID: def.ID,
			Name:      def.Name,
			Status:    "active",
			Progress:  0,
			Required:  len(def.ItemsRequired),
		}
		pe.Session.Send(protocol.TypePTMissionUpdate, seq, protocol.PTMissionUpdateResp{
			OK:       true,
			Mission:  &entry,
			Missions: entries,
		})
	})
}

// handlePTMissionComplete validates active status (anti-dupe), consumes required items atomically,
// checks inventory space before granting rewards (anti-P2W filtered), persists ACID, and emits
// pt_mission.update + inventory.update + player.stats_update.
func (w *World) handlePTMissionComplete(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	var req protocol.PTMissionCompleteReq
	if err := json.Unmarshal(raw, &req); err != nil {
		w.sendError(sess, protocol.TypePTMissionComplete, "invalid_payload", "Requisição de conclusão de missão de meio período inválida.")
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
			pe.Session.Send(protocol.TypePTMissionUpdate, seq, protocol.PTMissionUpdateResp{
				OK:    false,
				Error: msg,
			})
		}

		def, exists := r.gameData.GetPTMission(req.MissionID)
		if !exists || def == nil {
			reject(fmt.Sprintf("missão de meio período %d não encontrada", req.MissionID))
			return
		}
		if req.NpcID > 0 && def.FromNPCID > 0 && req.NpcID != def.FromNPCID {
			reject("NPC incorreto para concluir esta missão de meio período")
			return
		}

		existing, err := r.store.ListPTMissions(pe.Char.CharID)
		if err != nil {
			reject(fmt.Sprintf("falha ao consultar missões: %v", err))
			return
		}
		var current *store.StoredPTMission
		for i := range existing {
			if existing[i].MissionID == def.ID {
				current = &existing[i]
				break
			}
		}
		if current == nil || current.Status != "active" {
			reject("missão de meio período não está ativa para entrega")
			return
		}

		var itemsToConsume []protocol.ItemStack
		for _, it := range def.ItemsRequired {
			if it.ItemID <= 0 || it.Amount <= 0 {
				continue
			}
			if cqCountCharItem(pe.Char, it.ItemID) < it.Amount {
				reject("itens necessários para concluir a missão são insuficientes")
				return
			}
			itemsToConsume = append(itemsToConsume, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount})
		}

		var itemsToGrant []protocol.ItemStack
		for _, it := range def.ItemsReward {
			if it.ItemID <= 0 || it.Amount <= 0 {
				continue
			}
			if r.gameData.IsExcludedItem(it.ItemID) {
				log.Printf("[map %d] anti-p2w: skipped excluded PT mission reward item %d in mission %d", r.mapData.MapID, it.ItemID, def.ID)
				continue
			}
			itemsToGrant = append(itemsToGrant, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount})
		}

		if !cqCanFitItemChanges(pe.Char, itemsToConsume, itemsToGrant, r.gameData) {
			reject("espaço insuficiente no inventário para receber as recompensas")
			return
		}

		backup := pe.Char.Clone()
		if err := cqApplyItemChanges(pe.Char, itemsToConsume, itemsToGrant, r.gameData); err != nil {
			pe.Char = backup
			r.syncPlayerDerivedLocked(pe)
			reject(err.Error())
			return
		}

		pe.Char.Zed = cqAddZedClamped(pe.Char.Zed, def.Zed)
		leveledUp := applyExp(pe, def.Exp)

		if err := r.store.SaveCharacter(pe.Char); err != nil {
			pe.Char = backup
			r.syncPlayerDerivedLocked(pe)
			reject(fmt.Sprintf("falha ao salvar personagem: %v", err))
			return
		}
		if err := r.store.UpsertPTMission(store.StoredPTMission{
			CharID:    pe.Char.CharID,
			MissionID: def.ID,
			Status:    "completed",
			Progress:  len(def.ItemsRequired),
		}); err != nil {
			pe.Char = backup
			r.syncPlayerDerivedLocked(pe)
			_ = r.store.SaveCharacter(pe.Char)
			reject(fmt.Sprintf("falha ao finalizar missão: %v", err))
			return
		}

		all, _ := r.store.ListPTMissions(pe.Char.CharID)
		entries := cqPTMissionsToProtocol(all, r.gameData)
		entry := protocol.PTMissionEntry{
			MissionID: def.ID,
			Name:      def.Name,
			Status:    "completed",
			Progress:  len(def.ItemsRequired),
			Required:  len(def.ItemsRequired),
		}
		grantedOut := itemsToGrant
		if grantedOut == nil {
			grantedOut = []protocol.ItemStack{}
		}
		pe.Session.Send(protocol.TypePTMissionUpdate, seq, protocol.PTMissionUpdateResp{
			OK:       true,
			Mission:  &entry,
			Missions: entries,
			RewardsGranted: &protocol.RewardsGranted{
				Zed:   def.Zed,
				Exp:   def.Exp,
				Items: grantedOut,
			},
		})

		invResp := r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "pt_mission_complete"
		invResp.GrantedItems = grantedOut
		pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
		pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))

		if def.Exp > 0 || def.Zed > 0 {
			pe.Session.Send(protocol.TypePlayerExp, 0, protocol.PlayerExp{
				Gained:    def.Exp,
				Exp:       pe.Char.Exp,
				MaxExp:    pe.Char.MaxExp,
				Level:     pe.Char.Level,
				LeveledUp: leveledUp,
				Zed:       pe.Char.Zed,
			})
		}
	})
}

// --- Quest, Job & Inventory Helpers (combat-quest scoped) ---

func cqMobObjKey(mobID int) string     { return fmt.Sprintf("mob:%d", mobID) }
func cqItemObjKey(itemID int) string   { return fmt.Sprintf("item:%d", itemID) }
func cqDeliverObjKey(itemID int) string { return fmt.Sprintf("deliver:%d", itemID) }

func cqResolveObjectiveName(gd *data.GameData, kind string, targetID int) string {
	if gd == nil || targetID <= 0 {
		return ""
	}
	switch kind {
	case "mob", "talk":
		if def, ok := gd.NPCs[targetID]; ok && def != nil && def.NamePTBR != "" {
			return def.NamePTBR
		}
		if cdef, ok := gd.GetCanonicalNPC(targetID); ok && cdef != nil && cdef.Name != "" {
			return cdef.Name
		}
	case "item", "deliver":
		if it, ok := gd.GetItem(targetID); ok && it != nil && it.Name != "" {
			return it.Name
		}
	}
	return ""
}

func cqBuildObjectivesSnapshot(gd *data.GameData, cq *data.CanonicalQuestDef, sq *store.StoredQuest, ch *store.Character) ([]protocol.QuestObjectiveProgress, int, int) {
	objs := make([]protocol.QuestObjectiveProgress, 0, len(cq.MonstersRequired)+len(cq.ItemsRequired)+1)
	totalCur := 0
	totalReq := 0

	for _, m := range cq.MonstersRequired {
		if m.MobID <= 0 || m.Count <= 0 {
			continue
		}
		cur := 0
		if sq != nil && sq.Objectives != nil {
			cur = sq.Objectives[cqMobObjKey(m.MobID)]
		}
		if cur > m.Count {
			cur = m.Count
		}
		objs = append(objs, protocol.QuestObjectiveProgress{
			Kind:       "mob",
			TargetID:   m.MobID,
			TargetName: cqResolveObjectiveName(gd, "mob", m.MobID),
			Current:    cur,
			Required:   m.Count,
		})
		totalCur += cur
		totalReq += m.Count
	}

	for _, it := range cq.ItemsRequired {
		if it.ItemID <= 0 || it.Count <= 0 {
			continue
		}
		cur := cqCountCharItem(ch, it.ItemID)
		if cur > it.Count {
			cur = it.Count
		}
		objs = append(objs, protocol.QuestObjectiveProgress{
			Kind:       "item",
			TargetID:   it.ItemID,
			TargetName: cqResolveObjectiveName(gd, "item", it.ItemID),
			Current:    cur,
			Required:   it.Count,
		})
		totalCur += cur
		totalReq += it.Count
	}

	if cq.DeliveryQuest && cq.DeliverItemID > 0 {
		cur := 0
		if cqCountCharItem(ch, cq.DeliverItemID) >= 1 {
			cur = 1
		}
		objs = append(objs, protocol.QuestObjectiveProgress{
			Kind:       "deliver",
			TargetID:   cq.DeliverItemID,
			TargetName: cqResolveObjectiveName(gd, "deliver", cq.DeliverItemID),
			Current:    cur,
			Required:   1,
		})
		totalCur += cur
		totalReq++
	}

	if len(objs) == 0 {
		cur := 1
		if sq == nil {
			cur = 0
		}
		objs = append(objs, protocol.QuestObjectiveProgress{
			Kind:       "talk",
			TargetID:   cq.ToNPCID,
			TargetName: cqResolveObjectiveName(gd, "talk", cq.ToNPCID),
			Current:    cur,
			Required:   1,
		})
		totalCur = cur
		totalReq = 1
	}

	return objs, totalCur, totalReq
}

func cqResolveQuestRewards(gd *data.GameData, cq *data.CanonicalQuestDef) (zed, exp int, fixed, choose []protocol.ItemStack) {
	if gift, ok := gd.GetMissionGift(cq.ID); ok && gift != nil {
		zed = gift.Zed
		exp = gift.Exp
		for _, it := range gift.FixedItems {
			if it.ItemID <= 0 || it.Amount <= 0 || gd.IsExcludedItem(it.ItemID) {
				continue
			}
			fixed = append(fixed, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount})
		}
		for _, it := range gift.ChooseItems {
			if it.ItemID <= 0 || it.Amount <= 0 || gd.IsExcludedItem(it.ItemID) {
				continue
			}
			choose = append(choose, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount})
		}
		return zed, exp, fixed, choose
	}

	zed = cq.Rewards.Zed
	exp = cq.Rewards.Exp
	for _, it := range cq.Rewards.Items {
		if it.ItemID <= 0 || it.Amount <= 0 || gd.IsExcludedItem(it.ItemID) {
			continue
		}
		fixed = append(fixed, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount})
	}
	for _, itemID := range cq.Rewards.ChooseItems {
		if itemID <= 0 || gd.IsExcludedItem(itemID) {
			continue
		}
		choose = append(choose, protocol.ItemStack{ItemID: itemID, Amount: 1})
	}
	return zed, exp, fixed, choose
}

func cqResolveJobName(gd *data.GameData, jobID int) string {
	if gd != nil {
		if tree := gd.GetJobTree(); tree != nil {
			for _, j1 := range tree.Classes {
				if j1.JobID == jobID {
					return j1.Name
				}
				for _, j2 := range j1.AdvancesToJob2 {
					if j2.JobID == jobID {
						return j2.Name
					}
					if j2.AdvancesToJob3.JobID == jobID {
						return j2.AdvancesToJob3.Name
					}
				}
			}
		}
	}
	return fmt.Sprintf("Job %d", jobID)
}

func cqPTMissionsToProtocol(list []store.StoredPTMission, gd *data.GameData) []protocol.PTMissionEntry {
	out := make([]protocol.PTMissionEntry, 0, len(list))
	for _, m := range list {
		name := ""
		required := 0
		if def, ok := gd.GetPTMission(m.MissionID); ok && def != nil {
			name = def.Name
			required = len(def.ItemsRequired)
		}
		out = append(out, protocol.PTMissionEntry{
			MissionID: m.MissionID,
			Name:      name,
			Status:    m.Status,
			Progress:  m.Progress,
			Required:  required,
		})
	}
	return out
}

func cqAddZedClamped(cur, delta int) int {
	if delta <= 0 {
		return cur
	}
	sum := int64(cur) + int64(delta)
	if sum > store.MaxZed {
		sum = store.MaxZed
	}
	return int(sum)
}

func cqTargetContainerAndStack(gd *data.GameData, itemID int) (container int, maxStack int) {
	container = store.ContainerEtc
	maxStack = 99
	if gd == nil {
		return container, maxStack
	}
	if def, ok := gd.GetItem(itemID); ok && def != nil {
		tc := def.TargetContainer()
		if tc == data.ContainerEquip {
			container = store.ContainerEquip
		} else if tc == data.ContainerCosmeticWardrobe {
			// Cosmetics granted as rewards enter the Equip bag (never Cash container 4).
			container = store.ContainerEquip
		} else {
			container = store.ContainerEtc
		}
		maxStack = def.EffectiveMaxStack()
	}
	return container, maxStack
}

func cqBagCapForContainer(container int) int {
	if container == store.ContainerEquip {
		return cqMaxEquipBagSlots
	}
	return cqMaxEtcBagSlots
}

// cqCountCharItem counts total units of itemID across bag containers (Equip=2, Etc=3).
func cqCountCharItem(ch *store.Character, itemID int) int {
	if ch == nil || itemID <= 0 {
		return 0
	}
	total := 0
	for _, it := range ch.Items {
		if (it.Container == store.ContainerEquip || it.Container == store.ContainerEtc) && it.ItemID == itemID && it.Count > 0 {
			total += it.Count
		}
	}
	return total
}

func cqCanFitItemChanges(ch *store.Character, consume, grant []protocol.ItemStack, gd *data.GameData) bool {
	if ch == nil {
		return false
	}
	sim := ch.Clone()
	return cqApplyItemChanges(sim, consume, grant, gd) == nil
}

// cqApplyItemChanges atomically removes `consume` stacks and inserts `grant` stacks into ch.Items
// (respecting MaxStack, bag capacities, and anti-P2W container rules), then syncs legacy views.
func cqApplyItemChanges(ch *store.Character, consume, grant []protocol.ItemStack, gd *data.GameData) error {
	if ch == nil {
		return fmt.Errorf("personagem inválido")
	}

	// 1. Consume required items across all bag stacks (Equip=2, Etc=3).
	for _, req := range consume {
		if req.ItemID <= 0 || req.Amount <= 0 {
			continue
		}
		rem := req.Amount
		kept := ch.Items[:0]
		for _, it := range ch.Items {
			if rem > 0 && (it.Container == store.ContainerEquip || it.Container == store.ContainerEtc) && it.ItemID == req.ItemID {
				if it.Count > rem {
					it.Count -= rem
					rem = 0
					kept = append(kept, it)
				} else {
					rem -= it.Count
				}
				continue
			}
			kept = append(kept, it)
		}
		ch.Items = kept
		if rem > 0 {
			return fmt.Errorf("item %d insuficiente para consumo", req.ItemID)
		}
	}

	// 2. Grant reward items (merging existing stacks up to MaxStack, then allocating free slots).
	for _, st := range grant {
		if st.ItemID <= 0 || st.Amount <= 0 {
			continue
		}
		if gd != nil && gd.IsExcludedItem(st.ItemID) {
			continue
		}
		container, maxStack := cqTargetContainerAndStack(gd, st.ItemID)
		capSlots := cqBagCapForContainer(container)
		rem := st.Amount

		// Merge into existing stacks if stackable.
		if maxStack > 1 {
			for i := range ch.Items {
				if rem <= 0 {
					break
				}
				if ch.Items[i].Container == container && ch.Items[i].ItemID == st.ItemID && ch.Items[i].Count < maxStack {
					space := maxStack - ch.Items[i].Count
					add := rem
					if add > space {
						add = space
					}
					ch.Items[i].Count += add
					rem -= add
				}
			}
		}

		// Allocate new slots for remaining units.
		for rem > 0 {
			slot := cqFindFreeSlot(ch.Items, container, capSlots)
			if slot < 0 {
				return fmt.Errorf("espaço insuficiente no inventário")
			}
			chunk := rem
			if chunk > maxStack {
				chunk = maxStack
			}
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    st.ItemID,
				Container: container,
				Slot:      slot,
				Count:     chunk,
			})
			rem -= chunk
		}
	}

	ch.SyncLegacyViews()
	return nil
}

func cqFindFreeSlot(items []store.ItemInstance, container, maxSlots int) int {
	used := make(map[int]bool, len(items))
	for _, it := range items {
		if it.Container == container {
			used[it.Slot] = true
		}
	}
	for s := 0; s < maxSlots; s++ {
		if !used[s] {
			return s
		}
	}
	return -1
}

// cqTimeLimitSec returns the canonical quest time limit in seconds (0 when untimed).
func cqTimeLimitSec(cq *data.CanonicalQuestDef) int {
	if cq == nil {
		return 0
	}
	total := cq.TimeMin*60 + cq.TimeSec
	if total < 0 {
		return 0
	}
	return total
}

// cqRemainingSec returns the remaining whole seconds (rounded up) until expiresAtMs, or 0 if untimed/expired.
func cqRemainingSec(expiresAtMs int64, now time.Time) int {
	if expiresAtMs <= 0 {
		return 0
	}
	diffMs := expiresAtMs - now.UnixMilli()
	if diffMs <= 0 {
		return 0
	}
	return int((diffMs + 999) / 1000)
}

// cqRemoveDeliveryItemLocked removes 1 unit of cq.DeliverItemID from ch if held.
func cqRemoveDeliveryItemLocked(ch *store.Character, gd *data.GameData, cq *data.CanonicalQuestDef) bool {
	if ch == nil || cq == nil || !cq.DeliveryQuest || cq.DeliverItemID <= 0 {
		return false
	}
	if cqCountCharItem(ch, cq.DeliverItemID) < 1 {
		return false
	}
	if err := cqApplyItemChanges(ch, []protocol.ItemStack{{ItemID: cq.DeliverItemID, Amount: 1}}, nil, gd); err != nil {
		return false
	}
	return true
}

// expireTimedQuestsLocked checks all active timed quests on pe and auto-abandons any whose
// deadline has elapsed, removing undelivered quest items, persisting ACID, and notifying the client.
func (r *MapRoom) expireTimedQuestsLocked(pe *PlayerEntity, now time.Time) {
	if r == nil || pe == nil || pe.Char == nil || len(pe.Char.Quests) == 0 {
		return
	}
	nowMs := now.UnixMilli()
	var expiredIDs []int
	for qid, sq := range pe.Char.Quests {
		if sq == nil || sq.Status != "active" || sq.ExpiresAtMs <= 0 {
			continue
		}
		if nowMs >= sq.ExpiresAtMs {
			expiredIDs = append(expiredIDs, qid)
		}
	}
	if len(expiredIDs) == 0 {
		return
	}
	sort.Ints(expiredIDs)

	backup := pe.Char.Clone()
	type expiredSummary struct {
		questID      int
		name         string
		isDelivery   bool
		isMission    bool
		missionMapID int
		timeLimitSec int
	}
	summaries := make([]expiredSummary, 0, len(expiredIDs))
	removedAnyDelivery := false
	for _, qid := range expiredIDs {
		delete(pe.Char.Quests, qid)
		sum := expiredSummary{questID: qid}
		if qdef, ok := r.gameData.Quests[qid]; ok && qdef != nil {
			sum.name = qdef.NamePTBR
		} else if cq, ok := r.gameData.GetQuest(qid); ok && cq != nil {
			sum.name = cq.Name
			sum.isDelivery = cq.DeliveryQuest
			sum.isMission = cq.PortalID > 0
			sum.missionMapID = cq.PortalID
			sum.timeLimitSec = cqTimeLimitSec(cq)
			if cqRemoveDeliveryItemLocked(pe.Char, r.gameData, cq) {
				removedAnyDelivery = true
			}
		}
		summaries = append(summaries, sum)
	}

	if err := r.store.SaveCharacter(pe.Char); err != nil {
		pe.Char = backup
		r.syncPlayerDerivedLocked(pe)
		log.Printf("[quests] expireTimedQuestsLocked save failed for char=%d: %v", pe.Char.CharID, err)
		return
	}
	if removedAnyDelivery {
		if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
			pe.Char.Items = reloaded.Items
			pe.Char.SyncLegacyViews()
		}
	}

	if pe.Session == nil {
		return
	}
	for _, sum := range summaries {
		pe.Session.Send(protocol.TypeQuestState, 0, protocol.QuestStateResp{
			QuestID:        sum.questID,
			Name:           sum.name,
			Status:         "abandoned",
			Progress:       0,
			Required:       0,
			IsDelivery:     sum.isDelivery,
			IsMission:      sum.isMission,
			MissionMapID:   sum.missionMapID,
			TimeLimitSec:   sum.timeLimitSec,
			Expired:        true,
			RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
		})
		msg := fmt.Sprintf("Tempo da missão esgotado: %s.", sum.name)
		pe.Session.Send(protocol.TypeNotice, 0, protocol.Notice{
			Level:   "warn",
			Lines:   []string{msg},
			Message: msg,
		})
	}
	if removedAnyDelivery {
		invResp := r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "quest_expired_delivery"
		pe.Session.Send(protocol.TypeInventoryUpdate, 0, invResp)
	}
}
