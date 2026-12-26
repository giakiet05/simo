package legacy

import (
	"context"
	"time"

	"github.com/google/uuid"

	"simo-online/server/internal/calendar"
	"simo-online/server/internal/money"
	"simo-online/server/internal/postgres"
)

// Rows of the old database, already limited to what still exists there. Old instants
// become calendar days in the time zone given to the queries.
type (
	oldUser struct {
		ID        uuid.UUID
		GoogleID  *string
		Email     string
		Name      string
		Avatar    *string
		Currency  string
		Language  string
		Theme     string
		CreatedAt time.Time
	}
	oldWallet struct {
		ID        uuid.UUID
		Name      string
		Icon      string
		Color     string
		Initial   money.Amount
		IsDefault bool
		Excluded  bool
		Priority  int
		CreatedAt time.Time
		Balance   money.Amount
	}
	oldCategory struct {
		ID        string
		Kind      string
		Name      string
		Icon      string
		Color     string
		Limit     money.Amount
		CreatedAt time.Time
	}
	oldLimit struct {
		CategoryID string
		Year       int
		Month      int
		Amount     money.Amount
	}
	oldRule struct {
		ID         uuid.UUID
		CategoryID *string
		WalletID   *uuid.UUID
		Name       string
		Amount     money.Amount
		Kind       string
		Frequency  string
		Every      int
		DayOfWeek  *int
		DaysOfWeek string
		DayOfMonth *int
		NextRun    calendar.Date
		IsActive   bool
		CreatedAt  time.Time
	}
	oldTransaction struct {
		ID         uuid.UUID
		WalletID   *uuid.UUID
		CategoryID *string
		RuleID     *uuid.UUID
		Amount     money.Amount
		Formula    *string
		Note       string
		Kind       string
		Day        calendar.Date
		CreatedAt  time.Time
	}
	oldTransfer struct {
		ID        uuid.UUID
		FromID    uuid.UUID
		ToID      uuid.UUID
		Amount    money.Amount
		Fee       money.Amount
		Note      string
		Day       calendar.Date
		CreatedAt time.Time
	}
	oldLoan struct {
		ID        uuid.UUID
		Name      string
		Kind      string
		Remaining money.Amount
		Day       calendar.Date
		CreatedAt time.Time
	}
	oldLoanEntry struct {
		ID        uuid.UUID
		LoanID    uuid.UUID
		Amount    money.Amount
		Kind      string
		Note      string
		Day       calendar.Date
		CreatedAt time.Time
	}
	oldGoal struct {
		ID         uuid.UUID
		Name       string
		Target     money.Amount
		Saved      money.Amount
		TargetDate *calendar.Date
		Icon       string
		Color      string
		Note       string
		Day        calendar.Date
		CreatedAt  time.Time
	}
	oldGoalEntry struct {
		ID        uuid.UUID
		GoalID    uuid.UUID
		Amount    money.Amount
		Kind      string
		Note      string
		Day       calendar.Date
		CreatedAt time.Time
	}
)

const usersSQL = `
SELECT u.id, u.google_id, u.email, COALESCE(u.display_name, '') AS name, u.avatar_url AS avatar,
       COALESCE(s.currency, 'VND') AS currency, COALESCE(s.language, 'vi') AS language,
       COALESCE(s.theme_mode, 'system') AS theme, u.created_at
FROM users u LEFT JOIN user_settings s ON s.user_id = u.id
WHERE $1 = '' OR lower(u.email) = lower($1)
ORDER BY u.created_at`

// The balance is what the old app shows: loans are ordinary transactions there and
// goals never touched a wallet.
const walletsSQL = `
SELECT w.id, w.name, w.icon, w.color, w.initial_balance AS initial, w.is_default, w.exclude_from_total AS excluded,
       w.priority, w.client_created_at AS created_at,
       w.initial_balance
       + COALESCE((SELECT sum(CASE t.type WHEN 'income' THEN t.amount ELSE -t.amount END) FROM transactions t
                   WHERE t.wallet_id = w.id AND t.deleted_at IS NULL), 0)
       + COALESCE((SELECT sum(x.amount) FROM wallet_transfers x
                   WHERE x.destination_wallet_id = w.id AND x.deleted_at IS NULL), 0)
       - COALESCE((SELECT sum(x.amount + x.fee) FROM wallet_transfers x
                   WHERE x.source_wallet_id = w.id AND x.deleted_at IS NULL), 0) AS balance
FROM wallets w WHERE w.user_id = $1 AND w.deleted_at IS NULL
ORDER BY w.is_default DESC, w.priority, w.client_created_at`

const categoriesSQL = `
SELECT id, type AS kind, name, COALESCE(icon, '') AS icon, COALESCE(color, '') AS color,
       COALESCE(budget_limit, 0) AS "limit", client_created_at AS created_at
FROM categories WHERE user_id = $1 AND deleted_at IS NULL AND id NOT LIKE 'sys_loan%' AND type IN ('income', 'expense')
ORDER BY client_created_at, id`

