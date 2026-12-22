package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// WarehouseItem represents a single item stored in account_warehouse (shared across characters of an account).
type WarehouseItem struct {
	UID          int64        `json:"uid"`
	AccountID    int          `json:"account_id"`
	Slot         int          `json:"slot"`
	ItemID       int          `json:"item_id"`
	Count        int          `json:"count"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
}

// WarehouseState represents the full account-shared warehouse snapshot (Zed, bags, and items).
type WarehouseState struct {
	AccountID    int             `json:"account_id"`
	WarehouseZed int64           `json:"warehouse_zed"`
	Bags         int             `json:"bags"`
	Items        []WarehouseItem `json:"items"`
}

// CommitTrade executes an atomic, anti-dupe P2P trade between charA and charB in a single
// SQLite ACID transaction:
//   - Enforces conservation of Zed (zedDeltaA + zedDeltaB == 0) and bounds [0, MaxZed].
//   - Verifies every UID in removeUIDsA belongs to charA and every UID in removeUIDsB belongs
//     to charB, deleting them exactly once (any missing/duplicate UID rolls back the trade).
//   - Inserts itemsToA into charA and itemsToB into charB (rejecting container 4 / Cash,
//     auto-allocating the lowest free slot when item.Slot < 0, or rejecting occupied explicit slots).
func (s *Store) CommitTrade(
	charA, charB int,
	zedDeltaA, zedDeltaB int64,
	itemsToA, itemsToB []ItemInstance,
	removeUIDsA, removeUIDsB []int64,
) error {
	if charA <= 0 || charB <= 0 || charA == charB {
		return ErrCharNotFound
	}
	if zedDeltaA+zedDeltaB != 0 {
		return ErrInvalidAmount
	}
	if err := validateTradeItems(itemsToA); err != nil {
		return err
	}
	if err := validateTradeItems(itemsToB); err != nil {
		return err
	}
	if hasDuplicateInt64(removeUIDsA) || hasDuplicateInt64(removeUIDsB) {
		return ErrItemNotFound
	}

	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		// Deterministic lock/access ordering by char_id (docs/25 §7.2).
		firstID, secondID := charA, charB
		if firstID > secondID {
			firstID, secondID = secondID, firstID
		}

		selZedStmt := tx.StmtContext(ctx, s.stmts.txSelectCharZed)
		var firstZed, secondZed int64
		if err := selZedStmt.QueryRowContext(ctx, firstID).Scan(&firstZed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("trade query zed for char %d: %w", firstID, err)
		}
		if err := selZedStmt.QueryRowContext(ctx, secondID).Scan(&secondZed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("trade query zed for char %d: %w", secondID, err)
		}

		var curZedA, curZedB int64
		if firstID == charA {
			curZedA, curZedB = firstZed, secondZed
		} else {
			curZedA, curZedB = secondZed, firstZed
		}

		newZedA := curZedA + zedDeltaA
		newZedB := curZedB + zedDeltaB
		if newZedA < 0 || newZedA > MaxZed || newZedB < 0 || newZedB > MaxZed {
			return ErrInsufficientZed
		}

		// Delete removed UIDs strictly verifying ownership and exact row count (anti-dupe).
		if len(removeUIDsA) > 0 || len(removeUIDsB) > 0 {
			delStmt := tx.StmtContext(ctx, s.stmts.txDeleteItemByUID)
			if err := deleteTradeUIDsStmtTx(ctx, delStmt, charA, removeUIDsA); err != nil {
				return err
			}
			if err := deleteTradeUIDsStmtTx(ctx, delStmt, charB, removeUIDsB); err != nil {
				return err
			}
		}

		// Update Zed in deterministic char_id order.
		if zedDeltaA != 0 || zedDeltaB != 0 {
			updZedStmt := tx.StmtContext(ctx, s.stmts.txUpdateCharZed)
			firstNewZed, secondNewZed := newZedA, newZedB
			if firstID != charA {
				firstNewZed, secondNewZed = newZedB, newZedA
			}
			if _, err := updZedStmt.ExecContext(ctx, firstNewZed, firstID); err != nil {
				return fmt.Errorf("trade update zed for char %d: %w", firstID, err)
			}
			if _, err := updZedStmt.ExecContext(ctx, secondNewZed, secondID); err != nil {
				return fmt.Errorf("trade update zed for char %d: %w", secondID, err)
			}
		}

		// Insert received items for both characters (auto-slotting when Slot < 0).
		if len(itemsToA) > 0 || len(itemsToB) > 0 {
			insStmt := tx.StmtContext(ctx, s.stmts.txInsertItem)
			if err := s.insertTradeItemsStmtTx(ctx, tx, insStmt, charA, itemsToA); err != nil {
				return err
			}
			if err := s.insertTradeItemsStmtTx(ctx, tx, insStmt, charB, itemsToB); err != nil {
				return err
			}
		}
		return nil
	})
}

func validateTradeItems(items []ItemInstance) error {
	for _, it := range items {
		if it.ItemID <= 0 || it.Count <= 0 {
			return ErrInvalidAmount
		}
		if it.Container < ContainerEquipped || it.Container > ContainerEtc {
			return ErrForbiddenContainer
		}
		if it.EnchantLevel < 0 || it.EnchantLevel > 10 {
			return ErrInvalidAmount
		}
		if it.RareType < 0 || it.RareType > 3 {
			return ErrInvalidAmount
		}
	}
	return nil
}

func hasDuplicateInt64(ids []int64) bool {
	if len(ids) <= 1 {
		return false
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return true
		}
		if _, dup := seen[id]; dup {
			return true
		}
		seen[id] = struct{}{}
	}
	return false
}

func deleteTradeUIDsStmtTx(ctx context.Context, delStmt *sql.Stmt, charID int, uids []int64) error {
	for _, uid := range uids {
		if uid <= 0 {
			return ErrItemNotFound
		}
		res, err := delStmt.ExecContext(ctx, charID, uid)
		if err != nil {
			return fmt.Errorf("trade delete item uid %d char %d: %w", uid, charID, err)
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return ErrItemNotFound
		}
	}
	return nil
}

func (s *Store) insertTradeItemsStmtTx(ctx context.Context, tx *sql.Tx, insStmt *sql.Stmt, charID int, items []ItemInstance) error {
	var usedSlotsStmt *sql.Stmt
	for _, it := range items {
		slot := it.Slot
		if slot < 0 {
			if usedSlotsStmt == nil {
				usedSlotsStmt = tx.StmtContext(ctx, s.stmts.txSelectUsedSlots)
			}
			freeSlot, err := findFreeCharSlotStmtTx(ctx, usedSlotsStmt, charID, it.Container)
			if err != nil {
				return err
			}
			slot = freeSlot
		}
		optJSON, err := marshalItemOptions(it.Options)
		if err != nil {
			return err
		}
		if _, err := insStmt.ExecContext(ctx,
			charID, it.ItemID, it.Container, slot, it.Count, it.EnchantLevel, it.RareType, optJSON,
		); err != nil {
			return fmt.Errorf("trade insert item %d char %d slot %d: %w", it.ItemID, charID, slot, err)
		}
	}
	return nil
}

func findFreeCharSlotStmtTx(ctx context.Context, usedSlotsStmt *sql.Stmt, charID, container int) (int, error) {
	rows, err := usedSlotsStmt.QueryContext(ctx, charID, container)
	if err != nil {
		return -1, fmt.Errorf("query used slots char %d container %d: %w", charID, container, err)
	}
	defer rows.Close()

	// Rows are ordered by slot ASC: scan linearly for first gap in [0..99] with zero map allocation.
	expected := 0
	for rows.Next() {
		var sl int
		if err := rows.Scan(&sl); err != nil {
			return -1, err
		}
		if sl < expected {
			continue
		}
		if sl == expected {
			expected++
			if expected >= 100 {
				return -1, ErrSlotOccupied
			}
			continue
		}
		return expected, nil
	}
	if err := rows.Err(); err != nil {
		return -1, err
	}
	if expected < 100 {
		return expected, nil
	}
	return -1, ErrSlotOccupied
}

func (s *Store) findFreeCharSlotTx(ctx context.Context, tx *sql.Tx, charID, container int) (int, error) {
	rows, err := tx.StmtContext(ctx, s.stmts.txSelectUsedSlots).QueryContext(ctx, charID, container)
	if err != nil {
		return -1, fmt.Errorf("query used slots char %d container %d: %w", charID, container, err)
	}
	defer rows.Close()

	expected := 0
	var sl int
	for rows.Next() {
		if err := rows.Scan(&sl); err != nil {
			return -1, err
		}
		if sl < expected {
			continue
		}
		if sl == expected {
			expected++
			if expected >= 100 {
				return -1, ErrSlotOccupied
			}
			continue
		}
		return expected, nil
	}
	if err := rows.Err(); err != nil {
		return -1, err
	}
	if expected < 100 {
		return expected, nil
	}
	return -1, ErrSlotOccupied
}

func findFreeCharSlotTx(ctx context.Context, tx *sql.Tx, charID, container int) (int, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT slot FROM character_items WHERE char_id = ? AND container = ? ORDER BY slot ASC`,
		charID, container,
	)
	if err != nil {
		return -1, fmt.Errorf("query used slots char %d container %d: %w", charID, container, err)
	}
	defer rows.Close()

	expected := 0
	for rows.Next() {
		var sl int
		if err := rows.Scan(&sl); err != nil {
			return -1, err
		}
		if sl < expected {
			continue
		}
		if sl == expected {
			expected++
			if expected >= 100 {
				return -1, ErrSlotOccupied
			}
			continue
		}
		return expected, nil
	}
	if err := rows.Err(); err != nil {
		return -1, err
	}
	if expected < 100 {
		return expected, nil
	}
	return -1, ErrSlotOccupied
}

