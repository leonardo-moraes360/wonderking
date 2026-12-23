package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const QuickslotMaxSlots = 4

var (
	ErrInvalidQuickslot     = errors.New("slot de atalho inválido (use 0 a 3)")
	ErrInvalidQuickslotKind = errors.New("tipo de atalho inválido (use '', 'item' ou 'skill')")
)

// StoredMonsterBookCard represents a registered Monster Card A/B/C in character_monsterbook_cards.
type StoredMonsterBookCard struct {
	CharID       int       `json:"char_id"`
	MobID        int       `json:"mob_id"`
	CardItemID   int       `json:"card_item_id"`
	Count        int       `json:"count"`
	RegisteredAt time.Time `json:"registered_at"`
}

// StoredQuickslot represents a persisted A/S/D/F quickslot binding in character_quickslots (slot 0..3).
type StoredQuickslot struct {
	CharID    int       `json:"char_id"`
	Slot      int       `json:"slot"`
	Kind      string    `json:"kind"` // "item" | "skill"
	TargetID  int       `json:"target_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MonsterBookRegisterCard atomically registers cardItemID for (charID, mobID) inside an ACID transaction.
// Returns newlyAdded=true on first registration and newlyAdded=false if already registered.
func (s *Store) MonsterBookRegisterCard(charID, mobID, cardItemID int) (newlyAdded bool, err error) {
	if charID <= 0 {
		return false, ErrCharNotFound
	}
	if mobID <= 0 || cardItemID <= 0 {
		return false, ErrInvalidAmount
	}

	ctx := context.Background()
	nowStr := formatTS(time.Now().UTC())
	err = s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM characters WHERE char_id = ? LIMIT 1`, charID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return err
		}

		res, err := tx.StmtContext(ctx, s.stmts.txMonsterBookCardInsert).ExecContext(ctx, charID, mobID, cardItemID, nowStr)
		if err != nil {
			return fmt.Errorf("monsterbook register card char %d mob %d card %d: %w", charID, mobID, cardItemID, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("monsterbook register card rows affected: %w", err)
		}
		newlyAdded = affected > 0
		if !newlyAdded {
			if _, err := tx.StmtContext(ctx, s.stmts.txMonsterBookCardIncr).ExecContext(ctx, nowStr, charID, cardItemID); err != nil {
				return fmt.Errorf("monsterbook increment card char %d mob %d card %d: %w", charID, mobID, cardItemID, err)
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return newlyAdded, nil
}

// MonsterBookListCards returns all registered MonsterBook cards for charID ordered by mob_id ASC, card_item_id ASC.
// Uses the concurrent readDB prepared statement.
func (s *Store) MonsterBookListCards(charID int) ([]StoredMonsterBookCard, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	ctx := context.Background()
	rows, err := s.stmts.monsterBookCardsList.QueryContext(ctx, charID)
	if err != nil {
		return nil, fmt.Errorf("monsterbook list cards char %d: %w", charID, err)
	}
	defer rows.Close()

	out := make([]StoredMonsterBookCard, 0)
	var regStr string
	for rows.Next() {
		idx := len(out)
		out = append(out, StoredMonsterBookCard{})
		c := &out[idx]
		if err := rows.Scan(&c.CharID, &c.MobID, &c.CardItemID, &c.Count, &regStr); err != nil {
			return nil, fmt.Errorf("scan monsterbook card: %w", err)
		}
		if c.Count <= 0 {
			c.Count = 1
		}
		c.RegisteredAt = parseTS(regStr)
	}
	return out, rows.Err()
}

// SetQuickslot atomically upserts or clears quickslot (0..3) for charID inside an ACID transaction.
// If kind == "" or targetID <= 0, the quickslot binding is deleted.
func (s *Store) SetQuickslot(charID, slot int, kind string, targetID int) error {
	if charID <= 0 {
		return ErrCharNotFound
	}
	if slot < 0 || slot >= QuickslotMaxSlots {
		return ErrInvalidQuickslot
	}

	normKind := strings.TrimSpace(strings.ToLower(kind))
	if normKind != "" && normKind != "item" && normKind != "skill" {
		return ErrInvalidQuickslotKind
	}

	ctx := context.Background()
	nowStr := formatTS(time.Now().UTC())
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM characters WHERE char_id = ? LIMIT 1`, charID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return err
		}

		if normKind == "" || targetID <= 0 {
			if _, err := tx.StmtContext(ctx, s.stmts.txQuickslotDelete).ExecContext(ctx, charID, slot); err != nil {
				return fmt.Errorf("clear quickslot char %d slot %d: %w", charID, slot, err)
			}
			return nil
		}

		if _, err := tx.StmtContext(ctx, s.stmts.txQuickslotUpsert).ExecContext(ctx, charID, slot, normKind, targetID, nowStr); err != nil {
			return fmt.Errorf("set quickslot char %d slot %d: %w", charID, slot, err)
		}
		return nil
	})
}

// ListQuickslots returns all persisted quickslots for charID ordered by slot ASC (0..3).
// Uses the concurrent readDB prepared statement.
func (s *Store) ListQuickslots(charID int) ([]StoredQuickslot, error) {
	if charID <= 0 {
		return nil, ErrCharNotFound
	}
	ctx := context.Background()
	rows, err := s.stmts.quickslotList.QueryContext(ctx, charID)
	if err != nil {
		return nil, fmt.Errorf("list quickslots char %d: %w", charID, err)
	}
	defer rows.Close()

	out := make([]StoredQuickslot, 0, QuickslotMaxSlots)
	var updStr string
	for rows.Next() {
		idx := len(out)
		out = append(out, StoredQuickslot{})
		qs := &out[idx]
		if err := rows.Scan(&qs.CharID, &qs.Slot, &qs.Kind, &qs.TargetID, &updStr); err != nil {
			return nil, fmt.Errorf("scan quickslot: %w", err)
		}
		qs.UpdatedAt = parseTS(updStr)
	}
	return out, rows.Err()
}
