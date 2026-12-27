package analytics

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/money"
	"simo/server/internal/recurring"
	"simo/server/internal/wallet"
)

func TestForecastLimitsExampleAndRecurring(t *testing.T) {
	today := date(t, "2026-12-14")
	foodID := uuid.New()
	status := Status{
		CategoryID: foodID, Name: "Eating out", Icon: "food", Color: "#E0531A",
		Spent: vnd(4_550_000), Limit: vnd(6 * million), Left: vnd(1_450_000), Used: 75.8, State: "near",
	}
	// 260,000 per day over 90 days.
	recent := pace{days: 90, byCategory: map[uuid.UUID]money.Amount{foodID: vnd(260_000 * 90)}}

	got := forecastLimits(today, []Status{status}, recent, nil)
	require.Len(t, got, 1)
	assert.Equal(t, vnd(8_970_000), got[0].Forecast)
	require.NotNil(t, got[0].PassesOn)
	assert.Equal(t, "2026-12-20", got[0].PassesOn.String())

	// Adding a recurring payment on Dec 25 adds to the end-of-month forecast; passes date stays Dec 20.
	day25 := int16(25)
	rule := recurring.Rule{
		ID: uuid.New(), Kind: "expense", Name: "Meal plan", Amount: vnd(500_000),
		CategoryID: &foodID, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day25},
		NextRunOn: date(t, "2026-12-25"), IsActive: true,
	}
	withRule := forecastLimits(today, []Status{status}, recent, []recurring.Rule{rule})
	require.Len(t, withRule, 1)
	assert.Equal(t, vnd(9_470_000), withRule[0].Forecast)
	require.NotNil(t, withRule[0].PassesOn)
	assert.Equal(t, "2026-12-20", withRule[0].PassesOn.String())

	// A one-off large purchase early in the month does not blow up the 90-day pace.
	shopID := uuid.New()
	shopStatus := Status{
		CategoryID: shopID, Name: "Shopping", Icon: "bag", Color: "#D22F74",
		Spent: vnd(3_000_000), Limit: vnd(6 * million), Left: vnd(3 * million), Used: 50, State: "ok",
	}
	// Spent 3M once this month and 4.5M total across 90 days -> 50k/day -> +850k over 17 days = 3.85M <= 6M.
	shopPace := pace{days: 90, byCategory: map[uuid.UUID]money.Amount{shopID: vnd(4_500_000)}}
	shopGot := forecastLimits(today, []Status{shopStatus}, shopPace, nil)
	require.Len(t, shopGot, 1)
	assert.Equal(t, vnd(3_850_000), shopGot[0].Forecast)
	assert.Nil(t, shopGot[0].PassesOn)
}

func TestForecastLimitsBoundaries(t *testing.T) {
	today := date(t, "2026-12-14")
	catID := uuid.New()
	makeStatus := func(spent, limit int64) Status {
		state := "ok"
		if spent > limit {
			state = "over"
		}
		return Status{CategoryID: catID, Name: "Food", Spent: vnd(spent), Limit: vnd(limit), Left: vnd(limit - spent), State: state}
	}

	// Exactly 50% spent qualifies; 1 unit below 50% does not.
	highPace := pace{days: 90, byCategory: map[uuid.UUID]money.Amount{catID: vnd(300_000 * 90)}}
	at50 := forecastLimits(today, []Status{makeStatus(3_000_000, 6_000_000)}, highPace, nil)
	require.NotNil(t, at50[0].PassesOn)
	below50 := forecastLimits(today, []Status{makeStatus(2_999_999, 6_000_000)}, highPace, nil)
	assert.Nil(t, below50[0].PassesOn)

	// Forecast exactly 105% of limit does NOT warn; strictly above 105% does.
	// 17 days left. Limit = 1,000,000 -> 105% = 1,050,000. Spent = 540,000, pace = 30,000/day -> +510,000 = 1,050,000.
	pace30k := pace{days: 90, byCategory: map[uuid.UUID]money.Amount{catID: vnd(30_000 * 90)}}
	at105 := forecastLimits(today, []Status{makeStatus(540_000, 1_000_000)}, pace30k, nil)
	assert.Equal(t, vnd(1_050_000), at105[0].Forecast)
	assert.Nil(t, at105[0].PassesOn)

	above105 := forecastLimits(today, []Status{makeStatus(540_001, 1_000_000)}, pace30k, nil)
	assert.Equal(t, vnd(1_050_001), above105[0].Forecast)
	require.NotNil(t, above105[0].PassesOn)

	// Already equal to limit is not over, and on the last day of the month does not warn.
	lastDay := date(t, "2026-12-31")
	atLimitLastDay := forecastLimits(lastDay, []Status{makeStatus(1_000_000, 1_000_000)}, highPace, nil)
	assert.Equal(t, vnd(1_000_000), atLimitLastDay[0].Forecast)
	assert.Nil(t, atLimitLastDay[0].PassesOn)

	// Already over limit: PassesOn is nil (handled as limit_over).
	over := forecastLimits(today, []Status{makeStatus(6_100_000, 6_000_000)}, highPace, nil)
	assert.Nil(t, over[0].PassesOn)

	// 13 days of history does not warn; 14 days does.
	pace13 := pace{days: 13, byCategory: map[uuid.UUID]money.Amount{catID: vnd(300_000 * 13)}}
	assert.Nil(t, forecastLimits(today, []Status{makeStatus(4_550_000, 6_000_000)}, pace13, nil)[0].PassesOn)
	pace14 := pace{days: 14, byCategory: map[uuid.UUID]money.Amount{catID: vnd(300_000 * 14)}}
	require.NotNil(t, forecastLimits(today, []Status{makeStatus(4_550_000, 6_000_000)}, pace14, nil)[0].PassesOn)
}

