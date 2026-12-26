package undo

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"simo-online/server/internal/apperr"
	"simo-online/server/internal/money"
	"simo-online/server/internal/postgres"
)

// recordedSQL adds up everything a user has recorded, ignoring direction. A rule counts
// for every day a forecast can look ahead, because forecasts multiply it that way.
const recordedSQL = `SELECT
	(SELECT COALESCE(sum(abs(initial_balance)), 0) FROM wallets WHERE user_id = $1)
	+ (SELECT COALESCE(sum(amount), 0) FROM transactions WHERE user_id = $1)
	+ (SELECT COALESCE(sum(amount), 0) FROM wallet_transfers WHERE user_id = $1)
	+ (SELECT COALESCE(sum(abs(delta)), 0) FROM wallet_adjustments WHERE user_id = $1)
	+ (SELECT COALESCE(sum(amount), 0) FROM debt_entries WHERE user_id = $1)
	+ (SELECT COALESCE(sum(amount), 0) FROM goal_entries WHERE user_id = $1)
	+ (SELECT COALESCE(sum(target_amount), 0) FROM goals WHERE user_id = $1)
	+ (SELECT COALESCE(sum(amount), 0) FROM category_limits WHERE user_id = $1)
	+ (SELECT COALESCE(sum(amount), 0) * $3 FROM recurring_rules WHERE user_id = $1 AND is_active)
	<= $2`

// CheckTotals keeps every balance, sum and forecast inside money.Amount.
//
// No figure can be larger than all recorded money added up, so limiting that one number
// limits all of them. Everything that writes money calls it before committing. It returns
// a validation error when the account would hold more than money.MaxTotal.
func CheckTotals(ctx context.Context, q postgres.Querier, userID uuid.UUID) error {
	fits, err := postgres.Scalar[bool](ctx, q, recordedSQL, userID, money.MaxTotal, money.MaxRuns)
	if err != nil {
		return fmt.Errorf("check totals: %w", err)
	}
	if !fits {
		return apperr.Invalid("amount", "TOTAL_TOO_LARGE")
	}
	return nil
}
