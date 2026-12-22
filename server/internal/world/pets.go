package world

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	petExtKey                  = "social:pets"
	petMaxSatiety              = 100
	petDefaultSatietyRestore   = 20
	petFeedExpGain             = 25
	petExpPerLevel             = 100
	petStage2EvolutionLevel    = 10
	petStage3EvolutionLevel    = 20
	petDefaultDecayInterval    = 60 * time.Second
	bannedSuperPetFoodItemID   = 4479
)

// PetManager manages non-P2W pets loaded from pets.json and persisted in character_pets.
// Enforces satiety decay, fair Pet Food (3934) feeding with evolution, anti-P2W veto (4479 banned),
// PlayerEntity.ActivePet replication, and auto-loot distance + TTRO validation.
type PetManager struct {
	mu            sync.Mutex
	decayInterval time.Duration
	lastDecayAt   map[int]time.Time // [charID] -> last decay timestamp while active
}

func (w *World) petManager() *PetManager {
	return w.getOrInitExt(petExtKey, func() any {
		pm := &PetManager{
			decayInterval: petDefaultDecayInterval,
			lastDecayAt:   make(map[int]time.Time),
		}
		w.registerPlayerEnterHook(w.onPetPlayerEnter)
		w.registerDisconnectHook(w.onPetDisconnect)
		return pm
	}).(*PetManager)
}

func storedPetsToProtocolList(pets []store.StoredPet) []protocol.PetStateInfo {
	out := make([]protocol.PetStateInfo, 0, len(pets))
	for i := range pets {
		p := pets[i]
		out = append(out, *storedPetToProtocol(&p))
	}
	return out
}

func findActiveStoredPet(pets []store.StoredPet) *store.StoredPet {
	for i := range pets {
		if pets[i].IsActive {
			cp := pets[i]
			return &cp
		}
	}
	return nil
}

func (w *World) resolvePetFoodRestore(itemID int) (int, bool) {
	if itemID <= 0 || itemID == bannedSuperPetFoodItemID {
		return 0, false
	}
	if w.gameData != nil && w.gameData.IsExcludedItem(itemID) {
		return 0, false
	}
	if w.gameData != nil {
		if sr := w.gameData.GetSocialRules(); sr != nil && len(sr.Pets.PetFoodItems) > 0 {
			for _, f := range sr.Pets.PetFoodItems {
				if f.ItemID == itemID {
					if f.Policy == "excluded_anti_p2w" || f.SatietyRestore == nil || *f.SatietyRestore <= 0 {
						return 0, false
					}
					return *f.SatietyRestore, true
				}
			}
		}
	}
	if itemID == protocol.ItemIDPetFood {
		return petDefaultSatietyRestore, true
	}
	return 0, false
}

func (w *World) onPetPlayerEnter(sess *Session) {
	if sess == nil || sess.State() != StateInGame || w.store == nil {
		return
	}
	charID := sess.CharID()
	inGameID, _ := sess.InGameState()
	if charID <= 0 || inGameID <= 0 {
		return
	}
	pets, err := w.store.ListPets(charID)
	if err != nil {
		return
	}

	active := findActiveStoredPet(pets)
	if active != nil && active.Satiety <= 0 {
		// Hungry pet cannot stay active; auto-dismiss on enter.
		_ = w.store.SetActivePet(charID, 0)
		active = nil
		for i := range pets {
			pets[i].IsActive = false
		}
	}

	if active != nil {
		if room := w.sessionRoom(sess); room != nil {
			room.setPlayerActivePet(sess, active)
		}
		pm := w.petManager()
		pm.mu.Lock()
		pm.lastDecayAt[charID] = time.Now()
		pm.mu.Unlock()
	}

	if len(pets) > 0 {
		sess.Send(protocol.TypePetState, 0, protocol.PetStateResp{
			OK:            true,
			Event:         "init",
			OwnerInGameID: inGameID,
			ActivePet:     storedPetToProtocol(active),
			Pets:          storedPetsToProtocolList(pets),
		})
	}
}

func (w *World) onPetDisconnect(sess *Session) {
	if sess == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	w.tickCharPetSatiety(sess, time.Now())
	pm := w.petManager()
	pm.mu.Lock()
	delete(pm.lastDecayAt, charID)
	pm.mu.Unlock()
}

