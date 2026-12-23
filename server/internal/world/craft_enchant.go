package world

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

// handleItemEnchant handles `item.enchant`:
//   - Strictly rejects equipped items (ContainerEquipped=0) and non-Equip items.
//   - Requires matching classic enchant stone (type 50 weapon / type 51 armor, IDs 1284..1289).
//   - Applies canonical data.RollEnchant (+0..+10 anti-underflow, 20% break only at +5..+9).
//   - Consumes 1 stone and updates/destroys the item ACID, sending item.enchant_result + inventory.update.
func (w *World) handleItemEnchant(s *Session, seq int, payload json.RawMessage) {
	var req protocol.ItemEnchantReq
	if err := json.Unmarshal(payload, &req); err != nil || req.TargetItemUID <= 0 || req.StoneItemUID <= 0 {
		s.Send(protocol.TypeItemEnchantResult, seq, protocol.ItemEnchantResultResp{
			OK:    false,
			Error: "Pedido de encantamento inválido.",
		})
		return
	}
	if req.TargetItemUID == req.StoneItemUID {
		s.Send(protocol.TypeItemEnchantResult, seq, protocol.ItemEnchantResultResp{
			OK:    false,
			Error: "O item alvo e a pedra de encantamento devem ser distintos.",
		})
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		s.Send(protocol.TypeItemEnchantResult, seq, protocol.ItemEnchantResultResp{OK: false, Error: ErrPlayerNotInRoom.Error()})
		return
	}

	tm := w.tradeManager()
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var (
		resResp protocol.ItemEnchantResultResp
		invResp protocol.InventoryUpdateResp
		hasInv  bool
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		if tm.IsItemLocked(pe.Char.CharID, req.TargetItemUID) || tm.IsItemLocked(pe.Char.CharID, req.StoneItemUID) {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: errItemInTradeEscrow.Error()}
			return
		}

		targetIdx, foundTarget := findCharItemIndex(pe.Char, req.TargetItemUID, 0, 0)
		if !foundTarget {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: store.ErrItemNotFound.Error()}
			return
		}
		stoneIdx, foundStone := findCharItemIndex(pe.Char, req.StoneItemUID, 0, 0)
		if !foundStone {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: "pedra de encantamento não encontrada no inventário"}
			return
		}

		target := pe.Char.Items[targetIdx]
		stone := pe.Char.Items[stoneIdx]

		if target.Container == store.ContainerEquipped || target.Container == store.ContainerCosmeticWardrobe {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: "não é permitido encantar um item equipado"}
			return
		}
		if target.Container != store.ContainerEquip {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: "apenas equipamentos na bolsa Equip podem ser encantados"}
			return
		}
		if target.EnchantLevel >= data.EnchantMaxLevel {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: "item já atingiu o nível máximo (+10)"}
			return
		}
		if r.gameData != nil && (r.gameData.IsExcludedItem(target.ItemID) || r.gameData.IsExcludedItem(stone.ItemID)) {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: ErrExcludedP2WItem.Error()}
			return
		}

		// Validate classic enchant stone type (weapon type 50: 1284..1286; armor type 51: 1287..1289).
		if !isValidEnchantStoneForItem(target.ItemID, stone.ItemID, r.gameData) {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: "pedra de encantamento incompatível (use pedra tipo 50 para armas ou tipo 51 para armaduras)"}
			return
		}

		oldLevel := target.EnchantLevel
		delta, broken := data.RollEnchant(oldLevel, rng)

		// Consume 1 stone first (remember indices shift if stone deleted before target).
		if stone.Count <= 1 {
			pe.Char.Items = append(pe.Char.Items[:stoneIdx], pe.Char.Items[stoneIdx+1:]...)
			if stoneIdx < targetIdx {
				targetIdx--
			}
		} else {
			pe.Char.Items[stoneIdx].Count--
		}

		var (
			outcome   string
			newLevel  int
			destroyed bool
			resItem   *protocol.ItemInstanceState
		)
		if broken {
			outcome = protocol.EnchantOutcomeBroken
			newLevel = 0
			destroyed = true
			pe.Char.Items = append(pe.Char.Items[:targetIdx], pe.Char.Items[targetIdx+1:]...)
		} else {
			newLevel = oldLevel + delta
			if newLevel < 0 {
				newLevel = 0
			} else if newLevel > data.EnchantMaxLevel {
				newLevel = data.EnchantMaxLevel
			}
			pe.Char.Items[targetIdx].EnchantLevel = newLevel
			if delta > 0 {
				outcome = protocol.EnchantOutcomeSuccess
			} else {
				outcome = protocol.EnchantOutcomeFail
			}
			st := storeItemToProto(pe.Char.Items[targetIdx])
			resItem = &st
		}

		if err := recalcAndPersistInventory(r, pe); err != nil {
			resResp = protocol.ItemEnchantResultResp{OK: false, Error: err.Error()}
			return
		}

		if !destroyed && resItem != nil {
			if newIdx, ok := findCharItemIndex(pe.Char, 0, target.Container, target.Slot); ok {
				st := storeItemToProto(pe.Char.Items[newIdx])
				resItem = &st
			}
		}

		resResp = protocol.ItemEnchantResultResp{
			OK:            true,
			TargetItemUID: req.TargetItemUID,
			ItemID:        target.ItemID,
			Outcome:       outcome,
			OldLevel:      oldLevel,
			NewLevel:      newLevel,
			Destroyed:     destroyed,
			Item:          resItem,
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "enchant"
		hasInv = true
	})

	s.Send(protocol.TypeItemEnchantResult, seq, resResp)
	if hasInv {
		s.Send(protocol.TypeInventoryUpdate, 0, invResp)
	}
}

