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
	"simo-online/server/internal/money"
	"simo-online/server/internal/opt"
	"simo-online/server/internal/postgres"
	"simo-online/server/internal/undo"
)

const maxNote = 500

// Transfer moves money between two wallets. It is never income or spending.
type Transfer struct {
	ID             uuid.UUID     `json:"id"`
	FromWalletID   uuid.UUID     `json:"from_wallet_id"`
	FromWalletName string        `json:"from_wallet_name"`
	ToWalletID     uuid.UUID     `json:"to_wallet_id"`
	ToWalletName   string        `json:"to_wallet_name"`
	Amount         money.Amount  `json:"amount"`
	Note           string        `json:"note"`
	OccurredOn     calendar.Date `json:"occurred_on"`
	CreatedAt      time.Time     `json:"created_at"`
}

// NewTransfer is the input of CreateTransfer.
type NewTransfer struct {
	ID            *uuid.UUID     `json:"id"`
	FromWalletID  uuid.UUID      `json:"from_wallet_id"`
	ToWalletID    uuid.UUID      `json:"to_wallet_id"`
	Amount        money.Amount   `json:"amount"`
	Note          string         `json:"note"`
	OccurredOn    *calendar.Date `json:"occurred_on"`
	AllowNegative bool           `json:"allow_negative"`
}

// TransferPatch is a partial update of a transfer.
type TransferPatch struct {
	FromWalletID  opt.Field[uuid.UUID]     `json:"from_wallet_id"`
	ToWalletID    opt.Field[uuid.UUID]     `json:"to_wallet_id"`
	Amount        opt.Field[money.Amount]  `json:"amount"`
	Note          opt.Field[string]        `json:"note"`
	OccurredOn    opt.Field[calendar.Date] `json:"occurred_on"`
	AllowNegative bool                     `json:"allow_negative"`
}

// Adjustment closes the gap between the app and the money actually counted.
type Adjustment struct {
	ID            uuid.UUID     `json:"id"`
	WalletID      uuid.UUID     `json:"wallet_id"`
	WalletName    string        `json:"wallet_name"`
	ActualBalance money.Amount  `json:"actual_balance"`
	Delta         money.Amount  `json:"delta"`
	Note          string        `json:"note"`
	OccurredOn    calendar.Date `json:"occurred_on"`
	CreatedAt     time.Time     `json:"created_at"`
}

// NewAdjustment is the input of Adjust. ExpectedBalance is what the user saw.
type NewAdjustment struct {
	ID              *uuid.UUID     `json:"id"`
	WalletID        uuid.UUID      `json:"wallet_id"`
	ActualBalance   money.Amount   `json:"actual_balance"`
	ExpectedBalance *money.Amount  `json:"expected_balance"`
	Note            string         `json:"note"`
	OccurredOn      *calendar.Date `json:"occurred_on"`
}

// AdjustmentPatch is a partial update of an adjustment.
type AdjustmentPatch struct {
	Delta      opt.Field[money.Amount]  `json:"delta"`
	Note       opt.Field[string]        `json:"note"`
	OccurredOn opt.Field[calendar.Date] `json:"occurred_on"`
}

const transferSQL = `SELECT t.id, t.from_wallet_id, f.name AS from_wallet_name, t.to_wallet_id, d.name AS to_wallet_name,
	t.amount, t.note, t.occurred_on, t.created_at
	FROM wallet_transfers t JOIN wallets f ON f.id = t.from_wallet_id JOIN wallets d ON d.id = t.to_wallet_id
	WHERE t.user_id = $1`

const adjustmentSQL = `SELECT x.id, x.wallet_id, w.name AS wallet_name, x.actual_balance, x.delta, x.note, x.occurred_on, x.created_at
	FROM wallet_adjustments x JOIN wallets w ON w.id = x.wallet_id WHERE x.user_id = $1`

// GetTransfer returns one transfer.
func (s *Service) GetTransfer(ctx context.Context, a actor.Actor, id uuid.UUID) (Transfer, error) {
	return getTransfer(ctx, s.pool, a, id)
}

