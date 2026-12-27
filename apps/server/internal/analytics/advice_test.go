package analytics

import (
	"math/rand/v2"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/recurring"
)

// specOutlook builds the worked example from docs/spending-advice.md section 4:
// today 2026-12-27, balance 38M, everyday 250k/day, salary 18M on day 5, rent 4.5M on day 1.
func specOutlook(t *testing.T) (outlook, []goalReserve) {
	t.Helper()
	today := date(t, "2026-12-27")
	day1 := int16(1)
	day5 := int16(5)
	state := outlook{
		today:   today,
		until:   date(t, "2028-01-31"),
		balance: vnd(38 * million),
		recent:  pace{days: 90, byCategory: map[uuid.UUID]money.Amount{uuid.Nil: vnd(90 * 250_000)}},
		rules: []recurring.Rule{
			{
				ID: uuid.New(), Kind: category.Income, Amount: vnd(18 * million),
				NextRunOn: date(t, "2027-01-05"),
				Schedule:  recurring.Schedule{Frequency: recurring.Monthly, Every: 1, MonthDay: &day5},
				IsActive:  true,
			},
			{
				ID: uuid.New(), Kind: category.Expense, Amount: vnd(4_500_000),
				NextRunOn: date(t, "2027-01-01"),
				Schedule:  recurring.Schedule{Frequency: recurring.Monthly, Every: 1, MonthDay: &day1},
				IsActive:  true,
			},
		},
	}
	goals := []goalReserve{
		{
			ID:             uuid.New(),
			Name:           "iPhone",
			Target:         vnd(22 * million),
			Saved:          vnd(12 * million),
			AverageDeposit: vnd(2 * million),
		},
	}
	return state, goals
}

func TestCheckPurchaseSpecExamples(t *testing.T) {
	state, goals := specOutlook(t)

	// 1. Headphones 3M -> ok
	headphones, err := checkPurchase(state, goals, Purchase{Name: "Tai nghe", Amount: vnd(3 * million)})
	require.NoError(t, err)
	assert.Equal(t, VerdictOK, headphones.Day.Verdict)
	assert.Equal(t, vnd(28_500_000), headphones.Day.Lowest)
	assert.Equal(t, "2027-01-04", headphones.Day.LowestOn.String())
	assert.Equal(t, vnd(12*million), headphones.Day.Reserved)
	assert.Equal(t, vnd(16_500_000), headphones.Day.Free)
	assert.Equal(t, vnd(7_500_000), headphones.Keep)
	assert.Nil(t, headphones.Wait)
	require.NotNil(t, headphones.Income)
	assert.Equal(t, vnd(18*million), headphones.Income.Amount)
	require.NotNil(t, headphones.Income.Day)
	assert.Equal(t, 5, *headphones.Income.Day)
	assert.Equal(t, "rule", headphones.Income.Source)

	// 2. Camera 15M -> tight, wait 2027-01-05
	camera, err := checkPurchase(state, goals, Purchase{Name: "Máy ảnh", Amount: vnd(15 * million)})
	require.NoError(t, err)
	assert.Equal(t, VerdictTight, camera.Day.Verdict)
	assert.Equal(t, vnd(16_500_000), camera.Day.Lowest)
	assert.Equal(t, vnd(4_500_000), camera.Day.Free)
	require.NotNil(t, camera.Wait)
	assert.Equal(t, "2027-01-05", camera.Wait.On.String())
	assert.Equal(t, VerdictOK, camera.Wait.Verdict)
	assert.Equal(t, vnd(22_250_000), camera.Wait.Lowest)
	assert.Equal(t, vnd(14*million), camera.Wait.Reserved)
	assert.Equal(t, vnd(8_250_000), camera.Wait.Free)

	// 3. Laptop 25M -> goals, wait 2027-04-05
	laptop, err := checkPurchase(state, goals, Purchase{Name: "Laptop", Amount: vnd(25 * million)})
	require.NoError(t, err)
	assert.Equal(t, VerdictGoals, laptop.Day.Verdict)
	assert.Equal(t, vnd(6_500_000), laptop.Day.Lowest)
	assert.Equal(t, "2027-01-04", laptop.Day.LowestOn.String())
	assert.Equal(t, vnd(12*million), laptop.Day.Reserved)
	assert.Equal(t, vnd(-5_500_000), laptop.Day.Free)
	assert.Equal(t, vnd(5_500_000), laptop.Day.FromGoals)
	require.Len(t, laptop.Day.Delays, 1)
	assert.Equal(t, "iPhone", laptop.Day.Delays[0].Name)
	assert.Equal(t, vnd(5_500_000), laptop.Day.Delays[0].Amount)
	require.NotNil(t, laptop.Day.Delays[0].Months)
	assert.Equal(t, 3, *laptop.Day.Delays[0].Months)
	require.NotNil(t, laptop.Wait)
	assert.Equal(t, "2027-04-05", laptop.Wait.On.String())
	assert.Equal(t, vnd(30_500_000), laptop.Wait.Lowest)
	assert.Equal(t, vnd(20*million), laptop.Wait.Reserved)
	assert.Equal(t, vnd(10_500_000), laptop.Wait.Free)
}

