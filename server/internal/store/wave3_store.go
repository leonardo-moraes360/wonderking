package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"wonder-world/server/internal/data"
)

const (
	// AuctionTaxPercent is the canonical 7% Auction House sales tax (docs/24 §4.2).
	AuctionTaxPercent = 7
	// AuctionDefaultExpiration is the canonical 72-hour listing duration.
	AuctionDefaultExpiration = 72 * time.Hour
	// AuctionMaxPageSize caps paginated auction listings per query.
	AuctionMaxPageSize = 50
	// MailDefaultPageSize matches classic 13 messages per page (docs/24 §2.1).
	MailDefaultPageSize = 13
	// MailMaxInboxMessages caps a character's mailbox size (7 pages × 13 = 91).
	MailMaxInboxMessages = 91
	// PlayerStoreAllowedMapID is the exclusive map ID allowed for player stores (994 Open Market).
	PlayerStoreAllowedMapID = 994
	// PlayerStoreMaxItems caps items listed per open player store.
	PlayerStoreMaxItems = 15
	// MemoryStoneMaxSlots is the canonical maximum number of saved MemoryStone slots (0..9).
	MemoryStoneMaxSlots = 10
)

var (
	ErrAuctionNotFound         = errors.New("anúncio de leilão não encontrado")
	ErrAuctionNotActive        = errors.New("anúncio de leilão não está ativo")
	ErrAuctionExpired          = errors.New("anúncio de leilão expirado")
	ErrAuctionSelfBuy          = errors.New("não é possível comprar o próprio anúncio")
	ErrAuctionForbidden        = errors.New("operação de leilão não autorizada")
	ErrMailNotFound            = errors.New("mensagem de correio não encontrada")
	ErrMailForbidden           = errors.New("operação de correio não autorizada")
	ErrMailAlreadyClaimed      = errors.New("anexo do correio já foi resgatado")
	ErrMailUnclaimedAttachment = errors.New("não é possível excluir correio com anexo não resgatado")
	ErrMailInboxFull           = errors.New("caixa de entrada do destinatário está cheia")
	ErrStoreNotFound           = errors.New("loja de jogador não encontrada")
	ErrStoreAlreadyOpen        = errors.New("personagem já possui uma loja aberta")
	ErrStoreInvalidMap         = errors.New("lojas de jogador só podem ser abertas no Mercado Aberto (mapa 994)")
	ErrStoreSelfBuy            = errors.New("não é possível comprar da própria loja")
	ErrStoreClosed             = errors.New("loja de jogador está fechada")
	ErrStoreInvalidTitle       = errors.New("título da loja inválido (use 1 a 64 caracteres)")
	ErrInvalidMemorySlot       = errors.New("slot de MemoryStone inválido (use 0 a 9)")
	ErrInvalidMemoryMap        = errors.New("mapa inválido ou proibido para MemoryStone")
)

