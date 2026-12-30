package transaction

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
	"simo/server/internal/undo"
	"simo/server/internal/wallet"
)

// Service implements transaction and quick entry use cases.
type Service struct {
	pool    postgres.Pool
	changes *undo.Manager
}

// NewService creates the transaction service.
func NewService(pool postgres.Pool, changes *undo.Manager) *Service {
	return &Service{pool: pool, changes: changes}
}

// categoryKind maps a transaction kind to the category kind it may reference.
// Refunds always belong to expense categories.
func categoryKind(kind string) string {
	if kind == Refund {
		return category.Expense
	}
	return kind
}

// validate normalizes and checks the fields shared by create and update.
func validate(kind string, amount money.Amount, formula **string, note *string, effectiveMonth *calendar.Month) error {
	*note = strings.TrimSpace(*note)
	if *formula != nil && strings.TrimSpace(**formula) == "" {
		*formula = nil
	}
	var check apperr.Checker
	check.Require(kind == category.Income || kind == category.Expense || kind == Refund, "kind", "INVALID")
	check.Require(effectiveMonth == nil || kind == Refund, "effective_month", "NOT_ALLOWED")
	check.Require(amount > 0 && amount <= money.Max, "amount", "OUT_OF_RANGE")
	check.Text(*note, "note", false, maxNote)
	if *formula != nil {
		check.Text(**formula, "formula", false, 200)
	}
	return check.Err()
}

// Create adds a transaction. Sending the same id and content again returns the
// existing one with isNew false.
func (s *Service) Create(ctx context.Context, a actor.Actor, input New) (item Transaction, undoID *uuid.UUID, isNew bool, err error) {
	undoID, err = s.changes.Run(ctx, a, "transaction.create", func(u *undo.Unit) error {
		item, isNew, err = Insert(ctx, u, input)
		return err
	})
	return item, undoID, isNew, err
}

