package tools

import (
	"context"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/analytics"
	"simo-online/server/internal/calendar"
)

// statsInput is the argument of stats_query.
type statsInput struct {
	From          calendar.Date `json:"from"`
	To            calendar.Date `json:"to"`
	Kind          string        `json:"kind"`
	GroupBy       string        `json:"group_by"`
	WalletIDs     []uuid.UUID   `json:"wallet_ids"`
	CategoryIDs   []uuid.UUID   `json:"category_ids"`
	Uncategorized bool          `json:"uncategorized"`
	Text          string        `json:"text"`
	shown
}

// compareInput is the argument of stats_compare. Dates win over months.
type compareInput struct {
	Kind          string          `json:"kind"`
	Month         *calendar.Month `json:"month"`
	PreviousMonth *calendar.Month `json:"previous_month"`
	From          *calendar.Date  `json:"from"`
	To            *calendar.Date  `json:"to"`
	PreviousFrom  *calendar.Date  `json:"previous_from"`
	PreviousTo    *calendar.Date  `json:"previous_to"`
	shown
}

// untilInput is the argument of balance_forecast.
type untilInput struct {
	Until *calendar.Date `json:"until"`
	shown
}

// scenarioInput is the argument of scenario_simulate.
type scenarioInput struct {
	Changes []analytics.Assumption `json:"changes"`
	Until   *calendar.Date         `json:"until"`
	shown
}

// analysisTools compute and never write.
func (s Services) analysisTools() []*Tool {
	return []*Tool{
		define("stats_query", "Total, count, average, median, largest and smallest of income or expenses, optionally grouped with shares.",
			fields{
				"from!": "", "to!": "", "kind!": "enum(expense,income)", "group_by": "enum(day,week,month,weekday,category,wallet)",
				"wallet_ids": "", "category_ids": "", "uncategorized": "", "text": "Words in the note, category or wallet.", "show!": showText,
			},
			func(ctx context.Context, a actor.Actor, input statsInput) (Result, error) {
				data, err := s.Stats.StatsQuery(ctx, a, analytics.Query{
					From: input.From, To: input.To, Kind: input.Kind, GroupBy: input.GroupBy, WalletIDs: input.WalletIDs,
					CategoryIDs: input.CategoryIDs, Uncategorized: input.Uncategorized, Text: input.Text,
				})
				card := input.card("stats", map[string]any{"group_by": input.GroupBy, "result": data})
				return Result{Data: data, Card: card}, err
			}),
		define("stats_compare", "Why one period differs from another, by category. By default this month against the previous one over the same number of days.",
			fields{
				"kind!": "enum(expense,income)", "month": "YYYY-MM", "previous_month": "YYYY-MM", "from": "", "to": "",
				"previous_from": "", "previous_to": "", "show!": showText,
			}, s.compare),
		define("month_forecast", "Expected spending at the end of this month compared with the whole previous month. upcoming_planned are recurring payments not made yet.",
			fields{"show!": showText},
			func(ctx context.Context, a actor.Actor, input shown) (Result, error) {
				data, err := s.Stats.ForecastMonth(ctx, a)
				return Result{Data: data, Card: input.card("month_forecast", data)}, err
			}),
		define("balance_forecast", "Expected wallet money on a future day and the lowest point before it.",
			fields{"until": "Last day. Omit for the end of next month.", "show!": showText},
			func(ctx context.Context, a actor.Actor, input untilInput) (Result, error) {
				data, err := s.Stats.ForecastBalance(ctx, a, input.Until)
				return Result{Data: data, Card: input.card("balance_forecast", data)}, err
			}),
		define("spending_anomalies", "Recent expenses that look unusually large or entered twice, and categories growing fast. Present them as worth a look, not as mistakes.",
			fields{"show!": showText},
			func(ctx context.Context, a actor.Actor, input shown) (Result, error) {
				data, err := s.Stats.FindAnomalies(ctx, a)
				return Result{Data: data, Card: input.card("anomalies", data)}, err
			}),
		define("recurring_detect", "Repeated payments that have no recurring rule yet. Offer to create the rule; do not create it unasked.",
			fields{"show!": showText},
			func(ctx context.Context, a actor.Actor, input shown) (Result, error) {
				items, err := s.Stats.DetectRecurring(ctx, a)
				data := map[string]any{"items": items}
				return Result{Data: data, Card: input.card("repetitions", data)}, err
			}),
		define("goal_plan", "Whether saving goals are on track: needed and actual monthly deposits, expected finish and average monthly surplus.",
			fields{"id": "One goal. Omit for all unfinished goals.", "show!": showText},
			func(ctx context.Context, a actor.Actor, input optionalID) (Result, error) {
				data, err := s.Stats.PlanGoals(ctx, a, input.ID)
				return Result{Data: data, Card: input.card("goal_plan", data)}, err
			}),
		define("scenario_simulate", "Compare the forecast before and after assumptions: spending of this month, wallet money, and the cash flow of the month the change happens in. Use it to answer whether something is affordable. Nothing is saved.",
			fields{
				"changes!":            "",
				"changes.type!":       "enum(category_spending,purchase,add_recurring,remove_recurring,income)",
				"changes.name":        "purchase and add_recurring: a short name such as Laptop.",
				"changes.category_id": "category_spending: omit for all everyday spending.",
				"changes.percent":     "category_spending and income: -20 means 20 percent less.",
				"changes.kind":        "enum(expense,income) purchase and add_recurring; expense by default.",
				"changes.amount":      "purchase and add_recurring. " + moneyText,
				"changes.on":          "purchase: the day; add_recurring: the first run. " + dateText,
				"changes.frequency":   "enum(day,week,month,year) add_recurring.",
				"changes.rule_id":     "remove_recurring.",
				"until":               "Last day of the balance forecast. Omit for the end of next month.",
				"show!":               showText,
			},
			func(ctx context.Context, a actor.Actor, input scenarioInput) (Result, error) {
				data, err := s.Stats.Simulate(ctx, a, input.Changes, input.Until)
				return Result{Data: data, Card: input.card("scenario", map[string]any{"changes": input.Changes, "result": data})}, err
			}),
		define("calculate", "Exact arithmetic with + - * / ( ) and %. Use it for every calculation the other tools do not cover, such as splitting a bill.",
			fields{"expression!": "Numbers and operators only.", "show!": showText},
			func(_ context.Context, _ actor.Actor, input struct {
				Expression string `json:"expression"`
				shown
			}) (Result, error) {
				value, err := analytics.Calculate(input.Expression)
				data := map[string]any{"expression": input.Expression, "result": value}
				return Result{Data: data, Card: input.card("calculation", data)}, err
			}),
	}
}

func (s Services) compare(ctx context.Context, a actor.Actor, input compareInput) (Result, error) {
	var data analytics.Comparison
	var err error
	if input.From != nil && input.To != nil && input.PreviousFrom != nil && input.PreviousTo != nil {
		data, err = s.Stats.ComparePeriods(ctx, a, input.Kind, *input.From, *input.To, *input.PreviousFrom, *input.PreviousTo)
	} else {
		month := a.Today().Month()
		if input.Month != nil {
			month = *input.Month
		}
		previous := month.Add(-1)
		if input.PreviousMonth != nil {
			previous = *input.PreviousMonth
		}
		data, err = s.Stats.Compare(ctx, a, input.Kind, month, previous)
	}
	return Result{Data: data, Card: input.card("comparison", data)}, err
}