// TickPetSatiety applies deterministic server-side satiety decay (-1 per decayInterval, default 60s)
// for all online players with an active pet, persisting changes to SQLite and auto-dismissing pets at 0 satiety.
func (w *World) TickPetSatiety(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	for _, sess := range w.allInGameSessions() {
		w.tickCharPetSatiety(sess, now)
	}
}

func (w *World) tickCharPetSatiety(sess *Session, now time.Time) {
	if sess == nil || sess.State() != StateInGame || w.store == nil {
		return
	}
	charID := sess.CharID()
	inGameID, _ := sess.InGameState()
	if charID <= 0 || inGameID <= 0 {
		return
	}
	room := w.sessionRoom(sess)
	if room == nil {
		return
	}

	snap, ok := room.PlayerSnapshot(inGameID)
	if !ok || snap.ActivePet == nil {
		return
	}

	pm := w.petManager()
	pm.mu.Lock()
	interval := pm.decayInterval
	if interval <= 0 {
		interval = petDefaultDecayInterval
	}
	last, hasLast := pm.lastDecayAt[charID]
	if !hasLast || last.IsZero() {
		pm.lastDecayAt[charID] = now
		pm.mu.Unlock()
		return
	}
	elapsed := now.Sub(last)
	if elapsed < interval {
		pm.mu.Unlock()
		return
	}
	ticks := int(elapsed / interval)
	pm.lastDecayAt[charID] = last.Add(time.Duration(ticks) * interval)
	pm.mu.Unlock()

	pet := *snap.ActivePet
	pet.Satiety -= ticks
	if pet.Satiety < 0 {
		pet.Satiety = 0
	}

	autoDismissed := false
	if pet.Satiety == 0 {
		pet.IsActive = false
		autoDismissed = true
	}
	if _, err := w.store.UpsertPet(pet); err != nil {
		return
	}
	if autoDismissed {
		_ = w.store.SetActivePet(charID, 0)
		room.setPlayerActivePet(sess, nil)
		pm.mu.Lock()
		delete(pm.lastDecayAt, charID)
		pm.mu.Unlock()

		pets, _ := w.store.ListPets(charID)
		sess.Send(protocol.TypePetState, 0, protocol.PetStateResp{
			OK:            true,
			Event:         "hungry_dismissed",
			OwnerInGameID: inGameID,
			ActivePet:     nil,
			Pets:          storedPetsToProtocolList(pets),
		})
		room.runLocked(func(r *MapRoom) {
			r.broadcastExcept(inGameID, protocol.TypePetState, protocol.PetStateResp{
				OK:            true,
				Event:         "hungry_dismissed",
				OwnerInGameID: inGameID,
				ActivePet:     nil,
			})
		})
		return
	}

	room.setPlayerActivePet(sess, &pet)
	sess.Send(protocol.TypePetState, 0, protocol.PetStateResp{
		OK:            true,
		Event:         "satiety_updated",
		OwnerInGameID: inGameID,
		ActivePet:     storedPetToProtocol(&pet),
	})
}