func TestShortfalls(t *testing.T) {
	today := date(t, "2026-12-14")
	momoID := uuid.New()
	bankID := uuid.New()
	negID := uuid.New()
	wallets := []wallet.Wallet{
		{ID: momoID, Name: "MoMo", Icon: "phone", Color: "#B02A9A", Balance: vnd(180_000)},
		{ID: bankID, Name: "Bank", Icon: "bank", Color: "#1D62B8", Balance: vnd(500_000), IsDefault: true},
		{ID: negID, Name: "Credit", Icon: "card", Color: "#16211F", Balance: vnd(-50_000)},
	}

	day15 := int16(15)
	netflix := recurring.Rule{
		ID: uuid.New(), Kind: "expense", Name: "Netflix", Amount: vnd(260_000),
		WalletID: &momoID, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day15},
		NextRunOn: date(t, "2026-12-15"), IsActive: true,
	}
	// Worked example: MoMo 180k, Netflix 260k tomorrow -> missing 80k.
	got := shortfalls(today, 7, wallets, []recurring.Rule{netflix})
	require.Len(t, got, 1)
	assert.Equal(t, momoID, got[0].WalletID)
	assert.Equal(t, netflix.ID, got[0].RuleID)
	assert.Equal(t, "2026-12-15", got[0].On.String())
	assert.Equal(t, vnd(80_000), got[0].Missing)

	// Same-day income arrives before expenses, preventing shortfall.
	salary := recurring.Rule{
		ID: uuid.New(), Kind: "income", Name: "Top up", Amount: vnd(100_000),
		WalletID: &momoID, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day15},
		NextRunOn: date(t, "2026-12-15"), IsActive: true,
	}
	assert.Empty(t, shortfalls(today, 7, wallets, []recurring.Rule{netflix, salary}))

	// Day 7 is included, day 8 is not.
	day21, day22 := int16(21), int16(22)
	onDay7 := recurring.Rule{
		ID: uuid.New(), Kind: "expense", Name: "Day7", Amount: vnd(200_000),
		WalletID: &momoID, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day21},
		NextRunOn: date(t, "2026-12-21"), IsActive: true,
	}
	onDay8 := recurring.Rule{
		ID: uuid.New(), Kind: "expense", Name: "Day8", Amount: vnd(200_000),
		WalletID: &momoID, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day22},
		NextRunOn: date(t, "2026-12-22"), IsActive: true,
	}
	gotDay7 := shortfalls(today, 7, wallets, []recurring.Rule{onDay7})
	require.Len(t, gotDay7, 1)
	assert.Equal(t, "2026-12-21", gotDay7[0].On.String())
	assert.Empty(t, shortfalls(today, 7, wallets, []recurring.Rule{onDay8}))

	// Two consecutive expenses: only the first one that pushes balance below zero is reported.
	day16 := int16(16)
	second := recurring.Rule{
		ID: uuid.New(), Kind: "expense", Name: "Spotify", Amount: vnd(59_000),
		WalletID: &momoID, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day16},
		NextRunOn: date(t, "2026-12-16"), IsActive: true,
	}
	gotFirst := shortfalls(today, 7, wallets, []recurring.Rule{netflix, second})
	require.Len(t, gotFirst, 1)
	assert.Equal(t, "Netflix", gotFirst[0].RuleName)

	// Negative wallet is ignored; nil wallet_id uses the default wallet.
	onNeg := recurring.Rule{
		ID: uuid.New(), Kind: "expense", Name: "Neg", Amount: vnd(100_000),
		WalletID: &negID, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day15},
		NextRunOn: date(t, "2026-12-15"), IsActive: true,
	}
	noWallet := recurring.Rule{
		ID: uuid.New(), Kind: "expense", Name: "Rent", Amount: vnd(600_000),
		WalletID: nil, Schedule: recurring.Schedule{Frequency: "month", Every: 1, MonthDay: &day15},
		NextRunOn: date(t, "2026-12-15"), IsActive: true,
	}
	gotDefault := shortfalls(today, 7, wallets, []recurring.Rule{onNeg, noWallet})
	require.Len(t, gotDefault, 1)
	assert.Equal(t, bankID, gotDefault[0].WalletID)
	assert.Equal(t, vnd(100_000), gotDefault[0].Missing)
}