func formatTS(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTS(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if len(s) == 0 {
		return time.Time{}
	}
	// Fast zero-alloc parser for canonical RFC3339Nano UTC timestamps produced by formatTS:
	// "YYYY-MM-DDTHH:MM:SSZ" or "YYYY-MM-DDTHH:MM:SS.nnnnnnnnnZ"
	if len(s) >= 20 && s[4] == '-' && s[7] == '-' && s[10] == 'T' && s[13] == ':' && s[16] == ':' && s[len(s)-1] == 'Z' {
		if t, ok := parseCanonicalRFC3339UTC(s); ok {
			return t
		}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func parse2Digits(s string, off int) (int, bool) {
	a := s[off] - '0'
	b := s[off+1] - '0'
	if a > 9 || b > 9 {
		return 0, false
	}
	return int(a)*10 + int(b), true
}

func parseCanonicalRFC3339UTC(s string) (time.Time, bool) {
	yHi, ok1 := parse2Digits(s, 0)
	yLo, ok2 := parse2Digits(s, 2)
	mon, ok3 := parse2Digits(s, 5)
	day, ok4 := parse2Digits(s, 8)
	hr, ok5 := parse2Digits(s, 11)
	min, ok6 := parse2Digits(s, 14)
	sec, ok7 := parse2Digits(s, 17)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) {
		return time.Time{}, false
	}
	year := yHi*100 + yLo
	if mon < 1 || mon > 12 || day < 1 || day > 31 || hr > 23 || min > 59 || sec > 59 {
		return time.Time{}, false
	}
	nsec := 0
	if len(s) > 20 {
		if s[19] != '.' {
			return time.Time{}, false
		}
		frac := s[20 : len(s)-1]
		if len(frac) == 0 || len(frac) > 9 {
			return time.Time{}, false
		}
		mult := 100000000
		for i := 0; i < len(frac); i++ {
			d := frac[i] - '0'
			if d > 9 {
				return time.Time{}, false
			}
			nsec += int(d) * mult
			mult /= 10
		}
	}
	return time.Date(year, time.Month(mon), day, hr, min, sec, nsec, time.UTC), true
}

// --- Auction House (cross-channel, 7% tax, ACID escrow) ---

// AuctionListing represents a persisted row in auction_listings.
type AuctionListing struct {
	ID           int64        `json:"id"`
	SellerCharID int          `json:"seller_char_id"`
	SellerName   string       `json:"seller_name"`
	ItemID       int          `json:"item_id"`
	Count        int          `json:"count"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
	Container    int          `json:"container"`
	PriceZed     int64        `json:"price_zed"`
	FeePaid      int64        `json:"fee_paid"`
	Status       string       `json:"status"`
	CreatedAt    time.Time    `json:"created_at"`
	ExpiresAt    time.Time    `json:"expires_at"`
	BuyerCharID  int          `json:"buyer_char_id,omitempty"`
}

// AuctionListFilter configures paginated Auction House searches.
type AuctionListFilter struct {
	ItemID       int
	Query        string
	SellerCharID int
	Status       string    // defaults to "active"
	Now          time.Time // defaults to time.Now().UTC()
	Page         int       // 1-based, defaults to 1
	PageSize     int       // defaults to 20, capped at AuctionMaxPageSize (50)
}

// AuctionListPage is the paginated response of AuctionList.
type AuctionListPage struct {
	Listings []AuctionListing `json:"listings"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

// AuctionBuyResult describes the ACID outcome of AuctionBuy.
type AuctionBuyResult struct {
	Listing      AuctionListing `json:"listing"`
	BuyerNewZed  int64          `json:"buyer_new_zed"`
	SellerNetZed int64          `json:"seller_net_zed"`
	TaxZed       int64          `json:"tax_zed"`
	DeliveredUID int64          `json:"delivered_uid"`
	SellerMailID int64          `json:"seller_mail_id"`
}

// AuctionCreate atomically moves count units of itemUID from sellerCharID's inventory into
// auction escrow, debits any optional listing feeZed, and creates an active auction_listings row.
func (s *Store) AuctionCreate(
	sellerCharID int,
	itemUID int64,
	count int,
	priceZed int64,
	feeZed int64,
	expiresAt time.Time,
) (*AuctionListing, error) {
	if sellerCharID <= 0 {
		return nil, ErrCharNotFound
	}
	if itemUID <= 0 || count <= 0 || priceZed <= 0 || priceZed > MaxZed || feeZed < 0 || feeZed > MaxZed {
		return nil, ErrInvalidAmount
	}
	now := time.Now().UTC()
	if expiresAt.IsZero() {
		expiresAt = now.Add(AuctionDefaultExpiration)
	}
	expiresAt = expiresAt.UTC()
	if !expiresAt.After(now) {
		return nil, ErrAuctionExpired
	}

	ctx := context.Background()
	var created *AuctionListing
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			sellerName string
			sellerZed  int64
		)
		if err := tx.StmtContext(ctx, s.stmts.txSelectCharNameZed).QueryRowContext(ctx, sellerCharID).Scan(&sellerName, &sellerZed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("auction create query seller %d: %w", sellerCharID, err)
		}
		if sellerZed < feeZed {
			return ErrInsufficientZed
		}

		var (
			itemID       int
			container    int
			invCount     int
			enchantLevel int
			rareType     int
			optJSON      string
		)
		if err := tx.StmtContext(ctx, s.stmts.txSelectCharItemByUID).QueryRowContext(ctx, itemUID, sellerCharID).Scan(&itemID, &container, &invCount, &enchantLevel, &rareType, &optJSON); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrItemNotFound
			}
			return fmt.Errorf("auction create query item uid %d: %w", itemUID, err)
		}
		if container < ContainerEquipped || container > ContainerEtc {
			return ErrForbiddenContainer
		}
		if container == ContainerEquipped {
			return ErrInvalidAmount
		}
		if invCount < count {
			return ErrInvalidAmount
		}

		if invCount == count {
			res, err := tx.StmtContext(ctx, s.stmts.txDeleteItemByUID).ExecContext(ctx, sellerCharID, itemUID)
			if err != nil {
				return fmt.Errorf("auction create delete item uid %d: %w", itemUID, err)
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return ErrItemNotFound
			}
		} else {
			res, err := tx.StmtContext(ctx, s.stmts.txDecrementCharItemCount).ExecContext(ctx, count, itemUID, sellerCharID, count)
			if err != nil {
				return fmt.Errorf("auction create decrement item uid %d: %w", itemUID, err)
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return ErrInvalidAmount
			}
		}

		if feeZed > 0 {
			if _, err := tx.StmtContext(ctx, s.stmts.txUpdateCharZed).ExecContext(ctx, sellerZed-feeZed, sellerCharID); err != nil {
				return fmt.Errorf("auction create debit fee seller %d: %w", sellerCharID, err)
			}
		}

		if optJSON == "" {
			optJSON = "[]"
		}
		createdStr := formatTS(now)
		expiresStr := formatTS(expiresAt)
		res, err := tx.StmtContext(ctx, s.stmts.txAuctionInsert).ExecContext(ctx,
			sellerCharID, sellerName, itemID, count, enchantLevel, rareType,
			optJSON, container, priceZed, feeZed, createdStr, expiresStr,
		)
		if err != nil {
			return fmt.Errorf("auction create insert listing: %w", err)
		}
		lid, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("auction create last insert id: %w", err)
		}

		var opts []ItemOption
		if optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &opts)
		}
		created = &AuctionListing{
			ID:           lid,
			SellerCharID: sellerCharID,
			SellerName:   sellerName,
			ItemID:       itemID,
			Count:        count,
			EnchantLevel: enchantLevel,
			RareType:     rareType,
			Options:      opts,
			Container:    container,
			PriceZed:     priceZed,
			FeePaid:      feeZed,
			Status:       "active",
			CreatedAt:    now,
			ExpiresAt:    expiresAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// AuctionList returns paginated auction listings filtered by ItemID, Query, SellerCharID, and Status.
func (s *Store) AuctionList(filter AuctionListFilter) (*AuctionListPage, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > AuctionMaxPageSize {
		pageSize = AuctionMaxPageSize
	}
	status := strings.TrimSpace(filter.Status)
	if status == "" {
		status = "active"
	}
	now := filter.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	ctx := context.Background()
	offset := (page - 1) * pageSize
	qStr := strings.TrimSpace(filter.Query)

	var (
		total    int
		rows     *sql.Rows
		err      error
		fastPath bool
	)

	// Fast path using prepared statements and covering sort indexes (zero temp B-tree sort)
	// for the common active browse/item queries.
	if status == "active" && filter.SellerCharID == 0 && qStr == "" {
		fastPath = true
		nowStr := formatTS(now)
		if filter.ItemID == 0 {
			if err = s.stmts.auctionCountActive.QueryRowContext(ctx, status, nowStr).Scan(&total); err != nil {
				return nil, fmt.Errorf("auction list count: %w", err)
			}
			if total == 0 || offset >= total {
				return &AuctionListPage{
					Listings: []AuctionListing{},
					Total:    total,
					Page:     page,
					PageSize: pageSize,
				}, nil
			}
			rows, err = s.stmts.auctionListActive.QueryContext(ctx, status, nowStr, pageSize, offset)
		} else {
			if err = s.stmts.auctionCountActiveItem.QueryRowContext(ctx, status, nowStr, filter.ItemID).Scan(&total); err != nil {
				return nil, fmt.Errorf("auction list count: %w", err)
			}
			if total == 0 || offset >= total {
				return &AuctionListPage{
					Listings: []AuctionListing{},
					Total:    total,
					Page:     page,
					PageSize: pageSize,
				}, nil
			}
			rows, err = s.stmts.auctionListActiveItem.QueryContext(ctx, status, nowStr, filter.ItemID, pageSize, offset)
		}
		if err != nil {
			return nil, fmt.Errorf("auction list query: %w", err)
		}
	} else {
		where := make([]string, 0, 5)
		args := make([]any, 0, 6)

		where = append(where, "status = ?")
		args = append(args, status)

		if status == "active" {
			where = append(where, "expires_at > ?")
			args = append(args, formatTS(now))
		}
		if filter.ItemID > 0 {
			where = append(where, "item_id = ?")
			args = append(args, filter.ItemID)
		}
		if filter.SellerCharID > 0 {
			where = append(where, "seller_char_id = ?")
			args = append(args, filter.SellerCharID)
		}
		if qStr != "" {
			if qID, convErr := strconv.Atoi(qStr); convErr == nil && qID > 0 {
				where = append(where, "(item_id = ? OR LOWER(seller_name) LIKE LOWER(?))")
				args = append(args, qID, "%"+qStr+"%")
			} else {
				where = append(where, "LOWER(seller_name) LIKE LOWER(?)")
				args = append(args, "%"+qStr+"%")
			}
		}

		whereClause := " WHERE " + strings.Join(where, " AND ")
		if err = s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM auction_listings`+whereClause, args...).Scan(&total); err != nil {
			return nil, fmt.Errorf("auction list count: %w", err)
		}
		if total == 0 || offset >= total {
			return &AuctionListPage{
				Listings: []AuctionListing{},
				Total:    total,
				Page:     page,
				PageSize: pageSize,
			}, nil
		}

		queryArgs := append(append([]any(nil), args...), pageSize, offset)
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT id, seller_char_id, seller_name, item_id, count, enchant_level, rare_type,
			       options_json, container, price_zed, fee_paid, status, created_at, expires_at, COALESCE(buyer_char_id, 0)
			FROM auction_listings`+whereClause+`
			ORDER BY created_at DESC, id DESC
			LIMIT ? OFFSET ?`, queryArgs...)
		if err != nil {
			return nil, fmt.Errorf("auction list query: %w", err)
		}
	}
	defer rows.Close()

	capHint := pageSize
	if rem := total - offset; rem > 0 && rem < capHint {
		capHint = rem
	}
	out := &AuctionListPage{
		Listings: make([]AuctionListing, 0, capHint),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	var (
		optJSON    string
		createdStr string
		expiresStr string
	)
	for rows.Next() {
		idx := len(out.Listings)
		out.Listings = append(out.Listings, AuctionListing{})
		al := &out.Listings[idx]
		if fastPath {
			if err := rows.Scan(
				&al.ID, &al.SellerCharID, &al.SellerName, &al.ItemID, &al.Count,
				&al.EnchantLevel, &al.RareType, &optJSON, &al.Container,
				&al.PriceZed, &al.FeePaid, &createdStr, &expiresStr,
			); err != nil {
				return nil, fmt.Errorf("scan auction listing: %w", err)
			}
			al.Status = status
		} else {
			if err := rows.Scan(
				&al.ID, &al.SellerCharID, &al.SellerName, &al.ItemID, &al.Count,
				&al.EnchantLevel, &al.RareType, &optJSON, &al.Container,
				&al.PriceZed, &al.FeePaid, &al.Status, &createdStr, &expiresStr, &al.BuyerCharID,
			); err != nil {
				return nil, fmt.Errorf("scan auction listing: %w", err)
			}
		}
		al.CreatedAt = parseTS(createdStr)
		al.ExpiresAt = parseTS(expiresStr)
		if optJSON != "" && optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &al.Options)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// AuctionBuy atomically purchases an active, non-expired auction listing in a single ACID transaction:
//   - Prevents race/double-buy (status='active' -> 'sold' with RowsAffected==1).
//   - Rejects expired listings and self-purchase (buyer == seller).
//   - Debits buyer's Zed and delivers the escrowed item into buyer's inventory.
//   - Credits seller's net proceeds (price - (price * 7) / 100) via system mail (offline-safe).
func (s *Store) AuctionBuy(buyerCharID int, listingID int64, now time.Time) (*AuctionBuyResult, error) {
	if buyerCharID <= 0 {
		return nil, ErrCharNotFound
	}
	if listingID <= 0 {
		return nil, ErrAuctionNotFound
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()

	ctx := context.Background()
	var result *AuctionBuyResult
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			al         AuctionListing
			optJSON    string
			createdStr string
			expiresStr string
			buyerNull  sql.NullInt64
		)
		err := tx.StmtContext(ctx, s.stmts.txAuctionSelectByID).QueryRowContext(ctx, listingID).Scan(
			&al.ID, &al.SellerCharID, &al.SellerName, &al.ItemID, &al.Count,
			&al.EnchantLevel, &al.RareType, &optJSON, &al.Container,
			&al.PriceZed, &al.FeePaid, &al.Status, &createdStr, &expiresStr, &buyerNull,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAuctionNotFound
		}
		if err != nil {
			return fmt.Errorf("auction buy query listing %d: %w", listingID, err)
		}
		al.CreatedAt = parseTS(createdStr)
		al.ExpiresAt = parseTS(expiresStr)
		if optJSON != "" && optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &al.Options)
		}

		if al.Status != "active" {
			return ErrAuctionNotActive
		}
		if !now.Before(al.ExpiresAt) {
			return ErrAuctionExpired
		}
		if al.SellerCharID == buyerCharID {
			return ErrAuctionSelfBuy
		}

		var buyerZed int64
		if err := tx.StmtContext(ctx, s.stmts.txSelectCharZed).QueryRowContext(ctx, buyerCharID).Scan(&buyerZed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("auction buy query buyer %d: %w", buyerCharID, err)
		}
		if buyerZed < al.PriceZed {
			return ErrInsufficientZed
		}

		res, err := tx.StmtContext(ctx, s.stmts.txAuctionMarkSold).ExecContext(ctx, buyerCharID, listingID)
		if err != nil {
			return fmt.Errorf("auction buy mark sold %d: %w", listingID, err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrAuctionNotActive
		}

		buyerNewZed := buyerZed - al.PriceZed
		if _, err := tx.StmtContext(ctx, s.stmts.txUpdateCharZed).ExecContext(ctx, buyerNewZed, buyerCharID); err != nil {
			return fmt.Errorf("auction buy debit buyer %d: %w", buyerCharID, err)
		}

		// Deliver purchased item into buyer's inventory.
		freeSlot, err := s.findFreeCharSlotTx(ctx, tx, buyerCharID, al.Container)
		if err != nil {
			return err
		}
		if optJSON == "" {
			optJSON = "[]"
		}
		insRes, err := tx.StmtContext(ctx, s.stmts.txInsertItem).ExecContext(ctx,
			buyerCharID, al.ItemID, al.Container, freeSlot, al.Count, al.EnchantLevel, al.RareType, optJSON,
		)
		if err != nil {
			return fmt.Errorf("auction buy deliver item to buyer %d: %w", buyerCharID, err)
		}
		deliveredUID, _ := insRes.LastInsertId()

		// Apply canonical 7% sales tax: gross - (gross * 7) / 100 (docs/24 §4.2).
		taxZed := (al.PriceZed * AuctionTaxPercent) / 100
		sellerNetZed := al.PriceZed - taxZed

		// Deliver net Zed proceeds to seller via offline-safe system mail.
		mailRes, err := tx.StmtContext(ctx, s.stmts.txMailInsert).ExecContext(ctx,
			0, "Casa de Leilões",
			al.SellerCharID,
			"Venda concluída (#"+strconv.FormatInt(al.ID, 10)+")",
			fmt.Sprintf("Seu item #%d (x%d) foi vendido por %d Zed (taxa 7%%: %d Zed).", al.ItemID, al.Count, al.PriceZed, taxZed),
			sellerNetZed,
			"",
			formatTS(now),
		)
		if err != nil {
			return fmt.Errorf("auction buy credit seller mail %d: %w", al.SellerCharID, err)
		}
		sellerMailID, _ := mailRes.LastInsertId()

		al.Status = "sold"
		al.BuyerCharID = buyerCharID
		result = &AuctionBuyResult{
			Listing:      al,
			BuyerNewZed:  buyerNewZed,
			SellerNetZed: sellerNetZed,
			TaxZed:       taxZed,
			DeliveredUID: deliveredUID,
			SellerMailID: sellerMailID,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// AuctionCancel cancels an active listing owned by sellerCharID and atomically returns the escrowed item
// to the seller's inventory (falling back to system mail if inventory is full so items are never lost).
func (s *Store) AuctionCancel(sellerCharID int, listingID int64) (*AuctionListing, error) {
	if sellerCharID <= 0 {
		return nil, ErrCharNotFound
	}
	if listingID <= 0 {
		return nil, ErrAuctionNotFound
	}

	ctx := context.Background()
	var cancelled *AuctionListing
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			al         AuctionListing
			optJSON    string
			createdStr string
			expiresStr string
			buyerNull  sql.NullInt64
		)
		err := tx.QueryRowContext(ctx, `
			SELECT id, seller_char_id, seller_name, item_id, count, enchant_level, rare_type,
			       options_json, container, price_zed, fee_paid, status, created_at, expires_at, buyer_char_id
			FROM auction_listings
			WHERE id = ? LIMIT 1`, listingID,
		).Scan(
			&al.ID, &al.SellerCharID, &al.SellerName, &al.ItemID, &al.Count,
			&al.EnchantLevel, &al.RareType, &optJSON, &al.Container,
			&al.PriceZed, &al.FeePaid, &al.Status, &createdStr, &expiresStr, &buyerNull,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAuctionNotFound
		}
		if err != nil {
			return fmt.Errorf("auction cancel query listing %d: %w", listingID, err)
		}
		al.CreatedAt = parseTS(createdStr)
		al.ExpiresAt = parseTS(expiresStr)
		if optJSON != "" && optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &al.Options)
		}

		if al.SellerCharID != sellerCharID {
			return ErrAuctionForbidden
		}
		if al.Status != "active" {
			return ErrAuctionNotActive
		}

		res, err := tx.ExecContext(ctx,
			`UPDATE auction_listings SET status = 'cancelled' WHERE id = ? AND seller_char_id = ? AND status = 'active'`,
			listingID, sellerCharID,
		)
		if err != nil {
			return fmt.Errorf("auction cancel update %d: %w", listingID, err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrAuctionNotActive
		}

		if optJSON == "" {
			optJSON = "[]"
		}
		freeSlot, err := findFreeCharSlotTx(ctx, tx, sellerCharID, al.Container)
		if err == nil {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO character_items (char_id, item_id, container, slot, count, enchant_level, rare_type, options_json)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				sellerCharID, al.ItemID, al.Container, freeSlot, al.Count, al.EnchantLevel, al.RareType, optJSON,
			); err != nil {
				return fmt.Errorf("auction cancel restore item seller %d: %w", sellerCharID, err)
			}
		} else {
			itemPayload, err := marshalMailItemAttachment(ItemInstance{
				ItemID:       al.ItemID,
				Container:    al.Container,
				Count:        al.Count,
				EnchantLevel: al.EnchantLevel,
				RareType:     al.RareType,
				Options:      al.Options,
			})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO mail_messages (
					sender_char_id, sender_name, recipient_char_id, subject, body,
					zed_amount, item_json, is_read, is_claimed, created_at
				) VALUES (0, 'Casa de Leilões', ?, ?, ?, 0, ?, 0, 0, ?)`,
				sellerCharID,
				fmt.Sprintf("Leilão cancelado (#%d)", al.ID),
				"Seu item foi devolvido via correio porque seu inventário estava cheio.",
				itemPayload,
				formatTS(time.Now().UTC()),
			); err != nil {
				return fmt.Errorf("auction cancel mail fallback seller %d: %w", sellerCharID, err)
			}
		}

		al.Status = "cancelled"
		cancelled = &al
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cancelled, nil
}

// AuctionExpireDue expires all active listings with expires_at <= now and returns each escrowed item
// to its seller via system mail in a single ACID transaction.
func (s *Store) AuctionExpireDue(now time.Time) (int, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	nowStr := formatTS(now)

	ctx := context.Background()
	expiredCount := 0
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT id, seller_char_id, seller_name, item_id, count, enchant_level, rare_type,
			       options_json, container, price_zed, fee_paid, status, created_at, expires_at, COALESCE(buyer_char_id, 0)
			FROM auction_listings
			WHERE status = 'active' AND expires_at <= ?
			ORDER BY id ASC`, nowStr)
		if err != nil {
			return fmt.Errorf("auction expire query due: %w", err)
		}
		var due []AuctionListing
		for rows.Next() {
			al, err := scanAuctionListing(rows)
			if err != nil {
				_ = rows.Close()
				return err
			}
			due = append(due, al)
		}
		if err := rows.Close(); err != nil {
			return err
		}

		for _, al := range due {
			res, err := tx.ExecContext(ctx,
				`UPDATE auction_listings SET status = 'expired' WHERE id = ? AND status = 'active'`,
				al.ID,
			)
			if err != nil {
				return fmt.Errorf("auction expire update %d: %w", al.ID, err)
			}
			if n, _ := res.RowsAffected(); n != 1 {
				continue
			}

			itemPayload, err := marshalMailItemAttachment(ItemInstance{
				ItemID:       al.ItemID,
				Container:    al.Container,
				Count:        al.Count,
				EnchantLevel: al.EnchantLevel,
				RareType:     al.RareType,
				Options:      al.Options,
			})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO mail_messages (
					sender_char_id, sender_name, recipient_char_id, subject, body,
					zed_amount, item_json, is_read, is_claimed, created_at
				) VALUES (0, 'Casa de Leilões', ?, ?, ?, 0, ?, 0, 0, ?)`,
				al.SellerCharID,
				fmt.Sprintf("Leilão expirado (#%d)", al.ID),
				fmt.Sprintf("Seu anúncio do item #%d (x%d) expirou e o item foi devolvido.", al.ItemID, al.Count),
				itemPayload,
				nowStr,
			); err != nil {
				return fmt.Errorf("auction expire mail seller %d: %w", al.SellerCharID, err)
			}
			expiredCount++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return expiredCount, nil
}

func scanAuctionListing(scanner interface {
	Scan(dest ...any) error
}) (AuctionListing, error) {
	var (
		al         AuctionListing
		optJSON    string
		createdStr string
		expiresStr string
	)
	if err := scanner.Scan(
		&al.ID, &al.SellerCharID, &al.SellerName, &al.ItemID, &al.Count,
		&al.EnchantLevel, &al.RareType, &optJSON, &al.Container,
		&al.PriceZed, &al.FeePaid, &al.Status, &createdStr, &expiresStr, &al.BuyerCharID,
	); err != nil {
		return AuctionListing{}, fmt.Errorf("scan auction listing: %w", err)
	}
	al.CreatedAt = parseTS(createdStr)
	al.ExpiresAt = parseTS(expiresStr)
	if optJSON != "" && optJSON != "[]" {
		_ = json.Unmarshal([]byte(optJSON), &al.Options)
	}
	return al, nil
}

// --- Offline-Capable Mail System (ACID attachments, anti-dupe 1x claim) ---

// MailMessage represents a persisted row in mail_messages.
type MailMessage struct {
	ID              int64         `json:"id"`
	SenderCharID    int           `json:"sender_char_id"`
	SenderName      string        `json:"sender_name"`
	RecipientCharID int           `json:"recipient_char_id"`
	Subject         string        `json:"subject"`
	Body            string        `json:"body"`
	ZedAmount       int64         `json:"zed_amount"`
	Item            *ItemInstance `json:"item,omitempty"`
	IsRead          bool          `json:"is_read"`
	IsClaimed       bool          `json:"is_claimed"`
	CreatedAt       time.Time     `json:"created_at"`
}

// MailListPage holds a paginated inbox snapshot for a character.
type MailListPage struct {
	Messages []MailMessage `json:"messages"`
	Total    int           `json:"total"`
	Unread   int           `json:"unread"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

// MailClaimResult describes the ACID result of claiming a mail's Zed and/or item attachment.
type MailClaimResult struct {
	MailID        int64         `json:"mail_id"`
	ZedClaimed    int64         `json:"zed_claimed"`
	NewZed        int64         `json:"new_zed"`
	DeliveredItem *ItemInstance `json:"delivered_item,omitempty"`
}

func marshalMailItemAttachment(it ItemInstance) (string, error) {
	if it.Container < ContainerEquipped || it.Container > ContainerEtc {
		return "", ErrForbiddenContainer
	}
	raw, err := json.Marshal(it)
	if err != nil {
		return "", fmt.Errorf("marshal mail item attachment: %w", err)
	}
	return string(raw), nil
}

// MailSend delivers a mail message (supporting offline recipients resolved via global case-insensitive name).
// When zedAmount > 0 or attachItemUID > 0, debits Zed and/or removes the item from senderCharID atomically.
func (s *Store) MailSend(
	senderCharID int,
	recipientName, subject, body string,
	zedAmount int64,
	attachItemUID int64,
	attachCount int,
) (*MailMessage, error) {
	targetName := strings.TrimSpace(recipientName)
	if targetName == "" {
		return nil, ErrCharNotFound
	}
	if zedAmount < 0 || zedAmount > MaxZed || attachCount < 0 {
		return nil, ErrInvalidAmount
	}
	if attachItemUID > 0 && attachCount <= 0 {
		return nil, ErrInvalidAmount
	}
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)
	if subject == "" {
		subject = "(Sem assunto)"
	}

	ctx := context.Background()
	now := time.Now().UTC()
	var sent *MailMessage
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var recipientCharID int
		if err := tx.StmtContext(ctx, s.stmts.txSelectCharIDByName).QueryRowContext(ctx, targetName).Scan(&recipientCharID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("mail send lookup recipient %q: %w", targetName, err)
		}
		if senderCharID > 0 && senderCharID == recipientCharID {
			return ErrMailForbidden
		}

		var inboxCount int
		if err := tx.StmtContext(ctx, s.stmts.txMailCountInbox).QueryRowContext(ctx, recipientCharID).Scan(&inboxCount); err != nil {
			return fmt.Errorf("mail send count inbox %d: %w", recipientCharID, err)
		}
		if inboxCount >= MailMaxInboxMessages {
			return ErrMailInboxFull
		}

		senderName := "Sistema"
		var attachedItem *ItemInstance
		itemJSON := ""

		if senderCharID > 0 {
			var senderZed int64
			if err := tx.StmtContext(ctx, s.stmts.txSelectCharNameZed).QueryRowContext(ctx, senderCharID).Scan(&senderName, &senderZed); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrCharNotFound
				}
				return fmt.Errorf("mail send query sender %d: %w", senderCharID, err)
			}
			if zedAmount > 0 {
				if senderZed < zedAmount {
					return ErrInsufficientZed
				}
				if _, err := tx.StmtContext(ctx, s.stmts.txUpdateCharZed).ExecContext(ctx, senderZed-zedAmount, senderCharID); err != nil {
					return fmt.Errorf("mail send debit zed sender %d: %w", senderCharID, err)
				}
			}
			if attachItemUID > 0 {
				var (
					itemID       int
					container    int
					invCount     int
					enchantLevel int
					rareType     int
					optJSON      string
				)
				if err := tx.StmtContext(ctx, s.stmts.txSelectCharItemByUID).QueryRowContext(ctx, attachItemUID, senderCharID).Scan(&itemID, &container, &invCount, &enchantLevel, &rareType, &optJSON); err != nil {
					if errors.Is(err, sql.ErrNoRows) {
						return ErrItemNotFound
					}
					return fmt.Errorf("mail send query attach item %d: %w", attachItemUID, err)
				}
				if container < ContainerEquipped || container > ContainerEtc {
					return ErrForbiddenContainer
				}
				if container == ContainerEquipped || invCount < attachCount {
					return ErrInvalidAmount
				}
				if invCount == attachCount {
					res, err := tx.StmtContext(ctx, s.stmts.txDeleteItemByUID).ExecContext(ctx, senderCharID, attachItemUID)
					if err != nil {
						return fmt.Errorf("mail send delete item %d: %w", attachItemUID, err)
					}
					if n, _ := res.RowsAffected(); n != 1 {
						return ErrItemNotFound
					}
				} else {
					res, err := tx.StmtContext(ctx, s.stmts.txDecrementCharItemCount).ExecContext(ctx, attachCount, attachItemUID, senderCharID, attachCount)
					if err != nil {
						return fmt.Errorf("mail send decrement item %d: %w", attachItemUID, err)
					}
					if n, _ := res.RowsAffected(); n != 1 {
						return ErrInvalidAmount
					}
				}

				var opts []ItemOption
				if optJSON != "" && optJSON != "[]" {
					_ = json.Unmarshal([]byte(optJSON), &opts)
				}
				att := ItemInstance{
					ItemID:       itemID,
					Container:    container,
					Count:        attachCount,
					EnchantLevel: enchantLevel,
					RareType:     rareType,
					Options:      opts,
				}
				encoded, err := marshalMailItemAttachment(att)
				if err != nil {
					return err
				}
				itemJSON = encoded
				attachedItem = &att
			}
		} else if attachItemUID > 0 {
			return ErrInvalidAmount
		}

		createdStr := formatTS(now)
		res, err := tx.StmtContext(ctx, s.stmts.txMailInsert).ExecContext(ctx,
			senderCharID, senderName, recipientCharID, subject, body,
			zedAmount, itemJSON, createdStr,
		)
		if err != nil {
			return fmt.Errorf("mail send insert: %w", err)
		}
		mid, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("mail send last insert id: %w", err)
		}
		sent = &MailMessage{
			ID:              mid,
			SenderCharID:    senderCharID,
			SenderName:      senderName,
			RecipientCharID: recipientCharID,
			Subject:         subject,
			Body:            body,
			ZedAmount:       zedAmount,
			Item:            attachedItem,
			IsRead:          false,
			IsClaimed:       false,
			CreatedAt:       now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return sent, nil
}