func TestCheckPurchaseBoundaries(t *testing.T) {
	state, goals := specOutlook(t)
	// Before purchase, lowest balance in [2026-12-27, 2027-01-31] is 31.5M, R = 12M, K = 7.5M.

	// F == K: L = 19.5M => P = 12M
	atKeep, err := checkPurchase(state, goals, Purchase{Name: "AtKeep", Amount: vnd(12 * million)})
	require.NoError(t, err)
	assert.Equal(t, vnd(7_500_000), atKeep.Day.Free)
	assert.Equal(t, VerdictOK, atKeep.Day.Verdict)

	// F == 0: L = 12M => P = 19.5M
	atZeroFree, err := checkPurchase(state, goals, Purchase{Name: "AtZeroFree", Amount: vnd(19_500_000)})
	require.NoError(t, err)
	assert.Equal(t, vnd(0), atZeroFree.Day.Free)
	assert.Equal(t, VerdictTight, atZeroFree.Day.Verdict)

	// L == 0 with R = 12M => F = -12M, L >= 0 => goals
	atZeroLowest, err := checkPurchase(state, goals, Purchase{Name: "AtZeroLowest", Amount: vnd(31_500_000)})
	require.NoError(t, err)
	assert.Equal(t, vnd(0), atZeroLowest.Day.Lowest)
	assert.Equal(t, VerdictGoals, atZeroLowest.Day.Verdict)

	// L < 0 => short
	shortItem, err := checkPurchase(state, goals, Purchase{Name: "Short", Amount: vnd(32 * million)})
	require.NoError(t, err)
	assert.Equal(t, vnd(-500_000), shortItem.Day.Lowest)
	assert.Equal(t, VerdictShort, shortItem.Day.Verdict)
	assert.Equal(t, vnd(12*million), shortItem.Day.FromGoals)
}

func TestCheckPurchaseStatedIncomePaydayAndMonthEnd(t *testing.T) {
	// Today is payday (day 5): stated salary must not fire today, next run is 2027-02-05.
	today := date(t, "2027-01-05")
	state := outlook{
		today:   today,
		until:   date(t, "2028-02-29"),
		balance: vnd(20 * million),
		recent:  pace{days: 30, byCategory: map[uuid.UUID]money.Amount{uuid.Nil: vnd(30 * 200_000)}},
	}
	incAmt := vnd(15 * million)
	incDay := 5
	got, err := checkPurchase(state, nil, Purchase{
		Name: "Phone", Amount: vnd(10 * million), IncomeAmount: &incAmt, IncomeDay: &incDay,
	})
	require.NoError(t, err)
	require.NotNil(t, got.Income)
	assert.Equal(t, "stated", got.Income.Source)
	// Dip on 2027-02-04 (30 days after Jan 5): 20M - 30*200k = 14M, minus 10M = 4M < keep (6M) -> tight.
	assert.Equal(t, "2027-02-04", got.Day.LowestOn.String())
	assert.Equal(t, vnd(4*million), got.Day.Lowest)
	assert.Equal(t, VerdictTight, got.Day.Verdict)

	// Salary on day 31 in February clamps to Feb 28.
	febState := outlook{
		today:   date(t, "2027-01-31"),
		until:   date(t, "2027-04-30"),
		balance: vnd(10 * million),
		recent:  pace{days: 30, byCategory: map[uuid.UUID]money.Amount{uuid.Nil: vnd(30 * 100_000)}},
	}
	day31 := 31
	febRes, err := checkPurchase(febState, nil, Purchase{
		Name: "Item", Amount: vnd(5 * million), IncomeAmount: &incAmt, IncomeDay: &day31,
	})
	require.NoError(t, err)
	// Lowest before Feb 28 payday is Feb 27 (27 days): 10M - 2.7M - 5M = 2.3M.
	assert.Equal(t, "2027-02-27", febRes.Day.LowestOn.String())
	assert.Equal(t, vnd(2_300_000), febRes.Day.Lowest)
}