func (w *World) handlePetSummon(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PetSummonReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:    false,
			Error: "Requisição de invocação de pet inválida.",
		})
		return
	}

	charID := sess.CharID()
	inGameID, _ := sess.InGameState()
	room := w.sessionRoom(sess)
	if charID <= 0 || inGameID <= 0 || room == nil {
		return
	}

	pets, err := w.store.ListPets(charID)
	if err != nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         "Erro ao carregar pets do personagem.",
		})
		return
	}

	var target *store.StoredPet
	for i := range pets {
		if pets[i].UID == req.PetUID {
			cp := pets[i]
			target = &cp
			break
		}
	}
	if target == nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Pets:          storedPetsToProtocolList(pets),
			Error:         "Pet não encontrado.",
		})
		return
	}

	if w.gameData != nil && w.gameData.IsExcludedItem(target.PetItemID) {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         "Pet bloqueado pela política anti-P2W.",
		})
		return
	}
	if w.gameData != nil && w.gameData.CatalogsLoaded() {
		if _, ok := w.gameData.GetPet(target.PetID); !ok {
			sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
				OK:            false,
				OwnerInGameID: inGameID,
				Error:         "Pet inválido no catálogo canônico.",
			})
			return
		}
	}
	if target.Satiety <= 0 {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Pets:          storedPetsToProtocolList(pets),
			Error:         "Seu pet está com saciedade 0. Alimente-o antes de invocar.",
		})
		return
	}

	if err := w.store.SetActivePet(charID, target.UID); err != nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         fmt.Sprintf("Erro ao invocar pet: %v", err),
		})
		return
	}

	target.IsActive = true
	for i := range pets {
		pets[i].IsActive = pets[i].UID == target.UID
	}

	room.setPlayerActivePet(sess, target)
	pm := w.petManager()
	pm.mu.Lock()
	pm.lastDecayAt[charID] = time.Now()
	pm.mu.Unlock()

	activeProto := storedPetToProtocol(target)
	sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
		OK:            true,
		Event:         "summoned",
		OwnerInGameID: inGameID,
		ActivePet:     activeProto,
		Pets:          storedPetsToProtocolList(pets),
	})
	room.runLocked(func(r *MapRoom) {
		r.broadcastExcept(inGameID, protocol.TypePetState, protocol.PetStateResp{
			OK:            true,
			Event:         "summoned",
			OwnerInGameID: inGameID,
			ActivePet:     activeProto,
		})
	})
}

func (w *World) handlePetDismiss(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	charID := sess.CharID()
	inGameID, _ := sess.InGameState()
	room := w.sessionRoom(sess)
	if charID <= 0 || inGameID <= 0 || room == nil {
		return
	}

	if err := w.store.SetActivePet(charID, 0); err != nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         fmt.Sprintf("Erro ao recolher pet: %v", err),
		})
		return
	}

	room.setPlayerActivePet(sess, nil)
	pm := w.petManager()
	pm.mu.Lock()
	delete(pm.lastDecayAt, charID)
	pm.mu.Unlock()

	pets, _ := w.store.ListPets(charID)
	sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
		OK:            true,
		Event:         "dismissed",
		OwnerInGameID: inGameID,
		ActivePet:     nil,
		Pets:          storedPetsToProtocolList(pets),
	})
	room.runLocked(func(r *MapRoom) {
		r.broadcastExcept(inGameID, protocol.TypePetState, protocol.PetStateResp{
			OK:            true,
			Event:         "dismissed",
			OwnerInGameID: inGameID,
			ActivePet:     nil,
		})
	})
}

