package analytics

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/fold"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
	"simo/server/internal/transaction"
)

const (
	maxGroups = 60
	// Fewer days of history than this cannot support a forecast.
	confidentDays = 14
)

// uncategorized names spending without a category, in the language of the app. The clients
// draw category names of an analysis as they come.
var uncategorized = map[string]string{"vi": "Chưa phân loại", "en": "Uncategorized"}

// entry is one income or expense used in a calculation.
type entry struct {
	ID              uuid.UUID
	Kind            string
	Amount          money.Amount
	CategoryID      *uuid.UUID
	CategoryName    string
	CategoryIcon    *string
	CategoryColor   *string
	WalletID        uuid.UUID
	WalletName      string
	OccurredOn      calendar.Date
	EffectiveMonth  *calendar.Month
	CreatedAt       time.Time
	Note            string
	RecurringRuleID *uuid.UUID
}

// signedAmount returns the amount contributed to its kind (refunds reduce expense).
func (e entry) signedAmount() money.Amount {
	if e.Kind == transaction.Refund {
		return -e.Amount
	}
	return e.Amount
}

// effectiveMonth returns the month this entry belongs to for spending analysis.
func (e entry) effectiveMonth() calendar.Month {
	if e.EffectiveMonth != nil {
		return *e.EffectiveMonth
	}
	return e.OccurredOn.Month()
}

// entries loads everything that counts as income, expense or refund in a period, oldest first.
func (s *Service) entries(ctx context.Context, a actor.Actor, from, to calendar.Date) ([]entry, error) {
	return postgres.All[entry](ctx, s.pool, `
		SELECT t.id, t.kind, t.amount, t.category_id, COALESCE(c.name, $4) AS category_name,
		       c.icon AS category_icon, c.color AS category_color, t.wallet_id, w.name AS wallet_name,
		       t.occurred_on, t.effective_month, t.created_at, t.note, t.recurring_rule_id
		FROM transactions t
		JOIN wallets w ON w.id = t.wallet_id
		LEFT JOIN categories c ON c.id = t.category_id
		WHERE t.user_id = $1 AND (
		    (t.kind <> 'refund' AND t.occurred_on BETWEEN $2 AND $3)
		    OR (t.kind = 'refund' AND COALESCE(t.effective_month, date_trunc('month', t.occurred_on::timestamp)::date) BETWEEN $2 AND $3)
		)
		ORDER BY t.occurred_on, t.created_at`, a.UserID, from, to, uncategorized[a.Language])
}

// Query selects and groups entries for StatsQuery.
type Query struct {
	From, To      calendar.Date
	Kind          string
	WalletIDs     []uuid.UUID
	CategoryIDs   []uuid.UUID
	Uncategorized bool
	Text          string
	GroupBy       string // "", day, week, month, weekday, category or wallet
}

// Summary describes a set of amounts.
type Summary struct {
	Total    money.Amount `json:"total"`
	Count    int          `json:"count"`
	Average  money.Amount `json:"average"`
	Median   money.Amount `json:"median"`
	Largest  money.Amount `json:"largest"`
	Smallest money.Amount `json:"smallest"`
}

// Group is one row of a grouped query.
type Group struct {
	Key string `json:"key"`
	Summary
	Share float64 `json:"share"`
}

// QueryResult always carries the period and count behind its figures.
type QueryResult struct {
	From         calendar.Date `json:"from"`
	To           calendar.Date `json:"to"`
	Kind         string        `json:"kind"`
	Days         int           `json:"days"` // days of the period that have passed
	PerDay       money.Amount  `json:"average_per_day"`
	Summary      Summary       `json:"summary"`
	Groups       []Group       `json:"groups,omitempty"`
	OmittedCount int           `json:"omitted_groups,omitempty"`
	// Adjustments is the net unexplained balance correction, never part of spending.
	Adjustments money.Amount `json:"balance_adjustments"`
}

