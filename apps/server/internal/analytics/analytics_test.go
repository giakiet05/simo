package analytics

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo-online/server/internal/calendar"
	"simo-online/server/internal/money"
	"simo-online/server/internal/recurring"
)

const million = 1_000_000

func date(t *testing.T, text string) calendar.Date {
	t.Helper()
	value, err := calendar.ParseDate(text)
	require.NoError(t, err)
	return value
}

func vnd(units int64) money.Amount { return money.FromUnits(units) }

// spend builds an expense for calculations that need no database.
func spend(t *testing.T, on, name, note string, units int64) entry {
	t.Helper()
	day := date(t, on)
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(name))
	return entry{
		ID: uuid.New(), Kind: "expense", Amount: vnd(units), CategoryID: &id, CategoryName: &name,
		WalletName: "Cash", OccurredOn: day, CreatedAt: day.Time().Add(12 * time.Hour), Note: note,
	}
}

// rentMonth is the worked example of the design document: day 10 of a 30-day month,
// 10 million spent of which 7 is rent, 1 million still due, 15 million spent the month before.
func rentMonth(t *testing.T) outlook {
	today := date(t, "2026-11-10")
	monthDay := int16(20)
	return outlook{
		today: today, until: date(t, "2026-11-30"), balance: vnd(8 * million), previous: vnd(15 * million),
		earned: vnd(12 * million),
		spent:  vnd(10 * million), recurring: vnd(7 * million),
		month:  pace{days: 10, byCategory: map[uuid.UUID]money.Amount{uuid.Nil: vnd(3 * million)}},
		recent: pace{days: 90, byCategory: map[uuid.UUID]money.Amount{uuid.Nil: vnd(27 * million)}},
		rules: []recurring.Rule{
			{ID: uuid.New(), Kind: "expense", Amount: vnd(million), NextRunOn: date(t, "2026-11-20"), Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &monthDay}},
		},
	}
}

func TestMonthForecastSeparatesRent(t *testing.T) {
	result := rentMonth(t).forecastMonth()
	assert.Equal(t, vnd(300_000), result.FlexiblePerDay)
	assert.Equal(t, vnd(17*million), result.Forecast)
	assert.Equal(t, "2026-10", result.PreviousMonth.String())
	assert.Equal(t, vnd(2*million), result.Change)
	assert.True(t, result.LowConfidence)
}

func TestMonthForecastOnTheLastDay(t *testing.T) {
	state := rentMonth(t)
	state.today = date(t, "2026-11-30")
	state.rules = nil
	result := state.forecastMonth()
	assert.Equal(t, 0, result.DaysLeft)
	assert.Equal(t, state.spent, result.Forecast)
	assert.Equal(t, vnd(-5*million), result.Change)
}

func TestCashFlowOfAMonth(t *testing.T) {
	state := rentMonth(t)
	// 12 earned - 10 spent - 1 still due - 0.3 * 20 days
	assert.Equal(t, vnd(-5*million), state.cashFlow(state.today.Month()))
	// Rent of 1 and 0.3 * 31 days, seen from the 90-day pace.
	assert.Equal(t, vnd(-10_300_000), state.cashFlow(state.today.Month().Add(1)))
	on := date(t, "2026-12-24")
	after, err := state.apply(Assumption{Type: "purchase", Amount: vnd(5 * million), On: &on})
	require.NoError(t, err)
	assert.Equal(t, vnd(-15_300_000), after.cashFlow(on.Month()))
	assert.Equal(t, state.cashFlow(state.today.Month()), after.cashFlow(state.today.Month()), "only the month of the purchase changes")
}

func TestStatusStartsWarningAtThreeQuarters(t *testing.T) {
	for spent, want := range map[int64]string{749: "ok", 750: "near", 1000: "near", 1001: "over"} {
		id, text, limit, left := uuid.New(), "Food", vnd(1000), vnd(1000-spent)
		got := newStatus(CategoryTotal{CategoryID: &id, Name: &text, Icon: &text, Color: &text, Total: vnd(spent), Limit: &limit, Left: &left})
		assert.Equal(t, want, got.State, spent)
	}
}