// WarehouseList returns the shared warehouse state (Zed, bags, and items sorted by slot) for accountID.
func (s *Store) WarehouseList(accountID int) (*WarehouseState, error) {
	ctx := context.Background()
	return s.loadWarehouseState(ctx, s.readDB, accountID)
}

type sqlQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (s *Store) loadWarehouseState(ctx context.Context, q sqlQuerier, accountID int) (*WarehouseState, error) {
	st := &WarehouseState{
		AccountID: accountID,
		Bags:      1,
		Items:     make([]WarehouseItem, 0),
	}

	err := q.QueryRowContext(ctx,
		`SELECT warehouse_zed, bags FROM account_warehouse_meta WHERE account_id = ?`,
		accountID,
	).Scan(&st.WarehouseZed, &st.Bags)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("query warehouse meta account %d: %w", accountID, err)
	}

	rows, err := q.QueryContext(ctx, `
		SELECT uid, account_id, slot, item_id, count, enchant_level, rare_type, options_json
		FROM account_warehouse
		WHERE account_id = ?
		ORDER BY slot ASC`, accountID)
	if err != nil {
		return nil, fmt.Errorf("query warehouse items account %d: %w", accountID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			it      WarehouseItem
			optJSON string
		)
		if err := rows.Scan(&it.UID, &it.AccountID, &it.Slot, &it.ItemID, &it.Count, &it.EnchantLevel, &it.RareType, &optJSON); err != nil {
			return nil, fmt.Errorf("scan warehouse item: %w", err)
		}
		if optJSON != "" && optJSON != "[]" {
			_ = json.Unmarshal([]byte(optJSON), &it.Options)
		}
		st.Items = append(st.Items, it)
	}
	return st, rows.Err()
}