func isValidEnchantStoneForItem(targetItemID, stoneItemID int, gd *data.GameData) bool {
	isWeaponTarget := false
	isWeaponStone := false
	isArmorStone := false

	if gd != nil {
		if tDef, ok := gd.GetItem(targetItemID); ok {
			isWeaponTarget = tDef.SlotNo == 3 || tDef.WeaponKind > 0
		}
		if sDef, ok := gd.GetItem(stoneItemID); ok {
			isWeaponStone = sDef.IsWeaponEnchantStone()
			isArmorStone = sDef.IsArmorEnchantStone()
		}
	}
	// Fallback check by canonical IDs (1284..1286 weapon, 1287..1289 armor) if catalog not loaded.
	if !isWeaponStone && !isArmorStone {
		switch stoneItemID {
		case 1284, 1285, 1286:
			isWeaponStone = true
		case 1287, 1288, 1289:
			isArmorStone = true
		}
	}
	if !isWeaponStone && !isArmorStone {
		return false
	}
	if gd != nil {
		if _, ok := gd.GetItem(targetItemID); ok {
			if isWeaponTarget {
				return isWeaponStone
			}
			return isArmorStone
		}
	}
	return isWeaponStone || isArmorStone
}

// handleCraftMake handles `craft.make` (mode="craft" fee 10.000 Zed + rarity roll on Equip,
// or mode="cook" fee 0 Zed): sums materials across all unlocked stacks BEFORE mutating anything,
// consumes materials + Zed atomically, increments MixerLevel, and persists ACID.
func (w *World) handleCraftMake(s *Session, seq int, payload json.RawMessage) {
	var req protocol.CraftMakeReq
	if err := json.Unmarshal(payload, &req); err != nil || req.RecipeItemID <= 0 {
		s.Send(protocol.TypeCraftResult, seq, protocol.CraftResultResp{OK: false, Error: "Pedido de craft/cook inválido."})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "craft"
	}
	if mode != "craft" && mode != "cook" {
		s.Send(protocol.TypeCraftResult, seq, protocol.CraftResultResp{OK: false, Mode: mode, Error: "Modo inválido (use 'craft' ou 'cook')."})
		return
	}

	recipeDef, ok := w.gameData.GetItem(req.RecipeItemID)
	if !ok || recipeDef == nil || recipeDef.Craft == nil || recipeDef.Craft.ResultItem <= 0 {
		s.Send(protocol.TypeCraftResult, seq, protocol.CraftResultResp{
			OK:           false,
			Mode:         mode,
			RecipeItemID: req.RecipeItemID,
			Error:        "Receita inválida ou sem definição de criação.",
		})
		return
	}
	if w.gameData.IsExcludedItem(recipeDef.Craft.ResultItem) {
		s.Send(protocol.TypeCraftResult, seq, protocol.CraftResultResp{
			OK:           false,
			Mode:         mode,
			RecipeItemID: req.RecipeItemID,
			Error:        ErrExcludedP2WItem.Error(),
		})
		return
	}

	feeZed := int64(0)
	if mode == "craft" {
		feeZed = 10000
		if w.gameData.Rules != nil && w.gameData.Rules.Economy.CommerceAndMail.CraftingAndCooking.CraftFeeZed > 0 {
			feeZed = int64(w.gameData.Rules.Economy.CommerceAndMail.CraftingAndCooking.CraftFeeZed)
		}
	} else {
		if w.gameData.Rules != nil {
			feeZed = int64(w.gameData.Rules.Economy.CommerceAndMail.CraftingAndCooking.CookFeeZed)
		}
	}

	room := w.sessionRoom(s)
	if room == nil {
		s.Send(protocol.TypeCraftResult, seq, protocol.CraftResultResp{OK: false, Mode: mode, Error: ErrPlayerNotInRoom.Error()})
		return
	}

	tm := w.tradeManager()
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var (
		resResp protocol.CraftResultResp
		invResp protocol.InventoryUpdateResp
		hasInv  bool
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			resResp = protocol.CraftResultResp{OK: false, Mode: mode, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		if int64(pe.Char.Zed) < feeZed {
			resResp = protocol.CraftResultResp{OK: false, Mode: mode, RecipeItemID: req.RecipeItemID, Error: store.ErrInsufficientZed.Error()}
			return
		}

		lockedUIDs := tm.LockedUIDsCopy(pe.Char.CharID)

		// Aggregate required material counts across all recipe entries (handles duplicate material IDs too).
		reqMats := make(map[int]int, len(recipeDef.Craft.Materials))
		for _, mat := range recipeDef.Craft.Materials {
			if mat.ItemID > 0 && mat.Count > 0 {
				reqMats[mat.ItemID] += mat.Count
			}
		}

		// Simulate material consumption + output addition on a clone BEFORE mutating pe.Char (all-or-nothing!).
		sim := pe.Char.Clone()
		for matID, need := range reqMats {
			if err := consumeItemFromCharacter(sim, matID, need, lockedUIDs); err != nil {
				resResp = protocol.CraftResultResp{
					OK:           false,
					Mode:         mode,
					RecipeItemID: req.RecipeItemID,
					Error:        fmt.Sprintf("materiais insuficientes para a receita (item %d)", matID),
				}
				return
			}
		}

		resultCount := recipeDef.Craft.ResultCount
		if resultCount <= 0 {
			resultCount = 1
		}
		outInst := store.ItemInstance{
			ItemID: recipeDef.Craft.ResultItem,
			Count:  resultCount,
		}
		if mode == "craft" {
			applyCraftRarity(&outInst, r.gameData, rng)
		}
		if _, err := addItemToCharacter(sim, r.gameData, outInst); err != nil {
			resResp = protocol.CraftResultResp{OK: false, Mode: mode, RecipeItemID: req.RecipeItemID, Error: err.Error()}
			return
		}

		// Commit validated mutation to pe.Char and persist ACID.
		pe.Char.Items = sim.Items
		pe.Char.Zed -= int(feeZed)
		if mode == "craft" {
			pe.MixerLevel++
		}
		if err := recalcAndPersistInventory(r, pe); err != nil {
			resResp = protocol.CraftResultResp{OK: false, Mode: mode, RecipeItemID: req.RecipeItemID, Error: err.Error()}
			return
		}

		var protoResult *protocol.ItemInstanceState
		for i := len(pe.Char.Items) - 1; i >= 0; i-- {
			if pe.Char.Items[i].ItemID == outInst.ItemID {
				st := storeItemToProto(pe.Char.Items[i])
				protoResult = &st
				break
			}
		}

		resResp = protocol.CraftResultResp{
			OK:           true,
			Mode:         mode,
			RecipeItemID: req.RecipeItemID,
			ResultItem:   protoResult,
			ZedSpent:     feeZed,
			Zed:          int64(pe.Char.Zed),
			MixerLevel:   pe.MixerLevel,
		}
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = mode
		hasInv = true
	})

	s.Send(protocol.TypeCraftResult, seq, resResp)
	if hasInv {
		s.Send(protocol.TypeInventoryUpdate, 0, invResp)
	}
}