const limitsSQL = `
SELECT category_id, year, month, amount FROM category_monthly_budgets
WHERE user_id = $1 AND deleted_at IS NULL ORDER BY category_id, year, month`

const rulesSQL = `
SELECT id, category_id, wallet_id, name, amount, type AS kind, frequency, interval AS every, day_of_week,
       COALESCE(days_of_week, '') AS days_of_week, day_of_month, (next_run AT TIME ZONE $2)::date AS next_run,
       is_active, client_created_at AS created_at
FROM recurring_configs WHERE user_id = $1 AND deleted_at IS NULL ORDER BY client_created_at, id`

const transactionsSQL = `
SELECT id, wallet_id, category_id, recurring_config_id AS rule_id, amount, NULLIF(btrim(formula), '') AS formula,
       COALESCE(note, '') AS note, type AS kind, transaction_date AS day, client_created_at AS created_at
FROM transactions WHERE user_id = $1 AND deleted_at IS NULL ORDER BY transaction_date, client_created_at, id`

const transfersSQL = `
SELECT id, source_wallet_id AS from_id, destination_wallet_id AS to_id, amount, fee, COALESCE(note, '') AS note,
       (transfer_date AT TIME ZONE $2)::date AS day, client_created_at AS created_at
FROM wallet_transfers WHERE user_id = $1 AND deleted_at IS NULL ORDER BY transfer_date, id`

const loansSQL = `
SELECT id, contact_name AS name, type AS kind, remaining_amount AS remaining,
       (client_created_at AT TIME ZONE $2)::date AS day, client_created_at AS created_at
FROM loan_contacts WHERE user_id = $1 AND deleted_at IS NULL ORDER BY client_created_at, id`

const loanEntriesSQL = `
SELECT e.id, e.loan_id, e.amount, e.type AS kind, COALESCE(e.note, '') AS note,
       (e.date AT TIME ZONE $2)::date AS day, e.client_created_at AS created_at
FROM loan_transactions e JOIN loan_contacts c ON c.id = e.loan_id
WHERE e.user_id = $1 AND e.deleted_at IS NULL AND c.deleted_at IS NULL ORDER BY e.date, e.client_created_at, e.id`

const goalsSQL = `
SELECT id, name, target_amount AS target, current_amount AS saved, target_date, COALESCE(icon, '') AS icon,
       COALESCE(color, '') AS color, COALESCE(note, '') AS note,
       (client_created_at AT TIME ZONE $2)::date AS day, client_created_at AS created_at
FROM saving_goals WHERE user_id = $1 AND deleted_at IS NULL ORDER BY client_created_at, id`

const goalEntriesSQL = `
SELECT l.id, l.goal_id, l.amount, l.type AS kind, COALESCE(l.note, '') AS note,
       (l.log_date AT TIME ZONE $2)::date AS day, l.client_created_at AS created_at
FROM saving_goal_logs l JOIN saving_goals g ON g.id = l.goal_id
WHERE l.user_id = $1 AND l.deleted_at IS NULL AND g.deleted_at IS NULL ORDER BY l.log_date, l.id`

// oldData is everything one user has in the old database.
type oldData struct {
	wallets      []oldWallet
	categories   []oldCategory
	limits       []oldLimit
	rules        []oldRule
	transactions []oldTransaction
	transfers    []oldTransfer
	loans        []oldLoan
	loanEntries  []oldLoanEntry
	goals        []oldGoal
	goalEntries  []oldGoalEntry
}

// read loads the data of one user.
func read(ctx context.Context, q postgres.Querier, userID uuid.UUID, timezone string) (oldData, error) {
	var data oldData
	steps := []func() error{
		func() (err error) { data.wallets, err = postgres.All[oldWallet](ctx, q, walletsSQL, userID); return },
		func() (err error) {
			data.categories, err = postgres.All[oldCategory](ctx, q, categoriesSQL, userID)
			return
		},
		func() (err error) { data.limits, err = postgres.All[oldLimit](ctx, q, limitsSQL, userID); return },
		func() (err error) {
			data.rules, err = postgres.All[oldRule](ctx, q, rulesSQL, userID, timezone)
			return
		},
		func() (err error) {
			data.transactions, err = postgres.All[oldTransaction](ctx, q, transactionsSQL, userID)
			return
		},
		func() (err error) {
			data.transfers, err = postgres.All[oldTransfer](ctx, q, transfersSQL, userID, timezone)
			return
		},
		func() (err error) {
			data.loans, err = postgres.All[oldLoan](ctx, q, loansSQL, userID, timezone)
			return
		},
		func() (err error) {
			data.loanEntries, err = postgres.All[oldLoanEntry](ctx, q, loanEntriesSQL, userID, timezone)
			return
		},
		func() (err error) {
			data.goals, err = postgres.All[oldGoal](ctx, q, goalsSQL, userID, timezone)
			return
		},
		func() (err error) {
			data.goalEntries, err = postgres.All[oldGoalEntry](ctx, q, goalEntriesSQL, userID, timezone)
			return
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return data, err
		}
	}
	return data, nil
}