func TestCheckPurchaseGoalsEdgeCases(t *testing.T) {
	state, goals := specOutlook(t)

	// Buying the exact goal item frees that goal's money.
	goalID := goals[0].ID
	iphone, err := checkPurchase(state, goals, Purchase{Name: "iPhone", Amount: vnd(22 * million), GoalID: &goalID})
	require.NoError(t, err)
	assert.Equal(t, vnd(0), iphone.Day.Reserved)
	assert.Equal(t, vnd(9_500_000), iphone.Day.Free)
	assert.Equal(t, VerdictOK, iphone.Day.Verdict)

	// Two goals: one undated, one dated; undated is taken first, irregular goal has nil Months.
	nearDate := date(t, "2027-06-01")
	farDate := date(t, "2028-06-01")
	multiGoals := []goalReserve{
		{ID: uuid.New(), Name: "Near", Target: vnd(10 * million), Saved: vnd(4 * million), TargetDate: &nearDate, AverageDeposit: vnd(1 * million)},
		{ID: uuid.New(), Name: "Far", Target: vnd(10 * million), Saved: vnd(4 * million), TargetDate: &farDate, AverageDeposit: vnd(2 * million)},
		{ID: uuid.New(), Name: "Undated", Target: vnd(10 * million), Saved: vnd(4 * million), TargetDate: nil, AverageDeposit: 0},
	}
	// Total reserved = 12M, P = 25M -> FromGoals = 5.5M -> 4M from Undated (nil months), 1.5M from Far (ceil(1.5/2)=1 month).
	got, err := checkPurchase(state, multiGoals, Purchase{Name: "Laptop", Amount: vnd(25 * million)})
	require.NoError(t, err)
	require.Len(t, got.Day.Delays, 2)
	assert.Equal(t, "Undated", got.Day.Delays[0].Name)
	assert.Equal(t, vnd(4*million), got.Day.Delays[0].Amount)
	assert.Nil(t, got.Day.Delays[0].Months)
	assert.Equal(t, "Far", got.Day.Delays[1].Name)
	assert.Equal(t, vnd(1_500_000), got.Day.Delays[1].Amount)
	require.NotNil(t, got.Day.Delays[1].Months)
	assert.Equal(t, 1, *got.Day.Delays[1].Months)

	// Already-full goal does not grow beyond target.
	fullGoals := []goalReserve{
		{ID: uuid.New(), Name: "Full", Target: vnd(12 * million), Saved: vnd(12 * million), AverageDeposit: vnd(2 * million)},
	}
	fullRes, err := checkPurchase(state, fullGoals, Purchase{Name: "Laptop", Amount: vnd(25 * million)})
	require.NoError(t, err)
	require.NotNil(t, fullRes.Wait)
	assert.Equal(t, vnd(12*million), fullRes.Wait.Reserved)

	// Already dipped into goal money before purchase: FromGoals is capped at purchase Amount.
	lowBalance := state
	lowBalance.balance = vnd(10 * million)
	// Before purchase lowest is 10M - 4.5M - 2M = 3.5M; R = 12M => already 8.5M short of R.
	// Buying a 1M item should report FromGoals = 1M, not 9.5M.
	small, err := checkPurchase(lowBalance, goals, Purchase{Name: "Cable", Amount: vnd(1 * million)})
	require.NoError(t, err)
	assert.Equal(t, vnd(1*million), small.Day.FromGoals)
}