func getTransfer(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Transfer, error) {
	item, err := postgres.One[Transfer](ctx, q, transferSQL+` AND t.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The transfer")
	}
	return item, err
}

// checkTransfer validates the fields shared by create and update.
func checkTransfer(from, to uuid.UUID, amount money.Amount, note string) error {
	var check apperr.Checker
	check.Require(amount > 0 && amount <= money.Max, "amount", "OUT_OF_RANGE")
	check.Require(from != to, "to_wallet_id", "SAME_WALLET")
	check.Text(note, "note", false, maxNote)
	return check.Err()
}

// CreateTransfer moves money. When the source wallet would go below zero it returns
// WALLET_WOULD_BE_NEGATIVE unless the user already agreed.
func (s *Service) CreateTransfer(ctx context.Context, a actor.Actor, input NewTransfer) (item Transfer, undoID *uuid.UUID, isNew bool, err error) {
	input.Note = strings.TrimSpace(input.Note)
	date := a.Today()
	if input.OccurredOn != nil {
		date = *input.OccurredOn
	}
	if err := checkTransfer(input.FromWalletID, input.ToWalletID, input.Amount, input.Note); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "transfer.create", func(u *undo.Unit) error {
		existing, err := getTransfer(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err,
			existing.FromWalletID == input.FromWalletID && existing.ToWalletID == input.ToWalletID && existing.Amount == input.Amount)
		if err != nil || !isNew {
			return err
		}
		if err := Require(ctx, u, a.UserID, input.FromWalletID, "from_wallet_id"); err != nil {
			return err
		}
		if err := Require(ctx, u, a.UserID, input.ToWalletID, "to_wallet_id"); err != nil {
			return err
		}
		if !input.AllowNegative {
			if err := requireMoney(ctx, u, input.FromWalletID, input.Amount); err != nil {
				return err
			}
		}
		if err := u.Track(ctx, "wallet_transfers", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO wallet_transfers (id, user_id, from_wallet_id, to_wallet_id, amount, note, occurred_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, a.UserID, input.FromWalletID, input.ToWalletID, input.Amount, input.Note, date); err != nil {
			return fmt.Errorf("insert transfer: %w", err)
		}
		item, err = getTransfer(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// requireMoney refuses to take more out of a wallet than it holds.
func requireMoney(ctx context.Context, u *undo.Unit, id uuid.UUID, amount money.Amount) error {
	available, err := balance(ctx, u, u.Actor.UserID, id)
	if err != nil {
		return err
	}
	if available < amount {
		return apperr.New(apperr.WalletNegative, "The wallet does not have enough money.")
	}
	return nil
}

// UpdateTransfer changes the given fields. Like CreateTransfer it returns
// WALLET_WOULD_BE_NEGATIVE when the change would leave the source wallet below zero.
func (s *Service) UpdateTransfer(ctx context.Context, a actor.Actor, id uuid.UUID, patch TransferPatch) (item Transfer, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "transfer.update", func(u *undo.Unit) error {
		item, err = getTransfer(ctx, u, a, id)
		if err != nil {
			return err
		}
		previous := item
		patch.FromWalletID.Apply(&item.FromWalletID)
		patch.ToWalletID.Apply(&item.ToWalletID)
		patch.Amount.Apply(&item.Amount)
		patch.Note.Apply(&item.Note)
		patch.OccurredOn.Apply(&item.OccurredOn)
		item.Note = strings.TrimSpace(item.Note)
		if err := checkTransfer(item.FromWalletID, item.ToWalletID, item.Amount, item.Note); err != nil {
			return err
		}
		// An archived wallet may stay on an old transfer but cannot be chosen again.
		if item.FromWalletID != previous.FromWalletID {
			if err := Require(ctx, u, a.UserID, item.FromWalletID, "from_wallet_id"); err != nil {
				return err
			}
		}
		if item.ToWalletID != previous.ToWalletID {
			if err := Require(ctx, u, a.UserID, item.ToWalletID, "to_wallet_id"); err != nil {
				return err
			}
		}
		if err := u.Track(ctx, "wallet_transfers", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE wallet_transfers SET from_wallet_id = $3, to_wallet_id = $4, amount = $5, note = $6,
			occurred_on = $7, updated_at = now() WHERE user_id = $1 AND id = $2`,
			a.UserID, id, item.FromWalletID, item.ToWalletID, item.Amount, item.Note, item.OccurredOn); err != nil {
			return fmt.Errorf("update transfer: %w", err)
		}
		// The balance already contains the new transfer here, so nothing more may be missing.
		takesMore := item.FromWalletID != previous.FromWalletID || item.Amount > previous.Amount
		if takesMore && !patch.AllowNegative {
			if err := requireMoney(ctx, u, item.FromWalletID, 0); err != nil {
				return err
			}
		}
		item, err = getTransfer(ctx, u, a, id)
		return err
	})
	return item, undoID, err
}

// DeleteTransfer removes a transfer; both balances follow.
func (s *Service) DeleteTransfer(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.remove(ctx, a, "transfer.delete", "wallet_transfers", "The transfer", id)
}

