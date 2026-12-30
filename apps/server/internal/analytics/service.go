// Package analytics computes every figure shown on the overview and statistics screens
// and every number the assistant quotes. It never writes and knows nothing about AI.
package analytics

import (
	"context"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/goal"
	"simo/server/internal/money"
	"simo/server/internal/page"
	"simo/server/internal/postgres"
	"simo/server/internal/recurring"
	"simo/server/internal/transaction"
	"simo/server/internal/undo"
	"simo/server/internal/wallet"
)

const (
	recentCount = 5
	trendMonths = 6 // the shortest run of months in a chart
)

// Service answers questions about a user's money.
type Service struct {
	pool         postgres.Pool
	changes      *undo.Manager
	wallets      *wallet.Service
	categories   *category.Service
	transactions *transaction.Service
	rules        *recurring.Service
	goals        *goal.Service
}

// NewService creates the analytics service on top of the modules that own the data.
func NewService(pool postgres.Pool, changes *undo.Manager, wallets *wallet.Service, categories *category.Service,
	transactions *transaction.Service, rules *recurring.Service, goals *goal.Service) *Service {
	return &Service{
		pool: pool, changes: changes, wallets: wallets, categories: categories,
		transactions: transactions, rules: rules, goals: goals,
	}
}

// CategoryTotal is one category's part of a month. The id is nil for money without a
// category.
type CategoryTotal struct {
	CategoryID *uuid.UUID    `json:"category_id"`
	Name       *string       `json:"name"`
	Icon       *string       `json:"icon"`
	Color      *string       `json:"color"`
	Total      money.Amount  `json:"total"`
	Count      int           `json:"count"`
	Share      float64       `json:"share"` // percent of the month's total
	Limit      *money.Amount `json:"limit"`
	Left       *money.Amount `json:"left"`
}

// MonthFlow is the money in and out of one month.
type MonthFlow struct {
	Month   calendar.Month `json:"month"`
	Income  money.Amount   `json:"income"`
	Expense money.Amount   `json:"expense"`
	Net     money.Amount   `json:"net"`
}

// Overview is everything the first screen shows.
type Overview struct {
	Month              calendar.Month            `json:"month"`
	Income             money.Amount              `json:"income"`
	Expense            money.Amount              `json:"expense"`
	Categories         []CategoryTotal           `json:"categories"`
	ExpenseByMonth     []MonthFlow               `json:"expense_by_month"`
	RecentTransactions []transaction.Transaction `json:"recent_transactions"`
	Wallets            []wallet.Wallet           `json:"wallets"`
	TotalAssets        money.Amount              `json:"total_assets"`
	QuickEntries       []transaction.QuickEntry  `json:"quick_entries"`
}

// CategoryStats is the breakdown of one month by category.
type CategoryStats struct {
	Month calendar.Month  `json:"month"`
	Kind  string          `json:"kind"`
	Total money.Amount    `json:"total"`
	Items []CategoryTotal `json:"items"`
}

// CashFlow is every month from the first record to today, oldest first.
type CashFlow struct {
	Months []MonthFlow `json:"months"`
}

// Overview gathers the first screen for a month.
func (s *Service) Overview(ctx context.Context, a actor.Actor, month calendar.Month) (Overview, error) {
	result := Overview{Month: month}
	months, err := s.months(ctx, a, month, month)
	if err != nil {
		return result, err
	}
	// The chart always runs up to today, whichever month is on screen.
	history, err := s.CashFlow(ctx, a)
	if err != nil {
		return result, err
	}
	result.ExpenseByMonth = history.Months
	current := months[0]
	result.Income, result.Expense = current.Income, current.Expense
	stats, err := s.CategoryStats(ctx, a, month, category.Expense)
	if err != nil {
		return result, err
	}
	result.Categories = stats.Items
	from, to := month.First(), month.Last()
	recent, err := s.transactions.List(ctx, a, transaction.Filter{From: &from, To: &to}, page.Request{Limit: recentCount})
	if err != nil {
		return result, err
	}
	result.RecentTransactions = recent.Items
	wallets, err := s.wallets.List(ctx, a)
	if err != nil {
		return result, err
	}
	result.Wallets, result.TotalAssets = wallets.Items, wallets.TotalAssets
	quick, err := s.transactions.ListQuick(ctx, a)
	if err != nil {
		return result, err
	}
	result.QuickEntries = []transaction.QuickEntry{}
	for _, entry := range quick {
		if entry.PinPosition != nil {
			result.QuickEntries = append(result.QuickEntries, entry)
		}
	}
	return result, nil
}