// StatsQuery filters, groups and summarizes income or expenses.
func (s *Service) StatsQuery(ctx context.Context, a actor.Actor, query Query) (QueryResult, error) {
	var check apperr.Checker
	check.Require(query.Kind == category.Income || query.Kind == category.Expense, "kind", "INVALID")
	check.Require(!query.To.Before(query.From), "to", "BEFORE_FROM")
	check.Require(slices.Contains([]string{"", "day", "week", "month", "weekday", "category", "wallet"}, query.GroupBy), "group_by", "INVALID")
	if err := check.Err(); err != nil {
		return QueryResult{}, err
	}
	all, err := s.entries(ctx, a, query.From, query.To)
	if err != nil {
		return QueryResult{}, err
	}
	adjustments, err := postgres.Scalar[money.Amount](ctx, s.pool, `SELECT COALESCE(sum(delta), 0) FROM wallet_adjustments
		WHERE user_id = $1 AND occurred_on BETWEEN $2 AND $3 AND (cardinality($4::uuid[]) = 0 OR wallet_id = ANY($4))`,
		a.UserID, query.From, query.To, append([]uuid.UUID{}, query.WalletIDs...))
	if err != nil {
		return QueryResult{}, err
	}
	result := aggregate(query.filter(all), query, a.Today())
	result.Adjustments = adjustments
	return result, nil
}

// filter keeps the entries a query asks for.
func (q Query) filter(all []entry) []entry {
	words := strings.Fields(fold.String(q.Text))
	return slices.DeleteFunc(slices.Clone(all), func(item entry) bool {
		matchesKind := item.Kind == q.Kind || (q.Kind == category.Expense && item.Kind == transaction.Refund)
		if !matchesKind || (len(q.WalletIDs) > 0 && !slices.Contains(q.WalletIDs, item.WalletID)) {
			return true
		}
		if q.Uncategorized || len(q.CategoryIDs) > 0 {
			chosen := item.CategoryID == nil && q.Uncategorized ||
				item.CategoryID != nil && slices.Contains(q.CategoryIDs, *item.CategoryID)
			if !chosen {
				return true
			}
		}
		text := fold.String(item.Note + " " + item.CategoryName + " " + item.WalletName)
		return slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) })
	})
}

// aggregate summarizes entries, whole and by group.
func aggregate(items []entry, query Query, today calendar.Date) QueryResult {
	result := QueryResult{From: query.From, To: query.To, Kind: query.Kind, Summary: summarize(items)}
	last := query.To
	if last.After(today) {
		last = today
	}
	result.Days = max(1, last.DaysSince(query.From)+1)
	result.PerDay = result.Summary.Total.MulDiv(1, int64(result.Days)).RoundUnits()
	if query.GroupBy == "" {
		return result
	}
	groups := map[string][]entry{}
	for _, item := range items {
		key := groupKey(item, query.GroupBy)
		groups[key] = append(groups[key], item)
	}
	for key, members := range groups {
		summary := summarize(members)
		result.Groups = append(result.Groups, Group{Key: key, Summary: summary, Share: percent(summary.Total, result.Summary.Total)})
	}
	slices.SortFunc(result.Groups, func(x, y Group) int {
		if query.GroupBy == "category" || query.GroupBy == "wallet" {
			return cmp.Or(cmp.Compare(y.Total, x.Total), strings.Compare(x.Key, y.Key))
		}
		return strings.Compare(x.Key, y.Key)
	})
	if extra := len(result.Groups) - maxGroups; extra > 0 {
		result.Groups, result.OmittedCount = result.Groups[:maxGroups], extra
	}
	return result
}

// groupKey names the group of an entry. Time keys sort in calendar order.
func groupKey(item entry, by string) string {
	switch by {
	case "day":
		return item.OccurredOn.String()
	case "week":
		return item.OccurredOn.AddDays(1 - item.OccurredOn.ISOWeekday()).String()
	case "month":
		return item.effectiveMonth().String()
	case "weekday":
		return fmt.Sprintf("%d_%s", item.OccurredOn.ISOWeekday(), item.OccurredOn.Format("Monday"))
	case "wallet":
		return item.WalletName
	default:
		return item.CategoryName
	}
}

func total(items []entry) money.Amount {
	var sum money.Amount
	for _, item := range items {
		sum += item.signedAmount()
	}
	return sum
}

