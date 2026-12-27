package analytics

import (
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
	"simo/server/internal/recurring"
	"simo/server/internal/wallet"
)

const (
	// limitWarnPercent is the minimum share of a limit spent before projecting an overrun.
	limitWarnPercent = 50
	// limitOverrunPercent is the projected end-of-month threshold (strictly greater than 105%).
	limitOverrunPercent = 105
	// weekTopCategories is the maximum number of categories listed in a weekly summary.
	weekTopCategories = 3
)

// LimitForecast says when a category will pass its limit at the usual pace.
type LimitForecast struct {
	Status
	Forecast money.Amount   `json:"forecast"`  // at the end of the month
	PassesOn *calendar.Date `json:"passes_on"` // nil when it stays within
}

// Shortfall is a planned payment its wallet cannot cover.
type Shortfall struct {
	RuleID      uuid.UUID     `json:"rule_id"`
	RuleName    string        `json:"rule_name"`
	WalletID    uuid.UUID     `json:"wallet_id"`
	WalletName  string        `json:"wallet_name"`
	WalletIcon  string        `json:"wallet_icon"`
	WalletColor string        `json:"wallet_color"`
	On          calendar.Date `json:"on"`
	Missing     money.Amount  `json:"missing"`
}

// Week is the everyday spending of one week. Previous is nil when nothing was spent before.
type Week struct {
	From     calendar.Date   `json:"from"`
	To       calendar.Date   `json:"to"`
	Spent    money.Amount    `json:"spent"`
	Previous *money.Amount   `json:"previous"`
	Top      []CategoryTotal `json:"top"`
}

// categoryOver projects one category's everyday spending onto a number of days.
func (p pace) categoryOver(id uuid.UUID, days int) money.Amount {
	if p.days <= 0 || days <= 0 {
		return 0
	}
	return p.byCategory[id].MulDiv(int64(days), int64(p.days)).RoundUnits()
}

// ForecastLimits projects every limited category to the end of the current month using
// the user's 90-day everyday pace and upcoming recurring expenses.
func (s *Service) ForecastLimits(ctx context.Context, a actor.Actor) ([]LimitForecast, error) {
	today := a.Today()
	limits, err := s.Limits(ctx, a, today.Month())
	if err != nil || len(limits) == 0 {
		return []LimitForecast{}, err
	}
	rules, err := s.rules.All(ctx, a)
	if err != nil {
		return nil, err
	}
	from := today.AddDays(1 - paceDays)
	oldest, err := postgres.Scalar[*calendar.Date](ctx, s.pool, `SELECT min(occurred_on) FROM transactions WHERE user_id = $1`, a.UserID)
	if err != nil {
		return nil, err
	}
	if oldest == nil || oldest.After(today) {
		from = today
	} else if oldest.After(from) {
		from = *oldest
	}
	type catRow struct {
		CategoryID *uuid.UUID
		Total      money.Amount
	}
	rows, err := postgres.All[catRow](ctx, s.pool, `
		SELECT category_id, COALESCE(sum(amount), 0) AS total
		FROM transactions
		WHERE user_id = $1 AND kind = 'expense' AND recurring_rule_id IS NULL AND occurred_on BETWEEN $2 AND $3
		GROUP BY category_id`, a.UserID, from, today)
	if err != nil {
		return nil, err
	}
	recent := pace{days: today.DaysSince(from) + 1, byCategory: make(map[uuid.UUID]money.Amount, len(rows))}
	for _, row := range rows {
		id := uuid.Nil
		if row.CategoryID != nil {
			id = *row.CategoryID
		}
		recent.byCategory[id] += row.Total
	}
	return forecastLimits(today, limits, recent, rules), nil
}