func TestSummarizeWeek(t *testing.T) {
	monday := date(t, "2026-12-07")
	ruleID := uuid.New()
	rent := spend(t, "2026-12-08", "House", "Rent", 5_000_000)
	rent.RecurringRuleID = &ruleID

	items := []entry{
		// Previous week: 4,180,000
		spend(t, "2026-12-01", "Food", "lunch", 2_000_000),
		spend(t, "2026-12-05", "Shopping", "clothes", 2_180_000),
		// Target week: 3,420,000 across 4 categories (+ recurring rent excluded)
		spend(t, "2026-12-07", "Food", "pho", 1_350_000),
		spend(t, "2026-12-09", "Shopping", "shoes", 980_000),
		spend(t, "2026-12-11", "Transport", "grab", 420_000),
		spend(t, "2026-12-13", "Coffee", "latte", 670_000),
		rent,
	}

	got := summarizeWeek(monday, items)
	assert.Equal(t, "2026-12-07", got.From.String())
	assert.Equal(t, "2026-12-13", got.To.String())
	assert.Equal(t, vnd(3_420_000), got.Spent)
	require.NotNil(t, got.Previous)
	assert.Equal(t, vnd(4_180_000), *got.Previous)
	assert.Equal(t, vnd(760_000), *got.Previous-got.Spent)
	require.Len(t, got.Top, 3)
	assert.Equal(t, "Food", *got.Top[0].Name)
	assert.Equal(t, vnd(1_350_000), got.Top[0].Total)
	assert.Equal(t, "Shopping", *got.Top[1].Name)
	assert.Equal(t, "Coffee", *got.Top[2].Name)

	// Empty week returns zero spent and empty top.
	empty := summarizeWeek(monday, nil)
	assert.Equal(t, money.Amount(0), empty.Spent)
	assert.Nil(t, empty.Previous)
	assert.Empty(t, empty.Top)

	// No spending in previous week leaves Previous nil; fewer than 3 categories kept as-is.
	noPrev := summarizeWeek(monday, []entry{spend(t, "2026-12-08", "Food", "lunch", 100_000)})
	assert.Equal(t, vnd(100_000), noPrev.Spent)
	assert.Nil(t, noPrev.Previous)
	require.Len(t, noPrev.Top, 1)

	// Week crossing two years (2026-12-28 .. 2027-01-03).
	crossYear := summarizeWeek(date(t, "2026-12-28"), []entry{
		spend(t, "2026-12-31", "Food", "new year eve", 200_000),
		spend(t, "2027-01-01", "Food", "new year day", 300_000),
	})
	assert.Equal(t, "2026-12-28", crossYear.From.String())
	assert.Equal(t, "2027-01-03", crossYear.To.String())
	assert.Equal(t, vnd(500_000), crossYear.Spent)
}
