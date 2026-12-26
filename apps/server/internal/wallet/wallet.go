// Package wallet manages wallets, transfers between them and balance adjustments.
package wallet

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/look"
	"simo-online/server/internal/money"
	"simo-online/server/internal/opt"
	"simo-online/server/internal/postgres"
	"simo-online/server/internal/undo"
)

// Wallet is a place that holds money. Balance is always computed from history.
type Wallet struct {
	ID               uuid.UUID    `json:"id"`
	Name             string       `json:"name"`
	Icon             string       `json:"icon"`
	Color            string       `json:"color"`
	InitialBalance   money.Amount `json:"initial_balance"`
	Balance          money.Amount `json:"balance"`
	IsDefault        bool         `json:"is_default"`
	ExcludeFromTotal bool         `json:"exclude_from_total"`
	SortOrder        int          `json:"sort_order"`
	ArchivedAt       *time.Time   `json:"archived_at"`
}

// List is every active wallet with the user's total assets.
type List struct {
	Items       []Wallet     `json:"items"`
	TotalAssets money.Amount `json:"total_assets"`
}

// Detail is a wallet with the money that moved in one month.
type Detail struct {
	Wallet
	Month   calendar.Month `json:"month"`
	Inflow  money.Amount   `json:"inflow"`
	Outflow money.Amount   `json:"outflow"`
}

// NewWallet is the input of Create.
type NewWallet struct {
	ID               *uuid.UUID   `json:"id"`
	Name             string       `json:"name"`
	Icon             string       `json:"icon"`
	Color            string       `json:"color"`
	InitialBalance   money.Amount `json:"initial_balance"`
	IsDefault        bool         `json:"is_default"`
	ExcludeFromTotal bool         `json:"exclude_from_total"`
}

// Patch is a partial update of a wallet.
type Patch struct {
	Name             opt.Field[string]       `json:"name"`
	Icon             opt.Field[string]       `json:"icon"`
	Color            opt.Field[string]       `json:"color"`
	InitialBalance   opt.Field[money.Amount] `json:"initial_balance"`
	IsDefault        opt.Field[bool]         `json:"is_default"`
	ExcludeFromTotal opt.Field[bool]         `json:"exclude_from_total"`
	SortOrder        opt.Field[int]          `json:"sort_order"`
}

// Service implements wallet use cases.
type Service struct {
	pool    postgres.Pool
	changes *undo.Manager
}

// NewService creates the wallet service.
func NewService(pool postgres.Pool, changes *undo.Manager) *Service {
	return &Service{pool: pool, changes: changes}
}

const selectSQL = `SELECT w.id, w.name, w.icon, w.color, w.initial_balance, b.balance, w.is_default,
	w.exclude_from_total, w.sort_order, w.archived_at
	FROM wallets w JOIN wallet_balances b ON b.wallet_id = w.id WHERE w.user_id = $1`

// Require checks that a wallet exists for the user and is not archived.
func Require(ctx context.Context, q postgres.Querier, userID, id uuid.UUID, field string) error {
	active, err := postgres.Scalar[bool](ctx, q, `SELECT archived_at IS NULL FROM wallets WHERE user_id = $1 AND id = $2`, userID, id)
	if postgres.NotFound(err) {
		return apperr.Invalid(field, "NOT_FOUND")
	}
	if err != nil {
		return err
	}
	if !active {
		return apperr.Invalid(field, "ARCHIVED")
	}
	return nil
}

// Default returns the user's default wallet, or a validation error when they have none.
func Default(ctx context.Context, q postgres.Querier, userID uuid.UUID) (uuid.UUID, error) {
	id, err := postgres.Scalar[uuid.UUID](ctx, q, `SELECT id FROM wallets WHERE user_id = $1 AND is_default`, userID)
	if postgres.NotFound(err) {
		return id, apperr.Invalid("wallet_id", "NO_WALLET")
	}
	return id, err
}

// Choose checks a chosen wallet or picks the default one. It returns nil only when the
// user has no wallet at all.
func Choose(ctx context.Context, q postgres.Querier, userID uuid.UUID, id *uuid.UUID) (*uuid.UUID, error) {
	if id != nil {
		return id, Require(ctx, q, userID, *id, "wallet_id")
	}
	found, err := postgres.Scalar[uuid.UUID](ctx, q, `SELECT id FROM wallets WHERE user_id = $1 AND is_default`, userID)
	if postgres.NotFound(err) {
		return nil, nil //nolint:nilnil // having no wallet is an answer, not an error
	}
	if err != nil {
		return nil, err
	}
	return &found, nil
}