func TestCheckPurchaseNoIncomeAndNoWaitDay(t *testing.T) {
	today := date(t, "2026-12-27")
	state := outlook{
		today:   today,
		until:   date(t, "2028-01-31"),
		balance: vnd(30 * million),
		recent:  pace{days: 30, byCategory: map[uuid.UUID]money.Amount{uuid.Nil: vnd(30 * 250_000)}},
	}
	// No income: small purchase still ok (30M - 35*250k - 2M = 19.25M >= 7.5M).
	small, err := checkPurchase(state, nil, Purchase{Name: "Book", Amount: vnd(2 * million)})
	require.NoError(t, err)
	assert.Equal(t, VerdictOK, small.Day.Verdict)
	assert.Nil(t, small.Income)

	// No income: large purchase -> need_income, Wait is nil.
	large, err := checkPurchase(state, nil, Purchase{Name: "Laptop", Amount: vnd(25 * million)})
	require.NoError(t, err)
	assert.Equal(t, VerdictNeedIncome, large.Day.Verdict)
	assert.Nil(t, large.Wait)

	// With income smaller than everyday spending: no day in 12 months is ok -> Wait is nil.
	incAmt := vnd(5 * million)
	incDay := 5
	never, err := checkPurchase(state, nil, Purchase{
		Name: "Car", Amount: vnd(200 * million), IncomeAmount: &incAmt, IncomeDay: &incDay,
	})
	require.NoError(t, err)
	assert.Equal(t, VerdictShort, never.Day.Verdict)
	assert.Nil(t, never.Wait)
}

// specLimitData builds the worked example from docs/spending-advice.md section 5.
func specLimitData(t *testing.T) ([]entry, []category.Category, []calendar.Month, map[string]uuid.UUID) {
	t.Helper()
	ids := map[string]uuid.UUID{
		"food": uuid.New(),
		"shop": uuid.New(),
		"fun":  uuid.New(),
		"move": uuid.New(),
	}
	cats := []category.Category{
		{ID: ids["food"], Kind: category.Expense, Name: "Ăn uống", Icon: "food", Color: "#E0531A"},
		{ID: ids["shop"], Kind: category.Expense, Name: "Mua sắm", Icon: "bag", Color: "#D22F74"},
		{ID: ids["fun"], Kind: category.Expense, Name: "Giải trí", Icon: "film", Color: "#7A45D1"},
		{ID: ids["move"], Kind: category.Expense, Name: "Đi lại", Icon: "car", Color: "#2469D6"},
	}
	m1, m2, m3 := calendar.NewMonth(2026, 9), calendar.NewMonth(2026, 10), calendar.NewMonth(2026, 11)
	add := func(m calendar.Month, key string, units int64) entry {
		id := ids[key]
		return entry{ID: uuid.New(), Kind: category.Expense, Amount: vnd(units), CategoryID: &id, OccurredOn: m.Day(10)}
	}
	items := []entry{
		// Ăn uống: 3.3M, 4.2M, 4.5M -> U=4.2M, min=3.3M, C=900k
		add(m1, "food", 3_300_000), add(m2, "food", 4_200_000), add(m3, "food", 4_500_000),
		// Mua sắm: 1.4M, 2.6M, 2.8M -> U=2.6M, min=1.4M, C=780k
		add(m1, "shop", 1_400_000), add(m2, "shop", 2_600_000), add(m3, "shop", 2_800_000),
		// Giải trí: 0.7M, 1.2M, 1.5M -> U=1.2M, min=0.7M, C=360k
		add(m1, "fun", 700_000), add(m2, "fun", 1_200_000), add(m3, "fun", 1_500_000),
		// Đi lại: 0.65M, 0.8M, 0.9M -> U=0.8M, min=0.65M, C=150k
		add(m1, "move", 650_000), add(m2, "move", 800_000), add(m3, "move", 900_000),
	}
	return items, cats, []calendar.Month{m1, m2, m3}, ids
}

