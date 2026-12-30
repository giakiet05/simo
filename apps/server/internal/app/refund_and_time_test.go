package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/calendar"
)

// TestRefundTransactions verifies same-month and cross-month refunds, wallet balances,
// monthly overview/category limits, validation, and undo.
func TestRefundTransactions(t *testing.T) {
	h := start(t)
	user := h.signIn("refund-user")
	walletID := user.wallet("Bank", "1000000")

	var shopCatID, incomeCatID string
	for _, item := range items(user.ok("GET", "/categories", nil)) {
		if item["kind"] == "expense" && shopCatID == "" {
			shopCatID = item["id"].(string)
		}
		if item["kind"] == "income" && incomeCatID == "" {
			incomeCatID = item["id"].(string)
		}
	}
	require.NotEmpty(t, shopCatID)
	require.NotEmpty(t, incomeCatID)

	// Set a 600,000 limit on the shopping category from previous month.
	prevMonth := calendar.NewMonth(2026, time.November)
	currMonth := calendar.NewMonth(2026, time.December)
	user.ok("PATCH", "/categories/"+shopCatID, object{"limit": "600000"})
	h.exec(`UPDATE category_limits SET effective_month = $1`, prevMonth.First())

	// Buy 3 grouped items on 2026-11-29 for 500,000.
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "500000", "category_id": shopCatID,
		"wallet_id": walletID, "occurred_on": "2026-11-29", "note": "Shopee 3 items",
	})

	// Return 1 item on 2026-12-03 for 150,000, applied back to 2026-11.
	refund, undoID := user.changed("POST", "/transactions", object{
		"kind": "refund", "amount": "150000", "category_id": shopCatID,
		"wallet_id": walletID, "occurred_on": "2026-12-03",
		"effective_month": "2026-11", "note": "Shopee refund 1 item",
	})
	assert.Equal(t, "refund", refund["kind"])
	assert.Equal(t, "2026-11", refund["effective_month"])

	// Wallet balance: 1,000,000 - 500,000 + 150,000 = 650,000.
	wallet := user.ok("GET", "/wallets/"+walletID, nil)
	assert.Equal(t, "650000", wallet["balance"])

	// November overview: expense reduced from 500,000 to 350,000; income stays 0.
	nov := user.ok("GET", "/overview?month=2026-11", nil)
	assert.Equal(t, "0", nov["income"])
	assert.Equal(t, "350000", nov["expense"])

	// November category stats: spent 350,000 out of 600,000 limit -> 250,000 left.
	novCats := items(user.ok("GET", "/stats/categories?month=2026-11&kind=expense", nil))
	var found bool
	for _, cat := range novCats {
		if cat["category_id"] == shopCatID {
			found = true
			assert.Equal(t, "350000", cat["total"])
			assert.Equal(t, "250000", cat["left"])
		}
	}
	assert.True(t, found)

	// December overview: unaffected by November's refund (income 0, expense 0).
	dec := user.ok("GET", "/overview?month=2026-12", nil)
	assert.Equal(t, "0", dec["income"])
	assert.Equal(t, "0", dec["expense"])

	// Validation: refund cannot use an income category; expense cannot set effective_month.
	user.fails("VALIDATION_FAILED category_id WRONG_KIND", "POST", "/transactions", object{
		"kind": "refund", "amount": "50000", "category_id": incomeCatID, "wallet_id": walletID,
	})
	user.fails("VALIDATION_FAILED effective_month NOT_ALLOWED", "POST", "/transactions", object{
		"kind": "expense", "amount": "50000", "effective_month": "2026-11", "wallet_id": walletID,
	})

	// Undo restores balance to 500,000 and November expense back to 500,000.
	user.ok("POST", "/undo/"+undoID, nil)
	assert.Equal(t, "500000", user.ok("GET", "/wallets/"+walletID, nil)["balance"])
	assert.Equal(t, "500000", user.ok("GET", "/overview?month=2026-11", nil)["expense"])
	_ = currMonth
}

// TestRecurringRunTime verifies default run_time, validation, and worker scheduling by HH:MM.
func TestRecurringRunTime(t *testing.T) {
	h := start(t)
	user := h.signIn("recur-time")
	user.wallet("Cash", "1000000")

	// Default run_time is 00:00.
	def := user.ok("POST", "/recurring-rules", object{
		"kind": "expense", "name": "Midnight", "amount": "10000", "frequency": "day",
	})
	assert.Equal(t, "00:00", def["run_time"])

	// Invalid run_time formats are rejected.
	user.fails("VALIDATION_FAILED run_time INVALID", "POST", "/recurring-rules", object{
		"kind": "expense", "name": "Bad", "amount": "10000", "frequency": "day", "run_time": "25:00",
	})
	user.fails("VALIDATION_FAILED run_time INVALID", "POST", "/recurring-rules", object{
		"kind": "expense", "name": "Bad2", "amount": "10000", "frequency": "day", "run_time": "8:30",
	})

	// Custom run_time persists on create and update.
	rule := user.ok("POST", "/recurring-rules", object{
		"kind": "expense", "name": "Salary check", "amount": "50000", "frequency": "day", "run_time": "23:59",
	})
	assert.Equal(t, "23:59", rule["run_time"])
	ruleID := rule["id"].(string)

	// Move next_run_on to yesterday while run_time is 23:59 (future relative to now unless 23:59):
	// catch-up must record yesterday, and if current HCM time < 23:59, stop before today.
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	nowHCM := time.Now().In(loc)
	today := calendar.DateOf(nowHCM)
	yesterday := today.AddDays(-1)

	h.exec(`UPDATE recurring_rules SET is_active = FALSE WHERE id = $1`, def["id"])
	h.exec(`UPDATE recurring_rules SET next_run_on = $1 WHERE id = $2`, yesterday, ruleID)

	created, err := h.app.Recurring.RunDue(context.Background())
	require.NoError(t, err)
	if nowHCM.Format("15:04") < "23:59" {
		assert.Equal(t, 1, created, "only yesterday should run before 23:59 today")
		assert.Equal(t, today.String(), user.ok("GET", "/recurring-rules/"+ruleID, nil)["next_run_on"])
	} else {
		assert.Equal(t, 2, created)
	}

	// Updating run_time to 00:00 makes today immediately due.
	updated := user.ok("PATCH", "/recurring-rules/"+ruleID, object{"run_time": "00:00"})
	assert.Equal(t, "00:00", updated["run_time"])
	if nowHCM.Format("15:04") < "23:59" {
		created, err = h.app.Recurring.RunDue(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 1, created, "today runs once run_time <= now")
		assert.Equal(t, today.AddDays(1).String(), user.ok("GET", "/recurring-rules/"+ruleID, nil)["next_run_on"])
	}
}