func TestBalanceForecastFindsLowestDay(t *testing.T) {
	state := rentMonth(t)
	monthDay := int16(25)
	state.rules = append(state.rules, recurring.Rule{
		Kind: "income", Amount: vnd(15 * million), NextRunOn: date(t, "2026-11-25"),
		Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &monthDay},
	})
	result := state.forecastBalance()
	// 8 - 1 + 15 - 0.3 * 20 days
	assert.Equal(t, vnd(16*million), result.Forecast)
	// The day before payday: 8 - 1 - 0.3 * 14
	assert.Equal(t, vnd(2_800_000), result.LowestBalance)
	assert.Equal(t, "2026-11-24", result.LowestOn.String())
	assert.False(t, result.NoIncomeRule)
	assert.False(t, result.LowConfidence)
}

func TestScenarioLeavesOriginalUntouched(t *testing.T) {
	before := rentMonth(t)
	after, err := before.apply(Assumption{Type: "category_spending", Percent: -20})
	require.NoError(t, err)
	assert.Equal(t, vnd(15_800_000), after.forecastMonth().Forecast)

	after, err = after.apply(Assumption{Type: "purchase", Kind: "expense", Amount: vnd(5 * million)})
	require.NoError(t, err)
	assert.Equal(t, vnd(20_800_000), after.forecastMonth().Forecast)

	after, err = after.apply(Assumption{Type: "remove_recurring", RuleID: &before.rules[0].ID})
	require.NoError(t, err)
	assert.Equal(t, vnd(19_800_000), after.forecastMonth().Forecast)

	after, err = after.apply(Assumption{Type: "add_recurring", Kind: "expense", Amount: vnd(100_000), Frequency: "week"})
	require.NoError(t, err)
	assert.Equal(t, vnd(20_100_000), after.forecastMonth().Forecast, "runs on the 10th, 17th and 24th")

	assert.Equal(t, vnd(17*million), before.forecastMonth().Forecast)
	for _, invalid := range []Assumption{{Type: "wish"}, {Type: "purchase", Kind: "expense"}, {Type: "remove_recurring"}, {Type: "income"}} {
		_, err := before.apply(invalid)
		assert.Error(t, err)
	}
}

func TestAggregate(t *testing.T) {
	items := []entry{
		spend(t, "2026-12-21", "Food", "", 40_000), spend(t, "2026-12-22", "Food", "", 60_000),
		spend(t, "2026-12-28", "Food", "", 50_000), spend(t, "2026-12-28", "Travel", "", 150_000),
	}
	query := Query{From: date(t, "2026-12-01"), To: date(t, "2026-12-31"), Kind: "expense", GroupBy: "category"}
	result := aggregate(items, query, date(t, "2026-12-30"))
	assert.Equal(t, Summary{Total: vnd(300_000), Count: 4, Average: vnd(75_000), Median: vnd(55_000), Largest: vnd(150_000), Smallest: vnd(40_000)}, result.Summary)
	assert.Equal(t, 30, result.Days)
	assert.Equal(t, vnd(10_000), result.PerDay)
	require.Len(t, result.Groups, 2)
	assert.Equal(t, 50.0, result.Groups[0].Share)

	query.GroupBy = "week"
	result = aggregate(items, query, date(t, "2026-12-30"))
	assert.Equal(t, []string{"2026-12-21", "2026-12-28"}, []string{result.Groups[0].Key, result.Groups[1].Key})

	empty := aggregate(nil, query, date(t, "2026-12-30"))
	assert.Zero(t, empty.Summary)
}

func TestQueryFilterIgnoresAccents(t *testing.T) {
	items := []entry{spend(t, "2026-12-21", "Ăn uống", "Cơm gà", 1), spend(t, "2026-12-21", "Đi lại", "Xe", 1)}
	assert.Len(t, Query{Kind: "expense", Text: "com ga"}.filter(items), 1)
	assert.Len(t, Query{Kind: "expense", Text: "DI LAI"}.filter(items), 1)
	assert.Len(t, Query{Kind: "income"}.filter(items), 0)
	assert.Len(t, Query{Kind: "expense", Uncategorized: true}.filter(items), 0)
	assert.Len(t, Query{Kind: "expense", CategoryIDs: []uuid.UUID{*items[0].CategoryID}}.filter(items), 1)
}