// CreateMany adds several transactions as one change with one undo.
func (s *Service) CreateMany(ctx context.Context, a actor.Actor, inputs []New) ([]Transaction, *uuid.UUID, error) {
	items := make([]Transaction, 0, len(inputs))
	undoID, err := s.changes.Run(ctx, a, "transaction.create", func(u *undo.Unit) error {
		for _, input := range inputs {
			item, _, err := Insert(ctx, u, input)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		return nil
	})
	return items, undoID, err
}

// Insert adds a transaction inside a larger change, such as running a recurring rule.
func Insert(ctx context.Context, u *undo.Unit, input New) (Transaction, bool, error) {
	a := u.Actor
	if err := validate(input.Kind, input.Amount, &input.Formula, &input.Note, input.EffectiveMonth); err != nil {
		return Transaction{}, false, err
	}
	date := a.Today()
	if input.OccurredOn != nil {
		date = *input.OccurredOn
	}
	effectiveMonth := input.EffectiveMonth
	if input.Kind == Refund && effectiveMonth == nil {
		month := date.Month()
		effectiveMonth = &month
	}
	id := undo.NewID(input.ID)
	existing, err := get(ctx, u, a, id)
	item, isNew, err := undo.Reuse(existing, err,
		existing.Kind == input.Kind && existing.Amount == input.Amount && existing.Note == input.Note &&
			(input.OccurredOn == nil || existing.OccurredOn == date) && (input.WalletID == nil || existing.WalletID == *input.WalletID))
	if err != nil || !isNew {
		return item, false, err
	}
	walletID, err := resolveWallet(ctx, u, input.WalletID)
	if err != nil {
		return Transaction{}, false, err
	}
	if input.CategoryID != nil {
		if err := category.Require(ctx, u, a.UserID, *input.CategoryID, categoryKind(input.Kind)); err != nil {
			return Transaction{}, false, err
		}
	}
	if err := u.Track(ctx, "transactions", id); err != nil {
		return Transaction{}, false, err
	}
	if _, err := u.Exec(ctx, `INSERT INTO transactions (id, user_id, kind, amount, formula, note, wallet_id, category_id, occurred_on, effective_month, recurring_rule_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, a.UserID, input.Kind, input.Amount, input.Formula, input.Note, walletID, input.CategoryID, date, effectiveMonth, input.RecurringRuleID); err != nil {
		return Transaction{}, false, fmt.Errorf("insert transaction: %w", err)
	}
	item, err = get(ctx, u, a, id)
	return item, true, err
}

// resolveWallet checks a chosen wallet or falls back to the default one.
func resolveWallet(ctx context.Context, u *undo.Unit, id *uuid.UUID) (uuid.UUID, error) {
	if id == nil {
		return wallet.Default(ctx, u, u.Actor.UserID)
	}
	return *id, wallet.Require(ctx, u, u.Actor.UserID, *id, "wallet_id")
}

// Update changes the given fields. Switching between income and expense without
// choosing a new category leaves the transaction uncategorized.
func (s *Service) Update(ctx context.Context, a actor.Actor, id uuid.UUID, patch Patch) (item Transaction, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "transaction.update", func(u *undo.Unit) error {
		item, err = get(ctx, u, a, id)
		if err != nil {
			return err
		}
		previous := item
		patch.Kind.Apply(&item.Kind)
		patch.Amount.Apply(&item.Amount)
		patch.Note.Apply(&item.Note)
		patch.WalletID.Apply(&item.WalletID)
		patch.OccurredOn.Apply(&item.OccurredOn)
		patch.CategoryID.ApplyNullable(&item.CategoryID)
		patch.Formula.ApplyNullable(&item.Formula)
		patch.EffectiveMonth.ApplyNullable(&item.EffectiveMonth)
		if categoryKind(item.Kind) != categoryKind(previous.Kind) && !patch.CategoryID.Set {
			item.CategoryID = nil
		}
		if item.Kind != Refund && !patch.EffectiveMonth.Set {
			item.EffectiveMonth = nil
		}
		if item.Kind == Refund {
			if item.EffectiveMonth == nil {
				month := item.OccurredOn.Month()
				item.EffectiveMonth = &month
			} else if item.OccurredOn != previous.OccurredOn && !patch.EffectiveMonth.Set &&
				previous.EffectiveMonth != nil && *previous.EffectiveMonth == previous.OccurredOn.Month() {
				month := item.OccurredOn.Month()
				item.EffectiveMonth = &month
			}
		}
		// A formula that no longer produces the amount would mislead.
		if item.Amount != previous.Amount && !patch.Formula.Set {
			item.Formula = nil
		}
		if err := validate(item.Kind, item.Amount, &item.Formula, &item.Note, item.EffectiveMonth); err != nil {
			return err
		}
		if item.WalletID != previous.WalletID {
			if err := wallet.Require(ctx, u, a.UserID, item.WalletID, "wallet_id"); err != nil {
				return err
			}
		}
		if item.CategoryID != nil {
			if err := category.Require(ctx, u, a.UserID, *item.CategoryID, categoryKind(item.Kind)); err != nil {
				return err
			}
		}
		if err := u.Track(ctx, "transactions", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE transactions SET kind = $3, amount = $4, formula = $5, note = $6, wallet_id = $7,
			category_id = $8, occurred_on = $9, effective_month = $10, updated_at = now() WHERE user_id = $1 AND id = $2`,
			a.UserID, id, item.Kind, item.Amount, item.Formula, item.Note, item.WalletID, item.CategoryID, item.OccurredOn, item.EffectiveMonth); err != nil {
			return fmt.Errorf("update transaction: %w", err)
		}
		item, err = get(ctx, u, a, id)
		return err
	})
	return item, undoID, err
}

// Delete removes one transaction.
func (s *Service) Delete(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.delete(ctx, a, []uuid.UUID{id}, false)
}

// selection is what a bulk change applies to: rows of the transaction list, which mixes
// two tables.
type selection struct{ entries, transfers []uuid.UUID }

// prepareBulk checks the ids and remembers the rows. All must exist, so a bulk change
// never applies to only part of a selection.
func prepareBulk(ctx context.Context, u *undo.Unit, ids []uuid.UUID) (selection, error) {
	unique := slices.Clone(ids)
	slices.SortFunc(unique, func(x, y uuid.UUID) int { return strings.Compare(x.String(), y.String()) })
	unique = slices.Compact(unique)
	if len(unique) == 0 || len(unique) > maxBulk {
		return selection{}, apperr.Invalid("ids", "OUT_OF_RANGE")
	}
	var found selection
	for table, target := range map[string]*[]uuid.UUID{"transactions": &found.entries, "wallet_transfers": &found.transfers} {
		rows, err := postgres.Column[uuid.UUID](ctx, u, `SELECT id FROM `+table+` WHERE user_id = $1 AND id = ANY($2)`, u.Actor.UserID, unique)
		if err != nil {
			return selection{}, err
		}
		if err := u.Track(ctx, table, rows...); err != nil {
			return selection{}, err
		}
		*target = rows
	}
	if len(found.entries)+len(found.transfers) != len(unique) {
		return selection{}, apperr.Missing("A transaction")
	}
	return found, nil
}

