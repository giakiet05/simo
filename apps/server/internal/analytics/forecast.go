package analytics

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
	"simo/server/internal/recurring"
)

const (
	paceDays       = 90
	maxHorizonDays = money.MaxRuns - 1
)

// pace is everyday spending observed over some days, without recurring payments.
// Rent paid on the 1st would otherwise make every forecast explode.
type pace struct {
	days       int
	byCategory map[uuid.UUID]money.Amount // uuid.Nil collects uncategorized spending
}

// newPace collects the expenses not created by a recurring rule.
func newPace(items []entry, days int) pace {
	result := pace{days: days, byCategory: map[uuid.UUID]money.Amount{}}
	for _, item := range items {
		if item.Kind != category.Expense || item.RecurringRuleID != nil {
			continue
		}
		id := uuid.Nil
		if item.CategoryID != nil {
			id = *item.CategoryID
		}
		result.byCategory[id] += item.Amount
	}
	return result
}

// over projects the pace onto a number of days.
func (p pace) over(days int) money.Amount {
	var sum money.Amount
	for _, amount := range p.byCategory {
		sum += amount
	}
	return sum.MulDiv(int64(days), int64(p.days)).RoundUnits()
}

// scaled changes one category, or all when id is nil, by a percentage.
func (p pace) scaled(id *uuid.UUID, percent int) pace {
	changed := pace{days: p.days, byCategory: maps.Clone(p.byCategory)}
	for key, amount := range p.byCategory {
		if id == nil || *id == key {
			changed.byCategory[key] = amount.MulDiv(int64(100+percent), 100)
		}
	}
	return changed
}

// event is a single future payment. Delta is negative for money going out.
type event struct {
	on    calendar.Date
	delta money.Amount
}

// outlook holds everything a forecast depends on, so assumptions can be changed and
// the same formulas run again.
type outlook struct {
	today     calendar.Date
	until     calendar.Date
	balance   money.Amount
	previous  money.Amount   // spent in the whole previous month
	earned    money.Amount   // this month so far
	spent     money.Amount   // this month so far
	recurring money.Amount   // the part of spent created by rules
	daily     []money.Amount // spent up to each day of this month
	month     pace           // this month, for its own forecast
	recent    pace           // up to 90 days, for the balance
	rules     []recurring.Rule
	extra     []event
}

// MonthForecast projects spending to the end of the current month and compares it with
// the month before.
type MonthForecast struct {
	Month             calendar.Month `json:"month"`
	Spent             money.Amount   `json:"spent"`
	Daily             []money.Amount `json:"daily"` // spent up to and including each day so far
	SpentRecurring    money.Amount   `json:"spent_recurring"`
	UpcomingRecurring money.Amount   `json:"upcoming_planned"`
	FlexiblePerDay    money.Amount   `json:"flexible_per_day"`
	DaysElapsed       int            `json:"days_elapsed"`
	DaysLeft          int            `json:"days_left"`
	Forecast          money.Amount   `json:"forecast"`
	PreviousMonth     calendar.Month `json:"previous_month"`
	PreviousSpent     money.Amount   `json:"previous_spent"`
	Change            money.Amount   `json:"change"` // forecast minus previous_spent
	LowConfidence     bool           `json:"low_confidence"`
	Categories        []Status       `json:"categories,omitempty"`
}

// nearLimit is the used percentage from which a category is close to its limit. The
// screens change color at the same point.
const nearLimit = 75

// Status compares a category with its limit.
type Status struct {
	CategoryID uuid.UUID    `json:"category_id"`
	Name       string       `json:"name"`
	Icon       string       `json:"icon"`
	Color      string       `json:"color"`
	Spent      money.Amount `json:"spent"`
	Limit      money.Amount `json:"limit"`
	Left       money.Amount `json:"left"`
	Used       float64      `json:"used_percent"`
	State      string       `json:"state"` // over, near (from 75 percent) or ok
}

