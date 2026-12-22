package world

import (
	"encoding/json"
	"math"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	auctionDefaultDurationHours = 72
	auctionMaxDurationHours     = 168
)

func (w *World) auctionFeeRatePct() int {
	if w.gameData != nil {
		if rules := w.gameData.GetAuctionRules(); rules != nil && rules.SalesTaxRate > 0 {
			return int(math.Round(rules.SalesTaxRate * 100.0))
		}
	}
	return protocol.AuctionFeeRatePct
}

func auctionListingToProto(al *store.AuctionListing) protocol.AuctionListingState {
	var opts []protocol.ItemOption
	if len(al.Options) > 0 {
		opts = make([]protocol.ItemOption, len(al.Options))
		for i, o := range al.Options {
			opts[i] = protocol.ItemOption{Type: o.Type, Value: o.Value}
		}
	}
	var createdUnix, expiresUnix int64
	if !al.CreatedAt.IsZero() {
		createdUnix = al.CreatedAt.Unix()
	}
	if !al.ExpiresAt.IsZero() {
		expiresUnix = al.ExpiresAt.Unix()
	}
	return protocol.AuctionListingState{
		ListingID:    al.ID,
		SellerCharID: al.SellerCharID,
		SellerName:   al.SellerName,
		ItemID:       al.ItemID,
		Count:        al.Count,
		EnchantLevel: al.EnchantLevel,
		RareType:     al.RareType,
		Options:      opts,
		PriceZed:     al.PriceZed,
		FeePaid:      al.FeePaid,
		Status:       al.Status,
		CreatedAt:    createdUnix,
		ExpiresAt:    expiresUnix,
		BuyerCharID:  al.BuyerCharID,
	}
}

func (w *World) sendAuctionError(s *Session, seq int, msg string) {
	s.Send(protocol.TypeAuctionState, seq, protocol.AuctionStateResp{
		OK:         false,
		Event:      "error",
		Listings:   []protocol.AuctionListingState{},
		Page:       1,
		PageSize:   20,
		Total:      0,
		FeeRatePct: w.auctionFeeRatePct(),
		Error:      msg,
	})
}

// handleAuctionList handles `auction.list`: paginated cross-channel listing search with item_id/query filters.
func (w *World) handleAuctionList(s *Session, seq int, payload json.RawMessage) {
	var req protocol.AuctionListReq
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}

	page, err := w.store.AuctionList(store.AuctionListFilter{
		ItemID:   req.ItemID,
		Query:    req.Query,
		Status:   protocol.AuctionStatusActive,
		Now:      time.Now().UTC(),
		Page:     req.Page,
		PageSize: req.PageSize,
	})
	if err != nil {
		w.sendAuctionError(s, seq, err.Error())
		return
	}

	listings := make([]protocol.AuctionListingState, len(page.Listings))
	for i := range page.Listings {
		listings[i] = auctionListingToProto(&page.Listings[i])
	}
	s.Send(protocol.TypeAuctionState, seq, protocol.AuctionStateResp{
		OK:         true,
		Event:      "list",
		Listings:   listings,
		Page:       page.Page,
		PageSize:   page.PageSize,
		Total:      page.Total,
		FeeRatePct: w.auctionFeeRatePct(),
	})
}