// DeleteAdjustment removes an adjustment; the balance follows.
func (s *Service) DeleteAdjustment(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.remove(ctx, a, "adjustment.delete", "wallet_adjustments", "The adjustment", id)
}

// remove deletes one row of a table named by this package.
func (s *Service) remove(ctx context.Context, a actor.Actor, operation, table, what string, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, operation, func(u *undo.Unit) error {
		if err := u.Track(ctx, table, id); err != nil {
			return err
		}
		tag, err := u.Exec(ctx, `DELETE FROM `+table+` WHERE user_id = $1 AND id = $2`, a.UserID, id)
		if err != nil {
			return fmt.Errorf("%s: %w", operation, err)
		}
		if tag.RowsAffected() == 0 {
			return apperr.Missing(what)
		}
		return nil
	})
}

// GetAdjustment returns one adjustment.
func (s *Service) GetAdjustment(ctx context.Context, a actor.Actor, id uuid.UUID) (Adjustment, error) {
	return getAdjustment(ctx, s.pool, a, id)
}

func getAdjustment(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Adjustment, error) {
	item, err := postgres.One[Adjustment](ctx, q, adjustmentSQL+` AND x.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The adjustment")
	}
	return item, err
}

// Adjust records the difference between the computed balance and the counted one.
// The initial balance is never touched, so the correction stays visible.
func (s *Service) Adjust(ctx context.Context, a actor.Actor, input NewAdjustment) (item Adjustment, undoID *uuid.UUID, isNew bool, err error) {
	input.Note = strings.TrimSpace(input.Note)
	date := a.Today()
	if input.OccurredOn != nil {
		date = *input.OccurredOn
	}
	var check apperr.Checker
	check.Require(input.ActualBalance.Abs() <= money.MaxBalance, "actual_balance", "OUT_OF_RANGE")
	check.Text(input.Note, "note", false, maxNote)
	if err := check.Err(); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "adjustment.create", func(u *undo.Unit) error {
		existing, err := getAdjustment(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err,
			existing.WalletID == input.WalletID && existing.ActualBalance == input.ActualBalance)
		if err != nil || !isNew {
			return err
		}
		if err := Require(ctx, u, a.UserID, input.WalletID, "wallet_id"); err != nil {
			return err
		}
		current, err := balance(ctx, u, a.UserID, input.WalletID)
		if err != nil {
			return err
		}
		if input.ExpectedBalance != nil && *input.ExpectedBalance != current {
			return apperr.Invalid("expected_balance", "BALANCE_CHANGED")
		}
		if current == input.ActualBalance {
			return apperr.Invalid("actual_balance", "NO_DIFFERENCE")
		}
		if err := u.Track(ctx, "wallet_adjustments", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO wallet_adjustments (id, user_id, wallet_id, actual_balance, delta, note, occurred_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, a.UserID, input.WalletID, input.ActualBalance, input.ActualBalance-current, input.Note, date); err != nil {
			return fmt.Errorf("insert adjustment: %w", err)
		}
		item, err = getAdjustment(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// UpdateAdjustment corrects a past adjustment. Changing the difference moves the
// counted balance by the same amount.
func (s *Service) UpdateAdjustment(ctx context.Context, a actor.Actor, id uuid.UUID, patch AdjustmentPatch) (item Adjustment, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "adjustment.update", func(u *undo.Unit) error {
		item, err = getAdjustment(ctx, u, a, id)
		if err != nil {
			return err
		}
		previous := item.Delta
		patch.Delta.Apply(&item.Delta)
		patch.Note.Apply(&item.Note)
		patch.OccurredOn.Apply(&item.OccurredOn)
		item.Note = strings.TrimSpace(item.Note)
		item.ActualBalance += item.Delta - previous
		var check apperr.Checker
		check.Require(item.Delta != 0 && item.Delta.Abs() <= money.MaxTotal && item.ActualBalance.Abs() <= money.MaxBalance, "delta", "OUT_OF_RANGE")
		check.Text(item.Note, "note", false, maxNote)
		if err := check.Err(); err != nil {
			return err
		}
		if err := u.Track(ctx, "wallet_adjustments", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE wallet_adjustments SET delta = $3, actual_balance = $4, note = $5, occurred_on = $6, updated_at = now()
			WHERE user_id = $1 AND id = $2`, a.UserID, id, item.Delta, item.ActualBalance, item.Note, item.OccurredOn); err != nil {
			return fmt.Errorf("update adjustment: %w", err)
		}
		return nil
	})
	return item, undoID, err
}