func TestPlanLimitsSpecExamples(t *testing.T) {
	items, cats, months, ids := specLimitData(t)

	// Example 1: save 2M across all 4 categories.
	save := vnd(2 * million)
	plan, err := planLimits(items, cats, months, LimitRequest{Save: &save}, "VND")
	require.NoError(t, err)
	assert.True(t, plan.Enough)
	assert.Equal(t, vnd(2_020_000), plan.Freed)
	assert.Equal(t, 3, plan.Months)
	require.Len(t, plan.Items, 4)
	byID := map[uuid.UUID]ProposedLimit{}
	for _, it := range plan.Items {
		byID[it.CategoryID] = it
	}
	assert.Equal(t, vnd(3_370_000), byID[ids["food"]].Limit)
	assert.Equal(t, vnd(830_000), byID[ids["food"]].Cut)
	assert.Equal(t, vnd(1_880_000), byID[ids["shop"]].Limit)
	assert.Equal(t, vnd(720_000), byID[ids["shop"]].Cut)
	assert.Equal(t, vnd(870_000), byID[ids["fun"]].Limit)
	assert.Equal(t, vnd(330_000), byID[ids["fun"]].Cut)
	assert.Equal(t, vnd(660_000), byID[ids["move"]].Limit)
	assert.Equal(t, vnd(140_000), byID[ids["move"]].Cut)

	// Example 2: exclude Ăn uống -> max 1,290,000, Enough=false.
	excl, err := planLimits(items, cats, months, LimitRequest{Save: &save, Exclude: []uuid.UUID{ids["food"]}}, "VND")
	require.NoError(t, err)
	assert.False(t, excl.Enough)
	assert.Equal(t, vnd(1_290_000), excl.Freed)
	require.Len(t, excl.Items, 3)
	byID = map[uuid.UUID]ProposedLimit{}
	for _, it := range excl.Items {
		byID[it.CategoryID] = it
	}
	assert.Equal(t, vnd(1_820_000), byID[ids["shop"]].Limit)
	assert.Equal(t, vnd(840_000), byID[ids["fun"]].Limit)
	assert.Equal(t, vnd(650_000), byID[ids["move"]].Limit)

	// Example 3: no save target -> usual rounded up to 10k, Cut=0.
	base, err := planLimits(items, cats, months, LimitRequest{}, "VND")
	require.NoError(t, err)
	assert.True(t, base.Enough)
	assert.Equal(t, vnd(0), base.Freed)
	require.Len(t, base.Items, 4)
	for _, it := range base.Items {
		assert.Equal(t, vnd(0), it.Cut)
		assert.Equal(t, it.Usual, it.Limit)
	}
}