// forecastLimits computes limit projections from preloaded statuses, recent pace, and rules.
func forecastLimits(today calendar.Date, limits []Status, recent pace, rules []recurring.Rule) []LimitForecast {
	last := today.Month().Last()
	plannedByCat := map[uuid.UUID]map[calendar.Date]money.Amount{}
	for _, rule := range rules {
		if !rule.IsActive || rule.Kind != category.Expense || rule.CategoryID == nil {
			continue
		}
		for _, on := range rule.Between(rule.NextRunOn, last) {
			if on.Before(today) {
				on = today
			}
			byDay := plannedByCat[*rule.CategoryID]
			if byDay == nil {
				byDay = map[calendar.Date]money.Amount{}
				plannedByCat[*rule.CategoryID] = byDay
			}
			byDay[on] += rule.Amount
		}
	}

	result := make([]LimitForecast, 0, len(limits))
	for _, status := range limits {
		byDay := plannedByCat[status.CategoryID]
		planned := status.Spent
		var forecast money.Amount
		var firstOver *calendar.Date
		for day, passed := today, 0; !day.After(last); day, passed = day.AddDays(1), passed+1 {
			planned += byDay[day]
			projected := planned + recent.categoryOver(status.CategoryID, passed)
			forecast = projected
			if firstOver == nil && projected > status.Limit {
				d := day
				firstOver = &d
			}
		}
		var passesOn *calendar.Date
		if recent.days >= confidentDays &&
			status.Limit > 0 &&
			status.Spent <= status.Limit &&
			status.Spent*100 >= status.Limit*limitWarnPercent &&
			forecast*100 > status.Limit*limitOverrunPercent {
			passesOn = firstOver
		}
		result = append(result, LimitForecast{
			Status:   status,
			Forecast: forecast,
			PassesOn: passesOn,
		})
	}
	return result
}

// Shortfalls finds, for each non-negative wallet, the first recurring expense in the next
// days that would push the wallet balance below zero.
func (s *Service) Shortfalls(ctx context.Context, a actor.Actor, days int) ([]Shortfall, error) {
	wallets, err := s.wallets.List(ctx, a)
	if err != nil {
		return nil, err
	}
	rules, err := s.rules.All(ctx, a)
	if err != nil {
		return nil, err
	}
	return shortfalls(a.Today(), days, wallets.Items, rules), nil
}

