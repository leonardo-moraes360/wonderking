package bdd

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func wiringContainsInt(slice []int, target int) bool {
	for _, v := range slice {
		if v == target {
			return true
		}
	}
	return false
}

func wiringCountItemInCharacter(ch *store.Character, itemID int) int {
	if ch == nil {
		return 0
	}
	total := 0
	for _, it := range ch.Items {
		if it.ItemID == itemID {
			total += it.Count
		}
	}
	return total
}

func wiringCountItemInSnapshot(snap protocol.WorldSnapshot, itemID int) int {
	total := 0
	if len(snap.Self.Items) > 0 {
		for _, it := range snap.Self.Items {
			if it.ItemID == itemID {
				total += it.Count
			}
		}
		return total
	}
	for _, it := range snap.Self.Inventory {
		if it.ItemID == itemID {
			total += it.Amount
		}
	}
	return total
}

func registerWiringClientServerSteps(r *Registry) {
	// =========================================================================
	// Shared restart helper step for Feature 11
	// =========================================================================
	r.Step(`o servidor e reiniciado mantendo o mesmo banco SQLite WAL para validacao de wiring`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		return ctx.RestartServer()
	})

	// =========================================================================
	// Scenario 11.1: MonsterBook A/B/C persistence + PassiveBonus -> DerivedStats
	// =========================================================================
	r.Step(`o cliente wiring "([^"]+)" entrou no mapa (\d+) com as cartas A/B/C do Puma Amarelo \(4480, 4481, 4482\) e a carta Cash proibida 4506`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		return ctx.loginSeededAndEnter(alias, "wire_mb_"+alias, "WireMB", 1, mapID, func(ch *store.Character) {
			ch.Level = 5
			ch.Items = append(ch.Items,
				store.ItemInstance{ItemID: 4480, Container: store.ContainerEtc, Slot: 0, Count: 1},
				store.ItemInstance{ItemID: 4481, Container: store.ContainerEtc, Slot: 1, Count: 1},
				store.ItemInstance{ItemID: 4482, Container: store.ContainerEtc, Slot: 2, Count: 1},
				store.ItemInstance{ItemID: 4506, Container: store.ContainerEtc, Slot: 3, Count: 1},
			)
		})
	})

	r.Step(`"([^"]+)" registra o baseline de DerivedStats e tenta usar a carta Cash proibida 4506 via inventory\.use`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		snap := ctx.snapshots[alias]
		room := ctx.w.Room(snap.MapID)
		if room == nil {
			return fmt.Errorf("room %d not found", snap.MapID)
		}
		info, ok := room.PlayerSnapshot(snap.Self.InGameID)
		if !ok {
			return fmt.Errorf("player %q not found in room %d", alias, snap.MapID)
		}
		ctx.savedInt["mb_base_maxhp"] = info.Char.MaxHP
		ctx.savedInt["mb_base_maxmp"] = info.Char.MaxMP
		ctx.savedInt["mb_base_melee"] = info.Derived.Melee
		ctx.savedInt["mb_base_min_melee"] = info.Derived.MinMelee
		ctx.savedInt["mb_base_max_melee"] = info.Derived.MaxMelee
		ctx.savedInt["mb_base_magic"] = info.Derived.MagicPower
		ctx.savedInt["mb_base_def"] = info.Derived.PhysDef

		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeInventoryUse, protocol.InventoryUseReq{
			Container: store.ContainerEtc,
			Slot:      3,
			ItemID:    4506,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.InventoryUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastInvUpdate[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a carta Cash proibida 4506 sem alterar o Livro de Monstros`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastInvUpdate["colecionador"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected banned Cash card 4506 rejected, got %+v", resp)
		}
		charID := ctx.snapshots["colecionador"].Self.CharID
		cards, err := ctx.st.MonsterBookListCards(charID)
		if err != nil {
			return fmt.Errorf("MonsterBookListCards: %w", err)
		}
		if len(cards) != 0 {
			return fmt.Errorf("expected 0 registered cards after banned Cash card attempt, got %+v", cards)
		}
		entries, err := ctx.st.MonsterBookList(charID)
		if err != nil {
			return fmt.Errorf("MonsterBookList: %w", err)
		}
		if len(entries) != 0 {
			return fmt.Errorf("expected 0 unlocked mobs after banned Cash card attempt, got %+v", entries)
		}
		return nil
	})

	r.Step(`"([^"]+)" usa as cartas A \(4480\), B \(4481\) e C \(4482\) do Puma Amarelo via inventory\.use`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cards := []struct {
			slot   int
			itemID int
		}{
			{0, 4480},
			{1, 4481},
			{2, 4482},
		}
		for _, c := range cards {
			cl.Drain()
			if _, err := cl.Send(protocol.TypeInventoryUse, protocol.InventoryUseReq{
				Container: store.ContainerEtc,
				Slot:      c.slot,
				ItemID:    c.itemID,
			}); err != nil {
				return err
			}
			var gotInv, gotMB, gotStats bool
			deadline := time.Now().Add(defaultRecvTimeout)
			for time.Now().Before(deadline) && (!gotInv || !gotMB || !gotStats) {
				env, ok := cl.Recv(time.Until(deadline))
				if !ok {
					break
				}
				switch env.Type {
				case protocol.TypeInventoryUpdate:
					inv, err := decodePayload[protocol.InventoryUpdateResp](env)
					if err != nil {
						return err
					}
					if !inv.OK {
						return fmt.Errorf("inventory.use card %d failed: %+v", c.itemID, inv)
					}
					ctx.lastInvUpdate[alias] = inv
					gotInv = true
				case protocol.TypeMonsterBookState:
					mb, err := decodePayload[protocol.MonsterBookStateResp](env)
					if err != nil {
						return err
					}
					ctx.lastMonsterBook[alias] = mb
					gotMB = true
				case protocol.TypePlayerStatsUpdate:
					su, err := decodePayload[protocol.PlayerStatsUpdateResp](env)
					if err != nil {
						return err
					}
					ctx.lastStatsUpdate[alias] = su
					gotStats = true
				}
			}
			if !gotInv {
				return fmt.Errorf("timed out waiting for inventory.update after using card %d", c.itemID)
			}
			if !gotMB {
				return fmt.Errorf("timed out waiting for monsterbook.state after using card %d", c.itemID)
			}
			if !gotStats {
				return fmt.Errorf("timed out waiting for player.stats_update after using card %d (PassiveBonus -> DerivedStats wiring)", c.itemID)
			}
		}
		return nil
	})

	r.Step(`o servidor persiste as 3 cartas em character_monsterbook_cards e emite monsterbook\.state com cards_collected, registered_cards e passive_bonus`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		charID := ctx.snapshots["colecionador"].Self.CharID
		dbCards, err := ctx.st.MonsterBookListCards(charID)
		if err != nil {
			return fmt.Errorf("MonsterBookListCards: %w", err)
		}
		if len(dbCards) != 3 {
			return fmt.Errorf("expected 3 persisted rows in character_monsterbook_cards, got %d: %+v", len(dbCards), dbCards)
		}
		dbCardIDs := make([]int, 0, len(dbCards))
		for _, c := range dbCards {
			if c.MobID != 21 {
				return fmt.Errorf("expected persisted card mob_id=21, got %+v", c)
			}
			dbCardIDs = append(dbCardIDs, c.CardItemID)
		}
		for _, want := range []int{4480, 4481, 4482} {
			if !wiringContainsInt(dbCardIDs, want) {
				return fmt.Errorf("card %d missing from SQLite character_monsterbook_cards: %v", want, dbCardIDs)
			}
		}

		mb := ctx.lastMonsterBook["colecionador"]
		if !mb.OK {
			return fmt.Errorf("expected OK monsterbook.state, got %+v", mb)
		}
		for _, want := range []int{4480, 4481, 4482} {
			if !wiringContainsInt(mb.RegisteredCards, want) {
				return fmt.Errorf("expected registered_cards to contain %d, got %v", want, mb.RegisteredCards)
			}
		}
		var pumaEntry *protocol.MonsterBookEntry
		for i := range mb.UnlockedMobs {
			if mb.UnlockedMobs[i].MobID == 21 {
				pumaEntry = &mb.UnlockedMobs[i]
				break
			}
		}
		if pumaEntry == nil {
			return fmt.Errorf("expected MobID 21 in unlocked_mobs, got %+v", mb.UnlockedMobs)
		}
		for _, want := range []int{4480, 4481, 4482} {
			if !wiringContainsInt(pumaEntry.CardsCollected, want) {
				return fmt.Errorf("expected Mob 21 cards_collected to contain %d, got %v", want, pumaEntry.CardsCollected)
			}
			if !wiringContainsInt(pumaEntry.CardsRequired, want) {
				return fmt.Errorf("expected Mob 21 cards_required to contain %d, got %v", want, pumaEntry.CardsRequired)
			}
		}
		if mb.PassiveBonus == nil {
			return fmt.Errorf("expected non-nil passive_bonus in monsterbook.state, got nil")
		}
		// 1 unique mob (+5 HP, +2 MP, +1 Def) + 1 completed 3-card set (+15 HP, +5 MP, +2 Melee, +2 Magic) = +20 HP, +7 MP, +1 Def, +2 Atk/MAtk
		if mb.PassiveBonus.MaxHP < 20 || mb.PassiveBonus.MaxMP < 7 || mb.PassiveBonus.Def < 1 || mb.PassiveBonus.MaxAtk < 2 || mb.PassiveBonus.MaxMAtk < 2 {
			return fmt.Errorf("expected full 3-card set passive_bonus (>=20 HP, >=7 MP, >=1 Def, >=2 Atk/MAtk), got %+v", mb.PassiveBonus)
		}
		ctx.savedInt["mb_pb_maxhp"] = mb.PassiveBonus.MaxHP
		ctx.savedInt["mb_pb_maxmp"] = mb.PassiveBonus.MaxMP
		ctx.savedInt["mb_pb_def"] = mb.PassiveBonus.Def
		ctx.savedInt["mb_pb_atk"] = mb.PassiveBonus.MaxAtk
		ctx.savedInt["mb_pb_matk"] = mb.PassiveBonus.MaxMAtk
		return nil
	})

	r.Step(`o servidor emite player\.stats_update refletindo o aumento efetivo de DerivedStats pelo bonus passivo do MonsterBook`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		su := ctx.lastStatsUpdate["colecionador"]
		if !su.OK {
			return fmt.Errorf("expected OK player.stats_update, got %+v", su)
		}
		wantMinHP := ctx.savedInt["mb_base_maxhp"] + ctx.savedInt["mb_pb_maxhp"]
		wantMinMP := ctx.savedInt["mb_base_maxmp"] + ctx.savedInt["mb_pb_maxmp"]
		wantMinDef := ctx.savedInt["mb_base_def"] + ctx.savedInt["mb_pb_def"]
		wantMinMelee := ctx.savedInt["mb_base_melee"] + ctx.savedInt["mb_pb_atk"]
		wantMinMagic := ctx.savedInt["mb_base_magic"] + ctx.savedInt["mb_pb_matk"]

		if su.MaxHP < wantMinHP {
			return fmt.Errorf("expected MaxHP >= %d (base %d + bonus %d), got %d", wantMinHP, ctx.savedInt["mb_base_maxhp"], ctx.savedInt["mb_pb_maxhp"], su.MaxHP)
		}
		if su.MaxMP < wantMinMP {
			return fmt.Errorf("expected MaxMP >= %d (base %d + bonus %d), got %d", wantMinMP, ctx.savedInt["mb_base_maxmp"], ctx.savedInt["mb_pb_maxmp"], su.MaxMP)
		}
		if su.Derived.PhysDef < wantMinDef {
			return fmt.Errorf("expected Derived.PhysDef >= %d (base %d + bonus %d), got %d", wantMinDef, ctx.savedInt["mb_base_def"], ctx.savedInt["mb_pb_def"], su.Derived.PhysDef)
		}
		if su.Derived.Melee < wantMinMelee && su.Derived.MaxMelee < ctx.savedInt["mb_base_max_melee"]+ctx.savedInt["mb_pb_atk"] {
			return fmt.Errorf("expected Derived.Melee/MaxMelee boosted by +%d (base melee=%d max=%d), got melee=%d max=%d",
				ctx.savedInt["mb_pb_atk"], ctx.savedInt["mb_base_melee"], ctx.savedInt["mb_base_max_melee"], su.Derived.Melee, su.Derived.MaxMelee)
		}
		if su.Derived.MagicPower < wantMinMagic {
			return fmt.Errorf("expected Derived.MagicPower >= %d (base %d + bonus %d), got %d", wantMinMagic, ctx.savedInt["mb_base_magic"], ctx.savedInt["mb_pb_matk"], su.Derived.MagicPower)
		}
		return nil
	})

	r.Step(`"([^"]+)" reconecta no mundo e consulta monsterbook\.list`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		username := ctx.clientUser[alias]
		slot := ctx.clientSlot[alias]
		charName := ctx.snapshots[alias].Self.Name
		classID := ctx.snapshots[alias].Self.ClassID
		if _, err := ctx.LoginCreateAndEnterOnChannel(alias, username, username, charName, slot, classID, 1); err != nil {
			return err
		}
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMonsterBookList, map[string]any{}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMonsterBookState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mb, err := decodePayload[protocol.MonsterBookStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMonsterBook[alias] = mb
		return nil
	})

	r.Step(`o monsterbook\.state pos-restart preserva cards_collected, registered_cards e passive_bonus do Puma Amarelo 21`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		mb := ctx.lastMonsterBook["colecionador"]
		if !mb.OK || mb.PassiveBonus == nil {
			return fmt.Errorf("expected OK monsterbook.state with passive_bonus after restart, got %+v", mb)
		}
		for _, want := range []int{4480, 4481, 4482} {
			if !wiringContainsInt(mb.RegisteredCards, want) {
				return fmt.Errorf("post-restart registered_cards missing %d: %v", want, mb.RegisteredCards)
			}
		}
		found := false
		for _, e := range mb.UnlockedMobs {
			if e.MobID == 21 {
				found = true
				for _, want := range []int{4480, 4481, 4482} {
					if !wiringContainsInt(e.CardsCollected, want) {
						return fmt.Errorf("post-restart Mob 21 cards_collected missing %d: %v", want, e.CardsCollected)
					}
				}
			}
		}
		if !found {
			return fmt.Errorf("post-restart Mob 21 missing from unlocked_mobs: %+v", mb.UnlockedMobs)
		}
		if mb.PassiveBonus.MaxHP != ctx.savedInt["mb_pb_maxhp"] ||
			mb.PassiveBonus.MaxMP != ctx.savedInt["mb_pb_maxmp"] ||
			mb.PassiveBonus.Def != ctx.savedInt["mb_pb_def"] ||
			mb.PassiveBonus.MaxAtk != ctx.savedInt["mb_pb_atk"] {
			return fmt.Errorf("post-restart passive_bonus mismatch: got %+v, want HP=%d MP=%d Def=%d Atk=%d",
				mb.PassiveBonus, ctx.savedInt["mb_pb_maxhp"], ctx.savedInt["mb_pb_maxmp"], ctx.savedInt["mb_pb_def"], ctx.savedInt["mb_pb_atk"])
		}
		return nil
	})

	r.Step(`os DerivedStats de "([^"]+)" pos-restart mantem o bonus passivo aplicado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		snap := ctx.snapshots[alias]
		room := ctx.w.Room(snap.MapID)
		if room == nil {
			return fmt.Errorf("room %d not found post-restart", snap.MapID)
		}
		info, ok := room.PlayerSnapshot(snap.Self.InGameID)
		if !ok {
			return fmt.Errorf("player %q not found in room %d post-restart", alias, snap.MapID)
		}
		wantMinHP := ctx.savedInt["mb_base_maxhp"] + ctx.savedInt["mb_pb_maxhp"]
		wantMinDef := ctx.savedInt["mb_base_def"] + ctx.savedInt["mb_pb_def"]
		if info.Char.MaxHP < wantMinHP {
			return fmt.Errorf("post-restart MaxHP=%d < expected %d", info.Char.MaxHP, wantMinHP)
		}
		if info.Derived.PhysDef < wantMinDef {
			return fmt.Errorf("post-restart PhysDef=%d < expected %d", info.Derived.PhysDef, wantMinDef)
		}
		return nil
	})

	// =========================================================================
	// Scenario 11.2: Quickslots A/S/D/F persistence + snapshot reload
	// =========================================================================
	r.Step(`o cliente wiring "([^"]+)" entrou no mapa (\d+) para configurar quickslots A/S/D/F`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		return ctx.loginSeededAndEnter(alias, "wire_qs_"+alias, "WireQS", 1, mapID, nil)
	})

	r.Step(`"([^"]+)" configura o quickslot 0 com item 380, o quickslot 1 com skill 1 e o quickslot 2 com item 432 via player\.set_quickslot`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		reqs := []protocol.PlayerSetQuickslotReq{
			{Slot: 0, Kind: protocol.QuickslotKindItem, ID: 380},
			{Slot: 1, Kind: protocol.QuickslotKindSkill, ID: 1},
			{Slot: 2, Kind: protocol.QuickslotKindItem, ID: 432},
		}
		for _, req := range reqs {
			cl.Drain()
			if _, err := cl.Send(protocol.TypePlayerSetQuickslot, req); err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypePlayerQuickslotsUpdate, defaultRecvTimeout)
			if err != nil {
				return err
			}
			resp, err := decodePayload[protocol.PlayerQuickslotsUpdateResp](env)
			if err != nil {
				return err
			}
			if !resp.OK {
				return fmt.Errorf("player.set_quickslot %+v failed: %+v", req, resp)
			}
			ctx.lastQuickslots[alias] = resp
		}
		return nil
	})

	r.Step(`o servidor confirma os 3 quickslots em player\.quickslots_update`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastQuickslots["aventureiro"]
		if !resp.OK || len(resp.Quickslots) != 3 {
			return fmt.Errorf("expected 3 quickslots confirmed, got %+v", resp)
		}
		bySlot := make(map[int]protocol.QuickslotEntry, 3)
		for _, q := range resp.Quickslots {
			bySlot[q.Slot] = q
		}
		if bySlot[0] != (protocol.QuickslotEntry{Slot: 0, Kind: "item", ID: 380}) ||
			bySlot[1] != (protocol.QuickslotEntry{Slot: 1, Kind: "skill", ID: 1}) ||
			bySlot[2] != (protocol.QuickslotEntry{Slot: 2, Kind: "item", ID: 432}) {
			return fmt.Errorf("quickslots content mismatch: %+v", resp.Quickslots)
		}
		return nil
	})

	r.Step(`"([^"]+)" tenta configurar um slot invalido \(4\) e um item P2W excluido \(4352\) via player\.set_quickslot`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		invalids := []struct {
			key string
			req protocol.PlayerSetQuickslotReq
		}{
			{"qs_err_slot", protocol.PlayerSetQuickslotReq{Slot: 4, Kind: protocol.QuickslotKindItem, ID: 380}},
			{"qs_err_p2w", protocol.PlayerSetQuickslotReq{Slot: 3, Kind: protocol.QuickslotKindItem, ID: 4352}},
		}
		for _, inv := range invalids {
			cl.Drain()
			if _, err := cl.Send(protocol.TypePlayerSetQuickslot, inv.req); err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypePlayerQuickslotsUpdate, defaultRecvTimeout)
			if err != nil {
				return err
			}
			resp, err := decodePayload[protocol.PlayerQuickslotsUpdateResp](env)
			if err != nil {
				return err
			}
			if resp.OK || resp.Error == "" {
				return fmt.Errorf("expected rejection for %s (%+v), got %+v", inv.key, inv.req, resp)
			}
			ctx.savedStr[inv.key] = resp.Error
		}
		return nil
	})

	r.Step(`o servidor rejeita ambas as configuracoes invalidas sem corromper os quickslots salvos`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		if ctx.savedStr["qs_err_slot"] == "" || ctx.savedStr["qs_err_p2w"] == "" {
			return fmt.Errorf("expected both invalid quickslot errors recorded")
		}
		charID := ctx.snapshots["aventureiro"].Self.CharID
		rows, err := ctx.st.ListQuickslots(charID)
		if err != nil {
			return fmt.Errorf("ListQuickslots: %w", err)
		}
		if len(rows) != 3 {
			return fmt.Errorf("expected 3 uncorrupted quickslots in SQLite, got %+v", rows)
		}
		return nil
	})

	r.Step(`"([^"]+)" limpa o quickslot (\d+) via player\.set_quickslot com kind vazio`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		slot, _ := strconv.Atoi(args[1])
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypePlayerSetQuickslot, protocol.PlayerSetQuickslotReq{
			Slot: slot,
			Kind: protocol.QuickslotKindEmpty,
			ID:   0,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerQuickslotsUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PlayerQuickslotsUpdateResp](env)
		if err != nil {
			return err
		}
		ctx.lastQuickslots[alias] = resp
		return nil
	})

	r.Step(`o servidor remove o quickslot 2 mantendo apenas os slots 0 e 1 em player\.quickslots_update`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastQuickslots["aventureiro"]
		if !resp.OK || len(resp.Quickslots) != 2 {
			return fmt.Errorf("expected 2 quickslots after clearing slot 2, got %+v", resp)
		}
		sort.Slice(resp.Quickslots, func(i, j int) bool { return resp.Quickslots[i].Slot < resp.Quickslots[j].Slot })
		if resp.Quickslots[0] != (protocol.QuickslotEntry{Slot: 0, Kind: "item", ID: 380}) ||
			resp.Quickslots[1] != (protocol.QuickslotEntry{Slot: 1, Kind: "skill", ID: 1}) {
			return fmt.Errorf("unexpected remaining quickslots: %+v", resp.Quickslots)
		}
		return nil
	})

	r.Step(`"([^"]+)" reconecta no mundo recebendo world\.snapshot`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		username := ctx.clientUser[alias]
		slot := ctx.clientSlot[alias]
		charName := ctx.snapshots[alias].Self.Name
		classID := ctx.snapshots[alias].Self.ClassID
		_, err := ctx.LoginCreateAndEnterOnChannel(alias, username, username, charName, slot, classID, 1)
		return err
	})

	r.Step(`o world\.snapshot de "([^"]+)" devolve exatamente os quickslots persistidos nos slots 0 \(item 380\) e 1 \(skill 1\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		snap := ctx.snapshots[args[0]]
		qs := append([]protocol.QuickslotEntry(nil), snap.Self.Quickslots...)
		if len(qs) != 2 {
			return fmt.Errorf("expected exactly 2 quickslots in post-restart world.snapshot, got %+v", qs)
		}
		sort.Slice(qs, func(i, j int) bool { return qs[i].Slot < qs[j].Slot })
		if qs[0] != (protocol.QuickslotEntry{Slot: 0, Kind: "item", ID: 380}) ||
			qs[1] != (protocol.QuickslotEntry{Slot: 1, Kind: "skill", ID: 1}) {
			return fmt.Errorf("post-restart world.snapshot quickslots mismatch: %+v", qs)
		}
		return nil
	})

	// =========================================================================
	// Scenario 11.3: Hostile Mob AI (Map 302 Puma 21) -> Rest cancel -> Death -> Revive
	// =========================================================================
	r.Step(`o cliente wiring "([^"]+)" entrou no mapa (\d+) proximo a um Puma Amarelo hostil \(21\) com HP reduzido para teste de combate`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		if err := ctx.loginSeededAndEnter(alias, "wire_mob_"+alias, "WireMobAI", 1, mapID, nil); err != nil {
			return err
		}
		room := ctx.w.Room(mapID)
		if room == nil {
			return fmt.Errorf("room %d not found", mapID)
		}
		var pumaX, pumaY float64
		var pumaOID int
		for _, n := range room.NPCsSnapshot() {
			if n.NpcID == 21 && n.Alive {
				pumaOID = n.ObjectID
				pumaX = n.X
				pumaY = n.Y
				break
			}
		}
		if pumaOID == 0 {
			return fmt.Errorf("no alive Yellow Puma (21) found on map %d", mapID)
		}
		ctx.mobOID = pumaOID

		// Position player ~95px from the Puma on the same foothold (inside aggro, outside melee <=80px so Puma must move first!).
		targetX := pumaX - 95
		if targetX < 40 {
			targetX = pumaX + 95
		}
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypePlayerMove, protocol.PlayerMove{
			InGameID: ctx.snapshots[alias].Self.InGameID,
			X:        targetX,
			Y:        pumaY,
			Facing:   1,
		}); err != nil {
			return err
		}
		time.Sleep(30 * time.Millisecond)

		// Lower HP to 15 (survives 1st hit so Rest interruption is observable before death, then dies quickly on next hits).
		igid := ctx.snapshots[alias].Self.InGameID
		info, ok := room.PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player %q not found in room %d", alias, mapID)
		}
		if info.Char.HP > 15 {
			_, died := room.ApplyPlayerDamage(igid, info.Char.HP-15)
			if died {
				return fmt.Errorf("setup damage unexpectedly killed player")
			}
		}
		ctx.baseTime = time.Now()
		return nil
	})

	r.Step(`"([^"]+)" entra em descanso via player\.rest \(SID 41\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		reqSeq, err := cl.Send(protocol.TypePlayerRest, protocol.PlayerRestReq{Resting: true})
		if err != nil {
			return err
		}
		deadline := time.Now().Add(defaultRecvTimeout)
		for time.Now().Before(deadline) {
			env, ok := cl.Recv(time.Until(deadline))
			if !ok {
				break
			}
			if env.Type == protocol.TypePlayerBuffUpdate && env.Seq == reqSeq {
				bu, err := decodePayload[protocol.PlayerBuffUpdate](env)
				if err != nil {
					return err
				}
				if bu.Buff != nil && bu.Buff.SkillID == data.RestBuffSkillID && (bu.Action == "applied" || bu.Action == "refreshed") {
					ctx.savedInt["rest_applied_"+alias] = 1
					return nil
				}
				return fmt.Errorf("unexpected player.buff_update for rest: %+v", bu)
			}
		}
		return fmt.Errorf("client %q timed out waiting for player.buff_update (seq=%d) on player.rest", alias, reqSeq)
	})

	r.Step(`"([^"]+)" recebe player\.buff_update confirmando Rest SID 41 ativo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		if ctx.savedInt["rest_applied_"+alias] != 1 {
			return fmt.Errorf("expected Rest SID 41 applied via player.buff_update for %q", alias)
		}
		snap := ctx.snapshots[alias]
		info, ok := ctx.w.Room(snap.MapID).PlayerSnapshot(snap.Self.InGameID)
		if !ok {
			return fmt.Errorf("player %q not found in room %d", alias, snap.MapID)
		}
		for _, b := range info.Buffs {
			if b.SkillID == data.RestBuffSkillID {
				return nil
			}
		}
		return fmt.Errorf("expected Rest buff SID %d active in PlayerSnapshot, got %+v", data.RestBuffSkillID, info.Buffs)
	})

	r.Step(`avanco ticks deterministicos de combate no mapa (\d+) ate o Puma Amarelo 21 se mover, atacar e derrotar "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[0])
		alias := args[1]
		room := ctx.w.Room(mapID)
		if room == nil {
			return fmt.Errorf("room %d not found", mapID)
		}
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		igid := ctx.snapshots[alias].Self.InGameID

		var (
			moves       []protocol.MobMove
			attacks     []protocol.MobAttack
			gotDeath    bool
			deathMsg    protocol.PlayerDeath
			restCleared bool
			tickTime    = time.Now().Add(50 * time.Millisecond)
		)

		drainFrame := func(env protocol.Envelope) {
			switch env.Type {
			case protocol.TypeMobMove:
				if mm, err := decodePayload[protocol.MobMove](env); err == nil {
					moves = append(moves, mm)
				}
			case protocol.TypeMobAttack:
				if ma, err := decodePayload[protocol.MobAttack](env); err == nil && ma.TargetInGameID == igid {
					attacks = append(attacks, ma)
					// Check immediately after first attack that Rest buff SID 41 was interrupted.
					if info, ok := room.PlayerSnapshot(igid); ok {
						hasRest := false
						for _, b := range info.Buffs {
							if b.SkillID == data.RestBuffSkillID {
								hasRest = true
								break
							}
						}
						if !hasRest {
							restCleared = true
						}
					}
				}
			case protocol.TypePlayerDeath:
				if pd, err := decodePayload[protocol.PlayerDeath](env); err == nil && pd.InGameID == igid {
					deathMsg = pd
					gotDeath = true
				}
			}
		}

		// Step deterministic clock up to 160 ticks (250ms each = 40s simulated time).
		for step := 1; step <= 160 && !gotDeath; step++ {
			tickTime = tickTime.Add(250 * time.Millisecond)
			room.TickAt(tickTime)
			for {
				env, ok := cl.Recv(10 * time.Millisecond)
				if !ok {
					break
				}
				drainFrame(env)
			}
		}

		ctx.mobMoves[alias] = moves
		ctx.mobAttacks[alias] = attacks
		ctx.lastDeath[alias] = deathMsg
		ctx.baseTime = tickTime
		if restCleared {
			ctx.savedInt["mob_ai_rest_cleared"] = 1
		}
		if !gotDeath {
			return fmt.Errorf("player %q was not defeated after 160 deterministic combat ticks (moves=%d attacks=%d)",
				alias, len(moves), len(attacks))
		}
		return nil
	})

	r.Step(`"([^"]+)" recebeu mob\.move valido ancorado em foothold e mob\.attack autoritativo interrompendo Rest SID 41`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		moves := ctx.mobMoves[alias]
		attacks := ctx.mobAttacks[alias]
		if len(moves) == 0 {
			return fmt.Errorf("expected at least 1 mob.move frame, got 0")
		}
		validMove := false
		for _, m := range moves {
			if m.ObjectID > 0 && m.X > 10 && m.Y > 0 {
				validMove = true
				break
			}
		}
		if !validMove {
			return fmt.Errorf("expected mob.move anchored on valid foothold (X>10, Y>0), got %+v", moves)
		}
		if len(attacks) == 0 {
			return fmt.Errorf("expected at least 1 mob.attack frame, got 0")
		}
		hasPositiveDmg := false
		hasKillingBlow := false
		for _, a := range attacks {
			if a.Damage > 0 {
				hasPositiveDmg = true
			}
			if a.Dead && a.TargetHP == 0 {
				hasKillingBlow = true
			}
		}
		if !hasPositiveDmg || !hasKillingBlow {
			return fmt.Errorf("expected mob.attack with damage>0 and killing blow (dead=true, hp=0), got %+v", attacks)
		}
		if ctx.savedInt["mob_ai_rest_cleared"] != 1 {
			return fmt.Errorf("expected Rest SID 41 buff to be cleared upon mob attack")
		}
		return nil
	})

	r.Step(`"([^"]+)" recebeu player\.death com RespawnMapID autoritativo e o Puma Amarelo limpou seu target sem continuar atacando`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		snap := ctx.snapshots[alias]
		pd := ctx.lastDeath[alias]
		wantRespawn := ctx.w.ResolveRespawnMapID(302)
		if pd.InGameID != snap.Self.InGameID || pd.RespawnMapID != wantRespawn {
			return fmt.Errorf("unexpected player.death: got %+v, want igid=%d respawn_map_id=%d", pd, snap.Self.InGameID, wantRespawn)
		}

		// Verify Puma cleared its target and emits NO further mob.attack while player is dead.
		room := ctx.w.Room(302)
		for _, n := range room.NPCsSnapshot() {
			if n.ObjectID == ctx.mobOID && n.TargetInGameID == snap.Self.InGameID {
				return fmt.Errorf("expected Puma (oid=%d) to clear target after killing player %d, still targeting %d",
					n.ObjectID, snap.Self.InGameID, n.TargetInGameID)
			}
		}

		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		t := ctx.baseTime
		for i := 0; i < 12; i++ {
			t = t.Add(500 * time.Millisecond)
			room.TickAt(t)
		}
		if err := cl.AssertNoType(protocol.TypeMobAttack, 120*time.Millisecond); err != nil {
			return fmt.Errorf("mob kept attacking dead player: %w", err)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia player\.revive via WebSocket`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypePlayerRevive, protocol.PlayerReviveReq{}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerRevived, defaultRecvTimeout)
		if err != nil {
			return err
		}
		rev, err := decodePayload[protocol.PlayerRevived](env)
		if err != nil {
			return err
		}
		ctx.lastRevived[alias] = rev
		return nil
	})

	r.Step(`o servidor revive "([^"]+)" autoritativamente no RespawnMapID com HP e MP cheios em player\.revived`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		rev := ctx.lastRevived[alias]
		wantRespawn := ctx.w.ResolveRespawnMapID(302)
		if !rev.OK || rev.MapID != wantRespawn || rev.HP <= 0 || rev.HP != rev.MaxHP || rev.MP != rev.MaxMP {
			return fmt.Errorf("unexpected player.revived: got %+v, want OK=true MapID=%d full HP/MP", rev, wantRespawn)
		}
		return nil
	})

	r.Step(`o Espantalho 20 no mapa 301 permanece 100% passivo sem emitir mob\.attack`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter("probe_301", "wire_probe301", "Probe301", 1, 301, nil); err != nil {
			return err
		}
		room301 := ctx.w.Room(301)
		if room301 == nil {
			return fmt.Errorf("room 301 not found")
		}
		var scX, scY float64
		var scOID int
		for _, n := range room301.NPCsSnapshot() {
			if n.NpcID == 20 && n.Alive {
				scOID = n.ObjectID
				scX = n.X
				scY = n.Y
				break
			}
		}
		if scOID == 0 {
			return fmt.Errorf("no alive Scarecrow (20) found on map 301")
		}
		cl, err := ctx.Client("probe_301")
		if err != nil {
			return err
		}
		// Move right next to Scarecrow and even hit it once to confirm it never fights back.
		_, _ = cl.Send(protocol.TypePlayerMove, protocol.PlayerMove{
			InGameID: ctx.snapshots["probe_301"].Self.InGameID,
			X:        scX - 20,
			Y:        scY,
			Facing:   1,
		})
		_, _ = cl.Send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: scOID})
		_, _ = cl.ExpectType(protocol.TypeMobDamaged, defaultRecvTimeout)
		cl.Drain()

		now := time.Now().Add(50 * time.Millisecond)
		for i := 0; i < 12; i++ {
			now = now.Add(500 * time.Millisecond)
			room301.TickAt(now)
		}
		return cl.AssertNoType(protocol.TypeMobAttack, 120*time.Millisecond)
	})

	// =========================================================================
	// Scenario 11.4: Warper Wapi (442) warper_routes in npc.dialog + MapMeta in map.changed
	// =========================================================================
	r.Step(`o cliente wiring "([^"]+)" entrou no mapa (\d+) com (\d+) Zed para usar o Warper Wapi 442`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		zed, _ := strconv.Atoi(args[2])
		ctx.savedInt["wapi_start_zed"] = zed
		return ctx.loginSeededAndEnter(alias, "wire_wapi_"+alias, "WireWapi", 1, mapID, func(ch *store.Character) {
			ch.Zed = zed
			ch.Level = 10
		})
	})

	r.Step(`"([^"]+)" fala com o NPC Warper Wapi 442 no mapa 303 via npc\.talk`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		var wapiOID int
		for _, n := range ctx.snapshots[alias].NPCs {
			if n.NpcID == 442 {
				wapiOID = n.ObjectID
				break
			}
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeNpcTalk, protocol.NpcTalkReq{NpcID: 442, ObjectID: wapiOID}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeNpcDialog, defaultRecvTimeout)
		if err != nil {
			return err
		}
		dlg, err := decodePayload[protocol.NpcDialogResp](env)
		if err != nil {
			return err
		}
		ctx.lastDialog[alias] = dlg
		return nil
	})

	r.Step(`o npc\.dialog retornado contem warper_routes autoritativas incluindo destino 316 \(Dioraf Bridge\)`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		dlg := ctx.lastDialog["viajante"]
		if dlg.NpcID != 442 {
			return fmt.Errorf("expected npc.dialog for 442, got %+v", dlg)
		}
		if len(dlg.WarperRoutes) < 3 {
			return fmt.Errorf("expected >= 3 warper_routes for Wapi 442, got %+v", dlg.WarperRoutes)
		}
		found316 := false
		for _, rt := range dlg.WarperRoutes {
			if rt.DestMapID == 316 {
				found316 = true
				if rt.DestMapName == "" || rt.CostZed <= 0 {
					return fmt.Errorf("expected non-empty dest_map_name and cost_zed>0 for route 316, got %+v", rt)
				}
				ctx.savedInt["wapi_route_316_idx"] = rt.RouteIndex
				ctx.savedInt64["wapi_route_316_cost"] = rt.CostZed
				break
			}
		}
		if !found316 {
			return fmt.Errorf("expected route to map 316 in warper_routes, got %+v", dlg.WarperRoutes)
		}
		return nil
	})

	r.Step(`"([^"]+)" usa warper\.use no NPC 442 para a rota do mapa 316`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeWarperUse, protocol.WarperUseReq{
			NpcID:      442,
			RouteIndex: ctx.savedInt["wapi_route_316_idx"],
		}); err != nil {
			return err
		}
		var gotInv, gotMC bool
		deadline := time.Now().Add(defaultRecvTimeout)
		for time.Now().Before(deadline) && (!gotInv || !gotMC) {
			env, ok := cl.Recv(time.Until(deadline))
			if !ok {
				break
			}
			switch env.Type {
			case protocol.TypeInventoryUpdate:
				inv, err := decodePayload[protocol.InventoryUpdateResp](env)
				if err != nil {
					return err
				}
				ctx.lastInvUpdate[alias] = inv
				gotInv = true
			case protocol.TypeMapChanged:
				mc, err := decodePayload[protocol.MapChangedResp](env)
				if err != nil {
					return err
				}
				ctx.mapChanged[alias] = mc
				gotMC = true
			}
		}
		if !gotInv || !gotMC {
			return fmt.Errorf("expected both inventory.update (got=%v) and map.changed (got=%v) on warper.use", gotInv, gotMC)
		}
		return nil
	})

	r.Step(`o servidor debita o Zed da tarifa e retorna map\.changed com map_meta completo \(nome, bounds, respawn_map_id, footholds, portais e NPCs\) para o mapa 316`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		inv := ctx.lastInvUpdate["viajante"]
		mc := ctx.mapChanged["viajante"]
		wantZed := int64(ctx.savedInt["wapi_start_zed"]) - ctx.savedInt64["wapi_route_316_cost"]
		if !inv.OK || inv.Zed != wantZed {
			return fmt.Errorf("expected Zed=%d after Wapi fare, got inv=%+v", wantZed, inv)
		}
		if !mc.OK || mc.MapID != 316 || mc.MapMeta == nil {
			return fmt.Errorf("expected OK map.changed with non-nil map_meta for map 316, got %+v", mc)
		}
		meta := mc.MapMeta
		if meta.MapID != 316 || strings.TrimSpace(meta.Name) == "" {
			return fmt.Errorf("invalid map_meta identity: %+v", meta)
		}
		if meta.Width <= 0 || meta.Height <= 0 {
			return fmt.Errorf("expected positive map_meta bounds (width/height), got %.1fx%.1f", meta.Width, meta.Height)
		}
		if meta.RespawnMapID <= 0 {
			return fmt.Errorf("expected positive respawn_map_id in map_meta, got %d", meta.RespawnMapID)
		}
		if len(meta.Footholds) < 80 {
			return fmt.Errorf("expected >= 80 footholds in map_meta for map 316, got %d", len(meta.Footholds))
		}
		if len(meta.Portals) < 2 {
			return fmt.Errorf("expected >= 2 portals in map_meta for map 316, got %d", len(meta.Portals))
		}
		if len(meta.NPCs) < 5 {
			return fmt.Errorf("expected >= 5 NPCs/spawns in map_meta for map 316, got %d", len(meta.NPCs))
		}
		return nil
	})

	// =========================================================================
	// Scenario 11.5: Elgale E2E Flow (302 -> 303): Quests #3, #3021, #8, #9 + Shops + ACID Restart
	// =========================================================================
	r.Step(`o cliente wiring "([^"]+)" entrou no mapa (\d+) com (\d+) Zed para completar o fluxo de Elgale`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		zed, _ := strconv.Atoi(args[2])
		return ctx.loginSeededAndEnter(alias, "wire_elgale_"+alias, "HeroiElgale", 1, mapID, func(ch *store.Character) {
			ch.Zed = zed
			ch.Level = 5
		})
	})

	r.Step(`"([^"]+)" completa a quest #3 de Robby \(524\) comprando a pocao 4413 na loja de Jena \(529\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		// 1. Accept Quest #3 at Robby (524)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 3, NpcID: 524}); err != nil {
			return err
		}
		accEnv, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		accResp, err := decodePayload[protocol.QuestStateResp](accEnv)
		if err != nil || accResp.Error != "" || accResp.Status != "active" {
			return fmt.Errorf("quest #3 accept failed: %+v err=%v", accResp, err)
		}

		// 2. Buy 1x 4413 HP Potion (Tutorial) from Jena (529, shop_index=0, cost=50)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeShopBuy, protocol.ShopBuyReq{NpcID: 529, ShopIndex: 0, Quantity: 1}); err != nil {
			return err
		}
		buyEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		buyResp, err := decodePayload[protocol.InventoryUpdateResp](buyEnv)
		if err != nil || !buyResp.OK {
			return fmt.Errorf("shop.buy at Jena (529) failed: %+v err=%v", buyResp, err)
		}

		// 3. Complete Quest #3 at Robby (524) — match response by seq to ignore async shop-gather progress push (seq=0)
		cl.Drain()
		compSeq, err := cl.Send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{QuestID: 3, NpcID: 524})
		if err != nil {
			return err
		}
		var compResp protocol.QuestStateResp
		gotComp := false
		deadline := time.Now().Add(defaultRecvTimeout)
		for time.Now().Before(deadline) {
			env, ok := cl.Recv(time.Until(deadline))
			if !ok {
				break
			}
			if env.Type == protocol.TypeQuestState && env.Seq == compSeq {
				compResp, err = decodePayload[protocol.QuestStateResp](env)
				if err != nil {
					return err
				}
				gotComp = true
				break
			}
		}
		if !gotComp {
			return fmt.Errorf("timed out waiting for quest #3 completion quest.state (seq=%d)", compSeq)
		}
		ctx.lastQuestState[alias+"_q3"] = compResp
		return nil
	})

	r.Step(`a quest #3 e concluida com recompensas ACID em Zed, EXP e 10x item 382`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastQuestState["heroi_elgale_q3"]
		if resp.Error != "" || resp.Status != "completed" {
			return fmt.Errorf("quest #3 completion failed: %+v", resp)
		}
		if resp.RewardsGranted.Zed != 100 || resp.RewardsGranted.Exp != 25 {
			return fmt.Errorf("quest #3 reward mismatch (want 100 Zed, 25 EXP): %+v", resp.RewardsGranted)
		}
		ch, ok := ctx.st.GetCharacter(ctx.snapshots["heroi_elgale"].Self.CharID)
		if !ok {
			return fmt.Errorf("character missing after quest #3")
		}
		if wiringCountItemInCharacter(ch, 382) < 10 {
			return fmt.Errorf("expected >=10x item 382 after quest #3, got %d", wiringCountItemInCharacter(ch, 382))
		}
		return nil
	})

	r.Step(`"([^"]+)" aceita a quest #3021 de Aru \(18\), derrota 3 Pumas Amarelos \(21\) e entrega em Aru \(18\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		room := ctx.w.Room(302)
		if room == nil {
			return fmt.Errorf("room 302 not found")
		}

		// 1. Accept Quest #3021 at Aru (18)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 3021, NpcID: 18}); err != nil {
			return err
		}
		accEnv, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		accResp, err := decodePayload[protocol.QuestStateResp](accEnv)
		if err != nil || accResp.Error != "" || accResp.Status != "active" {
			return fmt.Errorf("quest #3021 accept failed: %+v err=%v", accResp, err)
		}

		// 2. Kill 3 Yellow Pumas (21) via real WS mob.damage, respawning via TickAt when needed
		tickTime := time.Now().Add(50 * time.Millisecond)
		for kill := 0; kill < 3; kill++ {
			var pumaOID int
			for attempt := 0; attempt < 5; attempt++ {
				for _, n := range room.NPCsSnapshot() {
					if n.NpcID == 21 && n.Alive {
						pumaOID = n.ObjectID
						break
					}
				}
				if pumaOID > 0 {
					break
				}
				tickTime = tickTime.Add(15 * time.Second)
				room.TickAt(tickTime)
			}
			if pumaOID == 0 {
				return fmt.Errorf("no alive Yellow Puma (21) available for kill %d/3", kill+1)
			}

			killed := false
			for hit := 0; hit < 12; hit++ {
				cl.Drain()
				if _, err := cl.Send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: pumaOID}); err != nil {
					return err
				}
				dmgEnv, err := cl.ExpectType(protocol.TypeMobDamaged, defaultRecvTimeout)
				if err != nil {
					return err
				}
				dmg, err := decodePayload[protocol.MobDamaged](dmgEnv)
				if err != nil {
					return err
				}
				if dmg.HP == 0 {
					killed = true
					break
				}
			}
			if !killed {
				return fmt.Errorf("failed to kill Yellow Puma (oid=%d) within 12 hits", pumaOID)
			}
		}

		// 3. Complete Quest #3021 at Aru (18) — match response by seq to ignore async kill-progress push (seq=0)
		cl.Drain()
		compSeq, err := cl.Send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{QuestID: 3021, NpcID: 18})
		if err != nil {
			return err
		}
		deadline := time.Now().Add(defaultRecvTimeout)
		var compResp protocol.QuestStateResp
		gotComp := false
		for time.Now().Before(deadline) {
			env, ok := cl.Recv(time.Until(deadline))
			if !ok {
				break
			}
			if env.Type == protocol.TypeQuestState && env.Seq == compSeq {
				compResp, err = decodePayload[protocol.QuestStateResp](env)
				if err != nil {
					return err
				}
				gotComp = true
				break
			}
		}
		if !gotComp {
			return fmt.Errorf("timed out waiting for quest.state (seq=%d) on quest #3021 completion", compSeq)
		}
		ctx.lastQuestState[alias+"_q3021"] = compResp
		return nil
	})

	r.Step(`a quest #3021 e concluida com recompensas ACID em Zed, EXP, 5x item 380 e 3x item 432`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastQuestState["heroi_elgale_q3021"]
		if resp.Error != "" || resp.Status != "completed" {
			return fmt.Errorf("quest #3021 completion failed: %+v", resp)
		}
		if resp.RewardsGranted.Zed != 350 || resp.RewardsGranted.Exp != 40 {
			return fmt.Errorf("quest #3021 reward mismatch (want 350 Zed, 40 EXP): %+v", resp.RewardsGranted)
		}
		ch, ok := ctx.st.GetCharacter(ctx.snapshots["heroi_elgale"].Self.CharID)
		if !ok {
			return fmt.Errorf("character missing after quest #3021")
		}
		if wiringCountItemInCharacter(ch, 380) < 5 || wiringCountItemInCharacter(ch, 432) < 3 {
			return fmt.Errorf("expected >=5x 380 and >=3x 432 after quest #3021, got 380=%d 432=%d",
				wiringCountItemInCharacter(ch, 380), wiringCountItemInCharacter(ch, 432))
		}
		return nil
	})

	r.Step(`"([^"]+)" viaja para a Vila de Elgale \(303\) e conclui a quest #8 \(Draff 13 -> Dozer 537\) e a quest #9 \(Picareta 436 de Dozer 537\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		// Travel 302 -> 303 via map.change
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 303}); err != nil {
			return err
		}
		mcEnv, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](mcEnv)
		if err != nil || !mc.OK || mc.MapID != 303 {
			return fmt.Errorf("map.change 302 -> 303 failed: %+v err=%v", mc, err)
		}

		// Quest #8: accept at Draff (13), turnin at Dozer (537)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 8, NpcID: 13}); err != nil {
			return err
		}
		q8AccEnv, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		q8Acc, err := decodePayload[protocol.QuestStateResp](q8AccEnv)
		if err != nil || q8Acc.Error != "" || q8Acc.Status != "active" {
			return fmt.Errorf("quest #8 accept failed: %+v err=%v", q8Acc, err)
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{QuestID: 8, NpcID: 537}); err != nil {
			return err
		}
		q8CompEnv, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		q8Comp, err := decodePayload[protocol.QuestStateResp](q8CompEnv)
		if err != nil {
			return err
		}
		ctx.lastQuestState[alias+"_q8"] = q8Comp

		// Quest #9: accept at Dozer (537), buy Pickaxe (436) from Dozer (537, shop_index=0), complete at Dozer (537)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 9, NpcID: 537}); err != nil {
			return err
		}
		q9AccEnv, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		q9Acc, err := decodePayload[protocol.QuestStateResp](q9AccEnv)
		if err != nil || q9Acc.Error != "" || q9Acc.Status != "active" {
			return fmt.Errorf("quest #9 accept failed: %+v err=%v", q9Acc, err)
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeShopBuy, protocol.ShopBuyReq{NpcID: 537, ShopIndex: 0, Quantity: 1}); err != nil {
			return err
		}
		pickEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		pickResp, err := decodePayload[protocol.InventoryUpdateResp](pickEnv)
		if err != nil || !pickResp.OK {
			return fmt.Errorf("shop.buy Pickaxe (436) at Dozer (537) failed: %+v err=%v", pickResp, err)
		}
		cl.Drain()
		q9CompSeq, err := cl.Send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{QuestID: 9, NpcID: 537})
		if err != nil {
			return err
		}
		var q9Comp protocol.QuestStateResp
		gotQ9Comp := false
		q9Deadline := time.Now().Add(defaultRecvTimeout)
		for time.Now().Before(q9Deadline) {
			env, ok := cl.Recv(time.Until(q9Deadline))
			if !ok {
				break
			}
			if env.Type == protocol.TypeQuestState && env.Seq == q9CompSeq {
				q9Comp, err = decodePayload[protocol.QuestStateResp](env)
				if err != nil {
					return err
				}
				gotQ9Comp = true
				break
			}
		}
		if !gotQ9Comp {
			return fmt.Errorf("timed out waiting for quest #9 completion quest.state (seq=%d)", q9CompSeq)
		}
		ctx.lastQuestState[alias+"_q9"] = q9Comp
		return nil
	})

	r.Step(`as quests #8 e #9 sao concluidas com recompensas ACID`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		q8 := ctx.lastQuestState["heroi_elgale_q8"]
		if q8.Error != "" || q8.Status != "completed" || q8.RewardsGranted.Zed != 250 || q8.RewardsGranted.Exp != 30 {
			return fmt.Errorf("quest #8 mismatch: %+v", q8)
		}
		q9 := ctx.lastQuestState["heroi_elgale_q9"]
		if q9.Error != "" || q9.Status != "completed" || q9.RewardsGranted.Zed != 300 || q9.RewardsGranted.Exp != 35 {
			return fmt.Errorf("quest #9 mismatch: %+v", q9)
		}
		ch, ok := ctx.st.GetCharacter(ctx.snapshots["heroi_elgale"].Self.CharID)
		if !ok {
			return fmt.Errorf("character missing after quests #8/#9")
		}
		if wiringCountItemInCharacter(ch, 380) < 10 {
			return fmt.Errorf("expected >=10x item 380 total after quests #3021 + #9, got %d", wiringCountItemInCharacter(ch, 380))
		}
		return nil
	})

	r.Step(`"([^"]+)" compra e vende itens em lojas NPC da Vila de Elgale \(303\) com verificacao de Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		charID := ctx.snapshots[alias].Self.CharID
		chBefore, ok := ctx.st.GetCharacter(charID)
		if !ok {
			return fmt.Errorf("character missing before Elgale shop checks")
		}
		zedBefore := chBefore.Zed

		// 1. Buy Wooden Club (item 70, cost 100) from Adell Schmit (NPC 9, shop_index=0)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeShopBuy, protocol.ShopBuyReq{NpcID: 9, ShopIndex: 0, Quantity: 1}); err != nil {
			return err
		}
		buyAdellEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		buyAdell, err := decodePayload[protocol.InventoryUpdateResp](buyAdellEnv)
		if err != nil || !buyAdell.OK {
			return fmt.Errorf("shop.buy at Adell Schmit (9) failed: %+v err=%v", buyAdell, err)
		}
		if int(buyAdell.Zed) != zedBefore-100 {
			return fmt.Errorf("expected Zed=%d after buying Wooden Club (100), got %d", zedBefore-100, buyAdell.Zed)
		}

		// Locate the bought item 70 in ContainerEquip (2)
		var clubUID int64
		var clubSlot int
		foundClub := false
		for _, it := range buyAdell.Items {
			if it.ItemID == 70 && it.Container == store.ContainerEquip {
				clubUID = it.UID
				clubSlot = it.Slot
				foundClub = true
				break
			}
		}
		if !foundClub {
			return fmt.Errorf("bought Wooden Club (70) not found in ContainerEquip: %+v", buyAdell.Items)
		}

		// 2. Sell Wooden Club (70) back to Adell Schmit (NPC 9)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeShopSell, protocol.ShopSellReq{
			NpcID:     9,
			UID:       clubUID,
			Container: store.ContainerEquip,
			Slot:      clubSlot,
			Quantity:  1,
		}); err != nil {
			return err
		}
		sellAdellEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		sellAdell, err := decodePayload[protocol.InventoryUpdateResp](sellAdellEnv)
		if err != nil || !sellAdell.OK {
			return fmt.Errorf("shop.sell at Adell Schmit (9) failed: %+v err=%v", sellAdell, err)
		}
		if sellAdell.Zed <= buyAdell.Zed {
			return fmt.Errorf("expected Zed to increase after selling Wooden Club (before=%d after=%d)", buyAdell.Zed, sellAdell.Zed)
		}

		// 3. Also buy from Shue (NPC 11, shop_index=0 -> Town Scroll 432, cost 200) to verify multiple Elgale shops
		cl.Drain()
		if _, err := cl.Send(protocol.TypeShopBuy, protocol.ShopBuyReq{NpcID: 11, ShopIndex: 0, Quantity: 1}); err != nil {
			return err
		}
		buyShueEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		buyShue, err := decodePayload[protocol.InventoryUpdateResp](buyShueEnv)
		if err != nil || !buyShue.OK {
			return fmt.Errorf("shop.buy at Shue (11) failed: %+v err=%v", buyShue, err)
		}
		if buyShue.Zed != sellAdell.Zed-200 {
			return fmt.Errorf("expected Zed=%d after Shue buy (-200), got %d", sellAdell.Zed-200, buyShue.Zed)
		}

		ctx.savedInt64["elgale_final_zed"] = buyShue.Zed
		chAfter, _ := ctx.st.GetCharacter(charID)
		ctx.savedInt["elgale_cnt_382"] = wiringCountItemInCharacter(chAfter, 382)
		ctx.savedInt["elgale_cnt_380"] = wiringCountItemInCharacter(chAfter, 380)
		ctx.savedInt["elgale_cnt_432"] = wiringCountItemInCharacter(chAfter, 432)
		return nil
	})

	r.Step(`"([^"]+)" reconecta no mundo$`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		username := ctx.clientUser[alias]
		slot := ctx.clientSlot[alias]
		charName := ctx.snapshots[alias].Self.Name
		classID := ctx.snapshots[alias].Self.ClassID
		_, err := ctx.LoginCreateAndEnterOnChannel(alias, username, username, charName, slot, classID, 1)
		return err
	})

	r.Step(`todas as quests \(#3, #3021, #8, #9\), saldo Zed e inventario de "([^"]+)" permanecem persistidos ACID apos o restart`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		snap := ctx.snapshots[alias]
		if int64(snap.Self.Zed) != ctx.savedInt64["elgale_final_zed"] {
			return fmt.Errorf("post-restart Zed mismatch: snapshot=%d want=%d", snap.Self.Zed, ctx.savedInt64["elgale_final_zed"])
		}
		if wiringCountItemInSnapshot(snap, 382) != ctx.savedInt["elgale_cnt_382"] ||
			wiringCountItemInSnapshot(snap, 380) != ctx.savedInt["elgale_cnt_380"] ||
			wiringCountItemInSnapshot(snap, 432) != ctx.savedInt["elgale_cnt_432"] {
			return fmt.Errorf("post-restart inventory mismatch: 382=%d(want %d) 380=%d(want %d) 432=%d(want %d)",
				wiringCountItemInSnapshot(snap, 382), ctx.savedInt["elgale_cnt_382"],
				wiringCountItemInSnapshot(snap, 380), ctx.savedInt["elgale_cnt_380"],
				wiringCountItemInSnapshot(snap, 432), ctx.savedInt["elgale_cnt_432"])
		}
		ch, ok := ctx.st.GetCharacter(snap.Self.CharID)
		if !ok {
			return fmt.Errorf("character missing from SQLite post-restart")
		}
		for _, qid := range []int{3, 3021, 8, 9} {
			sq, exists := ch.Quests[qid]
			if !exists || sq == nil || sq.Status != "completed" {
				return fmt.Errorf("post-restart quest #%d expected completed, got %+v", qid, sq)
			}
		}
		return nil
	})
}