func TestPlanLimitsEdgeCases(t *testing.T) {
	items, cats, months, ids := specLimitData(t)

	// Recurring spending in a category is added back and never cut.
	ruleID := uuid.New()
	foodID := ids["food"]
	withRec := append(items,
		entry{ID: uuid.New(), Kind: category.Expense, Amount: vnd(1 * million), CategoryID: &foodID, OccurredOn: months[0].Day(1), RecurringRuleID: &ruleID},
		entry{ID: uuid.New(), Kind: category.Expense, Amount: vnd(1 * million), CategoryID: &foodID, OccurredOn: months[1].Day(1), RecurringRuleID: &ruleID},
		entry{ID: uuid.New(), Kind: category.Expense, Amount: vnd(1 * million), CategoryID: &foodID, OccurredOn: months[2].Day(1), RecurringRuleID: &ruleID},
	)
	save := vnd(2 * million)
	recPlan, err := planLimits(withRec, cats, months, LimitRequest{Save: &save}, "VND")
	require.NoError(t, err)
	for _, it := range recPlan.Items {
		if it.CategoryID == foodID {
			assert.Equal(t, vnd(5_200_000), it.Usual)
			assert.Equal(t, vnd(830_000), it.Cut)
			assert.Equal(t, vnd(4_370_000), it.Limit)
		}
	}

	// Category with existing lower limit is omitted and never raised.
	lower := vnd(3 * million)
	catsWithLimit := append([]category.Category(nil), cats...)
	catsWithLimit[0].Limit = &lower
	limPlan, err := planLimits(items, catsWithLimit, months, LimitRequest{Save: &save}, "VND")
	require.NoError(t, err)
	for _, it := range limPlan.Items {
		assert.NotEqual(t, foodID, it.CategoryID)
	}

	// Fixed limit is applied verbatim, remainder split across others.
	fixedPlan, err := planLimits(items, cats, months, LimitRequest{
		Save:  &save,
		Fixed: []FixedLimit{{CategoryID: foodID, Limit: vnd(4 * million)}},
	}, "VND")
	require.NoError(t, err)
	assert.False(t, fixedPlan.Enough) // 200k from food + 1,290k from others = 1,490k < 2M
	assert.Equal(t, vnd(1_490_000), fixedPlan.Freed)

	// 1 full month -> NOT_ENOUGH.
	_, err = planLimits(items, cats, months[:1], LimitRequest{}, "VND")
	require.True(t, apperr.Is(err, apperr.ValidationFailed))

	// 2 full months -> uses average.
	twoPlan, err := planLimits(items, cats, months[:2], LimitRequest{}, "VND")
	require.NoError(t, err)
	assert.Equal(t, 2, twoPlan.Months)
	for _, it := range twoPlan.Items {
		if it.CategoryID == foodID {
			assert.Equal(t, vnd(3_750_000), it.Usual) // avg(3.3M, 4.2M)
		}
	}

	// USD rounds to 1 unit, not 10,000.
	usdID := uuid.New()
	usdCats := []category.Category{{ID: usdID, Kind: category.Expense, Name: "Dining", Icon: "food", Color: "#E0531A"}}
	usdItems := []entry{
		{ID: uuid.New(), Kind: category.Expense, Amount: money.FromUnits(100), CategoryID: &usdID, OccurredOn: months[0].Day(5)},
		{ID: uuid.New(), Kind: category.Expense, Amount: money.FromUnits(150), CategoryID: &usdID, OccurredOn: months[1].Day(5)},
		{ID: uuid.New(), Kind: category.Expense, Amount: money.FromUnits(180), CategoryID: &usdID, OccurredOn: months[2].Day(5)},
	}
	usdSave := money.FromUnits(25)
	usdPlan, err := planLimits(usdItems, usdCats, months, LimitRequest{Save: &usdSave}, "USD")
	require.NoError(t, err)
	assert.True(t, usdPlan.Enough)
	require.Len(t, usdPlan.Items, 1)
	assert.Equal(t, money.FromUnits(25), usdPlan.Items[0].Cut)
	assert.Equal(t, money.FromUnits(125), usdPlan.Items[0].Limit)
}

func TestPlanLimitsRandomizedInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	months := []calendar.Month{
		calendar.NewMonth(2026, 9),
		calendar.NewMonth(2026, 10),
		calendar.NewMonth(2026, 11),
	}
	for range 100 {
		n := 1 + rng.IntN(6)
		cats := make([]category.Category, n)
		var items []entry
		usuals := map[uuid.UUID]money.Amount{}
		for i := range n {
			id := uuid.New()
			cats[i] = category.Category{ID: id, Kind: category.Expense, Name: "Cat", Icon: "bag", Color: "#D22F74"}
			vals := []money.Amount{
				vnd(int64(100_000 + rng.IntN(5_000_000))),
				vnd(int64(100_000 + rng.IntN(5_000_000))),
				vnd(int64(100_000 + rng.IntN(5_000_000))),
			}
			u, _ := usualAndMin(vals)
			usuals[id] = u
			for mi, v := range vals {
				items = append(items, entry{ID: uuid.New(), Kind: category.Expense, Amount: v, CategoryID: &id, OccurredOn: months[mi].Day(12)})
			}
		}
		save := vnd(int64(10_000 + rng.IntN(3_000_000)))
		plan, err := planLimits(items, cats, months, LimitRequest{Save: &save}, "VND")
		require.NoError(t, err)
		if plan.Enough {
			assert.GreaterOrEqual(t, plan.Freed, save)
		}
		for _, it := range plan.Items {
			maxAllowed := usuals[it.CategoryID].MulDiv(30, 100)
			assert.LessOrEqual(t, it.Cut, maxAllowed)
		}
	}
}
