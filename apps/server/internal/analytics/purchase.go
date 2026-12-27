package analytics

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/recurring"
)

const (
	purchaseHorizonDays = 365
	defaultKeepDays     = 30
)

// Verdict classifies whether a one-time purchase is affordable.
type Verdict string

// Possible outcomes of a purchase check.
const (
	VerdictOK         Verdict = "ok"
	VerdictTight      Verdict = "tight"
	VerdictGoals      Verdict = "goals"
	VerdictShort      Verdict = "short"
	VerdictNeedIncome Verdict = "need_income"
)

// Purchase is something the user thinks of buying once.
type Purchase struct {
	Name         string         `json:"name"`
	Amount       money.Amount   `json:"amount"`
	On           *calendar.Date `json:"on"`            // nil means today
	Keep         *money.Amount  `json:"keep"`          // nil means 30 days of everyday spending
	GoalID       *uuid.UUID     `json:"goal_id"`       // the goal this purchase fulfills
	IncomeAmount *money.Amount  `json:"income_amount"` // only used when no income rule is active
	IncomeDay    *int           `json:"income_day"`
}

// IncomeUsed records the monthly income basis used in a purchase check.
type IncomeUsed struct {
	Amount money.Amount `json:"amount"`
	Day    *int         `json:"day"`
	Source string       `json:"source"` // rule or stated
}

// Delay is what a savings goal loses when a purchase dips into reserved money.
// Months is nil when nothing is being saved regularly.
type Delay struct {
	GoalID uuid.UUID    `json:"goal_id"`
	Name   string       `json:"name"`
	Amount money.Amount `json:"amount"`
	Months *int         `json:"months"`
}

// PurchaseDay is what happens when the purchase is made on one day.
type PurchaseDay struct {
	On        calendar.Date `json:"on"`
	Verdict   Verdict       `json:"verdict"`
	Lowest    money.Amount  `json:"lowest_balance"`
	LowestOn  calendar.Date `json:"lowest_on"`
	Reserved  money.Amount  `json:"reserved_for_goals"`
	Free      money.Amount  `json:"free"`
	FromGoals money.Amount  `json:"from_goals"`
	Delays    []Delay       `json:"delays"`
}

// PurchaseCheck is the answer to "can I buy this".
type PurchaseCheck struct {
	Name          string       `json:"name"`
	Amount        money.Amount `json:"amount"`
	Keep          money.Amount `json:"keep"`
	Income        *IncomeUsed  `json:"income"`
	Day           PurchaseDay  `json:"day"`
	Wait          *PurchaseDay `json:"wait"`
	LowConfidence bool         `json:"low_confidence"`
}

// goalReserve holds the parts of a savings goal needed for purchase checks.
type goalReserve struct {
	ID             uuid.UUID
	Name           string
	Target         money.Amount
	Saved          money.Amount
	TargetDate     *calendar.Date
	AverageDeposit money.Amount
}

// CheckPurchase evaluates whether a one-time purchase is affordable on the requested day,
// how it affects savings goals, and the earliest day within a year when it becomes comfortable.
func (s *Service) CheckPurchase(ctx context.Context, a actor.Actor, purchase Purchase) (PurchaseCheck, error) {
	today := a.Today()
	on, err := validatePurchase(&purchase, today)
	if err != nil {
		return PurchaseCheck{}, err
	}
	lastWait := maxWaitDay(today, on)
	until := lastWait.Month().Add(1).Last()
	state, err := s.newOutlook(ctx, a, until)
	if err != nil {
		return PurchaseCheck{}, err
	}
	goals, err := s.goals.List(ctx, a)
	if err != nil {
		return PurchaseCheck{}, err
	}
	rates, err := s.goalAverageDeposits(ctx, a, today)
	if err != nil {
		return PurchaseCheck{}, err
	}
	reserves := make([]goalReserve, 0, len(goals))
	foundGoal := purchase.GoalID == nil
	for _, item := range goals {
		if purchase.GoalID != nil && item.ID == *purchase.GoalID {
			foundGoal = true
			continue
		}
		reserves = append(reserves, goalReserve{
			ID:             item.ID,
			Name:           item.Name,
			Target:         item.TargetAmount,
			Saved:          item.Saved,
			TargetDate:     item.TargetDate,
			AverageDeposit: rates[item.ID],
		})
	}
	if !foundGoal {
		return PurchaseCheck{}, apperr.Invalid("goal_id", "NOT_FOUND")
	}
	return checkPurchase(state, reserves, purchase)
}