func (w *World) handlePetFeed(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PetFeedReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:    false,
			Error: "Requisição de alimentação de pet inválida.",
		})
		return
	}

	charID := sess.CharID()
	inGameID, _ := sess.InGameState()
	room := w.sessionRoom(sess)
	if charID <= 0 || inGameID <= 0 || room == nil {
		return
	}

	foodItemID := req.FoodItemID
	if foodItemID == 0 {
		foodItemID = protocol.ItemIDPetFood
	}

	// Strictly block 4479 Super Pet Food and any P2W excluded item.
	if foodItemID == bannedSuperPetFoodItemID || (w.gameData != nil && w.gameData.IsExcludedItem(foodItemID)) {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         "Item bloqueado pela política anti-P2W (Super Pet Food proibido).",
		})
		return
	}

	// If FoodItemUID was supplied, verify the referenced item matches a valid non-P2W pet food.
	if req.FoodItemUID > 0 {
		var resolvedID int
		room.runLocked(func(r *MapRoom) {
			pe, ok := r.getPlayerBySession(sess)
			if !ok || pe.Char == nil {
				return
			}
			for _, it := range pe.Char.Items {
				if it.UID == req.FoodItemUID {
					resolvedID = it.ItemID
					break
				}
			}
		})
		if resolvedID > 0 {
			foodItemID = resolvedID
		}
	}

	restoreAmt, validFood := w.resolvePetFoodRestore(foodItemID)
	if !validFood {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         "Ração inválida ou bloqueada pela política anti-P2W.",
		})
		return
	}

	pets, err := w.store.ListPets(charID)
	if err != nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         "Erro ao carregar pets do personagem.",
		})
		return
	}

	var target *store.StoredPet
	for i := range pets {
		if req.PetUID > 0 && pets[i].UID == req.PetUID {
			cp := pets[i]
			target = &cp
			break
		}
		if req.PetUID == 0 && pets[i].IsActive {
			cp := pets[i]
			target = &cp
			break
		}
	}
	if target == nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Pets:          storedPetsToProtocolList(pets),
			Error:         "Pet não encontrado para alimentar.",
		})
		return
	}

	// Consume 1 unit of Pet Food atomically inside MapRoom and persist character.
	var (
		consumed bool
		invResp  protocol.InventoryUpdateResp
	)
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}
		if !socialConsumeItemLocked(pe.Char, foodItemID, req.FoodItemUID, 1) {
			return
		}
		if saveErr := r.store.SaveCharacter(pe.Char); saveErr != nil {
			return
		}
		consumed = true
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "pet_feed"
	})
	if !consumed {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Pets:          storedPetsToProtocolList(pets),
			Error:         fmt.Sprintf("Você não possui ração (item %d) no inventário.", foodItemID),
		})
		return
	}

	// Update satiety (0..100), EXP, level, and canonical evolution chain (10->11->12, 13->14->15).
	target.Satiety += restoreAmt
	if target.Satiety > petMaxSatiety {
		target.Satiety = petMaxSatiety
	}
	target.Exp += petFeedExpGain
	for target.Exp >= petExpPerLevel {
		target.Exp -= petExpPerLevel
		target.Level++
	}

	evolved := false
	if w.gameData != nil {
		if petDef, ok := w.gameData.GetPet(target.PetID); ok && petDef != nil && petDef.EvolutionNextID > 0 {
			canEvolve := false
			if nextDef, hasNext := w.gameData.GetPet(petDef.EvolutionNextID); hasNext && nextDef != nil {
				// Stage 1 -> Stage 2 at Lv 10; Stage 2 -> Stage 3 at Lv 20.
				if nextDef.EvolutionNextID > 0 {
					canEvolve = target.Level >= petStage2EvolutionLevel
				} else {
					canEvolve = target.Level >= petStage3EvolutionLevel
				}
				if canEvolve {
					oldDefaultName := petDef.Name
					target.PetID = nextDef.ID
					if target.Name == "" || target.Name == oldDefaultName {
						target.Name = nextDef.Name
					}
					evolved = true
				}
			}
		}
	}

	if _, err := w.store.UpsertPet(*target); err != nil {
		sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
			OK:            false,
			OwnerInGameID: inGameID,
			Error:         fmt.Sprintf("Erro ao salvar estado do pet: %v", err),
		})
		return
	}

	if target.IsActive {
		room.setPlayerActivePet(sess, target)
	}
	updatedPets, _ := w.store.ListPets(charID)
	event := "fed"
	if evolved {
		event = "evolved"
	}

	sess.Send(protocol.TypeInventoryUpdate, 0, invResp)
	sess.Send(protocol.TypePetState, seq, protocol.PetStateResp{
		OK:            true,
		Event:         event,
		OwnerInGameID: inGameID,
		ActivePet:     storedPetToProtocol(findActiveStoredPet(updatedPets)),
		Pets:          storedPetsToProtocolList(updatedPets),
	})
}