// months returns one row per month from first to last, including empty months.
// Refunds reduce the expense of their effective month rather than the month money returned.
func (s *Service) months(ctx context.Context, a actor.Actor, first, last calendar.Month) ([]MonthFlow, error) {
	return postgres.All[MonthFlow](ctx, s.pool, `SELECT m::date AS month,
		COALESCE(sum(f.amount) FILTER (WHERE f.kind = 'income'), 0) AS income,
		COALESCE(sum(f.amount) FILTER (WHERE f.kind = 'expense'), 0)
			- COALESCE(sum(f.amount) FILTER (WHERE f.kind = 'refund'), 0) AS expense,
		COALESCE(sum(CASE f.kind WHEN 'expense' THEN -f.amount ELSE f.amount END), 0) AS net
		FROM generate_series($2::date::timestamp, $3::date::timestamp, interval '1 month') m
		LEFT JOIN transactions f ON f.user_id = $1 AND (
			(f.kind <> 'refund' AND f.occurred_on >= m::date AND f.occurred_on < (m + interval '1 month')::date)
			OR (f.kind = 'refund' AND COALESCE(f.effective_month, date_trunc('month', f.occurred_on::timestamp)::date) = m::date)
		)
		GROUP BY m ORDER BY m`, a.UserID, first, last)
}

// firstMonth returns the month of the oldest income or expense, or latest when that is earlier.
func (s *Service) firstMonth(ctx context.Context, a actor.Actor, latest calendar.Month) (calendar.Month, error) {
	oldest, err := postgres.Scalar[*calendar.Date](ctx, s.pool, `SELECT min(LEAST(occurred_on, COALESCE(effective_month, occurred_on))) FROM transactions WHERE user_id = $1`, a.UserID)
	if err != nil || oldest == nil || !oldest.Before(latest.First()) {
		return latest, err
	}
	return oldest.Month(), nil
}

// CashFlow returns income and expense of every month, at least the last six.
func (s *Service) CashFlow(ctx context.Context, a actor.Actor) (CashFlow, error) {
	last := a.Today().Month()
	first, err := s.firstMonth(ctx, a, last.Add(1-trendMonths))
	if err != nil {
		return CashFlow{}, err
	}
	months, err := s.months(ctx, a, first, last)
	return CashFlow{Months: months}, err
}

// CategoryStats breaks a month down by category, largest first. Categories with a
// limit are listed even when nothing was spent.
func (s *Service) CategoryStats(ctx context.Context, a actor.Actor, month calendar.Month, kind string) (CategoryStats, error) {
	if kind != category.Income && kind != category.Expense {
		return CategoryStats{}, apperr.New(apperr.Malformed, "kind must be income or expense.")
	}
	type row struct {
		CategoryID *uuid.UUID
		Name       *string
		Icon       *string
		Color      *string
		Total      money.Amount
		Count      int
		Limit      *money.Amount
	}
	rows, err := postgres.All[row](ctx, s.pool, `
		WITH totals AS (
		    SELECT category_id,
		           sum(CASE kind WHEN 'refund' THEN -amount ELSE amount END) AS total,
		           count(*) AS count
		    FROM transactions
		    WHERE user_id = $1 AND (
		        (kind = $2 AND occurred_on BETWEEN $3 AND $4)
		        OR ($2 = 'expense' AND kind = 'refund' AND COALESCE(effective_month, date_trunc('month', occurred_on::timestamp)::date) = $3)
		    )
		    GROUP BY category_id
		), limits AS (
		    SELECT DISTINCT ON (category_id) category_id, amount FROM category_limits
		    WHERE user_id = $1 AND effective_month <= $3 ORDER BY category_id, effective_month DESC
		)
		SELECT c.id AS category_id, c.name, c.icon, c.color, COALESCE(t.total, 0) AS total, COALESCE(t.count, 0) AS count, l.amount AS "limit"
		FROM categories c LEFT JOIN totals t ON t.category_id = c.id LEFT JOIN limits l ON l.category_id = c.id
		WHERE c.user_id = $1 AND c.kind = $2 AND (t.total IS NOT NULL OR l.amount IS NOT NULL)
		UNION ALL
		SELECT NULL, NULL, NULL, NULL, total, count, NULL FROM totals WHERE category_id IS NULL
		ORDER BY total DESC, name`, a.UserID, kind, month.First(), month.Last())
	if err != nil {
		return CategoryStats{}, err
	}
	stats := CategoryStats{Month: month, Kind: kind, Items: make([]CategoryTotal, len(rows))}
	var positiveTotal money.Amount
	for _, item := range rows {
		stats.Total += item.Total
		if item.Total > 0 {
			positiveTotal += item.Total
		}
	}
	for index, item := range rows {
		share := 0.0
		if item.Total > 0 {
			share = percent(item.Total, positiveTotal)
		}
		stats.Items[index] = CategoryTotal{
			CategoryID: item.CategoryID, Name: item.Name, Icon: item.Icon, Color: item.Color,
			Total: item.Total, Count: item.Count, Share: share, Limit: item.Limit,
		}
		if item.Limit != nil {
			left := *item.Limit - item.Total
			stats.Items[index].Left = &left
		}
	}
	return stats, nil
}

// percent returns part of whole with one decimal, or 0 when whole is 0.
func percent(part, whole money.Amount) float64 {
	if whole == 0 {
		return 0
	}
	return float64(part.MulDiv(1000, int64(whole))) / 10
}
