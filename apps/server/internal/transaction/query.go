package transaction

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/page"
	"simo/server/internal/postgres"
)

const columnsSQL = `SELECT t.id, t.kind, t.amount, t.formula, t.note, t.wallet_id, w.name AS wallet_name, w.icon AS wallet_icon,
	w.color AS wallet_color, t.to_wallet_id, d.name AS to_wallet_name, d.icon AS to_wallet_icon, d.color AS to_wallet_color, t.category_id, c.name AS category_name, c.icon AS category_icon, c.color AS category_color,
	t.occurred_on, t.effective_month, t.recurring_rule_id, t.created_at`

const fromSQL = ` FROM activity_entries t JOIN wallets w ON w.id = t.wallet_id
	LEFT JOIN wallets d ON d.id = t.to_wallet_id LEFT JOIN categories c ON c.id = t.category_id`

// position is the sort key of the last row on a page.
type position struct {
	On calendar.Date `json:"on"`
	At time.Time     `json:"at"`
	ID uuid.UUID     `json:"id"`
}

// conditions builds a WHERE clause with numbered arguments.
type conditions struct {
	parts []string
	args  []any
}

// add appends a condition. Each %s in format becomes the placeholder of one argument.
func (c *conditions) add(format string, args ...any) {
	places := make([]any, len(args))
	for index, arg := range args {
		c.args = append(c.args, arg)
		places[index] = "$" + strconv.Itoa(len(c.args))
	}
	c.parts = append(c.parts, fmt.Sprintf(format, places...))
}

func (c *conditions) where() string { return " WHERE " + strings.Join(c.parts, " AND ") }

// build translates a filter into SQL conditions. The actor decides whose rows are visible
// and what "today" means.
func (f Filter) build(a actor.Actor) *conditions {
	c := &conditions{}
	c.add("t.user_id = %s", a.UserID)
	if f.From != nil {
		c.add("t.occurred_on >= %s", *f.From)
	}
	if f.To != nil {
		c.add("t.occurred_on <= %s", *f.To)
	}
	if f.Kind != "" {
		c.add("t.kind = %s", f.Kind)
	}
	if len(f.WalletIDs) > 0 {
		c.add("(t.wallet_id = ANY(%s) OR t.to_wallet_id = ANY(%s))", f.WalletIDs, f.WalletIDs)
	}
	// A transfer has no category by nature, so it is not "uncategorized".
	switch {
	case f.Uncategorized && len(f.CategoryIDs) > 0:
		c.add("t.kind <> 'transfer' AND (t.category_id IS NULL OR t.category_id = ANY(%s))", f.CategoryIDs)
	case f.Uncategorized:
		c.add("t.kind <> 'transfer' AND t.category_id IS NULL")
	case len(f.CategoryIDs) > 0:
		c.add("t.category_id = ANY(%s)", f.CategoryIDs)
	}
	if f.Min != nil {
		c.add("t.amount >= %s", *f.Min)
	}
	if f.Max != nil {
		c.add("t.amount <= %s", *f.Max)
	}
	for _, term := range parseSearch(f.Query, a.Today()) {
		term.add(c, f.typos)
	}
	return c
}