func TestCompareRanksByContribution(t *testing.T) {
	result := compare(
		[]entry{spend(t, "2026-12-01", "Shopping", "", 2_000_000), spend(t, "2026-12-01", "Food", "", 500_000)},
		[]entry{spend(t, "2026-11-01", "Shopping", "", 300_000), spend(t, "2026-11-01", "Food", "", 900_000), spend(t, "2026-11-01", "Fun", "", 100_000)},
	)
	assert.Equal(t, vnd(1_200_000), result.Change)
	assert.InDelta(t, 92.3, *result.ChangePercent, 0.01)
	assert.Equal(t, []string{"Shopping", "Food", "Fun"}, []string{result.ByCategory[0].Name, result.ByCategory[1].Name, result.ByCategory[2].Name})
	assert.Equal(t, vnd(-400_000), result.ByCategory[1].Change)
	assert.Nil(t, compare(nil, nil).ChangePercent)
}

func TestFindAnomalies(t *testing.T) {
	var items []entry
	for _, on := range []string{"2026-09-10", "2026-10-02", "2026-10-10", "2026-10-20", "2026-11-02", "2026-11-05", "2026-11-10", "2026-12-01", "2026-12-02", "2026-12-03"} {
		items = append(items, spend(t, on, "Food", "Meal "+on, 50_000))
	}
	items = append(items,
		spend(t, "2026-12-05", "Food", "Wedding dinner", 900_000),
		spend(t, "2026-12-06", "Food", "Cà phê", 30_000), spend(t, "2026-12-06", "Food", "ca phe", 30_000),
		spend(t, "2026-12-09", "Food", "ca phe", 30_000),
	)
	result := findAnomalies(items, date(t, "2026-12-10"), "VND")
	require.Len(t, result.Large, 1)
	assert.Equal(t, "Wedding dinner", result.Large[0].Note)
	require.Len(t, result.Duplicates, 1)
	assert.Len(t, result.Duplicates[0], 2)
	require.Len(t, result.Surges, 1)
	assert.Equal(t, vnd(100_000), result.Surges[0].Average)
	assert.False(t, result.LowConfidence)
	assert.True(t, findAnomalies(nil, date(t, "2026-12-10"), "VND").LowConfidence)
}

func TestDetectRecurring(t *testing.T) {
	items := []entry{
		spend(t, "2026-09-05", "Bills", "Tiền điện", 500_000), spend(t, "2026-10-05", "Bills", "tien dien", 520_000), spend(t, "2026-11-05", "Bills", "Tiền điện", 510_000),
		spend(t, "2026-11-01", "Fun", "Badminton", 80_000), spend(t, "2026-11-08", "Fun", "Badminton", 80_000), spend(t, "2026-11-15", "Fun", "Badminton", 80_000),
		spend(t, "2026-11-01", "Food", "Coffee", 30_000), spend(t, "2026-11-03", "Food", "Coffee", 30_000), spend(t, "2026-11-20", "Food", "Coffee", 30_000),
		spend(t, "2026-09-01", "Shop", "Gifts", 100_000), spend(t, "2026-10-01", "Shop", "Gifts", 300_000), spend(t, "2026-11-01", "Shop", "Gifts", 100_000),
	}
	found := detectRecurring(items, map[string]bool{})
	require.Len(t, found, 2)
	assert.Equal(t, "month", found[0].Frequency)
	assert.Equal(t, "Tiền điện", found[0].Name)
	assert.Equal(t, "week", found[1].Frequency)
	assert.Len(t, detectRecurring(items, map[string]bool{"expensetien dien": true}), 1)
}

func TestGoalProjection(t *testing.T) {
	target := date(t, "2027-03-31")
	plan := GoalPlan{Missing: vnd(10 * million), AverageDeposit: vnd(2 * million), TargetDate: &target}
	plan.project(date(t, "2026-12-25"))
	assert.Equal(t, "2027-05", *plan.ProjectedMonth)
	assert.True(t, *plan.Late)
	idle := GoalPlan{Missing: vnd(million)}
	idle.project(date(t, "2026-12-25"))
	assert.Nil(t, idle.ProjectedMonth)
}

func TestCalculate(t *testing.T) {
	for expression, want := range map[string]string{
		"(860000 - 60000) / 4": "200000", "0.1+0.2": "0.3", "10/3": "3.333333", "-5*-2": "10",
		"200000*8%": "16000", "2+3×4−1": "13", "1_000/8": "125", "100": "100",
	} {
		got, err := Calculate(expression)
		require.NoError(t, err, expression)
		assert.Equal(t, want, got, expression)
	}
	for _, expression := range []string{"", "1/0", "2+", "(1", "1..2", "rm -rf", "1e9", "2 ** 3"} {
		_, err := Calculate(expression)
		assert.Error(t, err, expression)
	}
}