// handleAuctionCreate handles `auction.create`: validates ownership, non-equipped, anti-P2W, and escrow,
// moves the item into SQLite ACID escrow, syncs character inventory, and replies with `auction.state`.
func (w *World) handleAuctionCreate(s *Session, seq int, payload json.RawMessage) {
	var req protocol.AuctionCreateReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendAuctionError(s, seq, "Pedido de criação de leilão inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		w.sendAuctionError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	if req.ItemUID <= 0 || req.Count <= 0 || req.PriceZed <= 0 || req.PriceZed > store.MaxZed {
		w.sendAuctionError(s, seq, store.ErrInvalidAmount.Error())
		return
	}

	tm := w.tradeManager()
	if tm.IsCharTrading(charID) || tm.IsItemLocked(charID, req.ItemUID) {
		w.sendAuctionError(s, seq, errItemInTradeEscrow.Error())
		return
	}

	w.flushSessionCharToStore(s)

	ch, ok := w.store.GetCharacter(charID)
	if !ok {
		w.sendAuctionError(s, seq, store.ErrCharNotFound.Error())
		return
	}
	idx, found := findCharItemIndex(ch, req.ItemUID, 0, 0)
	if !found {
		w.sendAuctionError(s, seq, store.ErrItemNotFound.Error())
		return
	}
	item := ch.Items[idx]
	if item.Container == data.ContainerCashForbidden {
		w.sendAuctionError(s, seq, errContainerForbidden.Error())
		return
	}
	if item.Container == store.ContainerEquipped {
		w.sendAuctionError(s, seq, "desequipe o item antes de anunciá-lo no leilão")
		return
	}
	if w.gameData != nil && w.gameData.IsExcludedItem(item.ItemID) {
		w.sendAuctionError(s, seq, ErrExcludedP2WItem.Error())
		return
	}
	if req.Count > item.Count {
		w.sendAuctionError(s, seq, store.ErrInvalidAmount.Error())
		return
	}

	durHours := req.DurationHours
	var feeZed int64
	if w.gameData != nil {
		if rules := w.gameData.GetAuctionRules(); rules != nil {
			if durHours <= 0 && rules.CanonicalExpirationHrs > 0 {
				durHours = rules.CanonicalExpirationHrs
			}
			feeZed = int64(rules.ListingFeeZed)
		}
	}
	if durHours <= 0 {
		durHours = auctionDefaultDurationHours
	}
	if durHours > auctionMaxDurationHours {
		durHours = auctionMaxDurationHours
	}

	expiresAt := time.Now().UTC().Add(time.Duration(durHours) * time.Hour)
	created, err := w.store.AuctionCreate(charID, req.ItemUID, req.Count, req.PriceZed, feeZed, expiresAt)
	if err != nil {
		w.sendAuctionError(s, seq, err.Error())
		return
	}

	invResp := w.reloadCharIntoRoom(s, "auction_create")
	s.Send(protocol.TypeAuctionState, seq, protocol.AuctionStateResp{
		OK:         true,
		Event:      "created",
		Listings:   []protocol.AuctionListingState{auctionListingToProto(created)},
		Page:       1,
		PageSize:   1,
		Total:      1,
		FeeRatePct: w.auctionFeeRatePct(),
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}

// handleAuctionBuy handles `auction.buy`: executes anti-race ACID purchase with exact 7% sales tax
// credited to seller via offline-safe mail, reloads buyer inventory/Zed, and notifies online seller.
func (w *World) handleAuctionBuy(s *Session, seq int, payload json.RawMessage) {
	var req protocol.AuctionBuyReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendAuctionError(s, seq, "Pedido de compra em leilão inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		w.sendAuctionError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	if req.ListingID <= 0 {
		w.sendAuctionError(s, seq, store.ErrAuctionNotFound.Error())
		return
	}
	if w.tradeManager().IsCharTrading(charID) {
		w.sendAuctionError(s, seq, errItemInTradeEscrow.Error())
		return
	}

	w.flushSessionCharToStore(s)

	res, err := w.store.AuctionBuy(charID, req.ListingID, time.Now().UTC())
	if err != nil {
		w.sendAuctionError(s, seq, err.Error())
		return
	}

	invResp := w.reloadCharIntoRoom(s, "auction_buy")
	s.Send(protocol.TypeAuctionState, seq, protocol.AuctionStateResp{
		OK:         true,
		Event:      "bought",
		Listings:   []protocol.AuctionListingState{auctionListingToProto(&res.Listing)},
		Page:       1,
		PageSize:   1,
		Total:      1,
		FeeRatePct: w.auctionFeeRatePct(),
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}

	// Notify seller in real time if currently online (proceeds arrived via system mail).
	w.pushMailNotification(res.Listing.SellerCharID, "received")
}

// handleAuctionCancel handles `auction.cancel`: only the seller may cancel an active listing,
// returning the escrowed item ACID to inventory (or mail if full).
func (w *World) handleAuctionCancel(s *Session, seq int, payload json.RawMessage) {
	var req protocol.AuctionCancelReq
	if err := json.Unmarshal(payload, &req); err != nil {
		w.sendAuctionError(s, seq, "Pedido de cancelamento de leilão inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		w.sendAuctionError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	if req.ListingID <= 0 {
		w.sendAuctionError(s, seq, store.ErrAuctionNotFound.Error())
		return
	}

	w.flushSessionCharToStore(s)

	cancelled, err := w.store.AuctionCancel(charID, req.ListingID)
	if err != nil {
		w.sendAuctionError(s, seq, err.Error())
		return
	}

	invResp := w.reloadCharIntoRoom(s, "auction_cancel")
	s.Send(protocol.TypeAuctionState, seq, protocol.AuctionStateResp{
		OK:         true,
		Event:      "cancelled",
		Listings:   []protocol.AuctionListingState{auctionListingToProto(cancelled)},
		Page:       1,
		PageSize:   1,
		Total:      1,
		FeeRatePct: w.auctionFeeRatePct(),
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}

// ExpireDueAuctions expires all active auction listings past `now` and returns escrowed items via mail.
func (w *World) ExpireDueAuctions(now time.Time) (int, error) {
	if w == nil || w.store == nil {
		return 0, nil
	}
	return w.store.AuctionExpireDue(now)
}