// socialAddItemToCharLocked adds an item instance to ch respecting EffectiveMaxStack and TargetContainer
// (strictly forbidding Container 4 Cash), returning the added/merged ItemInstance.
func socialAddItemToCharLocked(ch *store.Character, gd *data.GameData, itemID, amount int) store.ItemInstance {
	maxStack := 1
	targetContainer := store.ContainerEtc
	if gd != nil {
		if def, ok := gd.GetItem(itemID); ok && def != nil {
			maxStack = def.EffectiveMaxStack()
			targetContainer = def.TargetContainer()
		}
	}
	if targetContainer == data.ContainerCashForbidden {
		targetContainer = store.ContainerEtc
	}

	// Merge into existing stack if stackable.
	if maxStack > 1 {
		for i := range ch.Items {
			if ch.Items[i].Container == targetContainer && ch.Items[i].ItemID == itemID && ch.Items[i].Count < maxStack {
				space := maxStack - ch.Items[i].Count
				add := amount
				if add > space {
					add = space
				}
				ch.Items[i].Count += add
				amount -= add
				if amount <= 0 {
					ch.SyncLegacyViews()
					return ch.Items[i]
				}
			}
		}
	}

	var lastAdded store.ItemInstance
	for amount > 0 {
		chunk := amount
		if chunk > maxStack {
			chunk = maxStack
		}
		usedSlots := make(map[int]struct{}, len(ch.Items))
		for _, it := range ch.Items {
			if it.Container == targetContainer {
				usedSlots[it.Slot] = struct{}{}
			}
		}
		slot := 0
		for {
			if _, used := usedSlots[slot]; !used {
				break
			}
			slot++
		}
		inst := store.ItemInstance{
			ItemID:    itemID,
			Container: targetContainer,
			Slot:      slot,
			Count:     chunk,
		}
		ch.Items = append(ch.Items, inst)
		lastAdded = inst
		amount -= chunk
	}
	ch.SyncLegacyViews()
	return lastAdded
}

func (w *World) handlePetLoot(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PetLootReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:    false,
			Error: "Requisição de auto-loot de pet inválida.",
		})
		return
	}

	inGameID, _ := sess.InGameState()
	room := w.sessionRoom(sess)
	if inGameID <= 0 || room == nil {
		return
	}

	// Apply any pending satiety decay before authorizing auto-loot.
	now := time.Now()
	w.tickCharPetSatiety(sess, now)

	snap, ok := room.PlayerSnapshot(inGameID)
	if !ok || snap.Dead || snap.Char == nil || snap.Char.HP <= 0 {
		sess.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:       false,
			ObjectID: req.DropObjectID,
			Error:    "Jogador indisponível para coletar itens.",
		})
		return
	}
	if snap.ActivePet == nil {
		sess.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:       false,
			ObjectID: req.DropObjectID,
			Error:    "Nenhum pet ativo invocado para auto-loot.",
		})
		return
	}
	if snap.ActivePet.Satiety <= 0 {
		sess.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:       false,
			ObjectID: req.DropObjectID,
			Error:    "Seu pet está com saciedade 0 e não pode coletar itens.",
		})
		return
	}

	// Validate distance (<= 160px), TTRO / Party LootMode, and anti-P2W exclusion atomically.
	picked, err := room.PickupDropRaw(inGameID, req.DropObjectID, DropPickupMaxDist, now)
	if err != nil {
		sess.Send(protocol.TypeDropPickup, seq, protocol.DropPickupResp{
			OK:       false,
			ObjectID: req.DropObjectID,
			Error:    err.Error(),
		})
		return
	}

	var (
		resp    protocol.DropPickupResp
		invResp protocol.InventoryUpdateResp
	)
	room.runLocked(func(r *MapRoom) {
		pe, exists := r.getPlayerBySession(sess)
		if !exists || pe.Char == nil {
			return
		}
		resp = protocol.DropPickupResp{
			OK:             true,
			ObjectID:       picked.ObjectID,
			PickerInGameID: pe.InGameID,
			ItemID:         picked.ItemID,
			Amount:         picked.Amount,
		}
		if picked.ItemID == protocol.ItemIDZed {
			resp.IsZed = true
			if int64(pe.Char.Zed)+int64(picked.Amount) <= store.MaxZed {
				pe.Char.Zed += picked.Amount
			} else {
				pe.Char.Zed = int(store.MaxZed)
			}
			resp.Zed = int64(pe.Char.Zed)
		} else {
			added := socialAddItemToCharLocked(pe.Char, r.gameData, picked.ItemID, picked.Amount)
			protoItems := itemInstancesToProtocol([]store.ItemInstance{added})
			if len(protoItems) > 0 {
				resp.Item = &protoItems[0]
			}
		}
		_ = r.store.SaveCharacter(pe.Char)
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "pet_loot"

		r.broadcastAll(protocol.TypeDropDisappear, protocol.DropDisappear{
			ObjectID: picked.ObjectID,
			Reason:   "picked_up",
		})
	})

	sess.Send(protocol.TypeDropPickup, seq, resp)
	sess.Send(protocol.TypeInventoryUpdate, 0, invResp)
}