// MailList returns a paginated list of mailbox messages for charID (newest first).
func (s *Store) MailList(charID int, page, pageSize int) (*MailListPage, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = MailDefaultPageSize
	}
	if pageSize > MailMaxInboxMessages {
		pageSize = MailMaxInboxMessages
	}

	ctx := context.Background()
	var total, unread int
	if err := s.stmts.mailListCount.QueryRowContext(ctx, charID).Scan(&total, &unread); err != nil {
		return nil, fmt.Errorf("mail list counts char %d: %w", charID, err)
	}

	offset := (page - 1) * pageSize
	if total == 0 || offset >= total {
		return &MailListPage{
			Messages: []MailMessage{},
			Total:    total,
			Unread:   unread,
			Page:     page,
			PageSize: pageSize,
		}, nil
	}
	rows, err := s.stmts.mailListPage.QueryContext(ctx, charID, pageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("mail list query char %d: %w", charID, err)
	}
	defer rows.Close()

	out := &MailListPage{
		Messages: make([]MailMessage, 0, pageSize),
		Total:    total,
		Unread:   unread,
		Page:     page,
		PageSize: pageSize,
	}
	var (
		itemJSON   string
		isRead     int
		isClaimed  int
		createdStr string
	)
	for rows.Next() {
		idx := len(out.Messages)
		out.Messages = append(out.Messages, MailMessage{})
		m := &out.Messages[idx]
		if err := rows.Scan(
			&m.ID, &m.SenderCharID, &m.SenderName, &m.RecipientCharID, &m.Subject, &m.Body,
			&m.ZedAmount, &itemJSON, &isRead, &isClaimed, &createdStr,
		); err != nil {
			return nil, fmt.Errorf("scan mail message: %w", err)
		}
		m.IsRead = isRead != 0
		m.IsClaimed = isClaimed != 0
		m.CreatedAt = parseTS(createdStr)
		if itemJSON != "" {
			var it ItemInstance
			if err := json.Unmarshal([]byte(itemJSON), &it); err == nil {
				m.Item = &it
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// MailMarkRead marks mailID as read for its recipient charID.
func (s *Store) MailMarkRead(charID int, mailID int64) error {
	if charID <= 0 {
		return ErrCharNotFound
	}
	if mailID <= 0 {
		return ErrMailNotFound
	}
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var recipientID int
		if err := tx.QueryRowContext(ctx, `SELECT recipient_char_id FROM mail_messages WHERE id = ? LIMIT 1`, mailID).Scan(&recipientID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrMailNotFound
			}
			return err
		}
		if recipientID != charID {
			return ErrMailForbidden
		}
		_, err := tx.ExecContext(ctx, `UPDATE mail_messages SET is_read = 1 WHERE id = ? AND recipient_char_id = ?`, mailID, charID)
		return err
	})
}