// List returns active wallets, the default one first.
func (s *Service) List(ctx context.Context, a actor.Actor) (List, error) {
	items, err := postgres.All[Wallet](ctx, s.pool,
		selectSQL+` AND w.archived_at IS NULL ORDER BY w.is_default DESC, w.sort_order, w.created_at`, a.UserID)
	return List{Items: items, TotalAssets: totalAssets(items)}, err
}

// totalAssets is the only definition of the user's total: every wallet that counts.
// Money saved for goals is still in those wallets, so it is not added again.
func totalAssets(items []Wallet) money.Amount {
	total := money.Amount(0)
	for _, item := range items {
		if !item.ExcludeFromTotal {
			total += item.Balance
		}
	}
	return total
}

func get(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Wallet, error) {
	item, err := postgres.One[Wallet](ctx, q, selectSQL+` AND w.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The wallet")
	}
	return item, err
}

// Get returns a wallet, archived or not, with its flows in a month.
func (s *Service) Get(ctx context.Context, a actor.Actor, id uuid.UUID, month calendar.Month) (Detail, error) {
	item, err := get(ctx, s.pool, a, id)
	if err != nil {
		return Detail{}, err
	}
	type flows struct{ Inflow, Outflow money.Amount }
	sums, err := postgres.One[flows](ctx, s.pool, `SELECT
		COALESCE(sum(delta) FILTER (WHERE delta > 0), 0) AS inflow, COALESCE(-sum(delta) FILTER (WHERE delta < 0), 0) AS outflow
		FROM wallet_movements WHERE user_id = $1 AND wallet_id = $2 AND occurred_on BETWEEN $3 AND $4`,
		a.UserID, id, month.First(), month.Last())
	return Detail{Wallet: item, Month: month, Inflow: sums.Inflow, Outflow: sums.Outflow}, err
}

// Create adds a wallet. The first one always becomes the default.
func (s *Service) Create(ctx context.Context, a actor.Actor, input NewWallet) (item Wallet, undoID *uuid.UUID, isNew bool, err error) {
	input.Name = strings.TrimSpace(input.Name)
	var check apperr.Checker
	check.Text(input.Name, "name", true, 60)
	look.Check(&check, input.Icon, input.Color)
	check.Require(input.InitialBalance.Abs() <= money.MaxBalance, "initial_balance", "OUT_OF_RANGE")
	if err := check.Err(); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "wallet.create", func(u *undo.Unit) error {
		existing, err := get(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err,
			existing.Name == input.Name && existing.InitialBalance == input.InitialBalance)
		if err != nil || !isNew {
			return err
		}
		hasDefault, err := postgres.Scalar[bool](ctx, u, `SELECT EXISTS (SELECT 1 FROM wallets WHERE user_id = $1 AND is_default)`, a.UserID)
		if err != nil {
			return err
		}
		if err := u.Track(ctx, "wallets", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO wallets (id, user_id, name, icon, color, initial_balance, exclude_from_total, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7, (SELECT COALESCE(max(sort_order), -1) + 1 FROM wallets WHERE user_id = $2))`,
			id, a.UserID, input.Name, input.Icon, input.Color, input.InitialBalance, input.ExcludeFromTotal); err != nil {
			return fmt.Errorf("insert wallet: %w", err)
		}
		if input.IsDefault || !hasDefault {
			if err := makeDefault(ctx, u, id); err != nil {
				return err
			}
		}
		item, err = get(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// makeDefault moves the default flag to a wallet.
func makeDefault(ctx context.Context, u *undo.Unit, id uuid.UUID) error {
	previous, err := postgres.Column[uuid.UUID](ctx, u, `SELECT id FROM wallets WHERE user_id = $1 AND is_default AND id <> $2`, u.Actor.UserID, id)
	if err != nil {
		return err
	}
	if err := u.Track(ctx, "wallets", append(previous, id)...); err != nil {
		return err
	}
	if _, err := u.Exec(ctx, `UPDATE wallets SET is_default = FALSE, updated_at = now() WHERE id = ANY($1)`, previous); err != nil {
		return fmt.Errorf("clear default wallet: %w", err)
	}
	if _, err := u.Exec(ctx, `UPDATE wallets SET is_default = TRUE, updated_at = now() WHERE id = $1 AND NOT is_default`, id); err != nil {
		return fmt.Errorf("set default wallet: %w", err)
	}
	return nil
}

// Update changes the given fields of an active wallet.
func (s *Service) Update(ctx context.Context, a actor.Actor, id uuid.UUID, patch Patch) (item Wallet, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "wallet.update", func(u *undo.Unit) error {
		item, err = get(ctx, u, a, id)
		if err != nil {
			return err
		}
		if item.ArchivedAt != nil {
			return apperr.Missing("The wallet")
		}
		var check apperr.Checker
		// Another wallet must take over; a user with wallets always has a default one.
		check.Require(!item.IsDefault || patch.IsDefault.Value == nil || *patch.IsDefault.Value, "is_default", "DEFAULT_REQUIRED")
		patch.Name.Apply(&item.Name)
		patch.Icon.Apply(&item.Icon)
		patch.Color.Apply(&item.Color)
		patch.InitialBalance.Apply(&item.InitialBalance)
		patch.ExcludeFromTotal.Apply(&item.ExcludeFromTotal)
		patch.SortOrder.Apply(&item.SortOrder)
		item.Name = strings.TrimSpace(item.Name)
		check.Text(item.Name, "name", true, 60)
		look.Check(&check, item.Icon, item.Color)
		check.Require(item.InitialBalance.Abs() <= money.MaxBalance, "initial_balance", "OUT_OF_RANGE")
		if err := check.Err(); err != nil {
			return err
		}
		if err := u.Track(ctx, "wallets", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE wallets SET name = $3, icon = $4, color = $5, initial_balance = $6,
			exclude_from_total = $7, sort_order = $8, updated_at = now() WHERE user_id = $1 AND id = $2`,
			a.UserID, id, item.Name, item.Icon, item.Color, item.InitialBalance, item.ExcludeFromTotal, item.SortOrder); err != nil {
			return fmt.Errorf("update wallet: %w", err)
		}
		if patch.IsDefault.Value != nil && *patch.IsDefault.Value {
			if err := makeDefault(ctx, u, id); err != nil {
				return err
			}
		}
		item, err = get(ctx, u, a, id)
		return err
	})
	return item, undoID, err
}

// Delete archives a wallet. Its history stays in statistics; recurring rules and
// quick entries that used it move to the default wallet.
func (s *Service) Delete(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "wallet.delete", func(u *undo.Unit) error {
		item, err := get(ctx, u, a, id)
		if err != nil {
			return err
		}
		if item.ArchivedAt != nil {
			return apperr.Missing("The wallet")
		}
		if err := u.Track(ctx, "wallets", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE wallets SET archived_at = now(), is_default = FALSE, updated_at = now() WHERE id = $1`, id); err != nil {
			return fmt.Errorf("archive wallet: %w", err)
		}
		if item.IsDefault {
			if err := promoteNext(ctx, u); err != nil {
				return err
			}
		}
		fallback, err := Choose(ctx, u, a.UserID, nil)
		if err != nil {
			return err
		}
		for _, table := range []string{"recurring_rules", "quick_entries"} {
			if err := u.Relink(ctx, table, "wallet_id", id, fallback); err != nil {
				return err
			}
		}
		return nil
	})
}

// promoteNext makes the first remaining wallet the default. It does nothing when the last
// wallet is gone.
func promoteNext(ctx context.Context, u *undo.Unit) error {
	next, err := postgres.Scalar[uuid.UUID](ctx, u, `SELECT id FROM wallets WHERE user_id = $1 AND archived_at IS NULL
		ORDER BY sort_order, created_at, id LIMIT 1`, u.Actor.UserID)
	if postgres.NotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return makeDefault(ctx, u, next)
}

// balance returns the current balance of a wallet.
func balance(ctx context.Context, q postgres.Querier, userID, id uuid.UUID) (money.Amount, error) {
	return postgres.Scalar[money.Amount](ctx, q, `SELECT balance FROM wallet_balances WHERE user_id = $1 AND wallet_id = $2`, userID, id)
}
