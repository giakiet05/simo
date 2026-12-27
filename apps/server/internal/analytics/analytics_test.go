package analytics

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/calendar"
	"simo/server/internal/money"
	"simo/server/internal/recurring"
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
		ID: uuid.New(), Kind: "expense", Amount: vnd(units), CategoryID: &id, CategoryName: name,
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
	today := date(t, "2026-11-20")
	items := []entry{
		spend(t, "2026-09-05", "Bills", "Tiền điện", 500_000), spend(t, "2026-10-05", "Bills", "tien dien", 520_000), spend(t, "2026-11-05", "Bills", "Tiền điện", 510_000),
		spend(t, "2026-11-01", "Fun", "Badminton", 80_000), spend(t, "2026-11-08", "Fun", "Badminton", 80_000), spend(t, "2026-11-15", "Fun", "Badminton", 80_000),
		spend(t, "2026-11-01", "Food", "Coffee", 30_000), spend(t, "2026-11-03", "Food", "Coffee", 30_000), spend(t, "2026-11-20", "Food", "Coffee", 30_000),
		spend(t, "2026-09-01", "Shop", "Gifts", 100_000), spend(t, "2026-10-01", "Shop", "Gifts", 300_000), spend(t, "2026-11-01", "Shop", "Gifts", 100_000),
	}
	found := detectRecurring(items, map[string]bool{}, today)
	require.Len(t, found, 2)
	assert.Equal(t, "month", found[0].Frequency)
	assert.Equal(t, "Tiền điện", found[0].Name)
	assert.Equal(t, "week", found[1].Frequency)
	assert.Len(t, detectRecurring(items, map[string]bool{"expensetien dien": true}, today), 1)
}

func TestPaymentKeyAndCleanName(t *testing.T) {
	assert.Equal(t, paymentKey("Netflix T12"), paymentKey("netflix tháng 11"))
	assert.Equal(t, paymentKey("Netflix T12"), paymentKey("Netflix 12/2026"))
	assert.Equal(t, paymentKey("Netflix T12"), paymentKey("Netflix 5-12"))
	assert.Equal(t, "netflix", paymentKey("Netflix T12"))
	key, name := splitPaymentNote("Netflix tháng 12")
	assert.Equal(t, "netflix", key)
	assert.Equal(t, "Netflix", name)

	// Stripping everything falls back to the folded plain note, never empty.
	key, name = splitPaymentNote("Tháng 12")
	assert.Equal(t, "thang 12", key)
	assert.Equal(t, "Tháng 12", name)

	// "tháng" not followed by a number stays intact.
	key, name = splitPaymentNote("Gửi xe tháng")
	assert.Equal(t, "gui xe thang", key)
	assert.Equal(t, "Gửi xe tháng", name)

	// Numbers stripped: iPhone 15 and iPhone 16 share a key.
	assert.Equal(t, paymentKey("iPhone 15"), paymentKey("iPhone 16"))
}