// MailClaim atomically claims Zed and/or item attachment from mailID exactly once (is_claimed: 0 -> 1).
func (s *Store) MailClaim(charID int, mailID int64) (*MailClaimResult, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	if mailID <= 0 {
		return nil, ErrMailNotFound
	}

	ctx := context.Background()
	var result *MailClaimResult
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			recipientID int
			zedAmount   int64
			itemJSON    string
			isClaimed   int
		)
		err := tx.StmtContext(ctx, s.stmts.txMailSelectForClaim).QueryRowContext(ctx, mailID).Scan(&recipientID, &zedAmount, &itemJSON, &isClaimed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMailNotFound
		}
		if err != nil {
			return fmt.Errorf("mail claim query %d: %w", mailID, err)
		}
		if recipientID != charID {
			return ErrMailForbidden
		}
		if isClaimed != 0 {
			return ErrMailAlreadyClaimed
		}
		if zedAmount == 0 && itemJSON == "" {
			return ErrMailAlreadyClaimed
		}

		res, err := tx.StmtContext(ctx, s.stmts.txMailMarkClaimed).ExecContext(ctx, mailID, charID)
		if err != nil {
			return fmt.Errorf("mail claim mark claimed %d: %w", mailID, err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrMailAlreadyClaimed
		}

		var curZed int64
		if err := tx.StmtContext(ctx, s.stmts.txSelectCharZed).QueryRowContext(ctx, charID).Scan(&curZed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("mail claim query char zed %d: %w", charID, err)
		}
		newZed := curZed + zedAmount
		if newZed < 0 || newZed > MaxZed {
			return ErrInsufficientZed
		}
		if zedAmount > 0 {
			if _, err := tx.StmtContext(ctx, s.stmts.txUpdateCharZed).ExecContext(ctx, newZed, charID); err != nil {
				return fmt.Errorf("mail claim credit zed %d: %w", charID, err)
			}
		}

		var delivered *ItemInstance
		if itemJSON != "" {
			var it ItemInstance
			if err := json.Unmarshal([]byte(itemJSON), &it); err != nil {
				return fmt.Errorf("mail claim unmarshal item %d: %w", mailID, err)
			}
			if it.Container < ContainerEquipped || it.Container > ContainerEtc {
				return ErrForbiddenContainer
			}
			if it.Container == ContainerEquipped {
				it.Container = ContainerEquip
			}
			freeSlot, err := s.findFreeCharSlotTx(ctx, tx, charID, it.Container)
			if err != nil {
				return err
			}
			optJSON, err := marshalItemOptions(it.Options)
			if err != nil {
				return err
			}
			insRes, err := tx.StmtContext(ctx, s.stmts.txInsertItem).ExecContext(ctx,
				charID, it.ItemID, it.Container, freeSlot, it.Count, it.EnchantLevel, it.RareType, optJSON,
			)
			if err != nil {
				return fmt.Errorf("mail claim deliver item %d: %w", mailID, err)
			}
			uid, _ := insRes.LastInsertId()
			it.UID = uid
			it.Slot = freeSlot
			delivered = &it
		}

		result = &MailClaimResult{
			MailID:        mailID,
			ZedClaimed:    zedAmount,
			NewZed:        newZed,
			DeliveredItem: delivered,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// MailDelete deletes a mail message owned by charID, refusing deletion if an attachment is still unclaimed.
func (s *Store) MailDelete(charID int, mailID int64) error {
	if charID <= 0 {
		return ErrCharNotFound
	}
	if mailID <= 0 {
		return ErrMailNotFound
	}

	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			recipientID int
			zedAmount   int64
			itemJSON    string
			isClaimed   int
		)
		err := tx.QueryRowContext(ctx, `
			SELECT recipient_char_id, zed_amount, item_json, is_claimed
			FROM mail_messages
			WHERE id = ? LIMIT 1`, mailID,
		).Scan(&recipientID, &zedAmount, &itemJSON, &isClaimed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMailNotFound
		}
		if err != nil {
			return fmt.Errorf("mail delete query %d: %w", mailID, err)
		}
		if recipientID != charID {
			return ErrMailForbidden
		}
		if (zedAmount > 0 || itemJSON != "") && isClaimed == 0 {
			return ErrMailUnclaimedAttachment
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM mail_messages WHERE id = ? AND recipient_char_id = ?`, mailID, charID)
		return err
	})
}

// --- Player Stores (Map 994 Open Market only, 0% tax, real UID escrow) ---

// PlayerStoreItemInput references a real item UID owned by the store owner and its sale price in Zed.
// If Count <= 0, the entire stack of ItemUID is moved into store escrow; otherwise Count units are escrowed.
type PlayerStoreItemInput struct {
	ItemUID  int64 `json:"item_uid"`
	Count    int   `json:"count,omitempty"`
	PriceZed int64 `json:"price_zed"`
}

// PlayerStoreItem represents an item held in escrow inside player_store_items.
type PlayerStoreItem struct {
	ID           int64        `json:"id"`
	StoreID      int64        `json:"store_id"`
	Slot         int          `json:"slot"`
	ItemUID      int64        `json:"item_uid"`
	ItemID       int          `json:"item_id"`
	Container    int          `json:"container"`
	Count        int          `json:"count"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
	PriceZed     int64        `json:"price_zed"`
}

// PlayerStore represents an open or closed player store in map 994.
type PlayerStore struct {
	StoreID     int64             `json:"store_id"`
	OwnerCharID int               `json:"owner_char_id"`
	OwnerName   string            `json:"owner_name"`
	Title       string            `json:"title"`
	MapID       int               `json:"map_id"`
	X           float64           `json:"x"`
	Y           float64           `json:"y"`
	Status      string            `json:"status"`
	Items       []PlayerStoreItem `json:"items"`
	CreatedAt   time.Time         `json:"created_at"`
}

// PlayerStoreBuyResult describes the ACID result of buying an item from a player store (0% tax).
type PlayerStoreBuyResult struct {
	StoreID      int64           `json:"store_id"`
	OwnerCharID  int             `json:"owner_char_id"`
	Item         PlayerStoreItem `json:"item"`
	DeliveredUID int64           `json:"delivered_uid"`
	BuyerNewZed  int64           `json:"buyer_new_zed"`
	OwnerNewZed  int64           `json:"owner_new_zed"`
	StoreClosed  bool            `json:"store_closed"`
}

// PlayerStoreOpen validates mapID == 994, moves every referenced ItemUID owned by ownerCharID
// out of character_items into player_store_items escrow, and opens the store in one ACID tx.
func (s *Store) PlayerStoreOpen(
	ownerCharID int,
	title string,
	mapID int,
	x, y float64,
	listings []PlayerStoreItemInput,
) (*PlayerStore, error) {
	if ownerCharID <= 0 {
		return nil, ErrCharNotFound
	}
	if mapID != PlayerStoreAllowedMapID {
		return nil, ErrStoreInvalidMap
	}
	trimmedTitle := strings.TrimSpace(title)
	if n := utf8.RuneCountInString(trimmedTitle); n < 1 || n > 64 {
		return nil, ErrStoreInvalidTitle
	}
	if len(listings) == 0 || len(listings) > PlayerStoreMaxItems {
		return nil, ErrInvalidAmount
	}

	seenUID := make(map[int64]struct{}, len(listings))
	for _, li := range listings {
		if li.ItemUID <= 0 || li.PriceZed <= 0 || li.PriceZed > MaxZed {
			return nil, ErrInvalidAmount
		}
		if _, dup := seenUID[li.ItemUID]; dup {
			return nil, ErrInvalidAmount
		}
		seenUID[li.ItemUID] = struct{}{}
	}

	ctx := context.Background()
	now := time.Now().UTC()
	var opened *PlayerStore
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var ownerName string
		if err := tx.QueryRowContext(ctx,
			`SELECT name FROM characters WHERE char_id = ? LIMIT 1`, ownerCharID,
		).Scan(&ownerName); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("player store open query owner %d: %w", ownerCharID, err)
		}

		// Reject if owner already has an open store; clean up any stale closed store row.
		var (
			existingStoreID int64
			existingStatus  string
		)
		err := tx.QueryRowContext(ctx,
			`SELECT store_id, status FROM player_stores WHERE owner_char_id = ? LIMIT 1`, ownerCharID,
		).Scan(&existingStoreID, &existingStatus)
		if err == nil {
			if existingStatus == "open" {
				return ErrStoreAlreadyOpen
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM player_stores WHERE store_id = ?`, existingStoreID); err != nil {
				return fmt.Errorf("player store open prune closed store %d: %w", existingStoreID, err)
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("player store open check existing: %w", err)
		}

		createdStr := formatTS(now)
		res, err := tx.ExecContext(ctx, `
			INSERT INTO player_stores (owner_char_id, owner_name, title, map_id, x, y, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 'open', ?, ?)`,
			ownerCharID, ownerName, trimmedTitle, mapID, x, y, createdStr, createdStr,
		)
		if err != nil {
			return fmt.Errorf("player store open insert store: %w", err)
		}
		storeID, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("player store open last insert id: %w", err)
		}

		storeItems := make([]PlayerStoreItem, 0, len(listings))
		for slotIdx, li := range listings {
			var (
				itemID       int
				container    int
				count        int
				enchantLevel int
				rareType     int
				optJSON      string
			)
			if err := tx.QueryRowContext(ctx, `
				SELECT item_id, container, count, enchant_level, rare_type, options_json
				FROM character_items
				WHERE uid = ? AND char_id = ?
				LIMIT 1`, li.ItemUID, ownerCharID,
			).Scan(&itemID, &container, &count, &enchantLevel, &rareType, &optJSON); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrItemNotFound
				}
				return fmt.Errorf("player store open query item %d: %w", li.ItemUID, err)
			}
			if container < ContainerEquipped || container > ContainerEtc {
				return ErrForbiddenContainer
			}
			if container == ContainerEquipped {
				return ErrInvalidAmount
			}
			escrowCount := count
			if li.Count > 0 {
				if li.Count > count {
					return ErrInvalidAmount
				}
				escrowCount = li.Count
			}

			if escrowCount == count {
				delRes, err := tx.ExecContext(ctx, `DELETE FROM character_items WHERE uid = ? AND char_id = ?`, li.ItemUID, ownerCharID)
				if err != nil {
					return fmt.Errorf("player store open escrow item %d: %w", li.ItemUID, err)
				}
				if n, _ := delRes.RowsAffected(); n != 1 {
					return ErrItemNotFound
				}
			} else {
				updRes, err := tx.ExecContext(ctx, `UPDATE character_items SET count = count - ? WHERE uid = ? AND char_id = ? AND count >= ?`, escrowCount, li.ItemUID, ownerCharID, escrowCount)
				if err != nil {
					return fmt.Errorf("player store open partial escrow item %d: %w", li.ItemUID, err)
				}
				if n, _ := updRes.RowsAffected(); n != 1 {
					return ErrInvalidAmount
				}
			}

			if optJSON == "" {
				optJSON = "[]"
			}
			itemRes, err := tx.ExecContext(ctx, `
				INSERT INTO player_store_items (
					store_id, slot, item_uid, item_id, container, count, enchant_level, rare_type, options_json, price_zed
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				storeID, slotIdx, li.ItemUID, itemID, container, escrowCount, enchantLevel, rareType, optJSON, li.PriceZed,
			)
			if err != nil {
				return fmt.Errorf("player store open insert item %d: %w", li.ItemUID, err)
			}
			psiID, _ := itemRes.LastInsertId()
			var opts []ItemOption
			if optJSON != "[]" {
				_ = json.Unmarshal([]byte(optJSON), &opts)
			}
			storeItems = append(storeItems, PlayerStoreItem{
				ID:           psiID,
				StoreID:      storeID,
				Slot:         slotIdx,
				ItemUID:      li.ItemUID,
				ItemID:       itemID,
				Container:    container,
				Count:        escrowCount,
				EnchantLevel: enchantLevel,
				RareType:     rareType,
				Options:      opts,
				PriceZed:     li.PriceZed,
			})
		}

		opened = &PlayerStore{
			StoreID:     storeID,
			OwnerCharID: ownerCharID,
			OwnerName:   ownerName,
			Title:       trimmedTitle,
			MapID:       mapID,
			X:           x,
			Y:           y,
			Status:      "open",
			Items:       storeItems,
			CreatedAt:   now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return opened, nil
}

// PlayerStoreClose closes ownerCharID's open store and atomically returns every escrowed item
// back to ownerCharID's inventory (or system mail if inventory is full).
func (s *Store) PlayerStoreClose(ownerCharID int) ([]ItemInstance, error) {
	if ownerCharID <= 0 {
		return nil, ErrCharNotFound
	}

	ctx := context.Background()
	var returned []ItemInstance
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			storeID int64
			status  string
		)
		err := tx.QueryRowContext(ctx,
			`SELECT store_id, status FROM player_stores WHERE owner_char_id = ? LIMIT 1`, ownerCharID,
		).Scan(&storeID, &status)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && status != "open") {
			return ErrStoreNotFound
		}
		if err != nil {
			return fmt.Errorf("player store close query: %w", err)
		}

		items, err := loadPlayerStoreItemsTx(ctx, tx, storeID)
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM player_store_items WHERE store_id = ?`, storeID); err != nil {
			return fmt.Errorf("player store close clear items: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE player_stores SET status = 'closed', updated_at = CURRENT_TIMESTAMP WHERE store_id = ?`,
			storeID,
		); err != nil {
			return fmt.Errorf("player store close update status: %w", err)
		}

		returned = make([]ItemInstance, 0, len(items))
		for _, it := range items {
			optJSON, err := marshalItemOptions(it.Options)
			if err != nil {
				return err
			}
			freeSlot, err := findFreeCharSlotTx(ctx, tx, ownerCharID, it.Container)
			if err == nil {
				res, err := tx.ExecContext(ctx, `
					INSERT INTO character_items (char_id, item_id, container, slot, count, enchant_level, rare_type, options_json)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
					ownerCharID, it.ItemID, it.Container, freeSlot, it.Count, it.EnchantLevel, it.RareType, optJSON,
				)
				if err != nil {
					return fmt.Errorf("player store close restore item %d: %w", it.ItemID, err)
				}
				uid, _ := res.LastInsertId()
				returned = append(returned, ItemInstance{
					UID:          uid,
					ItemID:       it.ItemID,
					Container:    it.Container,
					Slot:         freeSlot,
					Count:        it.Count,
					EnchantLevel: it.EnchantLevel,
					RareType:     it.RareType,
					Options:      it.Options,
				})
			} else {
				inst := ItemInstance{
					ItemID:       it.ItemID,
					Container:    it.Container,
					Count:        it.Count,
					EnchantLevel: it.EnchantLevel,
					RareType:     it.RareType,
					Options:      it.Options,
				}
				payload, err := marshalMailItemAttachment(inst)
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO mail_messages (
						sender_char_id, sender_name, recipient_char_id, subject, body,
						zed_amount, item_json, is_read, is_claimed, created_at
					) VALUES (0, 'Mercado Aberto', ?, 'Loja fechada', 'Item devolvido via correio por falta de espaço.', 0, ?, 0, 0, ?)`,
					ownerCharID, payload, formatTS(time.Now().UTC()),
				); err != nil {
					return fmt.Errorf("player store close mail fallback: %w", err)
				}
				returned = append(returned, inst)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return returned, nil
}

// PlayerStoreList returns all open player stores on mapID (defaulting 0 to PlayerStoreAllowedMapID=994).
func (s *Store) PlayerStoreList(mapID int) ([]PlayerStore, error) {
	if mapID <= 0 {
		mapID = PlayerStoreAllowedMapID
	}
	ctx := context.Background()
	rows, err := s.stmts.playerStoreListOpen.QueryContext(ctx, mapID)
	if err != nil {
		return nil, fmt.Errorf("player store list query: %w", err)
	}
	stores := make([]PlayerStore, 0)
	var createdStr string
	for rows.Next() {
		idx := len(stores)
		stores = append(stores, PlayerStore{})
		ps := &stores[idx]
		if err := rows.Scan(&ps.StoreID, &ps.OwnerCharID, &ps.OwnerName, &ps.Title, &ps.MapID, &ps.X, &ps.Y, &ps.Status, &createdStr); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan player store: %w", err)
		}
		ps.CreatedAt = parseTS(createdStr)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range stores {
		items, err := s.loadPlayerStoreItemsRead(ctx, stores[i].StoreID)
		if err != nil {
			return nil, err
		}
		stores[i].Items = items
	}
	return stores, nil
}

// PlayerStoreGet loads a single player store and its escrowed items by storeID.
func (s *Store) PlayerStoreGet(storeID int64) (*PlayerStore, bool, error) {
	if storeID <= 0 {
		return nil, false, nil
	}
	ctx := context.Background()
	var (
		ps         PlayerStore
		createdStr string
	)
	err := s.stmts.playerStoreGetByID.QueryRowContext(ctx, storeID).Scan(&ps.StoreID, &ps.OwnerCharID, &ps.OwnerName, &ps.Title, &ps.MapID, &ps.X, &ps.Y, &ps.Status, &createdStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("player store get %d: %w", storeID, err)
	}
	ps.CreatedAt = parseTS(createdStr)
	items, err := s.loadPlayerStoreItemsRead(ctx, ps.StoreID)
	if err != nil {
		return nil, false, err
	}
	ps.Items = items
	return &ps, true, nil
}

// PlayerStoreBuy atomically purchases itemUID from storeID with 0% sales tax:
// debits buyer, credits owner in deterministic char_id order, transfers the real escrowed item,
// and closes the store automatically if it becomes empty.
func (s *Store) PlayerStoreBuy(buyerCharID int, storeID int64, itemUID int64) (*PlayerStoreBuyResult, error) {
	return s.playerStoreBuyInternal(buyerCharID, storeID, 0, itemUID, 0)
}

// PlayerStoreBuyByID atomically purchases count units (or full stack if count <= 0) of storeItemID
// (player_store_items.id) from storeID with 0% sales tax. When count < listing.Count, total cost is
// listing.PriceZed * count and the remaining stack stays in escrow; when buying the full listing,
// total cost is listing.PriceZed (or listing.PriceZed * count if count > 1 and partial pricing applies —
// full-listing purchases charge listing.PriceZed). Closes the store automatically when empty.
func (s *Store) PlayerStoreBuyByID(buyerCharID int, storeID int64, storeItemID int64, count int) (*PlayerStoreBuyResult, error) {
	if storeItemID <= 0 {
		return nil, ErrItemNotFound
	}
	if count < 0 {
		return nil, ErrInvalidAmount
	}
	return s.playerStoreBuyInternal(buyerCharID, storeID, storeItemID, 0, count)
}

func (s *Store) playerStoreBuyInternal(buyerCharID int, storeID int64, storeItemID int64, itemUID int64, reqCount int) (*PlayerStoreBuyResult, error) {
	if buyerCharID <= 0 {
		return nil, ErrCharNotFound
	}
	if storeID <= 0 {
		return nil, ErrStoreNotFound
	}
	if storeItemID <= 0 && itemUID <= 0 {
		return nil, ErrItemNotFound
	}

	ctx := context.Background()
	var result *PlayerStoreBuyResult
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			ownerCharID int
			status      string
		)
		err := tx.StmtContext(ctx, s.stmts.txPlayerStoreSelectStatus).QueryRowContext(ctx, storeID).Scan(&ownerCharID, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrStoreNotFound
		}
		if err != nil {
			return fmt.Errorf("player store buy query store %d: %w", storeID, err)
		}
		if status != "open" {
			return ErrStoreClosed
		}
		if buyerCharID == ownerCharID {
			return ErrStoreSelfBuy
		}

		var (
			psi     PlayerStoreItem
			optJSON string
		)
		if storeItemID > 0 {
			err = tx.StmtContext(ctx, s.stmts.txPlayerStoreItemByID).QueryRowContext(ctx, storeID, storeItemID).Scan(
				&psi.ID, &psi.StoreID, &psi.Slot, &psi.ItemUID, &psi.ItemID, &psi.Container, &psi.Count, &psi.EnchantLevel, &psi.RareType, &optJSON, &psi.PriceZed,
			)
		} else {
			err = tx.StmtContext(ctx, s.stmts.txPlayerStoreItemByUID).QueryRowContext(ctx, storeID, itemUID).Scan(
				&psi.ID, &psi.StoreID, &psi.Slot, &psi.ItemUID, &psi.ItemID, &psi.Container, &psi.Count, &psi.EnchantLevel, &psi.RareType, &optJSON, &psi.PriceZed,
			)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return ErrItemNotFound
		}
		if err != nil {
			return fmt.Errorf("player store buy query item: %w", err)
		}
		if optJSON != "" && optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &psi.Options)
		}

		buyCount := psi.Count
		totalPrice := psi.PriceZed
		if reqCount > 0 {
			if reqCount > psi.Count {
				return ErrInvalidAmount
			}
			buyCount = reqCount
			if buyCount < psi.Count {
				totalPrice = psi.PriceZed * int64(buyCount)
			}
		}
		if totalPrice <= 0 || totalPrice > MaxZed {
			return ErrInvalidAmount
		}

		// Query and update buyer/owner Zed in deterministic char_id order (anti-deadlock).
		firstID, secondID := buyerCharID, ownerCharID
		if firstID > secondID {
			firstID, secondID = secondID, firstID
		}
		selZedStmt := tx.StmtContext(ctx, s.stmts.txSelectCharZed)
		var firstZed, secondZed int64
		if err := selZedStmt.QueryRowContext(ctx, firstID).Scan(&firstZed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return err
		}
		if err := selZedStmt.QueryRowContext(ctx, secondID).Scan(&secondZed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return err
		}
		var buyerZed, ownerZed int64
		if firstID == buyerCharID {
			buyerZed, ownerZed = firstZed, secondZed
		} else {
			buyerZed, ownerZed = secondZed, firstZed
		}
		if buyerZed < totalPrice {
			return ErrInsufficientZed
		}
		buyerNewZed := buyerZed - totalPrice
		ownerNewZed := ownerZed + totalPrice // 0% sales tax in Open Market (map 994)
		if ownerNewZed > MaxZed {
			return ErrInsufficientZed
		}

		// Mutate escrowed item strictly once (anti-race/anti-dupe).
		if buyCount == psi.Count {
			delRes, err := tx.StmtContext(ctx, s.stmts.txPlayerStoreDeleteItem).ExecContext(ctx, storeID, psi.ID)
			if err != nil {
				return fmt.Errorf("player store buy delete escrowed item %d: %w", psi.ID, err)
			}
			if n, _ := delRes.RowsAffected(); n != 1 {
				return ErrItemNotFound
			}
		} else {
			updRes, err := tx.StmtContext(ctx, s.stmts.txPlayerStoreDecItem).ExecContext(ctx, buyCount, storeID, psi.ID, buyCount)
			if err != nil {
				return fmt.Errorf("player store buy decrement escrowed item %d: %w", psi.ID, err)
			}
			if n, _ := updRes.RowsAffected(); n != 1 {
				return ErrInvalidAmount
			}
		}

		firstNew, secondNew := buyerNewZed, ownerNewZed
		if firstID != buyerCharID {
			firstNew, secondNew = ownerNewZed, buyerNewZed
		}
		updZedStmt := tx.StmtContext(ctx, s.stmts.txUpdateCharZed)
		if _, err := updZedStmt.ExecContext(ctx, firstNew, firstID); err != nil {
			return err
		}
		if _, err := updZedStmt.ExecContext(ctx, secondNew, secondID); err != nil {
			return err
		}

		// Transfer purchased item stack to buyer's inventory.
		freeSlot, err := s.findFreeCharSlotTx(ctx, tx, buyerCharID, psi.Container)
		if err != nil {
			return err
		}
		if optJSON == "" {
			optJSON = "[]"
		}
		insRes, err := tx.StmtContext(ctx, s.stmts.txInsertItem).ExecContext(ctx,
			buyerCharID, psi.ItemID, psi.Container, freeSlot, buyCount, psi.EnchantLevel, psi.RareType, optJSON,
		)
		if err != nil {
			return fmt.Errorf("player store buy deliver item buyer %d: %w", buyerCharID, err)
		}
		deliveredUID, _ := insRes.LastInsertId()

		var hasItems int
		if err := tx.StmtContext(ctx, s.stmts.txPlayerStoreHasItems).QueryRowContext(ctx, storeID).Scan(&hasItems); err != nil {
			return err
		}
		storeClosed := false
		if hasItems == 0 {
			if _, err := tx.StmtContext(ctx, s.stmts.txPlayerStoreClose).ExecContext(ctx, storeID); err != nil {
				return err
			}
			storeClosed = true
		}

		soldItem := psi
		soldItem.Count = buyCount
		soldItem.PriceZed = totalPrice
		result = &PlayerStoreBuyResult{
			StoreID:      storeID,
			OwnerCharID:  ownerCharID,
			Item:         soldItem,
			DeliveredUID: deliveredUID,
			BuyerNewZed:  buyerNewZed,
			OwnerNewZed:  ownerNewZed,
			StoreClosed:  storeClosed,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Store) loadPlayerStoreItemsRead(ctx context.Context, storeID int64) ([]PlayerStoreItem, error) {
	rows, err := s.stmts.playerStoreItemsByStore.QueryContext(ctx, storeID)
	if err != nil {
		return nil, fmt.Errorf("load player store items %d: %w", storeID, err)
	}
	defer rows.Close()

	items := make([]PlayerStoreItem, 0)
	var optJSON string
	for rows.Next() {
		idx := len(items)
		items = append(items, PlayerStoreItem{})
		psi := &items[idx]
		if err := rows.Scan(&psi.ID, &psi.StoreID, &psi.Slot, &psi.ItemUID, &psi.ItemID, &psi.Container, &psi.Count, &psi.EnchantLevel, &psi.RareType, &optJSON, &psi.PriceZed); err != nil {
			return nil, fmt.Errorf("scan player store item: %w", err)
		}
		if optJSON != "" && optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &psi.Options)
		}
	}
	return items, rows.Err()
}