// WarehouseDeposit atomically transfers an inventory item (itemUID > 0, count > 0) and/or Zed (zedAmount > 0)
// from charID to the shared account_warehouse of accountID in a single ACID transaction.
// Passing targetSlot < 0 auto-allocates the lowest available warehouse slot.
func (s *Store) WarehouseDeposit(
	accountID, charID int,
	itemUID int64,
	count int,
	targetSlot int,
	zedAmount int64,
) (*WarehouseState, error) {
	if accountID <= 0 || charID <= 0 {
		return nil, ErrCharNotFound
	}
	if zedAmount < 0 || count < 0 {
		return nil, ErrInvalidAmount
	}
	if itemUID <= 0 && zedAmount == 0 {
		return nil, ErrInvalidAmount
	}
	if itemUID > 0 && count <= 0 {
		return nil, ErrInvalidAmount
	}

	ctx := context.Background()
	var out *WarehouseState
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			charAccountID int
			charZed       int64
		)
		err := tx.QueryRowContext(ctx,
			`SELECT account_id, zed FROM characters WHERE char_id = ?`,
			charID,
		).Scan(&charAccountID, &charZed)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && charAccountID != accountID) {
			return ErrCharNotFound
		}
		if err != nil {
			return fmt.Errorf("warehouse deposit query char %d: %w", charID, err)
		}

		// Ensure account_warehouse_meta row exists.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO account_warehouse_meta (account_id, warehouse_zed, bags)
			VALUES (?, 0, 1)
			ON CONFLICT(account_id) DO NOTHING`, accountID,
		); err != nil {
			return fmt.Errorf("init warehouse meta account %d: %w", accountID, err)
		}

		var (
			whZed  int64
			whBags int
		)
		if err := tx.QueryRowContext(ctx,
			`SELECT warehouse_zed, bags FROM account_warehouse_meta WHERE account_id = ?`,
			accountID,
		).Scan(&whZed, &whBags); err != nil {
			return fmt.Errorf("read warehouse meta account %d: %w", accountID, err)
		}
		maxSlots := whBags * WarehouseSlotsBag

		// 1. Optional Zed deposit.
		if zedAmount > 0 {
			if charZed < zedAmount || whZed+zedAmount > MaxZed {
				return ErrInsufficientZed
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE characters SET zed = zed - ?, updated_at = CURRENT_TIMESTAMP WHERE char_id = ?`,
				zedAmount, charID,
			); err != nil {
				return fmt.Errorf("debit char zed: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE account_warehouse_meta SET warehouse_zed = warehouse_zed + ?, updated_at = CURRENT_TIMESTAMP WHERE account_id = ?`,
				zedAmount, accountID,
			); err != nil {
				return fmt.Errorf("credit warehouse zed: %w", err)
			}
		}

		// 2. Optional item deposit.
		if itemUID > 0 {
			var (
				src     ItemInstance
				optJSON string
			)
			err := tx.QueryRowContext(ctx, `
				SELECT uid, item_id, container, slot, count, enchant_level, rare_type, options_json
				FROM character_items
				WHERE uid = ? AND char_id = ?`,
				itemUID, charID,
			).Scan(&src.UID, &src.ItemID, &src.Container, &src.Slot, &src.Count, &src.EnchantLevel, &src.RareType, &optJSON)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrItemNotFound
			}
			if err != nil {
				return fmt.Errorf("query source item %d: %w", itemUID, err)
			}
			if src.Container == ContainerEquipped || src.Container < 0 || src.Container > ContainerEtc {
				return ErrForbiddenContainer
			}
			if count > src.Count {
				return ErrInvalidAmount
			}

			// Remove or decrement from character_items (fixes legacy Handling.cs:5353 bug).
			if count == src.Count {
				if _, err := tx.ExecContext(ctx, `DELETE FROM character_items WHERE uid = ? AND char_id = ?`, itemUID, charID); err != nil {
					return fmt.Errorf("delete deposited char item %d: %w", itemUID, err)
				}
			} else {
				if _, err := tx.ExecContext(ctx, `UPDATE character_items SET count = count - ? WHERE uid = ? AND char_id = ?`, count, itemUID, charID); err != nil {
					return fmt.Errorf("decrement deposited char item %d: %w", itemUID, err)
				}
			}

			// Resolve destination warehouse slot.
			slot := targetSlot
			if slot < 0 {
				freeSlot, err := findFreeWarehouseSlotTx(ctx, tx, accountID, maxSlots)
				if err != nil {
					return err
				}
				slot = freeSlot
			} else if slot >= maxSlots {
				return ErrInvalidSlot
			}

			// Check if destination warehouse slot is occupied.
			var (
				dstUID     int64
				dstItemID  int
				dstEnchant int
				dstRare    int
				dstOptJSON string
			)
			dstErr := tx.QueryRowContext(ctx, `
				SELECT uid, item_id, enchant_level, rare_type, options_json
				FROM account_warehouse
				WHERE account_id = ? AND slot = ?`,
				accountID, slot,
			).Scan(&dstUID, &dstItemID, &dstEnchant, &dstRare, &dstOptJSON)
			switch {
			case errors.Is(dstErr, sql.ErrNoRows):
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO account_warehouse (account_id, slot, item_id, count, enchant_level, rare_type, options_json, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
					accountID, slot, src.ItemID, count, src.EnchantLevel, src.RareType, optJSON,
				); err != nil {
					return fmt.Errorf("insert warehouse item: %w", err)
				}
			case dstErr == nil:
				canMerge := src.Container == ContainerEtc &&
					dstItemID == src.ItemID &&
					src.EnchantLevel == 0 && dstEnchant == 0 &&
					src.RareType == 0 && dstRare == 0 &&
					(optJSON == "" || optJSON == "[]") &&
					(dstOptJSON == "" || dstOptJSON == "[]")
				if !canMerge {
					return ErrWarehouseSlotOccupied
				}
				if _, err := tx.ExecContext(ctx,
					`UPDATE account_warehouse SET count = count + ?, updated_at = CURRENT_TIMESTAMP WHERE uid = ?`,
					count, dstUID,
				); err != nil {
					return fmt.Errorf("merge warehouse item: %w", err)
				}
			default:
				return fmt.Errorf("check warehouse slot %d: %w", slot, dstErr)
			}
		}

		out, err = s.loadWarehouseState(ctx, tx, accountID)
		return err
	})
	return out, err
}