// BalanceForecast projects the money in counted wallets.
type BalanceForecast struct {
	Today          calendar.Date `json:"today"`
	Until          calendar.Date `json:"until"`
	Balance        money.Amount  `json:"balance"`
	Income         money.Amount  `json:"recurring_income"`
	Expense        money.Amount  `json:"recurring_expense"`
	FlexiblePerDay money.Amount  `json:"flexible_per_day"`
	Forecast       money.Amount  `json:"forecast"`
	LowestBalance  money.Amount  `json:"lowest_balance"`
	LowestOn       calendar.Date `json:"lowest_on"`
	ObservedDays   int           `json:"observed_days"`
	LowConfidence  bool          `json:"low_confidence"`
	// NoIncomeRule warns that a salary not set up as a rule is missing from the forecast.
	NoIncomeRule bool `json:"no_income_rule"`
}

// upcoming lists rule runs and one-time events up to a day. Runs due but not yet
// recorded count as today.
func (o outlook) upcoming(until calendar.Date) []event {
	var events []event
	for _, rule := range o.rules {
		delta := rule.Amount
		if rule.Kind == category.Expense {
			delta = -delta
		}
		for _, on := range rule.Between(rule.NextRunOn, until) {
			if on.Before(o.today) {
				on = o.today
			}
			events = append(events, event{on, delta})
		}
	}
	for _, item := range o.extra {
		if !item.on.After(until) {
			events = append(events, item)
		}
	}
	return events
}

// forecastMonth applies:
//
//	flexible_per_day = (spent - spent_recurring) / days_elapsed
//	forecast         = spent + upcoming_recurring + flexible_per_day * days_left
func (o outlook) forecastMonth() MonthForecast {
	month := o.today.Month()
	result := MonthForecast{
		Month: month, Spent: o.spent, Daily: o.daily, SpentRecurring: o.recurring,
		FlexiblePerDay: o.month.over(1), DaysElapsed: o.today.Day(), DaysLeft: month.Days() - o.today.Day(),
		PreviousMonth: month.Add(-1), PreviousSpent: o.previous, LowConfidence: o.today.Day() < confidentDays,
	}
	for _, item := range o.upcoming(month.Last()) {
		if item.delta < 0 {
			result.UpcomingRecurring -= item.delta
		}
	}
	result.Forecast = o.spent + result.UpcomingRecurring + o.month.over(result.DaysLeft)
	result.Change = result.Forecast - o.previous
	return result
}

// cashFlow is the expected income minus spending of the current or a later month.
func (o outlook) cashFlow(month calendar.Month) money.Amount {
	var sum money.Amount
	for _, item := range o.upcoming(month.Last()) {
		if item.on.Month() == month {
			sum += item.delta
		}
	}
	if month == o.today.Month() {
		return sum + o.earned - o.spent - o.month.over(month.Days()-o.today.Day())
	}
	return sum - o.recent.over(month.Days())
}

// dayBalance is the projected wallet total at the end of one day.
type dayBalance struct {
	day     calendar.Date
	balance money.Amount
}

// balances walks day by day from today through until, returning the projected balance of
// each day so callers can find dips without recomputing.
func (o outlook) balances(until calendar.Date) []dayBalance {
	byDay := map[calendar.Date]money.Amount{}
	for _, item := range o.upcoming(until) {
		byDay[item.on] += item.delta
	}
	days := until.DaysSince(o.today) + 1
	if days <= 0 {
		return nil
	}
	series := make([]dayBalance, 0, days)
	planned := o.balance
	for day, passed := o.today, 0; !day.After(until); day, passed = day.AddDays(1), passed+1 {
		planned += byDay[day]
		series = append(series, dayBalance{day: day, balance: planned - o.recent.over(passed)})
	}
	return series
}