func loadPlayerStoreItemsTx(ctx context.Context, q sqlQuerier, storeID int64) ([]PlayerStoreItem, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, store_id, slot, item_uid, item_id, container, count, enchant_level, rare_type, options_json, price_zed
		FROM player_store_items
		WHERE store_id = ?
		ORDER BY slot ASC`, storeID)
	if err != nil {
		return nil, fmt.Errorf("load player store items %d: %w", storeID, err)
	}
	defer rows.Close()

	items := make([]PlayerStoreItem, 0)
	for rows.Next() {
		var (
			psi     PlayerStoreItem
			optJSON string
		)
		if err := rows.Scan(&psi.ID, &psi.StoreID, &psi.Slot, &psi.ItemUID, &psi.ItemID, &psi.Container, &psi.Count, &psi.EnchantLevel, &psi.RareType, &optJSON, &psi.PriceZed); err != nil {
			return nil, fmt.Errorf("scan player store item: %w", err)
		}
		if optJSON != "" && optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &psi.Options)
		}
		items = append(items, psi)
	}
	return items, rows.Err()
}

// --- PvP Rankings (24 ranks) & GvG Records ---

// PvPRanking represents a character's persisted PvP standing in pvp_rankings.
type PvPRanking struct {
	CharID    int       `json:"char_id"`
	CharName  string    `json:"char_name,omitempty"`
	ClassID   int       `json:"class_id,omitempty"`
	Level     int       `json:"level,omitempty"`
	Points    int       `json:"points"`
	Wins      int       `json:"wins"`
	Losses    int       `json:"losses"`
	Draws     int       `json:"draws"`
	RankLevel int       `json:"rank_level"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GvGRecord represents a finished Guild vs Guild match in gvg_records.
type GvGRecord struct {
	ID            int64     `json:"id"`
	GuildAID      int       `json:"guild_a_id"`
	GuildBID      int       `json:"guild_b_id"`
	ScoreA        int       `json:"score_a"`
	ScoreB        int       `json:"score_b"`
	WinnerGuildID int       `json:"winner_guild_id"`
	FinishedAt    time.Time `json:"finished_at"`
}

// PvPRecordMatch atomically records a PvP match result between winnerCharID and loserCharID,
// updating points, W/L/D counters, and canonical 1..24 rank_level in deterministic char_id order.
func (s *Store) PvPRecordMatch(
	winnerCharID, loserCharID int,
	isDraw bool,
	pointsDelta int,
) (winnerRank *PvPRanking, loserRank *PvPRanking, err error) {
	if winnerCharID <= 0 || loserCharID <= 0 || winnerCharID == loserCharID {
		return nil, nil, ErrCharNotFound
	}
	if pointsDelta < 0 {
		return nil, nil, ErrInvalidAmount
	}

	ctx := context.Background()
	now := time.Now().UTC()
	nowStr := formatTS(now)

	err = s.withWriteTx(ctx, func(tx *sql.Tx) error {
		// Deterministic lock/update order by char_id.
		order := [2]int{winnerCharID, loserCharID}
		swapped := false
		if order[0] > order[1] {
			order[0], order[1] = order[1], order[0]
			swapped = true
		}

		selStmt := tx.StmtContext(ctx, s.stmts.txPvPSelectCharAndRank)
		var ranks [2]PvPRanking
		for i, cid := range order {
			rk := &ranks[i]
			rk.CharID = cid
			rk.UpdatedAt = now
			if err := selStmt.QueryRowContext(ctx, cid).Scan(
				&rk.CharName, &rk.ClassID, &rk.Level,
				&rk.Points, &rk.Wins, &rk.Losses, &rk.Draws, &rk.RankLevel,
			); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrCharNotFound
				}
				return err
			}
		}

		wIdx, lIdx := 0, 1
		if swapped {
			wIdx, lIdx = 1, 0
		}
		w := &ranks[wIdx]
		l := &ranks[lIdx]
		if isDraw {
			w.Draws++
			l.Draws++
		} else {
			w.Wins++
			w.Points += pointsDelta
			l.Losses++
			l.Points -= pointsDelta
			if l.Points < 0 {
				l.Points = 0
			}
		}
		w.RankLevel = data.ResolvePvPRankLevel(w.Points)
		l.RankLevel = data.ResolvePvPRankLevel(l.Points)
		w.UpdatedAt = now
		l.UpdatedAt = now

		upsertStmt := tx.StmtContext(ctx, s.stmts.txPvPUpsertRanking)
		for i := range ranks {
			rk := &ranks[i]
			if _, err := upsertStmt.ExecContext(ctx,
				rk.CharID, rk.Points, rk.Wins, rk.Losses, rk.Draws, rk.RankLevel, nowStr,
			); err != nil {
				return fmt.Errorf("pvp record match upsert char %d: %w", rk.CharID, err)
			}
		}

		wCopy := *w
		lCopy := *l
		winnerRank = &wCopy
		loserRank = &lCopy
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return winnerRank, loserRank, nil
}

// PvPGetRanking returns a character's PvP ranking (defaulting to Rank 1 / 0 points if no matches yet).
func (s *Store) PvPGetRanking(charID int) (*PvPRanking, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	ctx := context.Background()
	rk := &PvPRanking{
		CharID:    charID,
		RankLevel: 1,
	}
	var updStr string
	if err := s.stmts.pvpGetRanking.QueryRowContext(ctx, charID).Scan(
		&rk.CharName, &rk.ClassID, &rk.Level,
		&rk.Points, &rk.Wins, &rk.Losses, &rk.Draws, &rk.RankLevel, &updStr,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrCharNotFound
		}
		return nil, err
	}
	if updStr != "" {
		rk.UpdatedAt = parseTS(updStr)
	}
	return rk, nil
}