// WarehouseWithdraw atomically transfers a warehouse item (warehouseUID > 0, count > 0) and/or Zed (zedAmount > 0)
// from the shared account_warehouse of accountID to charID in a single ACID transaction.
// targetContainer must be ContainerCosmeticWardrobe (1), ContainerEquip (2), or ContainerEtc (3) (Cash=4 is banned).
// Passing targetSlot < 0 auto-allocates the lowest free slot in targetContainer.
func (s *Store) WarehouseWithdraw(
	accountID, charID int,
	warehouseUID int64,
	count int,
	targetContainer, targetSlot int,
	zedAmount int64,
) (*WarehouseState, error) {
	if accountID <= 0 || charID <= 0 {
		return nil, ErrCharNotFound
	}
	if zedAmount < 0 || count < 0 {
		return nil, ErrInvalidAmount
	}
	if warehouseUID <= 0 && zedAmount == 0 {
		return nil, ErrInvalidAmount
	}
	if warehouseUID > 0 {
		if count <= 0 {
			return nil, ErrInvalidAmount
		}
		if targetContainer != ContainerCosmeticWardrobe && targetContainer != ContainerEquip && targetContainer != ContainerEtc {
			return nil, ErrForbiddenContainer
		}
	}

	ctx := context.Background()
	var out *WarehouseState
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var (
			charAccountID int
			charZed       int64
		)
		err := tx.QueryRowContext(ctx,
			`SELECT account_id, zed FROM characters WHERE char_id = ?`,
			charID,
		).Scan(&charAccountID, &charZed)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && charAccountID != accountID) {
			return ErrCharNotFound
		}
		if err != nil {
			return fmt.Errorf("warehouse withdraw query char %d: %w", charID, err)
		}

		// 1. Optional Zed withdrawal.
		if zedAmount > 0 {
			var whZed int64
			err := tx.QueryRowContext(ctx,
				`SELECT warehouse_zed FROM account_warehouse_meta WHERE account_id = ?`,
				accountID,
			).Scan(&whZed)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && whZed < zedAmount) {
				return ErrInsufficientZed
			}
			if err != nil {
				return fmt.Errorf("read warehouse zed account %d: %w", accountID, err)
			}
			if charZed+zedAmount > MaxZed {
				return ErrInsufficientZed
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE account_warehouse_meta SET warehouse_zed = warehouse_zed - ?, updated_at = CURRENT_TIMESTAMP WHERE account_id = ?`,
				zedAmount, accountID,
			); err != nil {
				return fmt.Errorf("debit warehouse zed: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE characters SET zed = zed + ?, updated_at = CURRENT_TIMESTAMP WHERE char_id = ?`,
				zedAmount, charID,
			); err != nil {
				return fmt.Errorf("credit char zed: %w", err)
			}
		}

		// 2. Optional item withdrawal.
		if warehouseUID > 0 {
			var (
				wh      WarehouseItem
				optJSON string
			)
			err := tx.QueryRowContext(ctx, `
				SELECT uid, account_id, slot, item_id, count, enchant_level, rare_type, options_json
				FROM account_warehouse
				WHERE uid = ? AND account_id = ?`,
				warehouseUID, accountID,
			).Scan(&wh.UID, &wh.AccountID, &wh.Slot, &wh.ItemID, &wh.Count, &wh.EnchantLevel, &wh.RareType, &optJSON)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrItemNotFound
			}
			if err != nil {
				return fmt.Errorf("query warehouse item %d: %w", warehouseUID, err)
			}
			if count > wh.Count {
				return ErrInvalidAmount
			}

			if count == wh.Count {
				if _, err := tx.ExecContext(ctx, `DELETE FROM account_warehouse WHERE uid = ? AND account_id = ?`, warehouseUID, accountID); err != nil {
					return fmt.Errorf("delete withdrawn warehouse item %d: %w", warehouseUID, err)
				}
			} else {
				if _, err := tx.ExecContext(ctx, `UPDATE account_warehouse SET count = count - ?, updated_at = CURRENT_TIMESTAMP WHERE uid = ? AND account_id = ?`, count, warehouseUID, accountID); err != nil {
					return fmt.Errorf("decrement withdrawn warehouse item %d: %w", warehouseUID, err)
				}
			}

			slot := targetSlot
			if slot < 0 {
				freeSlot, err := findFreeCharSlotTx(ctx, tx, charID, targetContainer)
				if err != nil {
					return err
				}
				slot = freeSlot
			}

			var (
				dstUID     int64
				dstItemID  int
				dstEnchant int
				dstRare    int
				dstOptJSON string
			)
			dstErr := tx.QueryRowContext(ctx, `
				SELECT uid, item_id, enchant_level, rare_type, options_json
				FROM character_items
				WHERE char_id = ? AND container = ? AND slot = ?`,
				charID, targetContainer, slot,
			).Scan(&dstUID, &dstItemID, &dstEnchant, &dstRare, &dstOptJSON)
			switch {
			case errors.Is(dstErr, sql.ErrNoRows):
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO character_items (char_id, item_id, container, slot, count, enchant_level, rare_type, options_json)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
					charID, wh.ItemID, targetContainer, slot, count, wh.EnchantLevel, wh.RareType, optJSON,
				); err != nil {
					return fmt.Errorf("insert withdrawn char item: %w", err)
				}
			case dstErr == nil:
				canMerge := targetContainer == ContainerEtc &&
					dstItemID == wh.ItemID &&
					wh.EnchantLevel == 0 && dstEnchant == 0 &&
					wh.RareType == 0 && dstRare == 0 &&
					(optJSON == "" || optJSON == "[]") &&
					(dstOptJSON == "" || dstOptJSON == "[]")
				if !canMerge {
					return ErrSlotOccupied
				}
				if _, err := tx.ExecContext(ctx, `UPDATE character_items SET count = count + ? WHERE uid = ?`, count, dstUID); err != nil {
					return fmt.Errorf("merge withdrawn char item: %w", err)
				}
			default:
				return fmt.Errorf("check target char slot %d: %w", slot, dstErr)
			}
		}

		out, err = s.loadWarehouseState(ctx, tx, accountID)
		return err
	})
	return out, err
}

func findFreeWarehouseSlotTx(ctx context.Context, tx *sql.Tx, accountID, maxSlots int) (int, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT slot FROM account_warehouse WHERE account_id = ? ORDER BY slot ASC`,
		accountID,
	)
	if err != nil {
		return -1, fmt.Errorf("query used warehouse slots: %w", err)
	}
	defer rows.Close()

	used := make([]int, 0)
	for rows.Next() {
		var sl int
		if err := rows.Scan(&sl); err != nil {
			return -1, err
		}
		used = append(used, sl)
	}
	if err := rows.Err(); err != nil {
		return -1, err
	}
	sort.Ints(used)
	idx := 0
	for slot := 0; slot < maxSlots; slot++ {
		for idx < len(used) && used[idx] < slot {
			idx++
		}
		if idx < len(used) && used[idx] == slot {
			continue
		}
		return slot, nil
	}
	return -1, ErrWarehouseFull
}