// applyCraftRarity rolls canonical SetRndValues rarity (2% Rare3 / 14% Rare2 / 35% Rare1 / 49% Common)
// on craftable Equip items with options available (docs/24 §3.2).
func applyCraftRarity(inst *store.ItemInstance, gd *data.GameData, rng *rand.Rand) {
	if inst == nil || gd == nil {
		return
	}
	def, ok := gd.GetItem(inst.ItemID)
	if !ok || !def.OptionsAvailable || len(def.Options) == 0 || def.TargetContainer() != data.ContainerEquip {
		return
	}
	roll := rng.Intn(100)
	var (
		rareType int
		optCount int
		tierMult float64
	)
	switch {
	case roll <= 1:
		rareType, optCount, tierMult = 3, 3, 1.0
	case roll <= 15:
		rareType, optCount, tierMult = 2, 2, 0.8
	case roll <= 50:
		rareType, optCount, tierMult = 1, 1, 0.4
	default:
		return
	}

	classNo2 := 0
	if len(def.ClassReq) >= 2 {
		classNo2 = def.ClassReq[1]
	}

	// Sample distinct options from def.Options without replacement (fixing legacy Rare2 duplicate bug).
	pool := append([]int(nil), def.Options...)
	opts := make([]store.ItemOption, 0, optCount)
	for i := 0; i < optCount && len(pool) > 0; i++ {
		pickIdx := rng.Intn(len(pool))
		optID := pool[pickIdx]
		pool = append(pool[:pickIdx], pool[pickIdx+1:]...)
		if optID <= 0 {
			continue
		}
		baseVal := data.GetOptionValue(def.LevelReq, classNo2, optID)
		rndFactor := 0.80 + rng.Float64()*0.19
		val := int(math.Floor(baseVal*rndFactor*tierMult + 1.0))
		if val < 1 {
			val = 1
		}
		opts = append(opts, store.ItemOption{Type: optID, Value: val})
	}
	if len(opts) > 0 {
		inst.RareType = rareType
		inst.Options = opts
	}
}