// PvPLeaderboard returns the top PvP rankings ordered by points DESC, wins DESC, char_id ASC.
func (s *Store) PvPLeaderboard(limit int) ([]PvPRanking, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	ctx := context.Background()
	rows, err := s.stmts.pvpLeaderboard.QueryContext(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("pvp leaderboard query: %w", err)
	}
	defer rows.Close()

	out := make([]PvPRanking, 0, limit)
	var updStr string
	for rows.Next() {
		idx := len(out)
		out = append(out, PvPRanking{})
		rk := &out[idx]
		if err := rows.Scan(&rk.CharID, &rk.CharName, &rk.ClassID, &rk.Level, &rk.Points, &rk.Wins, &rk.Losses, &rk.Draws, &rk.RankLevel, &updStr); err != nil {
			return nil, fmt.Errorf("scan pvp leaderboard: %w", err)
		}
		rk.UpdatedAt = parseTS(updStr)
	}
	return out, rows.Err()
}

// GvGRecordMatch persists a completed Guild vs Guild match between guildAID and guildBID.
func (s *Store) GvGRecordMatch(guildAID, guildBID, scoreA, scoreB, winnerGuildID int) (*GvGRecord, error) {
	if guildAID <= 0 || guildBID <= 0 || guildAID == guildBID {
		return nil, ErrGuildNotFound
	}
	if scoreA < 0 || scoreB < 0 {
		return nil, ErrInvalidAmount
	}
	if winnerGuildID != 0 && winnerGuildID != guildAID && winnerGuildID != guildBID {
		return nil, ErrInvalidAmount
	}

	ctx := context.Background()
	now := time.Now().UTC()
	nowStr := formatTS(now)
	var rec *GvGRecord
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM guilds WHERE id = ? LIMIT 1`, guildAID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrGuildNotFound
			}
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM guilds WHERE id = ? LIMIT 1`, guildBID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrGuildNotFound
			}
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO gvg_records (guild_a_id, guild_b_id, score_a, score_b, winner_guild_id, finished_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			guildAID, guildBID, scoreA, scoreB, winnerGuildID, nowStr,
		)
		if err != nil {
			return fmt.Errorf("gvg record insert: %w", err)
		}
		id, _ := res.LastInsertId()
		rec = &GvGRecord{
			ID:            id,
			GuildAID:      guildAID,
			GuildBID:      guildBID,
			ScoreA:        scoreA,
			ScoreB:        scoreB,
			WinnerGuildID: winnerGuildID,
			FinishedAt:    now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// GvGListRecords returns recent GvG match records (optionally filtered by guildID > 0).
func (s *Store) GvGListRecords(guildID int, limit int) ([]GvGRecord, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	ctx := context.Background()
	var (
		rows *sql.Rows
		err  error
	)
	if guildID > 0 {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT id, guild_a_id, guild_b_id, score_a, score_b, winner_guild_id, finished_at
			FROM gvg_records
			WHERE guild_a_id = ? OR guild_b_id = ?
			ORDER BY finished_at DESC, id DESC
			LIMIT ?`, guildID, guildID, limit)
	} else {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT id, guild_a_id, guild_b_id, score_a, score_b, winner_guild_id, finished_at
			FROM gvg_records
			ORDER BY finished_at DESC, id DESC
			LIMIT ?`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("gvg list records: %w", err)
	}
	defer rows.Close()

	out := make([]GvGRecord, 0, limit)
	for rows.Next() {
		var (
			r   GvGRecord
			fin string
		)
		if err := rows.Scan(&r.ID, &r.GuildAID, &r.GuildBID, &r.ScoreA, &r.ScoreB, &r.WinnerGuildID, &fin); err != nil {
			return nil, fmt.Errorf("scan gvg record: %w", err)
		}
		r.FinishedAt = parseTS(fin)
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- MonsterBook & MemoryStone ---

// MonsterBookEntry represents a character's unlocked monster record in character_monsterbook.
type MonsterBookEntry struct {
	CharID     int       `json:"char_id"`
	MobID      int       `json:"mob_id"`
	Kills      int       `json:"kills"`
	UnlockedAt time.Time `json:"unlocked_at"`
}

// MemoryStoneSlot represents a saved teleport location in character_memory_stones (slot 0..9).
type MemoryStoneSlot struct {
	CharID    int       `json:"char_id"`
	Slot      int       `json:"slot"`
	MapID     int       `json:"map_id"`
	X         float64   `json:"x"`
	Y         float64   `json:"y"`
	Label     string    `json:"label"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MonsterBookUnlock unlocks mobID for charID (if new) and atomically increments kills by killDelta (>= 0).
func (s *Store) MonsterBookUnlock(charID, mobID, killDelta int) (*MonsterBookEntry, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	if mobID <= 0 || killDelta < 0 {
		return nil, ErrInvalidAmount
	}

	ctx := context.Background()
	now := time.Now().UTC()
	nowStr := formatTS(now)
	var entry *MonsterBookEntry
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM characters WHERE char_id = ? LIMIT 1`, charID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return err
		}

		if _, err := tx.StmtContext(ctx, s.stmts.txMonsterBookUpsert).ExecContext(ctx, charID, mobID, killDelta, nowStr); err != nil {
			return fmt.Errorf("monsterbook unlock char %d mob %d: %w", charID, mobID, err)
		}

		var (
			kills       int
			unlockedStr string
		)
		if err := tx.QueryRowContext(ctx,
			`SELECT kills, unlocked_at FROM character_monsterbook WHERE char_id = ? AND mob_id = ?`,
			charID, mobID,
		).Scan(&kills, &unlockedStr); err != nil {
			return err
		}
		entry = &MonsterBookEntry{
			CharID:     charID,
			MobID:      mobID,
			Kills:      kills,
			UnlockedAt: parseTS(unlockedStr),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entry, nil
}

// MonsterBookList returns all unlocked MonsterBook entries for charID ordered by mob_id ASC.
func (s *Store) MonsterBookList(charID int) ([]MonsterBookEntry, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	ctx := context.Background()
	rows, err := s.stmts.monsterBookList.QueryContext(ctx, charID)
	if err != nil {
		return nil, fmt.Errorf("monsterbook list char %d: %w", charID, err)
	}
	defer rows.Close()

	out := make([]MonsterBookEntry, 0)
	var unlockedStr string
	for rows.Next() {
		idx := len(out)
		out = append(out, MonsterBookEntry{})
		e := &out[idx]
		if err := rows.Scan(&e.CharID, &e.MobID, &e.Kills, &unlockedStr); err != nil {
			return nil, fmt.Errorf("scan monsterbook entry: %w", err)
		}
		e.UnlockedAt = parseTS(unlockedStr)
	}
	return out, rows.Err()
}

// MemoryStoneBind binds or updates slot (0..9) for charID to (mapID, x, y, label) inside an ACID tx.
// Map 999 (Item Mall) and invalid mapIDs (<= 0) are rejected at both Go and SQL CHECK layers.
func (s *Store) MemoryStoneBind(charID, slot, mapID int, x, y float64, label string) (*MemoryStoneSlot, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	if slot < 0 || slot >= MemoryStoneMaxSlots {
		return nil, ErrInvalidMemorySlot
	}
	if mapID <= 0 || mapID == 999 {
		return nil, ErrInvalidMemoryMap
	}
	label = strings.TrimSpace(label)

	ctx := context.Background()
	now := time.Now().UTC()
	nowStr := formatTS(now)
	var saved *MemoryStoneSlot
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM characters WHERE char_id = ? LIMIT 1`, charID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return err
		}

		if _, err := tx.StmtContext(ctx, s.stmts.txMemoryStoneUpsert).ExecContext(ctx, charID, slot, mapID, x, y, label, nowStr); err != nil {
			return fmt.Errorf("memory stone bind char %d slot %d: %w", charID, slot, err)
		}

		saved = &MemoryStoneSlot{
			CharID:    charID,
			Slot:      slot,
			MapID:     mapID,
			X:         x,
			Y:         y,
			Label:     label,
			UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// MemoryStoneList returns all bound MemoryStone slots for charID ordered by slot ASC.
func (s *Store) MemoryStoneList(charID int) ([]MemoryStoneSlot, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	ctx := context.Background()
	rows, err := s.stmts.memoryStoneList.QueryContext(ctx, charID)
	if err != nil {
		return nil, fmt.Errorf("memory stone list char %d: %w", charID, err)
	}
	defer rows.Close()

	out := make([]MemoryStoneSlot, 0, MemoryStoneMaxSlots)
	var updStr string
	for rows.Next() {
		idx := len(out)
		out = append(out, MemoryStoneSlot{})
		ms := &out[idx]
		if err := rows.Scan(&ms.CharID, &ms.Slot, &ms.MapID, &ms.X, &ms.Y, &ms.Label, &updStr); err != nil {
			return nil, fmt.Errorf("scan memory stone slot: %w", err)
		}
		ms.UpdatedAt = parseTS(updStr)
	}
	return out, rows.Err()
}

// MemoryStoneDelete clears a single saved MemoryStone slot for charID.
func (s *Store) MemoryStoneDelete(charID, slot int) error {
	if charID <= 0 {
		return ErrCharNotFound
	}
	if slot < 0 || slot >= MemoryStoneMaxSlots {
		return ErrInvalidMemorySlot
	}
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM character_memory_stones WHERE char_id = ? AND slot = ?`, charID, slot)
		return err
	})
}