// validatePurchase normalizes and validates the user-provided purchase parameters.
func validatePurchase(purchase *Purchase, today calendar.Date) (calendar.Date, error) {
	purchase.Name = strings.TrimSpace(purchase.Name)
	on := today
	if purchase.On != nil {
		on = *purchase.On
	}
	var check apperr.Checker
	check.Text(purchase.Name, "name", true, 120)
	check.Require(purchase.Amount > 0 && purchase.Amount <= money.Max, "amount", "OUT_OF_RANGE")
	check.Require(!on.Before(today), "on", "IN_THE_PAST")
	check.Require(on.DaysSince(today) <= purchaseHorizonDays, "on", "OUT_OF_RANGE")
	check.Require(purchase.Keep == nil || (*purchase.Keep >= 0 && *purchase.Keep <= money.MaxBalance), "keep", "OUT_OF_RANGE")
	check.Require(purchase.IncomeAmount == nil || (*purchase.IncomeAmount > 0 && *purchase.IncomeAmount <= money.Max), "income_amount", "OUT_OF_RANGE")
	check.Require(purchase.IncomeDay == nil || (*purchase.IncomeDay >= 1 && *purchase.IncomeDay <= 31), "income_day", "OUT_OF_RANGE")
	return on, check.Err()
}

// maxWaitDay returns the furthest candidate day whose evaluation window still fits inside maxHorizonDays.
func maxWaitDay(today, on calendar.Date) calendar.Date {
	limit := on.AddDays(purchaseHorizonDays)
	maxUntil := today.AddDays(maxHorizonDays)
	for limit.Month().Add(1).Last().After(maxUntil) {
		limit = limit.AddDays(-1)
	}
	return limit
}

// checkPurchase runs the pure purchase affordability calculation without database access.
func checkPurchase(state outlook, goals []goalReserve, purchase Purchase) (PurchaseCheck, error) {
	on, err := validatePurchase(&purchase, state.today)
	if err != nil {
		return PurchaseCheck{}, err
	}
	state.rules = slices.Clone(state.rules)
	income := resolveIncome(&state, purchase)

	keep := state.recent.over(defaultKeepDays)
	if purchase.Keep != nil {
		keep = *purchase.Keep
	}

	lastWait := maxWaitDay(state.today, on)
	until := lastWait.Month().Add(1).Last()
	if until.After(state.until) {
		state.until = until
	}
	series := state.balances(state.until)

	sortedGoals := slices.Clone(goals)
	if purchase.GoalID != nil {
		sortedGoals = slices.DeleteFunc(sortedGoals, func(g goalReserve) bool { return g.ID == *purchase.GoalID })
	}
	sortGoalsForDelay(sortedGoals)

	day := evaluatePurchaseDay(state.today, on, purchase.Amount, keep, series, sortedGoals)
	result := PurchaseCheck{
		Name:          purchase.Name,
		Amount:        purchase.Amount,
		Keep:          keep,
		Income:        income,
		Day:           day,
		LowConfidence: state.recent.days < confidentDays,
	}

	if income == nil && day.Verdict != VerdictOK {
		result.Day.Verdict = VerdictNeedIncome
		return result, nil
	}

	if day.Verdict != VerdictOK {
		for candidate := on.AddDays(1); !candidate.After(lastWait); candidate = candidate.AddDays(1) {
			next := evaluatePurchaseDay(state.today, candidate, purchase.Amount, keep, series, sortedGoals)
			if next.Verdict == VerdictOK {
				result.Wait = &next
				break
			}
		}
	}
	return result, nil
}