// forecastBalance walks day by day so that a dip before payday is not missed.
func (o outlook) forecastBalance() BalanceForecast {
	result := BalanceForecast{
		Today: o.today, Until: o.until, Balance: o.balance, FlexiblePerDay: o.recent.over(1),
		ObservedDays: o.recent.days, LowConfidence: o.recent.days < confidentDays,
		LowestBalance: o.balance, LowestOn: o.today, NoIncomeRule: true,
	}
	for _, item := range o.upcoming(o.until) {
		if item.delta > 0 {
			result.Income += item.delta
		} else {
			result.Expense -= item.delta
		}
	}
	for _, rule := range o.rules {
		result.NoIncomeRule = result.NoIncomeRule && rule.Kind != category.Income
	}
	for _, point := range o.balances(o.until) {
		result.Forecast = point.balance
		if point.balance < result.LowestBalance {
			result.LowestBalance, result.LowestOn = point.balance, point.day
		}
	}
	return result
}

// fits reports whether the money of every group in the outlook stays below money.MaxTotal.
// Recorded money always does; assumptions such as "+1000%" can be stacked and may not.
func (o outlook) fits() bool {
	rules, extra := make([]money.Amount, len(o.rules)), make([]money.Amount, len(o.extra))
	for index, rule := range o.rules {
		rules[index] = rule.Amount.MulDiv(money.MaxRuns, 1)
	}
	for index, item := range o.extra {
		extra[index] = item.delta
	}
	for _, group := range [][]money.Amount{
		slices.Collect(maps.Values(o.month.byCategory)), slices.Collect(maps.Values(o.recent.byCategory)), rules, extra,
	} {
		left := money.MaxTotal
		for _, amount := range group {
			// Checked one by one, so the sum itself can never overflow.
			if left -= amount.Abs(); left < 0 {
				return false
			}
		}
	}
	return true
}

// monthlySurplus is what an average month leaves: a year of rules minus everyday spending.
func (o outlook) monthlySurplus() money.Amount {
	var sum money.Amount
	for _, rule := range o.rules {
		amount := rule.Amount * money.Amount(len(rule.Between(rule.NextRunOn, o.today.AddDays(364))))
		if rule.Kind == category.Expense {
			amount = -amount
		}
		sum += amount
	}
	return (sum - o.recent.over(365)).MulDiv(1, 12).RoundUnits()
}

// newOutlook loads the current situation. until is the balance forecast's last day.
func (s *Service) newOutlook(ctx context.Context, a actor.Actor, until calendar.Date) (outlook, error) {
	today := a.Today()
	result := outlook{today: today, until: until}
	if until.Before(today) || until.DaysSince(today) > maxHorizonDays {
		return result, apperr.Invalid("until", "OUT_OF_RANGE")
	}
	wallets, err := s.wallets.List(ctx, a)
	if err != nil {
		return result, err
	}
	for _, item := range wallets.Items {
		if !item.ExcludeFromTotal {
			result.balance += item.Balance
		}
	}
	rules, err := s.rules.All(ctx, a)
	if err != nil {
		return result, err
	}
	result.rules = slices.DeleteFunc(rules, func(rule recurring.Rule) bool { return !rule.IsActive })

	from := today.AddDays(1 - paceDays)
	oldest, err := postgres.Scalar[*calendar.Date](ctx, s.pool, `SELECT min(occurred_on) FROM transactions WHERE user_id = $1`, a.UserID)
	if err != nil {
		return result, err
	}
	if oldest == nil || oldest.After(today) {
		from = today
	} else if oldest.After(from) {
		from = *oldest
	}
	recent, err := s.entries(ctx, a, from, today)
	if err != nil {
		return result, err
	}
	result.recent = newPace(recent, today.DaysSince(from)+1)

	first := today.Month().First()
	month, err := s.entries(ctx, a, first, today)
	if err != nil {
		return result, err
	}
	result.month = newPace(month, today.Day())
	result.daily = make([]money.Amount, today.Day())
	for _, item := range month {
		if item.Kind == category.Income {
			result.earned += item.Amount
			continue
		}
		result.spent += item.Amount
		for day := item.OccurredOn.Day(); day <= len(result.daily); day++ {
			result.daily[day-1] += item.Amount
		}
		if item.RecurringRuleID != nil {
			result.recurring += item.Amount
		}
	}
	earlier, err := s.months(ctx, a, today.Month().Add(-1), today.Month().Add(-1))
	if err != nil {
		return result, err
	}
	result.previous = earlier[0].Expense
	return result, nil
}