// shortfalls computes per-wallet recurring payment shortfalls from preloaded wallets and rules.
func shortfalls(today calendar.Date, days int, wallets []wallet.Wallet, rules []recurring.Rule) []Shortfall {
	if days < 0 || len(wallets) == 0 {
		return []Shortfall{}
	}
	until := today.AddDays(days)
	var defaultWallet *uuid.UUID
	byID := make(map[uuid.UUID]wallet.Wallet, len(wallets))
	for _, w := range wallets {
		byID[w.ID] = w
		if w.IsDefault {
			id := w.ID
			defaultWallet = &id
		}
	}

	type scheduled struct {
		on   calendar.Date
		rule recurring.Rule
	}
	byWallet := map[uuid.UUID][]scheduled{}
	for _, rule := range rules {
		if !rule.IsActive {
			continue
		}
		wid := rule.WalletID
		if wid == nil {
			wid = defaultWallet
		}
		if wid == nil {
			continue
		}
		if _, ok := byID[*wid]; !ok {
			continue
		}
		for _, on := range rule.Between(rule.NextRunOn, until) {
			if on.Before(today) {
				on = today
			}
			byWallet[*wid] = append(byWallet[*wid], scheduled{on: on, rule: rule})
		}
	}

	result := []Shortfall{}
	for _, w := range wallets {
		// Negative wallets are skipped because the user does not track their balance.
		if w.Balance < 0 {
			continue
		}
		items := byWallet[w.ID]
		if len(items) == 0 {
			continue
		}
		slices.SortFunc(items, func(x, y scheduled) int {
			if x.on != y.on {
				if x.on.Before(y.on) {
					return -1
				}
				return 1
			}
			// Income is credited before expenses on the same day.
			if x.rule.Kind != y.rule.Kind {
				if x.rule.Kind == category.Income {
					return -1
				}
				return 1
			}
			return cmp.Or(cmp.Compare(x.rule.Name, y.rule.Name), cmp.Compare(x.rule.ID.String(), y.rule.ID.String()))
		})
		balance := w.Balance
		for _, item := range items {
			if item.rule.Kind == category.Income {
				balance += item.rule.Amount
				continue
			}
			balance -= item.rule.Amount
			if balance < 0 {
				result = append(result, Shortfall{
					RuleID:      item.rule.ID,
					RuleName:    item.rule.Name,
					WalletID:    w.ID,
					WalletName:  w.Name,
					WalletIcon:  w.Icon,
					WalletColor: w.Color,
					On:          item.on,
					Missing:     -balance,
				})
				break
			}
		}
	}
	slices.SortFunc(result, func(x, y Shortfall) int {
		if x.On != y.On {
			if x.On.Before(y.On) {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(y.Missing, x.Missing), cmp.Compare(x.WalletName, y.WalletName))
	})
	return result
}

// SummarizeWeek computes everyday (non-recurring) spending for the Monday-to-Sunday week
// starting at monday, compared against the preceding week, with up to three top categories.
func (s *Service) SummarizeWeek(ctx context.Context, a actor.Actor, monday calendar.Date) (Week, error) {
	prevFrom := monday.AddDays(-7)
	to := monday.AddDays(6)
	items, err := s.entries(ctx, a, prevFrom, to)
	if err != nil {
		return Week{}, err
	}
	return summarizeWeek(monday, items), nil
}

// summarizeWeek computes the weekly summary from preloaded entries spanning the prior and target weeks.
func summarizeWeek(monday calendar.Date, items []entry) Week {
	prevFrom := monday.AddDays(-7)
	to := monday.AddDays(6)
	var spent, prevSpent money.Amount
	type bucket struct {
		categoryID *uuid.UUID
		name       *string
		icon       *string
		color      *string
		total      money.Amount
		count      int
	}
	groups := map[uuid.UUID]*bucket{}
	for _, item := range items {
		if item.Kind != category.Expense || item.RecurringRuleID != nil {
			continue
		}
		if item.OccurredOn.Before(prevFrom) || item.OccurredOn.After(to) {
			continue
		}
		if item.OccurredOn.Before(monday) {
			prevSpent += item.Amount
			continue
		}
		spent += item.Amount
		key := uuid.Nil
		if item.CategoryID != nil {
			key = *item.CategoryID
		}
		b := groups[key]
		if b == nil {
			var name *string
			if item.CategoryID != nil {
				n := item.CategoryName
				name = &n
			}
			b = &bucket{
				categoryID: item.CategoryID,
				name:       name,
				icon:       item.CategoryIcon,
				color:      item.CategoryColor,
			}
			groups[key] = b
		}
		b.total += item.Amount
		b.count++
	}

	top := make([]CategoryTotal, 0, len(groups))
	for _, b := range groups {
		top = append(top, CategoryTotal{
			CategoryID: b.categoryID,
			Name:       b.name,
			Icon:       b.icon,
			Color:      b.color,
			Total:      b.total,
			Count:      b.count,
			Share:      percent(b.total, spent),
		})
	}
	slices.SortFunc(top, func(x, y CategoryTotal) int {
		if c := cmp.Compare(y.Total, x.Total); c != 0 {
			return c
		}
		if x.Name == nil && y.Name == nil {
			return 0
		}
		if x.Name == nil {
			return 1
		}
		if y.Name == nil {
			return -1
		}
		return cmp.Compare(*x.Name, *y.Name)
	})
	if len(top) > weekTopCategories {
		top = top[:weekTopCategories]
	}

	result := Week{
		From:  monday,
		To:    to,
		Spent: spent,
		Top:   top,
	}
	if prevSpent > 0 {
		p := prevSpent
		result.Previous = &p
	}
	return result
}