// resolveIncome determines the monthly income basis from active income rules or stated pay.
// When stated pay is used, a synthetic monthly rule starting strictly after today is appended.
func resolveIncome(state *outlook, purchase Purchase) *IncomeUsed {
	var incomeRules []recurring.Rule
	for _, rule := range state.rules {
		if rule.Kind == category.Income {
			incomeRules = append(incomeRules, rule)
		}
	}
	if len(incomeRules) > 0 {
		if len(incomeRules) == 1 && incomeRules[0].Frequency == recurring.Monthly && incomeRules[0].Every == 1 && incomeRules[0].MonthDay != nil {
			day := int(*incomeRules[0].MonthDay)
			return &IncomeUsed{Amount: incomeRules[0].Amount, Day: &day, Source: "rule"}
		}
		var yearly money.Amount
		yearEnd := state.today.AddDays(364)
		for _, rule := range incomeRules {
			yearly += rule.Amount * money.Amount(len(rule.Between(rule.NextRunOn, yearEnd)))
		}
		return &IncomeUsed{Amount: yearly.MulDiv(1, 12).RoundUnits(), Source: "rule"}
	}
	if purchase.IncomeAmount != nil && purchase.IncomeDay != nil {
		monthDay := int16(*purchase.IncomeDay)
		schedule := recurring.Schedule{Frequency: recurring.Monthly, Every: 1, MonthDay: &monthDay}
		firstRun := schedule.First(state.today.AddDays(1))
		state.rules = append(state.rules, recurring.Rule{
			Kind:      category.Income,
			Amount:    *purchase.IncomeAmount,
			Schedule:  schedule,
			NextRunOn: firstRun,
			IsActive:  true,
		})
		day := *purchase.IncomeDay
		return &IncomeUsed{Amount: *purchase.IncomeAmount, Day: &day, Source: "stated"}
	}
	return nil
}

// sortGoalsForDelay orders goals so money is taken from undated goals first, then from the
// farthest target date first, with a deterministic name/id tie-breaker.
func sortGoalsForDelay(goals []goalReserve) {
	slices.SortFunc(goals, func(x, y goalReserve) int {
		if x.TargetDate == nil && y.TargetDate != nil {
			return -1
		}
		if x.TargetDate != nil && y.TargetDate == nil {
			return 1
		}
		if x.TargetDate != nil && y.TargetDate != nil {
			if y.TargetDate.After(*x.TargetDate) {
				return 1
			}
			if x.TargetDate.After(*y.TargetDate) {
				return -1
			}
		}
		return cmp.Or(strings.Compare(x.Name, y.Name), strings.Compare(x.ID.String(), y.ID.String()))
	})
}

// projectedGoalSaved returns how much money is reserved for a goal on day d.
func projectedGoalSaved(g goalReserve, today, on calendar.Date) money.Amount {
	saved := g.Saved
	if saved < 0 {
		saved = 0
	}
	months := on.Month().Sub(today.Month())
	if months <= 0 || g.AverageDeposit <= 0 {
		return saved
	}
	capAmount := max(saved, g.Target)
	projected := saved + g.AverageDeposit*money.Amount(months)
	if projected > capAmount {
		return capAmount
	}
	return projected
}

// evaluatePurchaseDay computes the verdict, lowest point, reserved goal money and delays
// for making the purchase on a single day.
func evaluatePurchaseDay(today, on calendar.Date, amount, keep money.Amount, series []dayBalance, goals []goalReserve) PurchaseDay {
	startIdx := on.DaysSince(today)
	endIdx := on.Month().Add(1).Last().DaysSince(today)
	if startIdx < 0 {
		startIdx = 0
	}
	if endIdx >= len(series) {
		endIdx = len(series) - 1
	}

	minPoint := series[startIdx]
	for idx := startIdx + 1; idx <= endIdx; idx++ {
		if series[idx].balance < minPoint.balance {
			minPoint = series[idx]
		}
	}
	lowest := minPoint.balance - amount

	var reserved money.Amount
	projected := make([]money.Amount, len(goals))
	for i, g := range goals {
		projected[i] = projectedGoalSaved(g, today, on)
		reserved += projected[i]
	}
	free := lowest - reserved

	var verdict Verdict
	switch {
	case free >= keep:
		verdict = VerdictOK
	case free >= 0:
		verdict = VerdictTight
	case lowest >= 0:
		verdict = VerdictGoals
	default:
		verdict = VerdictShort
	}

	var fromGoals money.Amount
	if free < 0 && reserved > 0 {
		fromGoals = min(amount, min(reserved, -free))
	}
	delays := []Delay{}
	remaining := fromGoals
	for i, g := range goals {
		if remaining <= 0 {
			break
		}
		available := projected[i]
		if available <= 0 {
			continue
		}
		taken := min(remaining, available)
		remaining -= taken
		delay := Delay{GoalID: g.ID, Name: g.Name, Amount: taken}
		if g.AverageDeposit > 0 {
			months := int((taken + g.AverageDeposit - 1) / g.AverageDeposit)
			delay.Months = &months
		}
		delays = append(delays, delay)
	}

	return PurchaseDay{
		On:        on,
		Verdict:   verdict,
		Lowest:    lowest,
		LowestOn:  minPoint.day,
		Reserved:  reserved,
		Free:      free,
		FromGoals: fromGoals,
		Delays:    delays,
	}
}
