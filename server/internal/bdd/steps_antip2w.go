package bdd

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
	"wonder-world/server/internal/world"
)

func registerAntiP2WSteps(r *Registry) {
	r.Step(`o GameData reconhece como excluidos os itens P2W:`, func(ctx *ScenarioContext, _ []string, table *DataTable) error {
		ctx.p2wIDs = nil
		for _, raw := range table.Column("item_id") {
			id, err := strconv.Atoi(raw)
			if err != nil {
				return err
			}
			if !ctx.gd.IsExcludedItem(id) {
				return fmt.Errorf("expected GameData.IsExcludedItem(%d) == true", id)
			}
			ctx.p2wIDs = append(ctx.p2wIDs, id)
		}
		return nil
	})

	r.Step(`tentar spawnar drop no mapa (\d+) para qualquer um desses itens P2W falha com ErrExcludedP2WItem`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[0])
		ownerID := ctx.snapshots["gm"].Self.InGameID
		now := time.Now()
		for _, id := range ctx.p2wIDs {
			_, err := ctx.w.Room(mapID).SpawnDrop(id, 1, 200, 606, ownerID, now)
			if !errors.Is(err, world.ErrExcludedP2WItem) {
				return fmt.Errorf("expected ErrExcludedP2WItem for banned item %d, got %v", id, err)
			}
		}
		return nil
	})

	r.Step(`o GameData reconhece como vetados os opcodes P2W e KR WK3:`, func(ctx *ScenarioContext, _ []string, table *DataTable) error {
		for _, raw := range table.Column("opcode") {
			op, err := strconv.Atoi(raw)
			if err != nil {
				return err
			}
			if !ctx.gd.IsExcludedOpcode(op) {
				return fmt.Errorf("expected GameData.IsExcludedOpcode(%d) == true", op)
			}
		}
		return nil
	})

	r.Step(`tentar persistir um item no container 4 \(Cash\) para "([^"]+)" falha no SQLite WAL`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		charID := ctx.snapshots[args[0]].Self.CharID
		_, err := ctx.st.UpsertItem(charID, store.ItemInstance{
			ItemID:    380,
			Container: data.ContainerCashForbidden,
			Slot:      0,
			Count:     1,
		})
		if err == nil {
			return fmt.Errorf("expected SQLite CHECK constraint failure for container 4 (Cash), got nil")
		}
		return nil
	})

	r.Step(`persistir um item no container 3 \(Etc\) para "([^"]+)" tem sucesso`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		charID := ctx.snapshots[args[0]].Self.CharID
		uid, err := ctx.st.UpsertItem(charID, store.ItemInstance{
			ItemID:    380,
			Container: store.ContainerEtc,
			Slot:      15,
			Count:     2,
		})
		if err != nil || uid <= 0 {
			return fmt.Errorf("expected UpsertItem in container 3 to succeed, got uid=%d err=%v", uid, err)
		}
		return nil
	})

	r.Step(`o GameData marca como excluidos os jobs de Job4:`, func(ctx *ScenarioContext, _ []string, table *DataTable) error {
		for _, raw := range table.Column("job_id") {
			jid, err := strconv.Atoi(raw)
			if err != nil {
				return err
			}
			if !ctx.gd.IsExcludedJob(jid) {
				return fmt.Errorf("expected GameData.IsExcludedJob(%d) == true", jid)
			}
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta criar personagem "([^"]+)" no slot (\d+) com classe (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		slot, _ := strconv.Atoi(args[2])
		classID, _ := strconv.Atoi(args[3])
		if _, err := cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{
			Slot: slot, Name: args[1], ClassID: classID, Gender: 1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
		if err != nil {
			return err
		}
		cr, err := decodePayload[protocol.CharCreatedResp](env)
		if err != nil {
			return err
		}
		ctx.charCreats[args[0]] = cr
		return nil
	})

	r.Step(`o GameData marca o mapa (\d+) como excluido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[0])
		if !ctx.gd.IsExcludedMap(mapID) {
			return fmt.Errorf("expected GameData.IsExcludedMap(%d) == true", mapID)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta mudar para o mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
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

	r.Step(`a mudanca de mapa de "([^"]+)" e rejeitada e o personagem permanece no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mc, ok := ctx.mapChanged[args[0]]
		if !ok {
			return fmt.Errorf("no map.changed recorded for %q", args[0])
		}
		wantMap, _ := strconv.Atoi(args[1])
		if mc.OK || mc.MapID != wantMap {
			return fmt.Errorf("expected map.change rejected remaining on map %d, got %+v", wantMap, mc)
		}
		return nil
	})

	r.Step(`o calculo canonico de stats derivados para Swordsman nivel (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		lv, _ := strconv.Atoi(args[0])
		base := data.BaseStatsForClass(1)
		ctx.statBase = data.CalculateDerivedStats(1, lv, base, nil, nil)
		return nil
	})

	r.Step(`comparo stats sem equipamentos contra stats com itens cosmeticos ou no Wardrobe carregando \+500 DEF e \+50 STR`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		base := data.BaseStatsForClass(1)
		cosmeticEquips := []data.EquipBonus{
			{
				Container: data.ContainerCosmeticWardrobe,
				Str:       50,
				PhysDef:   500,
				AddHP:     1000,
				Speed:     2.0,
			},
			{
				Container:  data.ContainerEquipped,
				IsCosmetic: true,
				Str:        50,
				PhysDef:    500,
				MinAttack:  200,
				MaxAttack:  300,
			},
			{
				Container: data.ContainerCashForbidden,
				Str:       99,
				PhysDef:   999,
			},
		}
		ctx.statCosm = data.CalculateDerivedStats(1, 10, base, cosmeticEquips, nil)
		return nil
	})

	r.Step(`todos os stats derivados de combate permanecem identicos com diferenca zero`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		if ctx.statBase != ctx.statCosm {
			return fmt.Errorf("cosmetic/wardrobe items leaked combat stats!\nbase: %+v\ncosm: %+v", ctx.statBase, ctx.statCosm)
		}
		return nil
	})

	// --- Onda 2 Anti-P2W Scenarios (Feature 07.6 & 07.7) ---
	r.Step(`as lojas NPC e as caixas Event_Gift sanitizadas 5026, 5027 e 5028 estao carregadas`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		if !ctx.gd.CatalogsLoaded() || len(ctx.gd.Shops) == 0 {
			return fmt.Errorf("expected canonical catalogs & shops loaded")
		}
		for _, boxID := range []int{5026, 5027, 5028} {
			if _, ok := ctx.gd.GetSanitizedEventBox(boxID); !ok {
				return fmt.Errorf("sanitized Event_Gift box %d not loaded", boxID)
			}
		}
		return nil
	})

	r.Step(`nenhuma loja NPC lista item presente em anti_p2w_exclusions\.json`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		for npcID, shop := range ctx.gd.Shops {
			for _, it := range shop.Items {
				if ctx.gd.IsExcludedItem(it.ItemID) {
					return fmt.Errorf("NPC shop %d lists excluded P2W item %d!", npcID, it.ItemID)
				}
			}
		}
		return nil
	})

	r.Step(`abrir as caixas 5026, 5027 e 5028 nunca sorteia itens excluidos como 4352 ou 3702`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		// Seed a character with 5x each of sanitized boxes 5026, 5027, 5028 and open them over WebSocket!
		if err := ctx.loginSeededAndEnter("box_hero", "dummy", "BoxTester", 1, 300, func(ch *store.Character) {
			ch.Items = append(ch.Items,
				store.ItemInstance{ItemID: 5026, Container: store.ContainerEtc, Slot: 10, Count: 5},
				store.ItemInstance{ItemID: 5027, Container: store.ContainerEtc, Slot: 11, Count: 5},
				store.ItemInstance{ItemID: 5028, Container: store.ContainerEtc, Slot: 12, Count: 5},
			)
		}); err != nil {
			return err
		}
		cl, _ := ctx.Client("box_hero")
		boxes := []struct{ slot, id int }{{10, 5026}, {11, 5027}, {12, 5028}}
		for _, b := range boxes {
			for i := 0; i < 5; i++ {
				if _, err := cl.Send(protocol.TypeInventoryUse, protocol.InventoryUseReq{
					Container: store.ContainerEtc, Slot: b.slot, ItemID: b.id,
				}); err != nil {
					return err
				}
				env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
				if err != nil {
					return err
				}
				resp, err := decodePayload[protocol.InventoryUpdateResp](env)
				if err != nil || !resp.OK || len(resp.GrantedItems) == 0 {
					return fmt.Errorf("opening sanitized box %d failed: %+v err=%v", b.id, resp, err)
				}
				for _, granted := range resp.GrantedItems {
					if ctx.gd.IsExcludedItem(granted.ItemID) || granted.ItemID == 4352 || granted.ItemID == 3702 {
						return fmt.Errorf("sanitized box %d granted excluded P2W item %d!", b.id, granted.ItemID)
					}
				}
			}
		}
		return nil
	})

	r.Step(`abrir caixas contaminadas excluidas \(842, 5141, 5142, 5143, 5768\) e rejeitado`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		bannedBoxes := []int{842, 5141, 5142, 5143, 5768}
		if err := ctx.seedCharacterAndReenter("box_hero", func(ch *store.Character) {
			for i, id := range bannedBoxes {
				ch.Items = removeItemsAt(ch.Items, store.ContainerEtc, 20+i)
				ch.Items = append(ch.Items, store.ItemInstance{
					ItemID: id, Container: store.ContainerEtc, Slot: 20 + i, Count: 1,
				})
			}
		}); err != nil {
			return err
		}
		cl, _ := ctx.Client("box_hero")
		for i, id := range bannedBoxes {
			if _, err := cl.Send(protocol.TypeInventoryUse, protocol.InventoryUseReq{
				Container: store.ContainerEtc, Slot: 20 + i, ItemID: id,
			}); err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
			if err != nil {
				return err
			}
			resp, err := decodePayload[protocol.InventoryUpdateResp](env)
			if err != nil || resp.OK {
				return fmt.Errorf("expected banned contaminated box %d rejected, got %+v", id, resp)
			}
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" possui um personagem Job3 nivel 100`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		return ctx.loginSeededAndEnter(args[0], "dummy", "VetJob3", 1, 300, func(ch *store.Character) {
			ch.Level = 100
			ch.JobTier = 3
			ch.Job2ID = 5
			ch.Job3ID = 13
		})
	})

	r.Step(`o cliente "([^"]+)" envia job\.change solicitando Job4 \(job_id (\d+)\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		jid, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypeJobChange, protocol.JobChangeReq{
			TargetTier:  4,
			TargetJobID: jid,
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

	r.Step(`o servidor rejeita a mudanca de classe por violacao da politica anti-P2W`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastJobChanged["veterano"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected Job4 job.change strictly rejected, got %+v", resp)
		}
		return nil
	})
}