// handleMiningGather handles `mining.gather`:
//   - Enforces Mining Site map (890, from GetMiningRules()).
//   - Requires classic Pickaxe (436) equipped or in inventory (rejects cash pickaxes 4351/4475).
//   - Rolls canonical non-P2W ores (filtering out excluded items such as 4352 Wonder Stone)
//     plus Quest 9 conditional Azure Ore (1392) if Quest 9 is active.
func (w *World) handleMiningGather(s *Session, seq int, payload json.RawMessage) {
	var req protocol.MiningGatherReq
	if err := json.Unmarshal(payload, &req); err != nil {
		s.Send(protocol.TypeMiningResult, seq, protocol.MiningResultResp{OK: false, Error: "Pedido de mineração inválido."})
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "stop" {
		s.Send(protocol.TypeMiningResult, seq, protocol.MiningResultResp{OK: true, Active: false})
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		s.Send(protocol.TypeMiningResult, seq, protocol.MiningResultResp{OK: false, Error: ErrPlayerNotInRoom.Error()})
		return
	}

	miningMapID := 890
	pickaxeID := protocol.ItemIDPickaxe // 436
	var ores []data.MiningOreRule
	var questDrop data.MiningQuestCondDropRule
	if mr := w.gameData.GetMiningRules(); mr != nil {
		if mr.MiningSiteMapID > 0 {
			miningMapID = mr.MiningSiteMapID
		}
		if mr.PickaxeRules.ClassicPickaxeItemID > 0 {
			pickaxeID = mr.PickaxeRules.ClassicPickaxeItemID
		}
		ores = mr.Ores
		questDrop = mr.QuestConditionalDrop
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var (
		resResp      protocol.MiningResultResp
		invResp      protocol.InventoryUpdateResp
		hasInv       bool
		questUpdates []protocol.QuestStateResp
	)

	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			resResp = protocol.MiningResultResp{OK: false, Error: ErrPlayerNotInRoom.Error()}
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			resResp = protocol.MiningResultResp{OK: false, Error: "personagem morto não pode minerar"}
			return
		}
		if r.mapData.MapID != miningMapID {
			resResp = protocol.MiningResultResp{
				OK:    false,
				Error: fmt.Sprintf("Mineração só é permitida em [Mina] (mapa %d).", miningMapID),
			}
			return
		}
		if !hasClassicPickaxe(pe.Char, pickaxeID) {
			resResp = protocol.MiningResultResp{
				OK:    false,
				Error: "Picareta necessária",
			}
			return
		}

		// Filter canonical ore table against anti-P2W exclusions (blocks 4352 Wonder Stone).
		allowedOres := make([]data.MiningOreRule, 0, len(ores))
		oreNames := make(map[int]string, len(ores)+1)
		for _, o := range ores {
			if o.ItemID <= 0 || r.gameData.IsExcludedItem(o.ItemID) {
				continue
			}
			if o.AntiP2WAction != "" && o.AntiP2WAction != "keep_classic" {
				continue
			}
			allowedOres = append(allowedOres, o)
			if o.Name != "" {
				oreNames[o.ItemID] = o.Name
			}
		}
		if len(allowedOres) == 0 {
			// Safe fallback ore list for isolated TempDir tests.
			allowedOres = []data.MiningOreRule{
				{ItemID: 392, Name: "Emerald Ore", Probability: 0.06},
				{ItemID: 391, Name: "Iron", Probability: 0.06},
				{ItemID: 1380, Name: "Copper", Probability: 0.06},
			}
			for _, o := range allowedOres {
				oreNames[o.ItemID] = o.Name
			}
		}
		if questDrop.ItemID > 0 && questDrop.Name != "" {
			oreNames[questDrop.ItemID] = questDrop.Name
		}

		gathered := make([]protocol.ItemStack, 0, 2)
		for _, o := range allowedOres {
			if rng.Float64() < o.Probability {
				gathered = append(gathered, protocol.ItemStack{ItemID: o.ItemID, Amount: 1})
			}
		}

		// Quest 9 conditional Azure Ore (1392) @ 61% when active and not already owned.
		if questDrop.QuestID > 0 && questDrop.ItemID > 0 && !r.gameData.IsExcludedItem(questDrop.ItemID) {
			if sq, okQ := pe.Char.Quests[questDrop.QuestID]; okQ && sq.Status == "active" {
				if !charOwnsItem(pe.Char, questDrop.ItemID) && rng.Float64() < questDrop.Probability {
					gathered = append(gathered, protocol.ItemStack{ItemID: questDrop.ItemID, Amount: 1})
				}
			}
		}

		// Add gathered ores atomically if inventory has capacity.
		var miningMsgs []string
		if len(gathered) > 0 {
			toAdd := make([]store.ItemInstance, len(gathered))
			miningMsgs = make([]string, 0, len(gathered))
			for i, st := range gathered {
				toAdd[i] = store.ItemInstance{ItemID: st.ItemID, Container: store.ContainerEtc, Count: st.Amount}
				miningMsgs = append(miningMsgs, fmt.Sprintf("Mineração> %s obtido", resolveMiningItemName(r.gameData, st.ItemID, oreNames)))
			}
			if !canFitItemsInCharacter(pe.Char, r.gameData, toAdd) {
				resResp = protocol.MiningResultResp{OK: false, Active: false, Error: errInventoryFull.Error()}
				return
			}
			for _, inst := range toAdd {
				_, _ = addItemToCharacter(pe.Char, r.gameData, inst)
			}
			if err := recalcAndPersistInventory(r, pe); err != nil {
				resResp = protocol.MiningResultResp{OK: false, Active: false, Error: err.Error()}
				return
			}
			invResp = r.buildInventoryUpdate(pe.Char)
			invResp.Reason = "mining"
			invResp.GrantedItems = gathered
			hasInv = true
			gainedIDs := make([]int, 0, len(gathered))
			for _, st := range gathered {
				gainedIDs = append(gainedIDs, st.ItemID)
			}
			questUpdates = collectQuestItemUpdatesLocked(r, pe, gainedIDs...)
		}

		resResp = protocol.MiningResultResp{
			OK:       true,
			Active:   true,
			Gathered: gathered,
			Message:  strings.Join(miningMsgs, "\n"),
			Messages: miningMsgs,
		}
	})

	s.Send(protocol.TypeMiningResult, seq, resResp)
	if hasInv {
		s.Send(protocol.TypeInventoryUpdate, 0, invResp)
	}
	if len(resResp.Messages) > 0 {
		s.Send(protocol.TypeNotice, 0, protocol.Notice{
			Level:   "info",
			Lines:   resResp.Messages,
			Message: resResp.Message,
		})
	}
	for _, qs := range questUpdates {
		s.Send(protocol.TypeQuestState, 0, qs)
	}
}

func resolveMiningItemName(gd *data.GameData, itemID int, oreNames map[int]string) string {
	if name := cqResolveObjectiveName(gd, "item", itemID); name != "" {
		return name
	}
	if name := oreNames[itemID]; name != "" {
		return name
	}
	return fmt.Sprintf("Item #%d", itemID)
}

func hasClassicPickaxe(ch *store.Character, pickaxeID int) bool {
	if ch == nil {
		return false
	}
	for _, it := range ch.Items {
		if it.ItemID == pickaxeID && it.Count > 0 &&
			(it.Container == store.ContainerEquipped || it.Container == store.ContainerEquip || it.Container == store.ContainerEtc) {
			return true
		}
	}
	return false
}

func charOwnsItem(ch *store.Character, itemID int) bool {
	if ch == nil {
		return false
	}
	for _, it := range ch.Items {
		if it.ItemID == itemID && it.Count > 0 {
			return true
		}
	}
	return false
}
