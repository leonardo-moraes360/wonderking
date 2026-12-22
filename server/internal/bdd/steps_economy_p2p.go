package bdd

import (
	"fmt"
	"math/rand"
	"strconv"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func registerEconomyP2PSteps(r *Registry) {
	// --- Scenario 05.1: PlayerTrade FSM + Escrow + ACID CommitTrade ---
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao no mesmo mapa (\d+) com itens e Zed validos`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[2])
		if err := ctx.loginSeededAndEnter(args[0], "dummy", "TradeAlice", 1, mapID, func(ch *store.Character) {
			ch.Zed = 1000
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    75, // Lv25 Sabre
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[1], "wk3r", "TradeBob", 2, mapID, func(ch *store.Character) {
			ch.Zed = 1000
		}); err != nil {
			return err
		}
		clA, _ := ctx.Client(args[0])
		_, _ = clA.ExpectType(protocol.TypePlayerAppear, defaultRecvTimeout)

		// Record Alice's Sabre UID.
		for _, it := range ctx.snapshots[args[0]].Self.Items {
			if it.ItemID == 75 && it.Container == store.ContainerEquip {
				ctx.savedInt64["alice_trade_uid"] = it.UID
				break
			}
		}
		if ctx.savedInt64["alice_trade_uid"] <= 0 {
			return fmt.Errorf("alice Sabre UID not found in snapshot.Self.Items: %+v", ctx.snapshots[args[0]].Self.Items)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia trade\.request para "([^"]+)" e "([^"]+)" aceita com trade\.respond`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		clB, err := ctx.Client(args[1])
		if err != nil {
			return err
		}
		bobIGID := ctx.snapshots[args[1]].Self.InGameID
		if _, err := clA.Send(protocol.TypeTradeRequest, protocol.TradeRequestReq{TargetInGameID: bobIGID}); err != nil {
			return err
		}
		trAEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trA, err := decodePayload[protocol.TradeStateResp](trAEnv)
		if err != nil || !trA.OK || trA.Status != protocol.TradeStatusRequested {
			return fmt.Errorf("expected requested trade state, got %+v err=%v", trA, err)
		}
		if _, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}

		if _, err := clB.Send(protocol.TypeTradeRespond, protocol.TradeRespondReq{TradeID: trA.TradeID, Accept: true}); err != nil {
			return err
		}
		trBEnv, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trB, err := decodePayload[protocol.TradeStateResp](trBEnv)
		if err != nil {
			return err
		}
		trAEnv2, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trA2, err := decodePayload[protocol.TradeStateResp](trAEnv2)
		if err != nil {
			return err
		}
		ctx.savedInt64["trade_id"] = trA.TradeID
		ctx.lastTradeState[args[0]] = trA2
		ctx.lastTradeState[args[1]] = trB
		return nil
	})

	r.Step(`a sessao de troca entra no estado "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		tr := ctx.lastTradeState["alice"]
		if !tr.OK || tr.Status != args[0] {
			return fmt.Errorf("expected trade status %q, got %+v", args[0], tr)
		}
		return nil
	})

	r.Step(`"([^"]+)" oferece um item por UID e "([^"]+)" oferece (\d+) Zed via trade\.offer`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		clB, _ := ctx.Client(args[1])
		tradeID := ctx.savedInt64["trade_id"]
		uid := ctx.savedInt64["alice_trade_uid"]
		zedVal, _ := strconv.ParseInt(args[2], 10, 64)

		if _, err := clA.Send(protocol.TypeTradeOffer, protocol.TradeOfferReq{
			TradeID: tradeID, AddItemUID: uid, AddCount: 1,
		}); err != nil {
			return err
		}
		trAEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trA, err := decodePayload[protocol.TradeStateResp](trAEnv)
		if err != nil || !trA.OK || len(trA.Initiator.Items) != 1 {
			return fmt.Errorf("alice trade.offer failed: %+v err=%v", trA, err)
		}
		if _, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}

		if _, err := clB.Send(protocol.TypeTradeOffer, protocol.TradeOfferReq{
			TradeID: tradeID, Zed: &zedVal,
		}); err != nil {
			return err
		}
		trBEnv, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trB, err := decodePayload[protocol.TradeStateResp](trBEnv)
		if err != nil || !trB.OK || trB.Partner.Zed != zedVal {
			return fmt.Errorf("bob trade.offer Zed failed: %+v err=%v", trB, err)
		}
		if _, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}
		ctx.lastTradeState[args[0]] = trA
		ctx.lastTradeState[args[1]] = trB
		return nil
	})

	r.Step(`o item de "([^"]+)" fica bloqueado em escrow contra drop, venda ou oferta duplicada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		uid := ctx.savedInt64["alice_trade_uid"]
		tradeID := ctx.savedInt64["trade_id"]

		// 1. Attempt drop of escrowed item -> MUST fail!
		if _, err := clA.Send(protocol.TypeInventoryDrop, protocol.InventoryDropReq{
			UID: uid, Container: store.ContainerEquip, Slot: 5, Amount: 1,
		}); err != nil {
			return err
		}
		invEnv, err := clA.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invResp, err := decodePayload[protocol.InventoryUpdateResp](invEnv)
		if err != nil || invResp.OK {
			return fmt.Errorf("escrow MUST reject inventory.drop of trade-locked item, got %+v", invResp)
		}

		// 2. Attempt offering duplicate UID -> MUST fail!
		if _, err := clA.Send(protocol.TypeTradeOffer, protocol.TradeOfferReq{
			TradeID: tradeID, AddItemUID: uid, AddCount: 1,
		}); err != nil {
			return err
		}
		dupEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		dupResp, err := decodePayload[protocol.TradeStateResp](dupEnv)
		if err != nil || dupResp.OK {
			return fmt.Errorf("escrow MUST reject duplicate trade.offer for same UID, got %+v", dupResp)
		}
		return nil
	})

	r.Step(`"([^"]+)" e "([^"]+)" enviam trade\.lock e depois trade\.confirm`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		clB, _ := ctx.Client(args[1])
		tradeID := ctx.savedInt64["trade_id"]

		if _, err := clA.Send(protocol.TypeTradeLock, protocol.TradeLockReq{TradeID: tradeID}); err != nil {
			return err
		}
		if _, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}

		if _, err := clB.Send(protocol.TypeTradeLock, protocol.TradeLockReq{TradeID: tradeID}); err != nil {
			return err
		}
		if _, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}

		if _, err := clA.Send(protocol.TypeTradeConfirm, protocol.TradeConfirmReq{TradeID: tradeID}); err != nil {
			return err
		}
		if _, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout); err != nil {
			return err
		}

		if _, err := clB.Send(protocol.TypeTradeConfirm, protocol.TradeConfirmReq{TradeID: tradeID}); err != nil {
			return err
		}
		trAEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trA, err := decodePayload[protocol.TradeStateResp](trAEnv)
		if err != nil {
			return err
		}
		trBEnv, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trB, err := decodePayload[protocol.TradeStateResp](trBEnv)
		if err != nil {
			return err
		}
		invAEnv, err := clA.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invA, err := decodePayload[protocol.InventoryUpdateResp](invAEnv)
		if err != nil {
			return err
		}
		invBEnv, err := clB.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invB, err := decodePayload[protocol.InventoryUpdateResp](invBEnv)
		if err != nil {
			return err
		}
		ctx.lastTradeState[args[0]] = trA
		ctx.lastTradeState[args[1]] = trB
		ctx.lastInvUpdate[args[0]] = invA
		ctx.lastInvUpdate[args[1]] = invB
		return nil
	})

	r.Step(`o servidor executa CommitTrade em transacao SQL ACID unica transferindo item e (\d+) Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		zedAmt, _ := strconv.ParseInt(args[0], 10, 64)
		trA := ctx.lastTradeState["alice"]
		invA := ctx.lastInvUpdate["alice"]
		invB := ctx.lastInvUpdate["bob"]
		if !trA.OK || trA.Status != protocol.TradeStatusCompleted {
			return fmt.Errorf("expected completed trade, got %+v", trA)
		}
		if invA.Zed != 1000+zedAmt || invB.Zed != 1000-zedAmt {
			return fmt.Errorf("expected Zed transfer A=%d B=%d, got A=%d B=%d", 1000+zedAmt, 1000-zedAmt, invA.Zed, invB.Zed)
		}
		// Verify item 75 transferred in SQLite from Alice to Bob!
		chA, _ := ctx.st.GetCharacter(ctx.snapshots["alice"].Self.CharID)
		chB, _ := ctx.st.GetCharacter(ctx.snapshots["bob"].Self.CharID)
		for _, it := range chA.Items {
			if it.ItemID == 75 {
				return fmt.Errorf("Alice still has item 75 after CommitTrade (DUPE!)")
			}
		}
		bobHas75 := false
		for _, it := range chB.Items {
			if it.ItemID == 75 {
				bobHas75 = true
				break
			}
		}
		if !bobHas75 {
			return fmt.Errorf("Bob did not receive item 75 in SQLite after CommitTrade")
		}
		return nil
	})

	// --- Scenario 05.2: Unlock on offer change + disconnect cancel ---
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao em trade "open" com ofertas registradas`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter(args[0], "dummy", "EscrowAlice", 1, 300, func(ch *store.Character) {
			ch.Zed = 1000
			ch.Items = append(ch.Items, store.ItemInstance{ItemID: 75, Container: store.ContainerEquip, Slot: 6, Count: 1})
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[1], "wk3r", "EscrowBob", 2, 300, func(ch *store.Character) {
			ch.Zed = 1000
		}); err != nil {
			return err
		}
		clA, _ := ctx.Client(args[0])
		clB, _ := ctx.Client(args[1])
		_, _ = clA.ExpectType(protocol.TypePlayerAppear, defaultRecvTimeout)

		var uid int64
		for _, it := range ctx.snapshots[args[0]].Self.Items {
			if it.ItemID == 75 && it.Container == store.ContainerEquip {
				uid = it.UID
				break
			}
		}
		ctx.savedInt64["alice_trade_uid"] = uid

		bobIGID := ctx.snapshots[args[1]].Self.InGameID
		_, _ = clA.Send(protocol.TypeTradeRequest, protocol.TradeRequestReq{TargetInGameID: bobIGID})
		trEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		tr, _ := decodePayload[protocol.TradeStateResp](trEnv)
		_, _ = clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		ctx.savedInt64["trade_id"] = tr.TradeID

		_, _ = clB.Send(protocol.TypeTradeRespond, protocol.TradeRespondReq{TradeID: tr.TradeID, Accept: true})
		_, _ = clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		_, _ = clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)

		_, _ = clA.Send(protocol.TypeTradeOffer, protocol.TradeOfferReq{TradeID: tr.TradeID, AddItemUID: uid, AddCount: 1})
		_, _ = clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		_, _ = clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		return nil
	})

	r.Step(`"([^"]+)" envia trade\.lock e "([^"]+)" altera sua oferta via trade\.offer`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		clB, _ := ctx.Client(args[1])
		tradeID := ctx.savedInt64["trade_id"]

		if _, err := clA.Send(protocol.TypeTradeLock, protocol.TradeLockReq{TradeID: tradeID}); err != nil {
			return err
		}
		trLockEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trLock, _ := decodePayload[protocol.TradeStateResp](trLockEnv)
		if trLock.Status != protocol.TradeStatusLockedOne {
			return fmt.Errorf("expected locked_one, got %+v", trLock)
		}
		_, _ = clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)

		z := int64(250)
		if _, err := clB.Send(protocol.TypeTradeOffer, protocol.TradeOfferReq{TradeID: tradeID, Zed: &z}); err != nil {
			return err
		}
		trBEnv, err := clB.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trB, err := decodePayload[protocol.TradeStateResp](trBEnv)
		if err != nil {
			return err
		}
		trAEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		trA, err := decodePayload[protocol.TradeStateResp](trAEnv)
		if err != nil {
			return err
		}
		ctx.lastTradeState[args[0]] = trA
		ctx.lastTradeState[args[1]] = trB
		return nil
	})

	r.Step(`o estado da troca retorna para "open" destravando ambos os jogadores`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		tr := ctx.lastTradeState["alice"]
		if !tr.OK || tr.Status != protocol.TradeStatusOpen || tr.Initiator.Locked || tr.Partner.Locked {
			return fmt.Errorf("expected unlocked open trade after offer change, got %+v", tr)
		}
		return nil
	})

	r.Step(`"([^"]+)" desconecta abruptamente durante a troca`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client("alice")
		ctx.DisconnectClient(args[0])
		trEnv, err := clA.ExpectType(protocol.TypeTradeState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		tr, err := decodePayload[protocol.TradeStateResp](trEnv)
		if err != nil {
			return err
		}
		ctx.lastTradeState["alice"] = tr
		return nil
	})

	r.Step(`a troca e cancelada automaticamente e o escrow de "([^"]+)" e liberado integralmente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		tr := ctx.lastTradeState[args[0]]
		if tr.Status != protocol.TradeStatusCancelled {
			return fmt.Errorf("expected cancelled trade on disconnect, got %+v", tr)
		}
		// Prove Alice's escrow was released by dropping the previously escrowed item!
		clA, _ := ctx.Client(args[0])
		uid := ctx.savedInt64["alice_trade_uid"]
		if _, err := clA.Send(protocol.TypeInventoryDrop, protocol.InventoryDropReq{
			UID: uid, Container: store.ContainerEquip, Slot: 6, Amount: 1,
		}); err != nil {
			return err
		}
		invEnv, err := clA.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		invResp, err := decodePayload[protocol.InventoryUpdateResp](invEnv)
		if err != nil || !invResp.OK {
			return fmt.Errorf("expected Alice's escrow released so item can be dropped, got %+v err=%v", invResp, err)
		}
		return nil
	})

	// --- Scenario 05.3: Warehouse ACID shared by AccountID ---
	r.Step(`a conta "([^"]+)" possui dois personagens "([^"]+)" e "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		user, char1, char2 := args[0], args[1], args[2]
		cl, err := ctx.Client("wh_setup")
		if err != nil {
			return err
		}
		_, _ = cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: user, Password: user})
		_, _ = cl.ExpectType(protocol.TypeAuthLoginOK, defaultRecvTimeout)
		_, _ = cl.Send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
		_, _ = cl.ExpectType(protocol.TypeChannelSelected, defaultRecvTimeout)

		for slot, name := range []string{char1, char2} {
			_, _ = cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: slot, Name: name, ClassID: 1, Gender: 1})
			env, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
			if err != nil {
				return err
			}
			cr, _ := decodePayload[protocol.CharCreatedResp](env)
			if !cr.OK || cr.Character == nil {
				return fmt.Errorf("create %q failed: %+v", name, cr)
			}
			if slot == 0 {
				// Seed CharUm with 500 Zed and an item 75 in Equip slot 4.
				ch, _ := ctx.st.GetCharacter(cr.Character.CharID)
				ch.Zed = 500
				ch.Items = append(ch.Items, store.ItemInstance{ItemID: 75, Container: store.ContainerEquip, Slot: 4, Count: 1})
				ch.SyncLegacyViews()
				if err := ctx.st.SaveCharacter(ch); err != nil {
					return err
				}
			}
		}
		ctx.DisconnectClient("wh_setup")
		time.Sleep(60 * time.Millisecond)
		ctx.savedStr["wh_user"] = user
		ctx.savedStr["wh_char1"] = char1
		ctx.savedStr["wh_char2"] = char2
		return nil
	})

	r.Step(`"([^"]+)" deposita um item e (\d+) Zed no Warehouse via warehouse\.deposit`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		charName := args[0]
		zedAmt, _ := strconv.ParseInt(args[1], 10, 64)
		user := ctx.savedStr["wh_user"]
		snap, err := ctx.LoginCreateAndEnterOnChannel(charName, user, user, charName, 0, 1, 1)
		if err != nil {
			return err
		}
		var uid int64
		for _, it := range snap.Self.Items {
			if it.ItemID == 75 && it.Container == store.ContainerEquip {
				uid = it.UID
				break
			}
		}
		if uid <= 0 {
			return fmt.Errorf("item 75 not found on %q", charName)
		}
		cl, _ := ctx.Client(charName)
		if _, err := cl.Send(protocol.TypeWarehouseDeposit, protocol.WarehouseDepositReq{
			ItemUID: uid, Count: 1, TargetSlot: 0, Zed: zedAmt,
		}); err != nil {
			return err
		}
		whEnv, err := cl.ExpectType(protocol.TypeWarehouseState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		wh, err := decodePayload[protocol.WarehouseStateResp](whEnv)
		if err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout); err != nil {
			return err
		}
		ctx.lastWHState[charName] = wh
		ctx.DisconnectClient(charName)
		time.Sleep(60 * time.Millisecond)
		return nil
	})

	r.Step(`o item e os (\d+) Zed sao debitados de "([^"]+)" e persistidos em account_warehouse`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantZed, _ := strconv.ParseInt(args[0], 10, 64)
		wh := ctx.lastWHState[args[1]]
		if !wh.OK || wh.WarehouseZed != wantZed || wh.PlayerZed != 500-wantZed || len(wh.Items) != 1 || wh.Items[0].ItemID != 75 {
			return fmt.Errorf("warehouse deposit mismatch: %+v", wh)
		}
		ctx.savedInt64["wh_item_uid"] = wh.Items[0].UID
		return nil
	})

	r.Step(`"([^"]+)" consulta warehouse\.list e saca o item e (\d+) Zed via warehouse\.withdraw`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		charName := args[0]
		zedAmt, _ := strconv.ParseInt(args[1], 10, 64)
		user := ctx.savedStr["wh_user"]
		if _, err := ctx.LoginCreateAndEnterOnChannel(charName, user, user, charName, 1, 1, 1); err != nil {
			return err
		}
		cl, _ := ctx.Client(charName)
		if _, err := cl.Send(protocol.TypeWarehouseList, protocol.WarehouseListReq{}); err != nil {
			return err
		}
		listEnv, err := cl.ExpectType(protocol.TypeWarehouseState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		listed, err := decodePayload[protocol.WarehouseStateResp](listEnv)
		if err != nil || !listed.OK || listed.WarehouseZed != zedAmt || len(listed.Items) != 1 {
			return fmt.Errorf("warehouse.list on %q mismatch: %+v err=%v", charName, listed, err)
		}

		if _, err := cl.Send(protocol.TypeWarehouseWithdraw, protocol.WarehouseWithdrawReq{
			ItemUID: listed.Items[0].UID, Count: 1, TargetSlot: -1, Zed: zedAmt,
		}); err != nil {
			return err
		}
		wdEnv, err := cl.ExpectType(protocol.TypeWarehouseState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		wd, err := decodePayload[protocol.WarehouseStateResp](wdEnv)
		if err != nil {
			return err
		}
		invEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return err
		}
		inv, err := decodePayload[protocol.InventoryUpdateResp](invEnv)
		if err != nil {
			return err
		}
		ctx.lastWHState[charName] = wd
		ctx.lastInvUpdate[charName] = inv
		return nil
	})

	r.Step(`"([^"]+)" recebe o item e (\d+) Zed e o saldo no Warehouse zera atomicamente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantZed, _ := strconv.ParseInt(args[1], 10, 64)
		wh := ctx.lastWHState[args[0]]
		inv := ctx.lastInvUpdate[args[0]]
		if !wh.OK || wh.WarehouseZed != 0 || len(wh.Items) != 0 || inv.Zed != wantZed {
			return fmt.Errorf("warehouse withdraw mismatch: wh=%+v inv=%+v", wh, inv)
		}
		found75 := false
		for _, it := range inv.Items {
			if it.ItemID == 75 {
				found75 = true
				break
			}
		}
		if !found75 {
			return fmt.Errorf("item 75 not found in %q inventory after withdraw", args[0])
		}
		return nil
	})

	// --- Scenario 05.4: Enchant +0..+10 anti-underflow & 20% break +5..+9 & no equipped ---
	r.Step(`o cliente "([^"]+)" possui uma arma \+0 em Equip e uma arma equipada em Equipped`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter(args[0], "dummy", "Blacksmith", 1, 300, func(ch *store.Character) {
			ch.Items = append(ch.Items,
				store.ItemInstance{ItemID: 75, Container: store.ContainerEquip, Slot: 5, Count: 1, EnchantLevel: 0},
				store.ItemInstance{ItemID: 1284, Container: store.ContainerEtc, Slot: 10, Count: 20}, // Weapon enchant stone (type 50)
				store.ItemInstance{ItemID: 380, Container: store.ContainerEtc, Slot: 11, Count: 5},   // Not a stone (HP Potion)
			)
		}); err != nil {
			return err
		}
		snap := ctx.snapshots[args[0]]
		for _, it := range snap.Self.Items {
			if it.Container == store.ContainerEquipped {
				ctx.savedInt64["ench_equipped_uid"] = it.UID
			}
			if it.ItemID == 75 && it.Container == store.ContainerEquip {
				ctx.savedInt64["ench_target_uid"] = it.UID
			}
			if it.ItemID == 1284 {
				ctx.savedInt64["ench_stone_uid"] = it.UID
			}
			if it.ItemID == 380 && it.Slot == 11 {
				ctx.savedInt64["ench_bad_stone_uid"] = it.UID
			}
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia item\.enchant para a arma equipada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeItemEnchant, protocol.ItemEnchantReq{
			TargetItemUID: ctx.savedInt64["ench_equipped_uid"],
			StoneItemUID:  ctx.savedInt64["ench_stone_uid"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeItemEnchantResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.ItemEnchantResultResp](env)
		if err != nil {
			return err
		}
		ctx.lastEnchant[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita o enchant em item equipado`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastEnchant["ferreiro"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected enchant on equipped item rejected, got %+v", resp)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia item\.enchant sem pedra valida \(tipo 50/51\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeItemEnchant, protocol.ItemEnchantReq{
			TargetItemUID: ctx.savedInt64["ench_target_uid"],
			StoneItemUID:  ctx.savedInt64["ench_bad_stone_uid"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeItemEnchantResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.ItemEnchantResultResp](env)
		if err != nil {
			return err
		}
		ctx.lastEnchant[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita o enchant sem alterar o item`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastEnchant["ferreiro"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected enchant without valid stone rejected, got %+v", resp)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" enchanta uma arma \+0 com pedra valida em caso de falha`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeItemEnchant, protocol.ItemEnchantReq{
			TargetItemUID: ctx.savedInt64["ench_target_uid"],
			StoneItemUID:  ctx.savedInt64["ench_stone_uid"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeItemEnchantResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.ItemEnchantResultResp](env)
		if err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout); err != nil {
			return err
		}
		ctx.lastEnchant[args[0]] = resp
		return nil
	})

	r.Step(`o nivel de enchant nunca sofre underflow abaixo de 0 \(zero wrap para 254/255\)`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastEnchant["ferreiro"]
		if !resp.OK || resp.Destroyed || resp.NewLevel < 0 || resp.NewLevel > 3 {
			return fmt.Errorf("unexpected +0 enchant WS result: %+v", resp)
		}
		// Exhaustively verify anti-underflow over 10,000 rolls at +0 and +1 using canonical data.RollEnchant.
		rng := rand.New(rand.NewSource(42))
		for _, lv := range []int{0, 1} {
			for i := 0; i < 10000; i++ {
				delta, broken := data.RollEnchant(lv, rng)
				if broken {
					return fmt.Errorf("enchant at +%d broke unexpectedly", lv)
				}
				if lv+delta < 0 {
					return fmt.Errorf("enchant underflow at +%d: delta=%d", lv, delta)
				}
			}
		}
		return nil
	})

	r.Step(`a tabela de probabilidades aplica 0% de quebra em \+0\.\.\+4 e 20% de quebra em \+5\.\.\+9`, func(_ *ScenarioContext, _ []string, _ *DataTable) error {
		rng := rand.New(rand.NewSource(1337))
		const trials = 20000
		for lv := 0; lv <= 9; lv++ {
			breaks := 0
			for i := 0; i < trials; i++ {
				_, broken := data.RollEnchant(lv, rng)
				if broken {
					breaks++
				}
			}
			rate := float64(breaks) / float64(trials)
			if lv < 5 && breaks != 0 {
				return fmt.Errorf("expected 0%% break at +%d, got %d/%d", lv, breaks, trials)
			}
			if lv >= 5 && (rate < 0.18 || rate > 0.22) {
				return fmt.Errorf("expected ~20%% break at +%d, got %.4f", lv, rate)
			}
		}
		return nil
	})

	// --- Scenario 05.5: Craft & Cook ---
	r.Step(`o cliente "([^"]+)" aprendeu uma receita de Craft com (\d+) Zed e materiais divididos em 2 stacks`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		zed, _ := strconv.Atoi(args[1])
		// Recipe 1844 -> result 846; materials: 847x1, 588x15 (split 7+8), 576x3, 1405x3.
		ctx.savedInt["craft_recipe_id"] = 1844
		ctx.savedInt["craft_zed_start"] = zed
		return ctx.loginSeededAndEnter(args[0], "dummy", "ArtisanHero", 1, 300, func(ch *store.Character) {
			ch.Zed = zed
			ch.Items = append(ch.Items,
				store.ItemInstance{ItemID: 847, Container: store.ContainerEtc, Slot: 11, Count: 1},
				store.ItemInstance{ItemID: 588, Container: store.ContainerEtc, Slot: 12, Count: 7},
				store.ItemInstance{ItemID: 588, Container: store.ContainerEtc, Slot: 13, Count: 8},
				store.ItemInstance{ItemID: 576, Container: store.ContainerEtc, Slot: 14, Count: 3},
				store.ItemInstance{ItemID: 1405, Container: store.ContainerEtc, Slot: 15, Count: 3},
			)
		})
	})

	r.Step(`o cliente "([^"]+)" envia craft\.make para a receita aprendida`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeCraftMake, protocol.CraftMakeReq{
			Mode:         "craft",
			RecipeItemID: ctx.savedInt["craft_recipe_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeCraftResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.CraftResultResp](env)
		if err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout); err != nil {
			return err
		}
		ctx.lastCraft[args[0]] = resp
		return nil
	})

	r.Step(`o servidor consome os materiais entre stacks, debita (\d+) Zed e entrega o item resultante com raridade`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		fee, _ := strconv.ParseInt(args[0], 10, 64)
		resp := ctx.lastCraft["artesao"]
		if !resp.OK || resp.ZedSpent != fee || resp.ResultItem == nil || resp.ResultItem.ItemID != 846 || resp.MixerLevel < 1 {
			return fmt.Errorf("craft.make mismatch: %+v", resp)
		}
		ctx.savedInt["craft_zed_after"] = int(resp.Zed)
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta craft\.make sem materiais suficientes`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeCraftMake, protocol.CraftMakeReq{
			Mode:         "craft",
			RecipeItemID: ctx.savedInt["craft_recipe_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeCraftResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.CraftResultResp](env)
		if err != nil {
			return err
		}
		ctx.lastCraft[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita atomicamente sem debitar Zed nem consumir materiais parciais`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastCraft["artesao"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected craft without materials rejected, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["artesao"].Self.CharID)
		if ch.Zed != ctx.savedInt["craft_zed_after"] {
			return fmt.Errorf("failed craft mutated Zed: got %d want %d", ch.Zed, ctx.savedInt["craft_zed_after"])
		}
		return nil
	})

	// --- Scenario 05.6: Mining Map 890 + Pickaxe 436 ---
	r.Step(`o cliente "([^"]+)" esta no mapa (\d+) fora de Mining Site`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		return ctx.loginSeededAndEnter(args[0], "dummy", "MinerHero", 1, mapID, nil)
	})

	r.Step(`o cliente "([^"]+)" envia mining\.gather`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeMiningGather, protocol.MiningGatherReq{Action: "gather"}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMiningResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MiningResultResp](env)
		if err != nil {
			return err
		}
		ctx.lastMining[args[0]] = resp
		return nil
	})

	r.Step(`o servidor rejeita mineracao fora do mapa 890`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMining["mineiro"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected mining outside map 890 rejected, got %+v", resp)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" entra no mapa 890 sem picareta classica 436`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		return ctx.seedCharacterAndReenter(args[0], func(ch *store.Character) {
			ch.MapID = 890
		})
	})

	r.Step(`envia mining\.gather`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl, _ := ctx.Client("mineiro")
		if _, err := cl.Send(protocol.TypeMiningGather, protocol.MiningGatherReq{Action: "gather"}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMiningResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MiningResultResp](env)
		if err != nil {
			return err
		}
		ctx.lastMining["mineiro"] = resp
		return nil
	})

	r.Step(`o servidor rejeita por ausencia da picareta classica 436`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMining["mineiro"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected mining without pickaxe 436 rejected, got %+v", resp)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" possui a picareta 436 no mapa 890 e envia mining\.gather`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.seedCharacterAndReenter(args[0], func(ch *store.Character) {
			ch.MapID = 890
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    protocol.ItemIDPickaxe,
				Container: store.ContainerEtc,
				Slot:      19,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeMiningGather, protocol.MiningGatherReq{Action: "gather"}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMiningResult, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MiningResultResp](env)
		if err != nil {
			return err
		}
		ctx.lastMining[args[0]] = resp
		return nil
	})

	r.Step(`o servidor sorteia minerios da tabela canonica sem incluir itens P2W excluidos`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMining["mineiro"]
		if !resp.OK || !resp.Active {
			return fmt.Errorf("expected mining.gather OK on map 890 with pickaxe 436, got %+v", resp)
		}
		for _, g := range resp.Gathered {
			if ctx.gd.IsExcludedItem(g.ItemID) || g.ItemID == 4352 {
				return fmt.Errorf("mining granted excluded P2W item %d!", g.ItemID)
			}
		}
		return nil
	})
}