// List returns a page of transactions, newest first, with totals of the whole result.
func (s *Service) List(ctx context.Context, a actor.Actor, filter Filter, request page.Request) (List, error) {
	summary, err := s.summarize(ctx, a, filter)
	// Typing mistakes are only forgiven when nothing matches what was really typed.
	if err == nil && summary.Count == 0 && filter.Query != "" {
		filter.typos = true
		summary, err = s.summarize(ctx, a, filter)
	}
	if err != nil {
		return List{}, err
	}
	paged := filter.build(a)
	if request.Cursor != "" {
		var last position
		if err := page.Decode(request.Cursor, &last); err != nil {
			return List{}, err
		}
		paged.add("(t.occurred_on, t.created_at, t.id) < (%s::date, %s::timestamptz, %s::uuid)", last.On, last.At, last.ID)
	}
	order := " ORDER BY t.occurred_on DESC, t.created_at DESC, t.id DESC"
	if filter.SortByAmount {
		order = " ORDER BY t.amount DESC, t.occurred_on DESC, t.id DESC"
	}
	items, err := postgres.All[Transaction](ctx, s.pool,
		columnsSQL+fromSQL+paged.where()+order+" LIMIT "+strconv.Itoa(request.Limit+1), paged.args...)
	if err != nil {
		return List{}, err
	}
	list := List{Items: items, Months: []MonthTotal{}, Years: []YearTotal{}, Summary: summary}
	if len(items) > request.Limit {
		list.Items = items[:request.Limit]
		last := list.Items[request.Limit-1]
		if !filter.SortByAmount {
			if list.Next, err = page.Encode(position{last.OccurredOn, last.CreatedAt, last.ID}); err != nil {
				return List{}, err
			}
		}
	}
	if len(list.Items) == 0 {
		return list, nil
	}
	if list.Months, err = s.monthTotals(ctx, a, filter, list.Items); err != nil {
		return List{}, err
	}
	list.Years = yearTotals(list.Months)
	return list, nil
}

// summarize counts and totals everything a filter matches.
func (s *Service) summarize(ctx context.Context, a actor.Actor, filter Filter) (Summary, error) {
	where := filter.build(a)
	return postgres.One[Summary](ctx, s.pool, `SELECT count(*) AS count,
		COALESCE(sum(t.amount) FILTER (WHERE t.kind = 'income'), 0) AS income,
		COALESCE(sum(t.amount) FILTER (WHERE t.kind = 'expense'), 0)
			- COALESCE(sum(t.amount) FILTER (WHERE t.kind = 'refund'), 0) AS expense`+fromSQL+where.where(), where.args...)
}

// monthTotals totals every month of the years on the page over the whole result, newest
// first, so a month or year split between two pages still shows its full total.
// Refunds reduce the expense of their effective month rather than the month money returned.
func (s *Service) monthTotals(ctx context.Context, a actor.Actor, filter Filter, items []Transaction) ([]MonthTotal, error) {
	oldest, newest := items[0].OccurredOn.Year(), items[0].OccurredOn.Year()
	for _, item := range items {
		oldest, newest = min(oldest, item.OccurredOn.Year()), max(newest, item.OccurredOn.Year())
	}
	where := filter.build(a)
	first := calendar.NewDate(oldest, time.January, 1)
	last := calendar.NewDate(newest, time.December, 31)
	where.add("COALESCE(t.effective_month, date_trunc('month', t.occurred_on::timestamp)::date) BETWEEN %s AND %s", first, last)
	return postgres.All[MonthTotal](ctx, s.pool, `SELECT COALESCE(t.effective_month, date_trunc('month', t.occurred_on::timestamp)::date) AS month,
		COALESCE(sum(t.amount) FILTER (WHERE t.kind = 'income'), 0) AS income,
		COALESCE(sum(t.amount) FILTER (WHERE t.kind = 'expense'), 0)
			- COALESCE(sum(t.amount) FILTER (WHERE t.kind = 'refund'), 0) AS expense`+
		fromSQL+where.where()+` GROUP BY 1 ORDER BY 1 DESC`, where.args...)
}

// yearTotals adds up months that are sorted by time.
func yearTotals(months []MonthTotal) []YearTotal {
	years := []YearTotal{}
	for _, month := range months {
		year := month.Month.First().Year()
		if len(years) == 0 || years[len(years)-1].Year != year {
			years = append(years, YearTotal{Year: year})
		}
		current := &years[len(years)-1]
		current.Income += month.Income
		current.Expense += month.Expense
	}
	return years
}

// Get returns one income or expense.
func (s *Service) Get(ctx context.Context, a actor.Actor, id uuid.UUID) (Transaction, error) {
	return get(ctx, s.pool, a, id)
}

func get(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Transaction, error) {
	item, err := postgres.One[Transaction](ctx, q, columnsSQL+fromSQL+` WHERE t.user_id = $1 AND t.id = $2 AND t.kind <> 'transfer'`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The transaction")
	}
	return item, err
}