func summarize(items []entry) Summary {
	if len(items) == 0 {
		return Summary{}
	}
	amounts := make([]money.Amount, len(items))
	for index, item := range items {
		amounts[index] = item.signedAmount()
	}
	slices.Sort(amounts)
	sum := total(items)
	return Summary{
		Total: sum, Count: len(items), Average: sum.MulDiv(1, int64(len(items))).RoundUnits(),
		Median: median(amounts), Largest: amounts[len(amounts)-1], Smallest: amounts[0],
	}
}

// median expects sorted amounts.
func median(sorted []money.Amount) money.Amount {
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]).MulDiv(1, 2)
}

// Difference is how one category moved between two periods.
type Difference struct {
	Name     string       `json:"name"`
	Current  money.Amount `json:"current"`
	Previous money.Amount `json:"previous"`
	Change   money.Amount `json:"change"`
}

// Comparison explains why one period differs from another.
type Comparison struct {
	Kind          string        `json:"kind"`
	From          calendar.Date `json:"from"`
	To            calendar.Date `json:"to"`
	PreviousFrom  calendar.Date `json:"previous_from"`
	PreviousTo    calendar.Date `json:"previous_to"`
	Current       Summary       `json:"current"`
	Previous      Summary       `json:"previous"`
	Change        money.Amount  `json:"change"`
	ChangePercent *float64      `json:"change_percent"` // nil when the earlier period is empty
	ByCategory    []Difference  `json:"by_category"`
}

// Compare sets a month against an earlier one. An unfinished month is compared with
// the same number of days, because half a month against a whole one always misleads.
func (s *Service) Compare(ctx context.Context, a actor.Actor, kind string, month, previous calendar.Month) (Comparison, error) {
	from, to := month.First(), month.Last()
	previousFrom, previousTo := previous.First(), previous.Last()
	if today := a.Today(); month == today.Month() && today.Before(to) {
		to, previousTo = today, previous.Day(today.Day())
	}
	return s.ComparePeriods(ctx, a, kind, from, to, previousFrom, previousTo)
}

// ComparePeriods compares any two periods.
func (s *Service) ComparePeriods(ctx context.Context, a actor.Actor, kind string, from, to, previousFrom, previousTo calendar.Date) (Comparison, error) {
	var check apperr.Checker
	check.Require(kind == category.Income || kind == category.Expense, "kind", "INVALID")
	check.Require(!to.Before(from) && !previousTo.Before(previousFrom), "to", "BEFORE_FROM")
	if err := check.Err(); err != nil {
		return Comparison{}, err
	}
	only := Query{Kind: kind}
	current, err := s.entries(ctx, a, from, to)
	if err != nil {
		return Comparison{}, err
	}
	earlier, err := s.entries(ctx, a, previousFrom, previousTo)
	if err != nil {
		return Comparison{}, err
	}
	result := compare(only.filter(current), only.filter(earlier))
	result.Kind, result.From, result.To, result.PreviousFrom, result.PreviousTo = kind, from, to, previousFrom, previousTo
	return result, nil
}

// compare lists categories by how much they contributed to the difference.
func compare(current, previous []entry) Comparison {
	result := Comparison{Current: summarize(current), Previous: summarize(previous)}
	result.Change = result.Current.Total - result.Previous.Total
	if result.Previous.Total > 0 {
		value := percent(result.Change, result.Previous.Total)
		result.ChangePercent = &value
	}
	differences := map[string]*Difference{}
	add := func(items []entry, apply func(*Difference, money.Amount)) {
		for _, item := range items {
			name := item.CategoryName
			if differences[name] == nil {
				differences[name] = &Difference{Name: name}
			}
			apply(differences[name], item.signedAmount())
		}
	}
	add(current, func(d *Difference, amount money.Amount) { d.Current += amount })
	add(previous, func(d *Difference, amount money.Amount) { d.Previous += amount })
	result.ByCategory = make([]Difference, 0, len(differences))
	for _, item := range differences {
		item.Change = item.Current - item.Previous
		result.ByCategory = append(result.ByCategory, *item)
	}
	slices.SortFunc(result.ByCategory, func(x, y Difference) int {
		return cmp.Or(cmp.Compare(y.Change.Abs(), x.Change.Abs()), strings.Compare(x.Name, y.Name))
	})
	return result
}