// DeleteMany removes every given transaction and transfer, or none.
func (s *Service) DeleteMany(ctx context.Context, a actor.Actor, ids []uuid.UUID) (*uuid.UUID, error) {
	return s.delete(ctx, a, ids, true)
}

// delete removes rows of the transaction list. Without transfers, one counts as missing.
func (s *Service) delete(ctx context.Context, a actor.Actor, ids []uuid.UUID, transfers bool) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "transaction.delete", func(u *undo.Unit) error {
		found, err := prepareBulk(ctx, u, ids)
		if err != nil {
			return err
		}
		if len(found.transfers) > 0 && !transfers {
			return apperr.Missing("The transaction")
		}
		if _, err := u.Exec(ctx, `DELETE FROM transactions WHERE user_id = $1 AND id = ANY($2)`, a.UserID, found.entries); err != nil {
			return fmt.Errorf("delete transactions: %w", err)
		}
		if _, err := u.Exec(ctx, `DELETE FROM wallet_transfers WHERE user_id = $1 AND id = ANY($2)`, a.UserID, found.transfers); err != nil {
			return fmt.Errorf("delete transfers: %w", err)
		}
		return nil
	})
}

// UpdateMany applies the same change to every given transaction, or to none. It
// returns how many were changed. A transfer has two wallets and no category, so only its
// date can change this way.
func (s *Service) UpdateMany(ctx context.Context, a actor.Actor, input BulkUpdate) (int, *uuid.UUID, error) {
	set := input.Set
	if set.WalletID.Value == nil && !set.CategoryID.Set && set.OccurredOn.Value == nil {
		return 0, nil, apperr.Invalid("set", "REQUIRED")
	}
	var count int
	undoID, err := s.changes.Run(ctx, a, "transaction.update", func(u *undo.Unit) error {
		found, err := prepareBulk(ctx, u, input.IDs)
		if err != nil {
			return err
		}
		if len(found.transfers) > 0 && (set.WalletID.Value != nil || set.CategoryID.Set) {
			return apperr.Invalid("ids", "NOT_ALLOWED")
		}
		ids := found.entries
		count = len(ids) + len(found.transfers)
		if set.WalletID.Value != nil {
			if err := wallet.Require(ctx, u, a.UserID, *set.WalletID.Value, "wallet_id"); err != nil {
				return err
			}
		}
		if set.CategoryID.Value != nil {
			kinds, err := postgres.Column[string](ctx, u, `SELECT DISTINCT kind FROM transactions WHERE id = ANY($1)`, ids)
			if err != nil {
				return err
			}
			for _, kind := range kinds {
				if err := category.Require(ctx, u, a.UserID, *set.CategoryID.Value, categoryKind(kind)); err != nil {
					return err
				}
			}
		}
		var date *calendar.Date
		if set.OccurredOn.Value != nil {
			date = set.OccurredOn.Value
		}
		if _, err := u.Exec(ctx, `UPDATE transactions SET wallet_id = COALESCE($3, wallet_id),
			category_id = CASE WHEN $4 THEN $5 ELSE category_id END, occurred_on = COALESCE($6::date, occurred_on), updated_at = now()
			WHERE user_id = $1 AND id = ANY($2)`,
			a.UserID, ids, set.WalletID.Value, set.CategoryID.Set, set.CategoryID.Value, date); err != nil {
			return fmt.Errorf("update transactions: %w", err)
		}
		if _, err := u.Exec(ctx, `UPDATE wallet_transfers SET occurred_on = COALESCE($3::date, occurred_on), updated_at = now()
			WHERE user_id = $1 AND id = ANY($2)`, a.UserID, found.transfers, date); err != nil {
			return fmt.Errorf("update transfers: %w", err)
		}
		return nil
	})
	return count, undoID, err
}