// ForecastMonth projects the current month and lists categories that have a limit.
func (s *Service) ForecastMonth(ctx context.Context, a actor.Actor) (MonthForecast, error) {
	state, err := s.newOutlook(ctx, a, a.Today())
	if err != nil {
		return MonthForecast{}, err
	}
	result := state.forecastMonth()
	result.Categories, err = s.Limits(ctx, a, a.Today().Month())
	return result, err
}

// Limits compares every category that has a limit with its spending in a month, the
// one closest to its limit first.
func (s *Service) Limits(ctx context.Context, a actor.Actor, month calendar.Month) ([]Status, error) {
	stats, err := s.CategoryStats(ctx, a, month, category.Expense)
	if err != nil {
		return nil, err
	}
	result := []Status{}
	for _, item := range stats.Items {
		if item.Limit != nil {
			result = append(result, newStatus(item))
		}
	}
	slices.SortStableFunc(result, func(x, y Status) int { return cmp.Compare(y.Used, x.Used) })
	return result, nil
}

// newStatus reads the state of a category that has a limit.
func newStatus(item CategoryTotal) Status {
	result := Status{
		CategoryID: *item.CategoryID, Name: *item.Name, Icon: *item.Icon, Color: *item.Color,
		Spent: item.Total, Limit: *item.Limit, Left: *item.Left, Used: percent(item.Total, *item.Limit), State: "ok",
	}
	switch {
	case item.Total > *item.Limit:
		result.State = "over"
	case item.Total*100 >= *item.Limit*nearLimit:
		result.State = "near"
	}
	return result
}

// ForecastBalance projects wallet money. A nil until means the end of next month.
func (s *Service) ForecastBalance(ctx context.Context, a actor.Actor, until *calendar.Date) (BalanceForecast, error) {
	state, err := s.newOutlook(ctx, a, horizon(a, until))
	if err != nil {
		return BalanceForecast{}, err
	}
	return state.forecastBalance(), nil
}

func horizon(a actor.Actor, until *calendar.Date) calendar.Date {
	if until != nil {
		return *until
	}
	return a.Today().Month().Add(1).Last()
}

// Assumption is one "what if". Type decides which other fields matter.
type Assumption struct {
	Name       string         `json:"name"` // only shown back
	Type       string         `json:"type"` // category_spending, purchase, add_recurring, remove_recurring or income
	CategoryID *uuid.UUID     `json:"category_id"`
	RuleID     *uuid.UUID     `json:"rule_id"`
	Percent    int            `json:"percent"`
	Kind       string         `json:"kind"`
	Amount     money.Amount   `json:"amount"`
	On         *calendar.Date `json:"on"`
	Frequency  string         `json:"frequency"`
}

// Situation is one side of a scenario.
type Situation struct {
	Month          MonthForecast   `json:"month"`
	Balance        BalanceForecast `json:"balance"`
	CashFlow       money.Amount    `json:"cash_flow"` // of Scenario.CashFlowMonth
	MonthlySurplus money.Amount    `json:"monthly_surplus"`
}

// Scenario compares the forecast before and after some assumptions.
type Scenario struct {
	Before Situation `json:"before"`
	After  Situation `json:"after"`
	// CashFlowMonth is the month of the first dated assumption, otherwise the next one.
	CashFlowMonth calendar.Month `json:"cash_flow_month"`
	// GoalsMonthlyNeeded is what all goals with a date require together each month.
	GoalsMonthlyNeeded money.Amount `json:"goals_monthly_needed"`
}