func TestRegularPaymentsSpecExamples(t *testing.T) {
	today := date(t, "2026-12-14")
	items := []entry{
		// ChatGPT Plus 499k on day 3, 4 times -> found, 5,988,000/yr
		spend(t, "2026-09-03", "Fun", "ChatGPT Plus T9", 499_000),
		spend(t, "2026-10-03", "Fun", "ChatGPT Plus T10", 499_000),
		spend(t, "2026-11-03", "Fun", "ChatGPT Plus T11", 499_000),
		spend(t, "2026-12-03", "Fun", "ChatGPT Plus T12", 499_000),
		// Gửi xe tháng 150k, months 8, 9, 11, 12 (skipped month 10) -> found, 1,800,000/yr
		spend(t, "2026-08-05", "Travel", "Gửi xe tháng", 150_000),
		spend(t, "2026-09-05", "Travel", "Gửi xe tháng", 150_000),
		spend(t, "2026-11-05", "Travel", "Gửi xe tháng", 150_000),
		spend(t, "2026-12-05", "Travel", "Gửi xe tháng", 150_000),
		// iCloud 59, 59, 59 then 79k on day 8 -> found, 948,000/yr, previous 59,000
		spend(t, "2026-09-08", "Bills", "iCloud", 59_000),
		spend(t, "2026-10-08", "Bills", "iCloud", 59_000),
		spend(t, "2026-11-08", "Bills", "iCloud", 59_000),
		spend(t, "2026-12-08", "Bills", "iCloud", 79_000),
		// Netflix last in September -> stale, not found
		spend(t, "2026-07-10", "Fun", "Netflix Old", 260_000),
		spend(t, "2026-08-10", "Fun", "Netflix Old", 260_000),
		spend(t, "2026-09-10", "Fun", "Netflix Old", 260_000),
		// Electricity 450, 620, 380k -> fluctuates too much, not found
		spend(t, "2026-10-10", "Bills", "Tiền điện", 450_000),
		spend(t, "2026-11-10", "Bills", "Tiền điện", 620_000),
		spend(t, "2026-12-10", "Bills", "Tiền điện", 380_000),
		// Gym only 2 times -> not enough yet
		spend(t, "2026-11-10", "Health", "Gym", 500_000),
		spend(t, "2026-12-10", "Health", "Gym", 500_000),
	}
	day1, day10, day15, day20, day2 := int16(1), int16(10), int16(15), int16(20), int16(2)
	rules := []recurring.Rule{
		{ID: uuid.New(), Kind: "expense", Name: "Tiền thuê căn hộ", Amount: vnd(7_000_000), IsActive: true, NextRunOn: date(t, "2027-01-01"), Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day1}},
		{ID: uuid.New(), Kind: "expense", Name: "Thẻ tập gym", Amount: vnd(800_000), IsActive: true, NextRunOn: date(t, "2027-01-10"), Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day10}},
		{ID: uuid.New(), Kind: "expense", Name: "Cà phê sáng", Amount: vnd(25_000), IsActive: true, NextRunOn: date(t, "2026-12-15"), Schedule: recurring.Schedule{Frequency: "day", Every: 1, Weekdays: []int16{2, 3, 4, 5, 6, 7}}},
		{ID: uuid.New(), Kind: "expense", Name: "Internet Viettel", Amount: vnd(330_000), IsActive: true, NextRunOn: date(t, "2026-12-20"), Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day20}},
		{ID: uuid.New(), Kind: "expense", Name: "Netflix Premium", Amount: vnd(260_000), IsActive: true, NextRunOn: date(t, "2026-12-15"), Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day15}},
		// Paused rule does not count toward yearly total.
		{ID: uuid.New(), Kind: "expense", Name: "Spotify Premium", Amount: vnd(59_000), IsActive: false, NextRunOn: date(t, "2027-01-02"), Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day2}},
		// Income rule does not count toward regular expense total.
		{ID: uuid.New(), Kind: "income", Name: "Lương tháng", Amount: vnd(35_000_000), IsActive: true, NextRunOn: date(t, "2027-01-05"), Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day1}},
	}
	res := regularPayments(items, rules, nil, today)
	assert.Equal(t, vnd(117_216_000), res.Yearly)
	require.Len(t, res.Found, 3)
	assert.Equal(t, "ChatGPT Plus", res.Found[0].Name)
	assert.Equal(t, vnd(5_988_000), res.Found[0].Yearly)
	assert.Equal(t, "2027-01-03", res.Found[0].NextOn.String())
	assert.Nil(t, res.Found[0].PreviousAmount)

	assert.Equal(t, "Gửi xe tháng", res.Found[1].Name)
	assert.Equal(t, vnd(1_800_000), res.Found[1].Yearly)
	assert.Equal(t, "2027-01-05", res.Found[1].NextOn.String())

	assert.Equal(t, "iCloud", res.Found[2].Name)
	assert.Equal(t, vnd(948_000), res.Found[2].Yearly)
	require.NotNil(t, res.Found[2].PreviousAmount)
	assert.Equal(t, vnd(59_000), *res.Found[2].PreviousAmount)
	assert.Equal(t, "2027-01-08", res.Found[2].NextOn.String())

	require.Len(t, res.Tracked, 5)
	assert.Equal(t, vnd(84_000_000), res.Tracked[0].Yearly)
	assert.Equal(t, vnd(9_600_000), res.Tracked[1].Yearly)
	assert.Equal(t, vnd(7_800_000), res.Tracked[2].Yearly)
	assert.Equal(t, vnd(3_960_000), res.Tracked[3].Yearly)
	assert.Equal(t, vnd(3_120_000), res.Tracked[4].Yearly)
}

