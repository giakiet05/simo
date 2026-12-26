package transaction

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/category"
	"simo-online/server/internal/money"
	"simo-online/server/internal/postgres"
	"simo-online/server/internal/undo"
	"simo-online/server/internal/wallet"
)

const (
	maxPins  = 5
	quickSQL = `SELECT q.id, q.name, q.amount, q.category_id, c.name AS category_name, c.icon AS category_icon,
	c.color AS category_color, q.wallet_id, w.name AS wallet_name, q.pin_position
	FROM quick_entries q LEFT JOIN categories c ON c.id = q.category_id LEFT JOIN wallets w ON w.id = q.wallet_id
	WHERE q.user_id = $1`
)

// ListQuick returns quick entries, pinned ones first.
func (s *Service) ListQuick(ctx context.Context, a actor.Actor) ([]QuickEntry, error) {
	return postgres.All[QuickEntry](ctx, s.pool, quickSQL+` ORDER BY q.pin_position NULLS LAST, q.created_at`, a.UserID)
}

// GetQuick returns one quick entry.
func (s *Service) GetQuick(ctx context.Context, a actor.Actor, id uuid.UUID) (QuickEntry, error) {
	return getQuick(ctx, s.pool, a, id)
}

func getQuick(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (QuickEntry, error) {
	item, err := postgres.One[QuickEntry](ctx, q, quickSQL+` AND q.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The quick entry")
	}
	return item, err
}

// checkQuick validates a quick entry before it is stored and fills in a missing wallet.
func checkQuick(ctx context.Context, u *undo.Unit, item *QuickEntry) error {
	var check apperr.Checker
	check.Text(item.Name, "name", true, 60)
	check.Require(item.Amount > 0 && item.Amount <= money.Max, "amount", "OUT_OF_RANGE")
	if err := check.Err(); err != nil {
		return err
	}
	if item.CategoryID != nil {
		if err := category.Require(ctx, u, u.Actor.UserID, *item.CategoryID, category.Expense); err != nil {
			return err
		}
	}
	walletID, err := wallet.Choose(ctx, u, u.Actor.UserID, item.WalletID)
	if err != nil {
		return err
	}
	item.WalletID = walletID
	return nil
}

// CreateQuick saves a quick entry. It is pinned while a place is free.
func (s *Service) CreateQuick(ctx context.Context, a actor.Actor, input NewQuickEntry) (item QuickEntry, undoID *uuid.UUID, isNew bool, err error) {
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "quick_entry.create", func(u *undo.Unit) error {
		wanted := QuickEntry{Name: strings.TrimSpace(input.Name), Amount: input.Amount, CategoryID: input.CategoryID, WalletID: input.WalletID}
		existing, err := getQuick(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err,
			existing.Name == wanted.Name && existing.Amount == wanted.Amount)
		if err != nil || !isNew {
			return err
		}
		if err := checkQuick(ctx, u, &wanted); err != nil {
			return err
		}
		if err := u.Track(ctx, "quick_entries", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO quick_entries (id, user_id, name, amount, category_id, wallet_id, pin_position)
			VALUES ($1, $2, $3, $4, $5, $6, (SELECT min(n) FROM generate_series(1, $7::int) n
				WHERE n NOT IN (SELECT pin_position FROM quick_entries WHERE user_id = $2 AND pin_position IS NOT NULL)))`,
			id, a.UserID, wanted.Name, wanted.Amount, wanted.CategoryID, wanted.WalletID, maxPins); err != nil {
			return fmt.Errorf("insert quick entry: %w", err)
		}
		item, err = getQuick(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// UpdateQuick changes the given fields.
func (s *Service) UpdateQuick(ctx context.Context, a actor.Actor, id uuid.UUID, patch QuickPatch) (item QuickEntry, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "quick_entry.update", func(u *undo.Unit) error {
		item, err = getQuick(ctx, u, a, id)
		if err != nil {
			return err
		}
		patch.Name.Apply(&item.Name)
		patch.Amount.Apply(&item.Amount)
		patch.CategoryID.ApplyNullable(&item.CategoryID)
		patch.WalletID.ApplyNullable(&item.WalletID)
		item.Name = strings.TrimSpace(item.Name)
		if err := checkQuick(ctx, u, &item); err != nil {
			return err
		}
		if err := u.Track(ctx, "quick_entries", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE quick_entries SET name = $3, amount = $4, category_id = $5, wallet_id = $6, updated_at = now()
			WHERE user_id = $1 AND id = $2`, a.UserID, id, item.Name, item.Amount, item.CategoryID, item.WalletID); err != nil {
			return fmt.Errorf("update quick entry: %w", err)
		}
		item, err = getQuick(ctx, u, a, id)
		return err
	})
	return item, undoID, err
}

// DeleteQuick removes a quick entry. Transactions it recorded stay.
func (s *Service) DeleteQuick(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "quick_entry.delete", func(u *undo.Unit) error {
		if err := u.Track(ctx, "quick_entries", id); err != nil {
			return err
		}
		tag, err := u.Exec(ctx, `DELETE FROM quick_entries WHERE user_id = $1 AND id = $2`, a.UserID, id)
		if err != nil {
			return fmt.Errorf("delete quick entry: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return apperr.Missing("The quick entry")
		}
		return nil
	})
}

// pins is the body of PUT /quick-entries/pins.
type pins struct {
	IDs []uuid.UUID `json:"ids"`
}

// SetPins chooses which quick entries show on the overview, in order.
func (s *Service) SetPins(ctx context.Context, a actor.Actor, input pins) ([]QuickEntry, *uuid.UUID, error) {
	if len(input.IDs) > maxPins {
		return nil, nil, apperr.Invalid("ids", "OUT_OF_RANGE")
	}
	undoID, err := s.changes.Run(ctx, a, "quick_entry.pin", func(u *undo.Unit) error {
		all, err := postgres.Column[uuid.UUID](ctx, u, `SELECT id FROM quick_entries WHERE user_id = $1`, a.UserID)
		if err != nil {
			return err
		}
		if err := u.Track(ctx, "quick_entries", all...); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE quick_entries SET pin_position = NULL WHERE user_id = $1`, a.UserID); err != nil {
			return fmt.Errorf("clear pins: %w", err)
		}
		for index, id := range input.IDs {
			tag, err := u.Exec(ctx, `UPDATE quick_entries SET pin_position = $3 WHERE user_id = $1 AND id = $2 AND pin_position IS NULL`,
				a.UserID, id, index+1)
			if err != nil {
				return fmt.Errorf("pin quick entry: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return apperr.Invalid("ids", "NOT_FOUND")
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	items, err := s.ListQuick(ctx, a)
	return items, undoID, err
}

// record is the body of POST /quick-entries/:id/record.
type record struct {
	TransactionID *uuid.UUID `json:"transaction_id"`
}

// RecordQuick turns a quick entry into an expense dated today.
func (s *Service) RecordQuick(ctx context.Context, a actor.Actor, id uuid.UUID, input record) (item Transaction, undoID *uuid.UUID, isNew bool, err error) {
	undoID, err = s.changes.Run(ctx, a, "transaction.create", func(u *undo.Unit) error {
		entry, err := getQuick(ctx, u, a, id)
		if err != nil {
			return err
		}
		item, isNew, err = Insert(ctx, u, New{
			ID: input.TransactionID, Kind: category.Expense, Amount: entry.Amount, Note: entry.Name,
			WalletID: entry.WalletID, CategoryID: entry.CategoryID,
		})
		return err
	})
	return item, undoID, isNew, err
}