// Simulate applies assumptions to the forecast without storing anything.
func (s *Service) Simulate(ctx context.Context, a actor.Actor, assumptions []Assumption, until *calendar.Date) (Scenario, error) {
	if len(assumptions) == 0 || len(assumptions) > 10 {
		return Scenario{}, apperr.Invalid("changes", "OUT_OF_RANGE")
	}
	state, err := s.newOutlook(ctx, a, horizon(a, until))
	if err != nil {
		return Scenario{}, err
	}
	changed := state
	for _, assumption := range assumptions {
		if changed, err = changed.apply(assumption); err != nil {
			return Scenario{}, err
		}
		if !changed.fits() {
			return Scenario{}, apperr.Invalid("changes", "OUT_OF_RANGE")
		}
	}
	month := a.Today().Month().Add(1)
	if index := slices.IndexFunc(assumptions, func(item Assumption) bool { return item.On != nil }); index >= 0 {
		month = assumptions[index].On.Month()
	}
	result := Scenario{Before: state.situation(month), After: changed.situation(month), CashFlowMonth: month}
	goals, err := s.goals.List(ctx, a)
	for _, item := range goals {
		if item.MonthlyNeeded != nil {
			result.GoalsMonthlyNeeded += *item.MonthlyNeeded
		}
	}
	return result, err
}

// situation runs every forecast; month is the one whose cash flow is shown.
func (o outlook) situation(month calendar.Month) Situation {
	return Situation{Month: o.forecastMonth(), Balance: o.forecastBalance(), CashFlow: o.cashFlow(month), MonthlySurplus: o.monthlySurplus()}
}

// apply returns a copy of the outlook with one assumption added.
func (o outlook) apply(change Assumption) (outlook, error) {
	o.rules, o.extra = slices.Clone(o.rules), slices.Clone(o.extra)
	on := o.today
	if change.On != nil {
		on = *change.On
	}
	if change.Kind == "" {
		change.Kind = category.Expense
	}
	var check apperr.Checker
	validMoney := change.Amount > 0 && change.Amount <= money.Max
	validKind := change.Kind == category.Income || change.Kind == category.Expense
	switch change.Type {
	case "category_spending", "income":
		check.Require(change.Percent >= -100 && change.Percent <= 1000 && change.Percent != 0, "percent", "OUT_OF_RANGE")
	case "purchase", "add_recurring":
		check.Require(validMoney, "amount", "OUT_OF_RANGE")
		check.Require(validKind, "kind", "INVALID")
		check.Require(!on.Before(o.today), "on", "IN_THE_PAST")
		check.Require(on.DaysSince(o.today) <= maxHorizonDays, "on", "OUT_OF_RANGE")
	case "remove_recurring":
		known := change.RuleID != nil && slices.ContainsFunc(o.rules, func(rule recurring.Rule) bool { return rule.ID == *change.RuleID })
		check.Require(known, "rule_id", "NOT_FOUND")
	default:
		check.Require(false, "type", "INVALID")
	}
	if err := check.Err(); err != nil {
		return o, err
	}
	switch change.Type {
	case "category_spending":
		o.month, o.recent = o.month.scaled(change.CategoryID, change.Percent), o.recent.scaled(change.CategoryID, change.Percent)
	case "income":
		for index, rule := range o.rules {
			if rule.Kind == category.Income {
				o.rules[index].Amount = rule.Amount.MulDiv(int64(100+change.Percent), 100)
			}
		}
	case "purchase":
		delta := change.Amount
		if change.Kind == category.Expense {
			delta = -delta
		}
		o.extra = append(o.extra, event{on, delta})
	case "remove_recurring":
		o.rules = slices.DeleteFunc(o.rules, func(rule recurring.Rule) bool { return rule.ID == *change.RuleID })
	case "add_recurring":
		schedule, err := recurring.NewSchedule(change.Frequency, on)
		if err != nil {
			return o, err
		}
		o.rules = append(o.rules, recurring.Rule{
			Kind: change.Kind, Amount: change.Amount, Schedule: schedule, NextRunOn: schedule.First(on), IsActive: true,
		})
	}
	return o, nil
}