func TestRepetitionBoundaries(t *testing.T) {
	makeSeries := func(dates []string, amounts []int64) []entry {
		out := make([]entry, len(dates))
		for i, on := range dates {
			out[i] = spend(t, on, "Bills", "Service", amounts[i])
		}
		return out
	}
	check := func(dates []string, amounts []int64, today string) (Repetition, bool) {
		return repetition("service", makeSeries(dates, amounts), date(t, today))
	}

	// Monthly gap boundaries: 24 (fail), 25 (pass), 35 (pass), 36 (fail).
	_, ok := check([]string{"2026-10-01", "2026-10-25", "2026-11-25"}, []int64{100, 100, 100}, "2026-12-01")
	assert.False(t, ok, "24-day gap")
	_, ok = check([]string{"2026-10-01", "2026-10-26", "2026-11-26"}, []int64{100, 100, 100}, "2026-12-01")
	assert.True(t, ok, "25-day gap")
	_, ok = check([]string{"2026-10-01", "2026-11-05", "2026-12-05"}, []int64{100, 100, 100}, "2026-12-10")
	assert.True(t, ok, "35-day gap")
	_, ok = check([]string{"2026-10-01", "2026-11-06", "2026-12-06"}, []int64{100, 100, 100}, "2026-12-10")
	assert.False(t, ok, "36-day gap")

	// Skipped month boundaries: 52 (fail), 53 (pass), 66 (pass), 67 (fail), two skips (fail).
	_, ok = check([]string{"2026-09-01", "2026-10-23", "2026-11-23"}, []int64{100, 100, 100}, "2026-12-01")
	assert.False(t, ok, "52-day gap")
	_, ok = check([]string{"2026-09-01", "2026-10-24", "2026-11-24"}, []int64{100, 100, 100}, "2026-12-01")
	assert.True(t, ok, "53-day gap")
	_, ok = check([]string{"2026-09-01", "2026-11-06", "2026-12-06"}, []int64{100, 100, 100}, "2026-12-10")
	assert.True(t, ok, "66-day gap")
	_, ok = check([]string{"2026-09-01", "2026-11-07", "2026-12-07"}, []int64{100, 100, 100}, "2026-12-10")
	assert.False(t, ok, "67-day gap")
	_, ok = check([]string{"2026-08-01", "2026-10-01", "2026-12-01"}, []int64{100, 100, 100}, "2026-12-10")
	assert.False(t, ok, "two skipped months")

	// Staleness boundaries: 45 days (pass), 46 days (fail) for monthly; 14 (pass), 15 (fail) for weekly.
	_, ok = check([]string{"2026-09-01", "2026-10-01", "2026-11-01"}, []int64{100, 100, 100}, "2026-12-16")
	assert.True(t, ok, "45 days since last monthly")
	_, ok = check([]string{"2026-09-01", "2026-10-01", "2026-11-01"}, []int64{100, 100, 100}, "2026-12-17")
	assert.False(t, ok, "46 days since last monthly")
	_, ok = check([]string{"2026-11-01", "2026-11-08", "2026-11-15"}, []int64{100, 100, 100}, "2026-11-29")
	assert.True(t, ok, "14 days since last weekly")
	_, ok = check([]string{"2026-11-01", "2026-11-08", "2026-11-15"}, []int64{100, 100, 100}, "2026-11-30")
	assert.False(t, ok, "15 days since last weekly")

	// Exact 10% deviation passes; 11% fails without valid price change.
	rep, ok := check([]string{"2026-10-01", "2026-11-01", "2026-12-01"}, []int64{90, 100, 110}, "2026-12-10")
	assert.True(t, ok, "exact 10% deviation")
	assert.Nil(t, rep.PreviousAmount)

	// Price change: exactly 2x passes, >2x fails, 0.5x passes, <0.5x fails.
	rep, ok = check([]string{"2026-10-01", "2026-11-01", "2026-12-01"}, []int64{100, 100, 200}, "2026-12-10")
	assert.True(t, ok, "exact 2x price increase")
	require.NotNil(t, rep.PreviousAmount)
	assert.Equal(t, vnd(100), *rep.PreviousAmount)

	_, ok = check([]string{"2026-10-01", "2026-11-01", "2026-12-01"}, []int64{100, 100, 201}, "2026-12-10")
	assert.False(t, ok, "over 2x price increase")

	rep, ok = check([]string{"2026-10-01", "2026-11-01", "2026-12-01"}, []int64{100, 100, 50}, "2026-12-10")
	assert.True(t, ok, "exact 0.5x price drop")
	require.NotNil(t, rep.PreviousAmount)
	assert.Equal(t, vnd(100), *rep.PreviousAmount)

	_, ok = check([]string{"2026-10-01", "2026-11-01", "2026-12-01"}, []int64{100, 100, 49}, "2026-12-10")
	assert.False(t, ok, "under 0.5x price drop")

	// Two price changes or change on second payment must not match.
	_, ok = check([]string{"2026-09-01", "2026-10-01", "2026-11-01", "2026-12-01"}, []int64{50, 50, 70, 90}, "2026-12-10")
	assert.False(t, ok, "two price changes")
	_, ok = check([]string{"2026-10-01", "2026-11-01", "2026-12-01"}, []int64{50, 70, 70}, "2026-12-10")
	assert.False(t, ok, "price change on second payment")

	// NextOn clamps day 31 in short months and advances past today when this cycle is late.
	rep, ok = check([]string{"2026-11-30", "2026-12-31", "2027-01-31"}, []int64{100, 100, 100}, "2027-02-10")
	require.True(t, ok)
	assert.Equal(t, "2027-02-28", rep.NextOn.String())

	rep, ok = check([]string{"2026-09-05", "2026-10-05", "2026-11-05"}, []int64{100, 100, 100}, "2026-12-14")
	require.True(t, ok)
	assert.Equal(t, "2027-01-05", rep.NextOn.String())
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
