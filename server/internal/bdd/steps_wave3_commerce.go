package bdd

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	wave3TestItemID = 75 // Classic Lv25 Sabre (non-P2W, ContainerEquip)
)

func findItemUIDByItemID(items []protocol.ItemInstanceState, itemID int) int64 {
	for _, it := range items {
		if it.ItemID == itemID && it.Container != store.ContainerEquipped {
			return it.UID
		}
	}
	return 0
}

func countItemIDInStore(st *store.Store, charID, itemID int) int {
	ch, ok := st.GetCharacter(charID)
	if !ok || ch == nil {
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

func registerWave3CommerceSteps(r *Registry) {
	// =========================================================================
	// Scenario 08.1: Auction create + list paginada + compra ACID com taxa 7%
	// =========================================================================
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao online com item valido e (\d+) Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias, buyerAlias := args[0], args[1]
		buyerZed, _ := strconv.Atoi(args[2])

		if err := ctx.loginSeededAndEnter(sellerAlias, "w3_auc_seller", "AucSeller", 1, 300, func(ch *store.Character) {
			ch.Zed = 500
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    wave3TestItemID,
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(buyerAlias, "w3_auc_buyer", "AucBuyer", 2, 300, func(ch *store.Character) {
			ch.Zed = buyerZed
		}); err != nil {
			return err
		}

		uid := findItemUIDByItemID(ctx.snapshots[sellerAlias].Self.Items, wave3TestItemID)
		if uid <= 0 {
			return fmt.Errorf("seller %q item %d UID not found in snapshot", sellerAlias, wave3TestItemID)
		}
		ctx.savedInt64["w3_item_uid"] = uid
		ctx.savedInt["w3_seller_start_zed"] = ctx.snapshots[sellerAlias].Self.Zed
		ctx.savedInt["w3_buyer_start_zed"] = ctx.snapshots[buyerAlias].Self.Zed
		return nil
	})

	r.Step(`"([^"]+)" anuncia o item via auction\.create por (\d+) Zed com duracao de (\d+) horas`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		price, _ := strconv.ParseInt(args[1], 10, 64)
		dur, _ := strconv.Atoi(args[2])
		cl, err := ctx.Client(sellerAlias)
		if err != nil {
			return err
		}
		cl.Drain()

		if _, err := cl.Send(protocol.TypeAuctionCreate, protocol.AuctionCreateReq{
			ItemUID:       ctx.savedInt64["w3_item_uid"],
			Count:         1,
			PriceZed:      price,
			DurationHours: dur,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil {
			return err
		}
		if !resp.OK || resp.Event != "created" || len(resp.Listings) != 1 {
			return fmt.Errorf("expected auction created, got %+v", resp)
		}
		ctx.lastAuctionState[sellerAlias] = resp
		ctx.savedInt64["w3_listing_id"] = resp.Listings[0].ListingID
		return nil
	})

	r.Step(`o item e movido para escrow da Auction House e aparece na consulta paginada auction\.list`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		sellerCharID := ctx.snapshots["vendedor"].Self.CharID
		if cnt := countItemIDInStore(ctx.st, sellerCharID, wave3TestItemID); cnt != 0 {
			return fmt.Errorf("expected item %d removed into auction escrow, seller still has count=%d", wave3TestItemID, cnt)
		}
		cl, err := ctx.Client("comprador")
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionList, protocol.AuctionListReq{
			Page:     1,
			PageSize: 10,
			ItemID:   wave3TestItemID,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil {
			return err
		}
		if !resp.OK || resp.Event != "list" || resp.Page != 1 || resp.PageSize != 10 || resp.Total < 1 || resp.FeeRatePct != 7 {
			return fmt.Errorf("unexpected paginated auction.list response: %+v", resp)
		}
		found := false
		for _, l := range resp.Listings {
			if l.ListingID == ctx.savedInt64["w3_listing_id"] && l.ItemID == wave3TestItemID && l.Status == protocol.AuctionStatusActive {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("listing %d not found in auction.list: %+v", ctx.savedInt64["w3_listing_id"], resp.Listings)
		}
		return nil
	})

	r.Step(`"([^"]+)" compra o anuncio via auction\.buy`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		buyerAlias := args[0]
		cl, err := ctx.Client(buyerAlias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionBuy, protocol.AuctionBuyReq{
			ListingID: ctx.savedInt64["w3_listing_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastAuctionState[buyerAlias] = resp
		if !resp.OK || resp.Event != "bought" {
			return fmt.Errorf("expected auction.buy ok, got %+v", resp)
		}
		return nil
	})

	r.Step(`"([^"]+)" paga exatamente (\d+) Zed e recebe o item em transacao SQL ACID`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		buyerAlias := args[0]
		paid, _ := strconv.Atoi(args[1])
		buyerCharID := ctx.snapshots[buyerAlias].Self.CharID
		ch, ok := ctx.st.GetCharacter(buyerCharID)
		if !ok {
			return fmt.Errorf("buyer character %d not found", buyerCharID)
		}
		wantZed := ctx.savedInt["w3_buyer_start_zed"] - paid
		if ch.Zed != wantZed {
			return fmt.Errorf("expected buyer Zed=%d (start %d - %d), got %d", wantZed, ctx.savedInt["w3_buyer_start_zed"], paid, ch.Zed)
		}
		if cnt := countItemIDInStore(ctx.st, buyerCharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("expected buyer to own 1x item %d, got %d", wave3TestItemID, cnt)
		}
		return nil
	})

	r.Step(`"([^"]+)" recebe exatamente (\d+) Zed apos a taxa canonica de 7% \((\d+) Zed retidos\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		wantNet, _ := strconv.ParseInt(args[1], 10, 64)
		cl, err := ctx.Client(sellerAlias)
		if err != nil {
			return err
		}
		// AuctionBuy credits seller via offline-safe system mail; claim it over WebSocket and verify exact net Zed!
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailList, protocol.MailListReq{Page: 1, PageSize: 13}); err != nil {
			return err
		}
		listEnv, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		listResp, err := decodePayload[protocol.MailStateResp](listEnv)
		if err != nil || !listResp.OK || len(listResp.Messages) == 0 {
			return fmt.Errorf("expected seller proceeds mail, got %+v err=%v", listResp, err)
		}
		var proceedsMail protocol.MailMessageState
		found := false
		for _, m := range listResp.Messages {
			if m.ZedAmount == wantNet && !m.IsClaimed {
				proceedsMail = m
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("expected unclaimed proceeds mail with ZedAmount=%d, got %+v", wantNet, listResp.Messages)
		}
		if _, err := cl.Send(protocol.TypeMailClaim, protocol.MailClaimReq{MailID: proceedsMail.MailID}); err != nil {
			return err
		}
		claimEnv, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		claimResp, err := decodePayload[protocol.MailStateResp](claimEnv)
		if err != nil || !claimResp.OK || claimResp.Event != "claimed" {
			return fmt.Errorf("expected seller mail.claim ok, got %+v err=%v", claimResp, err)
		}
		sellerCharID := ctx.snapshots[sellerAlias].Self.CharID
		ch, ok := ctx.st.GetCharacter(sellerCharID)
		if !ok {
			return fmt.Errorf("seller character %d not found", sellerCharID)
		}
		wantTotal := ctx.savedInt["w3_seller_start_zed"] + int(wantNet)
		if ch.Zed != wantTotal {
			return fmt.Errorf("expected seller Zed=%d (start %d + net %d), got %d", wantTotal, ctx.savedInt["w3_seller_start_zed"], wantNet, ch.Zed)
		}
		return nil
	})

	r.Step(`o anuncio deixa de aparecer como ativo em auction\.list`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl, err := ctx.Client("comprador")
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionList, protocol.AuctionListReq{Page: 1, PageSize: 20, ItemID: wave3TestItemID}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil || !resp.OK {
			return fmt.Errorf("auction.list failed: %+v err=%v", resp, err)
		}
		for _, l := range resp.Listings {
			if l.ListingID == ctx.savedInt64["w3_listing_id"] {
				return fmt.Errorf("expected listing %d absent from active auction.list, found %+v", l.ListingID, l)
			}
		}
		return nil
	})

	// =========================================================================
	// Scenario 08.2: Auction anti-race (2 concurrent buyers)
	// =========================================================================
	r.Step(`o cliente "([^"]+)" anunciou um item unico na Auction House por (\d+) Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		price, _ := strconv.ParseInt(args[1], 10, 64)
		if err := ctx.loginSeededAndEnter(sellerAlias, "w3_race_seller", "RaceSeller", 1, 300, func(ch *store.Character) {
			ch.Zed = 100
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    wave3TestItemID,
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		uid := findItemUIDByItemID(ctx.snapshots[sellerAlias].Self.Items, wave3TestItemID)
		cl, _ := ctx.Client(sellerAlias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionCreate, protocol.AuctionCreateReq{
			ItemUID: uid, Count: 1, PriceZed: price, DurationHours: 72,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil || !resp.OK || len(resp.Listings) != 1 {
			return fmt.Errorf("auction.create failed: %+v err=%v", resp, err)
		}
		ctx.savedInt64["w3_listing_id"] = resp.Listings[0].ListingID
		ctx.savedInt["w3_race_price"] = int(price)
		return nil
	})

	r.Step(`os clientes "([^"]+)" e "([^"]+)" possuem (\d+) Zed cada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		zed, _ := strconv.Atoi(args[2])
		if err := ctx.loginSeededAndEnter(args[0], "w3_race_buy_a", "RaceBuyerA", 2, 300, func(ch *store.Character) {
			ch.Zed = zed
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[1], "w3_race_buy_b", "RaceBuyerB", 3, 300, func(ch *store.Character) {
			ch.Zed = zed
		}); err != nil {
			return err
		}
		ctx.savedInt["w3_race_start_zed"] = zed
		return nil
	})

	r.Step(`"([^"]+)" e "([^"]+)" enviam auction\.buy simultaneamente para o mesmo anuncio`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		aAlias, bAlias := args[0], args[1]
		clA, err := ctx.Client(aAlias)
		if err != nil {
			return err
		}
		clB, err := ctx.Client(bAlias)
		if err != nil {
			return err
		}
		clA.Drain()
		clB.Drain()

		listingID := ctx.savedInt64["w3_listing_id"]
		startGate := make(chan struct{})
		var (
			wg        sync.WaitGroup
			mu        sync.Mutex
			respByCl  = make(map[string]protocol.AuctionStateResp, 2)
			firstErr  error
		)
		runBuy := func(alias string, cl *WSClient) {
			defer wg.Done()
			<-startGate
			if _, err := cl.Send(protocol.TypeAuctionBuy, protocol.AuctionBuyReq{ListingID: listingID}); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			resp, err := decodePayload[protocol.AuctionStateResp](env)
			mu.Lock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			respByCl[alias] = resp
			mu.Unlock()
		}

		wg.Add(2)
		go runBuy(aAlias, clA)
		go runBuy(bAlias, clB)
		close(startGate)
		wg.Wait()

		if firstErr != nil {
			return firstErr
		}
		ctx.lastAuctionState[aAlias] = respByCl[aAlias]
		ctx.lastAuctionState[bAlias] = respByCl[bAlias]
		ctx.savedStr["w3_race_a"] = aAlias
		ctx.savedStr["w3_race_b"] = bAlias
		return nil
	})

	r.Step(`exatamente um comprador conclui a compra e recebe o item unico com zero dupe`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		aAlias, bAlias := ctx.savedStr["w3_race_a"], ctx.savedStr["w3_race_b"]
		rA, rB := ctx.lastAuctionState[aAlias], ctx.lastAuctionState[bAlias]
		wins := 0
		var winner, loser string
		if rA.OK {
			wins++
			winner = aAlias
			loser = bAlias
		}
		if rB.OK {
			wins++
			winner = bAlias
			loser = aAlias
		}
		if wins != 1 {
			return fmt.Errorf("expected exactly 1 auction winner, got %d (A=%+v B=%+v)", wins, rA, rB)
		}
		ctx.savedStr["w3_race_winner"] = winner
		ctx.savedStr["w3_race_loser"] = loser

		wCharID := ctx.snapshots[winner].Self.CharID
		lCharID := ctx.snapshots[loser].Self.CharID
		wCnt := countItemIDInStore(ctx.st, wCharID, wave3TestItemID)
		lCnt := countItemIDInStore(ctx.st, lCharID, wave3TestItemID)
		if wCnt != 1 || lCnt != 0 {
			return fmt.Errorf("item conservation violated: winner=%d loser=%d", wCnt, lCnt)
		}
		wCh, _ := ctx.st.GetCharacter(wCharID)
		wantWinnerZed := ctx.savedInt["w3_race_start_zed"] - ctx.savedInt["w3_race_price"]
		if wCh.Zed != wantWinnerZed {
			return fmt.Errorf("expected winner Zed=%d, got %d", wantWinnerZed, wCh.Zed)
		}
		return nil
	})

	r.Step(`o outro comprador recebe erro de anuncio indisponivel mantendo intactos seus (\d+) Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantZed, _ := strconv.Atoi(args[0])
		loser := ctx.savedStr["w3_race_loser"]
		resp := ctx.lastAuctionState[loser]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected loser %q to receive error, got %+v", loser, resp)
		}
		lCh, ok := ctx.st.GetCharacter(ctx.snapshots[loser].Self.CharID)
		if !ok || lCh.Zed != wantZed {
			return fmt.Errorf("expected loser %q Zed intact at %d, got %+v", loser, wantZed, lCh)
		}
		return nil
	})

	// =========================================================================
	// Scenario 08.3: Auction cancel + reject foreign cancel & self-buy
	// =========================================================================
	r.Step(`o cliente "([^"]+)" anunciou um item na Auction House por (\d+) Zed e "([^"]+)" esta online com (\d+) Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias, intruderAlias := args[0], args[2]
		price, _ := strconv.ParseInt(args[1], 10, 64)
		intruderZed, _ := strconv.Atoi(args[3])

		if err := ctx.loginSeededAndEnter(sellerAlias, "w3_can_seller", "CanSeller", 1, 300, func(ch *store.Character) {
			ch.Zed = 1500
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    wave3TestItemID,
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(intruderAlias, "w3_can_intruder", "CanIntruder", 3, 300, func(ch *store.Character) {
			ch.Zed = intruderZed
		}); err != nil {
			return err
		}
		uid := findItemUIDByItemID(ctx.snapshots[sellerAlias].Self.Items, wave3TestItemID)
		cl, _ := ctx.Client(sellerAlias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionCreate, protocol.AuctionCreateReq{
			ItemUID: uid, Count: 1, PriceZed: price, DurationHours: 72,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil || !resp.OK || len(resp.Listings) != 1 {
			return fmt.Errorf("auction.create failed: %+v err=%v", resp, err)
		}
		ctx.savedInt64["w3_listing_id"] = resp.Listings[0].ListingID
		ctx.savedInt["w3_seller_start_zed"] = ctx.snapshots[sellerAlias].Self.Zed
		return nil
	})

	r.Step(`"([^"]+)" tenta cancelar o anuncio de "([^"]+)" via auction\.cancel`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		intruderAlias := args[0]
		cl, err := ctx.Client(intruderAlias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionCancel, protocol.AuctionCancelReq{
			ListingID: ctx.savedInt64["w3_listing_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastAuctionState[intruderAlias] = resp
		return nil
	})

	r.Step(`o servidor rejeita o cancelamento por falta de posse e o anuncio permanece ativo`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastAuctionState["intruso"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected foreign auction.cancel to be rejected, got %+v", resp)
		}
		page, err := ctx.st.AuctionList(store.AuctionListFilter{Status: protocol.AuctionStatusActive, Now: time.Now().UTC()})
		if err != nil {
			return err
		}
		active := false
		for _, l := range page.Listings {
			if l.ID == ctx.savedInt64["w3_listing_id"] && l.Status == protocol.AuctionStatusActive {
				active = true
				break
			}
		}
		if !active {
			return fmt.Errorf("expected listing %d to remain active after failed foreign cancel", ctx.savedInt64["w3_listing_id"])
		}
		return nil
	})

	r.Step(`"([^"]+)" tenta comprar o proprio anuncio via auction\.buy`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		cl, err := ctx.Client(sellerAlias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionBuy, protocol.AuctionBuyReq{
			ListingID: ctx.savedInt64["w3_listing_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastAuctionState[sellerAlias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a autocompra sem alterar Zed nem o anuncio`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastAuctionState["vendedor"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected self-buy rejection, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["vendedor"].Self.CharID)
		if ch.Zed != ctx.savedInt["w3_seller_start_zed"] {
			return fmt.Errorf("expected seller Zed unchanged (%d), got %d", ctx.savedInt["w3_seller_start_zed"], ch.Zed)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia auction\.cancel para seu anuncio`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		cl, err := ctx.Client(sellerAlias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionCancel, protocol.AuctionCancelReq{
			ListingID: ctx.savedInt64["w3_listing_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastAuctionState[sellerAlias] = resp
		return nil
	})

	r.Step(`o anuncio e encerrado e o item retorna integralmente ao inventario de "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		resp := ctx.lastAuctionState[sellerAlias]
		if !resp.OK || resp.Event != "cancelled" {
			return fmt.Errorf("expected auction cancelled, got %+v", resp)
		}
		if cnt := countItemIDInStore(ctx.st, ctx.snapshots[sellerAlias].Self.CharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("expected item %d returned to %q inventory, got count=%d", wave3TestItemID, sellerAlias, cnt)
		}
		return nil
	})

	// =========================================================================
	// Scenario 08.4: Auction expiration returns item to seller
	// =========================================================================
	r.Step(`o cliente "([^"]+)" anunciou um item na Auction House com expiracao configurada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		if err := ctx.loginSeededAndEnter(sellerAlias, "w3_exp_seller", "ExpSeller", 1, 300, func(ch *store.Character) {
			ch.Zed = 500
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    wave3TestItemID,
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter("exp_buyer", "w3_exp_buyer", "ExpBuyer", 2, 300, func(ch *store.Character) {
			ch.Zed = 2000
		}); err != nil {
			return err
		}
		uid := findItemUIDByItemID(ctx.snapshots[sellerAlias].Self.Items, wave3TestItemID)
		cl, _ := ctx.Client(sellerAlias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionCreate, protocol.AuctionCreateReq{
			ItemUID: uid, Count: 1, PriceZed: 750, DurationHours: 1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil || !resp.OK || len(resp.Listings) != 1 {
			return fmt.Errorf("auction.create failed: %+v err=%v", resp, err)
		}
		ctx.savedInt64["w3_listing_id"] = resp.Listings[0].ListingID
		return nil
	})

	r.Step(`o prazo do anuncio expira e o ciclo de expiracao e executado`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		expired, err := ctx.w.ExpireDueAuctions(time.Now().UTC().Add(2 * time.Hour))
		if err != nil {
			return fmt.Errorf("ExpireDueAuctions: %w", err)
		}
		if expired != 1 {
			return fmt.Errorf("expected 1 expired auction, got %d", expired)
		}
		return nil
	})

	r.Step(`o anuncio muda para estado expirado e deixa de aceitar compras em auction\.buy`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl, err := ctx.Client("exp_buyer")
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuctionBuy, protocol.AuctionBuyReq{
			ListingID: ctx.savedInt64["w3_listing_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuctionState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.AuctionStateResp](env)
		if err != nil {
			return err
		}
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected expired listing buy to fail, got %+v", resp)
		}
		return nil
	})

	r.Step(`o item retorna integralmente ao inventario ou caixa de devolucao de "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sellerAlias := args[0]
		cl, err := ctx.Client(sellerAlias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailList, protocol.MailListReq{Page: 1, PageSize: 13}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MailStateResp](env)
		if err != nil || !resp.OK {
			return fmt.Errorf("mail.list failed: %+v err=%v", resp, err)
		}
		var mailID int64
		for _, m := range resp.Messages {
			if m.Item != nil && m.Item.ItemID == wave3TestItemID && !m.IsClaimed {
				mailID = m.MailID
				break
			}
		}
		if mailID <= 0 {
			return fmt.Errorf("expected expired item %d in seller's return mail, got %+v", wave3TestItemID, resp.Messages)
		}
		if _, err := cl.Send(protocol.TypeMailClaim, protocol.MailClaimReq{MailID: mailID}); err != nil {
			return err
		}
		claimEnv, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		claimResp, err := decodePayload[protocol.MailStateResp](claimEnv)
		if err != nil || !claimResp.OK {
			return fmt.Errorf("mail.claim expired item failed: %+v err=%v", claimResp, err)
		}
		if cnt := countItemIDInStore(ctx.st, ctx.snapshots[sellerAlias].Self.CharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("expected seller to have item %d back after claiming expired mail, got count=%d", wave3TestItemID, cnt)
		}
		return nil
	})

	// =========================================================================
	// Scenario 08.5: Mail offline + attachment + 1x ACID claim (anti-dupe)
	// =========================================================================
	r.Step(`o personagem "([^"]+)" existe persistido no SQLite WAL e esta desconectado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		destName := args[0]
		if err := ctx.loginSeededAndEnter(destName, "w3_mail_dest", destName, 2, 300, func(ch *store.Character) {
			ch.Zed = 250
		}); err != nil {
			return err
		}
		ctx.savedInt["w3_dest_char_id"] = ctx.snapshots[destName].Self.CharID
		ctx.savedInt["w3_dest_start_zed"] = 250
		ctx.DisconnectClient(destName)
		time.Sleep(60 * time.Millisecond)
		return nil
	})

	r.Step(`o cliente "([^"]+)" esta online com (\d+) Zed e um item valido no inventario`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		senderAlias := args[0]
		startZed, _ := strconv.Atoi(args[1])
		if err := ctx.loginSeededAndEnter(senderAlias, "w3_mail_sender", "MailSender", 1, 300, func(ch *store.Character) {
			ch.Zed = startZed
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    wave3TestItemID,
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		uid := findItemUIDByItemID(ctx.snapshots[senderAlias].Self.Items, wave3TestItemID)
		if uid <= 0 {
			return fmt.Errorf("sender %q item %d UID not found", senderAlias, wave3TestItemID)
		}
		ctx.savedInt64["w3_mail_item_uid"] = uid
		ctx.savedInt["w3_sender_start_zed"] = startZed
		return nil
	})

	r.Step(`"([^"]+)" envia mail\.send para "([^"]+)" anexando (\d+) Zed e o item`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		senderAlias, toName := args[0], args[1]
		zedAmt, _ := strconv.ParseInt(args[2], 10, 64)
		cl, err := ctx.Client(senderAlias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailSend, protocol.MailSendReq{
			ToName:    toName,
			Subject:   "Entrega Offline",
			Body:      "Segue Zed e espada",
			ZedAmount: zedAmt,
			ItemUID:   ctx.savedInt64["w3_mail_item_uid"],
			ItemCount: 1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MailStateResp](env)
		if err != nil || !resp.OK || resp.Event != "sent" || len(resp.Messages) != 1 {
			return fmt.Errorf("expected mail.send ok, got %+v err=%v", resp, err)
		}
		ctx.savedInt64["w3_mail_id"] = resp.Messages[0].MailID
		return nil
	})

	r.Step(`(\d+) Zed e o item sao debitados atomicamente de "([^"]+)" e persistidos em mail_messages`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		zedAmt, _ := strconv.Atoi(args[0])
		senderAlias := args[1]
		senderCharID := ctx.snapshots[senderAlias].Self.CharID
		ch, ok := ctx.st.GetCharacter(senderCharID)
		if !ok {
			return fmt.Errorf("sender character %d not found", senderCharID)
		}
		wantZed := ctx.savedInt["w3_sender_start_zed"] - zedAmt
		if ch.Zed != wantZed {
			return fmt.Errorf("expected sender Zed=%d, got %d", wantZed, ch.Zed)
		}
		if cnt := countItemIDInStore(ctx.st, senderCharID, wave3TestItemID); cnt != 0 {
			return fmt.Errorf("expected sender item %d debited, still has %d", wave3TestItemID, cnt)
		}
		page, err := ctx.st.MailList(ctx.savedInt["w3_dest_char_id"], 1, 13)
		if err != nil || page.Total != 1 {
			return fmt.Errorf("expected 1 persisted mail in mail_messages for offline dest, got %+v err=%v", page, err)
		}
		return nil
	})

	r.Step(`"([^"]+)" conecta, consulta mail\.list e abre a mensagem via mail\.read`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		destName := args[0]
		if _, err := ctx.LoginCreateAndEnterOnChannel(destName, "w3_mail_dest", "w3_mail_dest", destName, 0, 2, 1); err != nil {
			return err
		}
		cl, err := ctx.Client(destName)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailList, protocol.MailListReq{Page: 1, PageSize: 13}); err != nil {
			return err
		}
		listEnv, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		listResp, err := decodePayload[protocol.MailStateResp](listEnv)
		if err != nil || !listResp.OK || len(listResp.Messages) != 1 {
			return fmt.Errorf("mail.list offline failed: %+v err=%v", listResp, err)
		}
		mailID := listResp.Messages[0].MailID
		ctx.savedInt64["w3_mail_id"] = mailID

		if _, err := cl.Send(protocol.TypeMailRead, protocol.MailReadReq{MailID: mailID}); err != nil {
			return err
		}
		readEnv, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		readResp, err := decodePayload[protocol.MailStateResp](readEnv)
		if err != nil || !readResp.OK || readResp.Event != "read" {
			return fmt.Errorf("mail.read failed: %+v err=%v", readResp, err)
		}
		ctx.lastMailState[destName] = readResp
		return nil
	})

	r.Step(`a mensagem offline exibe o anexo pendente de (\d+) Zed e o item`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantZed, _ := strconv.ParseInt(args[0], 10, 64)
		resp := ctx.lastMailState["DestOffline"]
		if len(resp.Messages) != 1 {
			return fmt.Errorf("expected 1 message, got %+v", resp.Messages)
		}
		m := resp.Messages[0]
		if !m.IsRead || m.IsClaimed || m.ZedAmount != wantZed || m.Item == nil || m.Item.ItemID != wave3TestItemID {
			return fmt.Errorf("unexpected offline mail state: %+v", m)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia mail\.claim para a mensagem`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailClaim, protocol.MailClaimReq{MailID: ctx.savedInt64["w3_mail_id"]}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MailStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMailState[alias] = resp
		return nil
	})

	r.Step(`"([^"]+)" recebe (\d+) Zed e o item atomicamente uma unica vez`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		wantGain, _ := strconv.Atoi(args[1])
		resp := ctx.lastMailState[alias]
		if !resp.OK || resp.Event != "claimed" {
			return fmt.Errorf("expected mail.claim ok, got %+v", resp)
		}
		ch, ok := ctx.st.GetCharacter(ctx.snapshots[alias].Self.CharID)
		if !ok {
			return fmt.Errorf("character %q not found", alias)
		}
		wantZed := ctx.savedInt["w3_dest_start_zed"] + wantGain
		if ch.Zed != wantZed {
			return fmt.Errorf("expected recipient Zed=%d, got %d", wantZed, ch.Zed)
		}
		if cnt := countItemIDInStore(ctx.st, ch.CharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("expected recipient item %d count=1, got %d", wave3TestItemID, cnt)
		}
		ctx.savedInt["w3_dest_after_claim_zed"] = ch.Zed
		return nil
	})

	r.Step(`"([^"]+)" envia um segundo mail\.claim para a mesma mensagem`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailClaim, protocol.MailClaimReq{MailID: ctx.savedInt64["w3_mail_id"]}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MailStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMailState[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita o segundo resgate impedindo qualquer duplicacao de Zed ou item`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMailState["DestOffline"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected 2nd mail.claim rejection, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["DestOffline"].Self.CharID)
		if ch.Zed != ctx.savedInt["w3_dest_after_claim_zed"] {
			return fmt.Errorf("Zed duplicated on 2nd claim: want %d got %d", ctx.savedInt["w3_dest_after_claim_zed"], ch.Zed)
		}
		if cnt := countItemIDInStore(ctx.st, ch.CharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("item duplicated on 2nd claim: got count=%d", cnt)
		}
		return nil
	})

	// =========================================================================
	// Scenario 08.6: Mail delete blocked with unclaimed attachment, ok after claim
	// =========================================================================
	r.Step(`o cliente "([^"]+)" possui uma mensagem de mail com anexo de (\d+) Zed ainda nao resgatado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		destAlias := args[0]
		amt, _ := strconv.ParseInt(args[1], 10, 64)
		if err := ctx.loginSeededAndEnter("mail_del_sender", "w3_mdel_s", "DelSender", 1, 300, func(ch *store.Character) {
			ch.Zed = 1000
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(destAlias, "w3_mdel_d", "DelDest", 2, 300, func(ch *store.Character) {
			ch.Zed = 100
		}); err != nil {
			return err
		}
		clS, _ := ctx.Client("mail_del_sender")
		clS.Drain()
		if _, err := clS.Send(protocol.TypeMailSend, protocol.MailSendReq{
			ToName:    "DelDest",
			Subject:   "Anexo Protegido",
			Body:      "Nao pode deletar antes de claim",
			ZedAmount: amt,
		}); err != nil {
			return err
		}
		env, err := clS.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MailStateResp](env)
		if err != nil || !resp.OK || len(resp.Messages) != 1 {
			return fmt.Errorf("seed mail.send failed: %+v err=%v", resp, err)
		}
		ctx.savedInt64["w3_mail_id"] = resp.Messages[0].MailID
		return nil
	})

	r.Step(`"([^"]+)" tenta excluir a mensagem via mail\.delete`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		reqSeq, err := cl.Send(protocol.TypeMailDelete, protocol.MailDeleteReq{MailID: ctx.savedInt64["w3_mail_id"]})
		if err != nil {
			return err
		}
		env, err := cl.ExpectTypeSeq(protocol.TypeMailState, reqSeq, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MailStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMailState[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a exclusao preservando a mensagem e o anexo intactos`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMailState["destinatario"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected mail.delete with unclaimed attachment to fail, got %+v", resp)
		}
		page, err := ctx.st.MailList(ctx.snapshots["destinatario"].Self.CharID, 1, 13)
		if err != nil || page.Total != 1 || page.Messages[0].IsClaimed {
			return fmt.Errorf("expected mail preserved unclaimed, got %+v err=%v", page, err)
		}
		return nil
	})

	r.Step(`"([^"]+)" resgata o anexo via mail\.claim e depois envia mail\.delete`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		mailID := ctx.savedInt64["w3_mail_id"]
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailClaim, protocol.MailClaimReq{MailID: mailID}); err != nil {
			return err
		}
		cEnv, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		cResp, err := decodePayload[protocol.MailStateResp](cEnv)
		if err != nil || !cResp.OK || cResp.Event != "claimed" {
			return fmt.Errorf("mail.claim failed: %+v err=%v", cResp, err)
		}
		if _, err := cl.Send(protocol.TypeMailDelete, protocol.MailDeleteReq{MailID: mailID}); err != nil {
			return err
		}
		dEnv, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		dResp, err := decodePayload[protocol.MailStateResp](dEnv)
		if err != nil {
			return err
		}
		ctx.lastMailState[alias] = dResp
		return nil
	})

	r.Step(`a mensagem e excluida com sucesso e desaparece de mail\.list`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMailState["destinatario"]
		if !resp.OK || resp.Event != "deleted" {
			return fmt.Errorf("expected mail.delete ok, got %+v", resp)
		}
		cl, _ := ctx.Client("destinatario")
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMailList, protocol.MailListReq{Page: 1, PageSize: 13}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMailState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		lResp, err := decodePayload[protocol.MailStateResp](env)
		if err != nil || !lResp.OK || len(lResp.Messages) != 0 {
			return fmt.Errorf("expected empty mail.list after delete, got %+v err=%v", lResp, err)
		}
		return nil
	})

	// =========================================================================
	// Scenario 08.7: PlayerStore restricted to map 994, real UID escrow, 0% tax
	// =========================================================================
	r.Step(`o cliente "([^"]+)" esta no mapa (\d+) com um item valido no inventario`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		if err := ctx.loginSeededAndEnter(alias, "w3_ps_owner", "StoreOwner", 1, mapID, func(ch *store.Character) {
			ch.Zed = 300
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    wave3TestItemID,
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		uid := findItemUIDByItemID(ctx.snapshots[alias].Self.Items, wave3TestItemID)
		if uid <= 0 {
			return fmt.Errorf("store owner item UID not found")
		}
		ctx.savedInt64["w3_pstore_item_uid"] = uid
		ctx.savedInt["w3_pstore_owner_start_zed"] = 300
		return nil
	})

	r.Step(`"([^"]+)" tenta abrir loja via pstore\.open no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypePStoreOpen, protocol.PStoreOpenReq{
			Title: "Loja Ilegal 300",
			Items: []protocol.PStoreOpenItem{
				{ItemUID: ctx.savedInt64["w3_pstore_item_uid"], Count: 1, PriceZed: 600},
			},
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePStoreState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PStoreStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastPStoreState[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a abertura pois PlayerStore e restrito ao mapa 994 \(Open Market\)`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastPStoreState["lojista"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected pstore.open on map 300 to be rejected, got %+v", resp)
		}
		return nil
	})

	r.Step(`"([^"]+)" entra no mapa 994 e abre loja via pstore\.open listando o item por (\d+) Zed`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		price, _ := strconv.ParseInt(args[1], 10, 64)
		if err := ctx.seedCharacterAndReenter(alias, func(ch *store.Character) {
			ch.MapID = protocol.MapIDPlayerStore
		}); err != nil {
			return err
		}
		uid := findItemUIDByItemID(ctx.snapshots[alias].Self.Items, wave3TestItemID)
		if uid <= 0 {
			return fmt.Errorf("item UID lost after entering map 994")
		}
		ctx.savedInt64["w3_pstore_item_uid"] = uid

		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypePStoreOpen, protocol.PStoreOpenReq{
			Title: "Barraca do Elgale",
			Items: []protocol.PStoreOpenItem{
				{ItemUID: uid, Count: 1, PriceZed: price},
			},
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePStoreState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PStoreStateResp](env)
		if err != nil || !resp.OK || resp.Event != "opened" || resp.Store == nil || len(resp.Store.Items) != 1 {
			return fmt.Errorf("expected pstore.open ok in map 994, got %+v err=%v", resp, err)
		}
		ctx.lastPStoreState[alias] = resp
		ctx.savedInt64["w3_store_id"] = resp.Store.StoreID
		ctx.savedInt64["w3_store_item_id"] = resp.Store.Items[0].StoreItemID
		return nil
	})

	r.Step(`a loja fica visivel em pstore\.list e pstore\.view com escrow ativo no UID do item`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl, _ := ctx.Client("lojista")
		cl.Drain()
		if _, err := cl.Send(protocol.TypePStoreList, protocol.PStoreListReq{}); err != nil {
			return err
		}
		lEnv, err := cl.ExpectType(protocol.TypePStoreState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		lResp, err := decodePayload[protocol.PStoreStateResp](lEnv)
		if err != nil || !lResp.OK || len(lResp.Stores) == 0 {
			return fmt.Errorf("expected store in pstore.list, got %+v err=%v", lResp, err)
		}
		found := false
		for _, s := range lResp.Stores {
			if s.StoreID == ctx.savedInt64["w3_store_id"] && s.MapID == protocol.MapIDPlayerStore {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("store %d not found in pstore.list: %+v", ctx.savedInt64["w3_store_id"], lResp.Stores)
		}

		if _, err := cl.Send(protocol.TypePStoreView, protocol.PStoreViewReq{StoreID: ctx.savedInt64["w3_store_id"]}); err != nil {
			return err
		}
		vEnv, err := cl.ExpectType(protocol.TypePStoreState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		vResp, err := decodePayload[protocol.PStoreStateResp](vEnv)
		if err != nil || !vResp.OK || vResp.Store == nil || len(vResp.Store.Items) != 1 || vResp.Store.Items[0].ItemUID != ctx.savedInt64["w3_pstore_item_uid"] {
			return fmt.Errorf("unexpected pstore.view escrow response: %+v err=%v", vResp, err)
		}
		if cnt := countItemIDInStore(ctx.st, ctx.snapshots["lojista"].Self.CharID, wave3TestItemID); cnt != 0 {
			return fmt.Errorf("expected item removed from character_items into store escrow, got count=%d", cnt)
		}
		return nil
	})

	r.Step(`"([^"]+)" e impedido de dropar ou vender em NPC o item bloqueado em escrow da loja`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		uid := ctx.savedInt64["w3_pstore_item_uid"]
		cl.Drain()

		// Attempt drop of escrowed UID -> must be rejected (inventory.update OK=false, no drop.spawn)
		if _, err := cl.Send(protocol.TypeInventoryDrop, protocol.InventoryDropReq{
			UID: uid, Container: store.ContainerEquip, Slot: 5, Amount: 1,
		}); err != nil {
			return err
		}
		dropEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return fmt.Errorf("expected reject inventory.update when dropping escrowed store item: %w", err)
		}
		dropResp, err := decodePayload[protocol.InventoryUpdateResp](dropEnv)
		if err != nil || dropResp.OK || dropResp.Error == "" {
			return fmt.Errorf("expected inventory.drop on escrowed store item rejected, got %+v err=%v", dropResp, err)
		}
		// Attempt NPC sell of escrowed UID -> must be rejected (inventory.update OK=false)
		if _, err := cl.Send(protocol.TypeShopSell, protocol.ShopSellReq{
			NpcID: 12, UID: uid, Container: store.ContainerEquip, Slot: 5, Quantity: 1,
		}); err != nil {
			return err
		}
		sellEnv, err := cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		if err != nil {
			return fmt.Errorf("expected reject inventory.update when selling escrowed store item: %w", err)
		}
		sellResp, err := decodePayload[protocol.InventoryUpdateResp](sellEnv)
		if err != nil || sellResp.OK || sellResp.Error == "" {
			return fmt.Errorf("expected shop.sell on escrowed store item rejected, got %+v err=%v", sellResp, err)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" entra no mapa 994 com (\d+) Zed e compra via pstore\.buy`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		buyerAlias := args[0]
		zed, _ := strconv.Atoi(args[1])
		if err := ctx.loginSeededAndEnter(buyerAlias, "w3_ps_buyer", "StoreBuyer", 2, protocol.MapIDPlayerStore, func(ch *store.Character) {
			ch.Zed = zed
		}); err != nil {
			return err
		}
		ctx.savedInt["w3_buyer_start_zed"] = zed
		cl, _ := ctx.Client(buyerAlias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypePStoreBuy, protocol.PStoreBuyReq{
			StoreID:     ctx.savedInt64["w3_store_id"],
			StoreItemID: ctx.savedInt64["w3_store_item_id"],
			Count:       1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePStoreState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PStoreStateResp](env)
		if err != nil || !resp.OK || resp.Event != "bought" {
			return fmt.Errorf("expected pstore.buy ok, got %+v err=%v", resp, err)
		}
		ctx.lastPStoreState[buyerAlias] = resp
		return nil
	})

	r.Step(`"([^"]+)" paga (\d+) Zed e recebe o item em transacao SQL ACID`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		buyerAlias := args[0]
		paid, _ := strconv.Atoi(args[1])
		ch, ok := ctx.st.GetCharacter(ctx.snapshots[buyerAlias].Self.CharID)
		if !ok {
			return fmt.Errorf("buyer %q not found", buyerAlias)
		}
		wantZed := ctx.savedInt["w3_buyer_start_zed"] - paid
		if ch.Zed != wantZed {
			return fmt.Errorf("expected buyer Zed=%d, got %d", wantZed, ch.Zed)
		}
		if cnt := countItemIDInStore(ctx.st, ch.CharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("expected buyer to own item %d, got count=%d", wave3TestItemID, cnt)
		}
		return nil
	})

	r.Step(`"([^"]+)" recebe exatamente (\d+) Zed integrais com taxa de 0%`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		ownerAlias := args[0]
		gain, _ := strconv.Atoi(args[1])
		ch, ok := ctx.st.GetCharacter(ctx.snapshots[ownerAlias].Self.CharID)
		if !ok {
			return fmt.Errorf("owner %q not found", ownerAlias)
		}
		wantZed := ctx.savedInt["w3_pstore_owner_start_zed"] + gain
		if ch.Zed != wantZed {
			return fmt.Errorf("expected owner Zed=%d (0%% fee), got %d", wantZed, ch.Zed)
		}
		return nil
	})

	// =========================================================================
	// Scenario 08.8: PlayerStore auto-close releasing escrow on map-change & disconnect
	// =========================================================================
	r.Step(`o cliente "([^"]+)" abriu uma PlayerStore no mapa 994 com um item em escrow`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		user := "w3_ps_auto_" + alias
		charName := "Auto" + alias
		if err := ctx.loginSeededAndEnter(alias, user, charName, 1, protocol.MapIDPlayerStore, func(ch *store.Character) {
			ch.Zed = 400
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    wave3TestItemID,
				Container: store.ContainerEquip,
				Slot:      5,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		uid := findItemUIDByItemID(ctx.snapshots[alias].Self.Items, wave3TestItemID)
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypePStoreOpen, protocol.PStoreOpenReq{
			Title: "Loja " + alias,
			Items: []protocol.PStoreOpenItem{{ItemUID: uid, Count: 1, PriceZed: 500}},
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePStoreState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PStoreStateResp](env)
		if err != nil || !resp.OK || resp.Store == nil {
			return fmt.Errorf("pstore.open for %q failed: %+v err=%v", alias, resp, err)
		}
		ctx.savedInt64["store_"+alias] = resp.Store.StoreID
		return nil
	})

	r.Step(`"([^"]+)" muda para o mapa (\d+) saindo de Open Market`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		targetMapID, _ := strconv.Atoi(args[1])
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: targetMapID}); err != nil {
			return err
		}
		mcEnv, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](mcEnv)
		if err != nil || !mc.OK || mc.MapID != targetMapID {
			return fmt.Errorf("expected map.changed to %d, got %+v err=%v", targetMapID, mc, err)
		}
		return nil
	})

	r.Step(`a PlayerStore de "([^"]+)" e fechada automaticamente e o item volta livre ao inventario`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		storeID := ctx.savedInt64["store_"+alias]
		ps, ok, err := ctx.st.PlayerStoreGet(storeID)
		if err != nil {
			return err
		}
		if ok && ps.Status == protocol.PStoreStatusOpen {
			return fmt.Errorf("expected store %d closed after map change, still open: %+v", storeID, ps)
		}
		if cnt := countItemIDInStore(ctx.st, ctx.snapshots[alias].Self.CharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("expected item %d restored to %q after map change, got count=%d", wave3TestItemID, alias, cnt)
		}
		return nil
	})

	r.Step(`"([^"]+)" desconecta abruptamente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		ctx.DisconnectClient(args[0])
		// Poll briefly until store closes on server disconnect hook.
		storeID := ctx.savedInt64["store_"+args[0]]
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			ps, ok, _ := ctx.st.PlayerStoreGet(storeID)
			if !ok || ps.Status != protocol.PStoreStatusOpen {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		return nil
	})

	r.Step(`a PlayerStore de "([^"]+)" desaparece de pstore\.list e o item em escrow e devolvido sem perda`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		storeID := ctx.savedInt64["store_"+alias]
		cl, err := ctx.Client("lojistaA")
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypePStoreList, protocol.PStoreListReq{}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePStoreState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PStoreStateResp](env)
		if err != nil || !resp.OK {
			return fmt.Errorf("pstore.list failed: %+v err=%v", resp, err)
		}
		for _, s := range resp.Stores {
			if s.StoreID == storeID {
				return fmt.Errorf("expected disconnected store %d absent from pstore.list", storeID)
			}
		}
		if cnt := countItemIDInStore(ctx.st, ctx.snapshots[alias].Self.CharID, wave3TestItemID); cnt != 1 {
			return fmt.Errorf("expected item %d restored to %q after disconnect, got count=%d", wave3TestItemID, alias, cnt)
		}
		return nil
	})
}