// GoalPlan says whether a goal is on track.
type GoalPlan struct {
	ID             uuid.UUID      `json:"id"`
	Name           string         `json:"name"`
	Target         money.Amount   `json:"target_amount"`
	Saved          money.Amount   `json:"saved"`
	Missing        money.Amount   `json:"missing"`
	TargetDate     *calendar.Date `json:"target_date"`
	MonthlyNeeded  *money.Amount  `json:"monthly_needed"`
	AverageDeposit money.Amount   `json:"average_monthly_deposit"` // net, last 90 days
	ProjectedMonth *string        `json:"projected_month"`         // nil when nothing is being saved
	Late           *bool          `json:"late"`                    // nil without a date or a projection
}

// GoalPlans holds every goal plan with the money an average month leaves.
type GoalPlans struct {
	Items          []GoalPlan   `json:"items"`
	AverageSurplus money.Amount `json:"average_monthly_surplus"` // last three full months
	MonthsUsed     int          `json:"months_used"`
	LowConfidence  bool         `json:"low_confidence"`
}

// goalAverageDeposits returns each goal's net monthly deposit rate averaged over the last 90 days.
func (s *Service) goalAverageDeposits(ctx context.Context, a actor.Actor, today calendar.Date) (map[uuid.UUID]money.Amount, error) {
	type deposit struct {
		GoalID uuid.UUID
		Net    money.Amount
	}
	deposits, err := postgres.All[deposit](ctx, s.pool, `SELECT goal_id, sum(CASE direction WHEN 'deposit' THEN amount ELSE -amount END) AS net
		FROM goal_entries WHERE user_id = $1 AND occurred_on > $2 GROUP BY goal_id`, a.UserID, today.AddDays(-paceDays))
	if err != nil {
		return nil, err
	}
	rates := make(map[uuid.UUID]money.Amount, len(deposits))
	for _, item := range deposits {
		rates[item.GoalID] = item.Net.MulDiv(1, 3).RoundUnits()
	}
	return rates, nil
}

// PlanGoals projects unfinished goals. id limits the result to one goal when not nil.
func (s *Service) PlanGoals(ctx context.Context, a actor.Actor, id *uuid.UUID) (GoalPlans, error) {
	goals, err := s.goals.List(ctx, a)
	if err != nil {
		return GoalPlans{}, err
	}
	today := a.Today()
	rates, err := s.goalAverageDeposits(ctx, a, today)
	if err != nil {
		return GoalPlans{}, err
	}
	months, err := s.months(ctx, a, today.Month().Add(-3), today.Month().Add(-1))
	if err != nil {
		return GoalPlans{}, err
	}
	result := GoalPlans{Items: []GoalPlan{}}
	for _, month := range months {
		if month.Income != 0 || month.Expense != 0 {
			result.AverageSurplus += month.Net
			result.MonthsUsed++
		}
	}
	result.LowConfidence = result.MonthsUsed == 0
	result.AverageSurplus = result.AverageSurplus.MulDiv(1, int64(max(1, result.MonthsUsed))).RoundUnits()
	for _, item := range goals {
		if (id != nil && *id != item.ID) || (id == nil && item.Missing == 0) {
			continue
		}
		plan := GoalPlan{
			ID: item.ID, Name: item.Name, Target: item.TargetAmount, Saved: item.Saved, Missing: item.Missing,
			TargetDate: item.TargetDate, MonthlyNeeded: item.MonthlyNeeded, AverageDeposit: rates[item.ID],
		}
		plan.project(today)
		result.Items = append(result.Items, plan)
	}
	if id != nil && len(result.Items) == 0 {
		return result, apperr.Missing("The goal")
	}
	return result, nil
}

// project estimates the finishing month from the average deposit.
func (p *GoalPlan) project(today calendar.Date) {
	if p.AverageDeposit <= 0 || p.Missing == 0 {
		return
	}
	months := int((p.Missing + p.AverageDeposit - 1) / p.AverageDeposit)
	if months > 1200 {
		return
	}
	projected := today.Month().Add(months)
	text := projected.String()
	p.ProjectedMonth = &text
	if p.TargetDate != nil {
		late := projected.First().After(p.TargetDate.Month().First())
		p.Late = &late
	}
}
