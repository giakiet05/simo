package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/analytics"
	"simo/server/internal/calendar"
)

func TestRegularPaymentsAPI(t *testing.T) {
	h := start(t) // assistant is off, verifying BR-REG-01
	user := h.signIn("regular")
	other := h.signIn("other-regular")

	walletID := user.wallet("Cash", "10000000")

	cats := items(user.ok("GET", "/categories", nil))
	var catID string
	for _, item := range cats {
		if item["kind"] == "expense" {
			catID = item["id"].(string)
			break
		}
	}
	require.NotEmpty(t, catID)

	// Record three monthly manual payments ending 5 days ago.
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	today := calendar.DateOf(time.Now().In(loc))
	lastOn := today.AddDays(-5)
	for _, shift := range []int{-2, -1, 0} {
		on := lastOn.Month().Add(shift).Day(lastOn.Day())
		user.ok("POST", "/transactions", object{
			"kind": "expense", "amount": "499000", "category_id": catID,
			"wallet_id": walletID, "occurred_on": on.String(), "note": "ChatGPT Plus",
		})
	}

	getRegular := func(c client) analytics.RegularPayments {
		t.Helper()
		res := c.send("GET", "/regular-payments", nil)
		require.Equal(t, http.StatusOK, res.Status, string(res.Raw))
		var out analytics.RegularPayments
		require.NoError(t, json.Unmarshal(res.Body.Data, &out))
		return out
	}

	// Detected for owner, invisible to another user.
	reg := getRegular(user)
	require.Len(t, reg.Found, 1)
	assert.Equal(t, "chatgpt plus", reg.Found[0].Key)
	assert.Equal(t, "ChatGPT Plus", reg.Found[0].Name)
	assert.Equal(t, "5988000", reg.Yearly.String())
	assert.True(t, reg.Found[0].NextOn.After(today))
	assert.Empty(t, getRegular(other).Found)

	// Validation on ignore key.
	badEmpty := user.send("POST", "/regular-payments/ignore", object{"key": "   "})
	assert.Equal(t, http.StatusUnprocessableEntity, badEmpty.Status)
	assert.Equal(t, "VALIDATION_FAILED", badEmpty.Body.Error.Code)

	badLong := user.send("POST", "/regular-payments/ignore", object{"key": strings.Repeat("a", 201)})
	assert.Equal(t, http.StatusUnprocessableEntity, badLong.Status)

	// Ignore, repeat ignore (nil undo_id), then undo.
	ignored := user.send("POST", "/regular-payments/ignore", object{"key": "chatgpt plus"})
	require.Equal(t, http.StatusOK, ignored.Status, string(ignored.Raw))
	require.NotEmpty(t, ignored.Body.Meta.UndoID)
	assert.Empty(t, getRegular(user).Found)

	ignoredAgain := user.send("POST", "/regular-payments/ignore", object{"key": "chatgpt plus"})
	require.Equal(t, http.StatusOK, ignoredAgain.Status)
	assert.Empty(t, ignoredAgain.Body.Meta.UndoID)

	user.ok("POST", "/undo/"+ignored.Body.Meta.UndoID, nil)
	require.Len(t, getRegular(user).Found, 1)

	// Make recurring from next_on, then RunDue must not create a transaction today (BR-REG-06).
	found := reg.Found[0]
	created := user.ok("POST", "/recurring-rules", object{
		"kind": "expense", "name": found.Name, "amount": found.Amount.String(),
		"category_id": catID, "wallet_id": walletID,
		"frequency": found.Frequency, "every": 1, "start_on": found.NextOn.String(),
	})
	ruleID := created["id"].(string)

	ran, err := h.app.Recurring.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, ran)
	txToday := items(user.ok("GET", "/transactions?from="+today.String()+"&to="+today.String(), nil))
	assert.Empty(t, txToday, "no transaction should be recorded today")

	afterRule := getRegular(user)
	assert.Empty(t, afterRule.Found)
	require.Len(t, afterRule.Tracked, 1)
	assert.Equal(t, "5988000", afterRule.Yearly.String())

	// Delete a recurring rule that has run multiple times -> must not reappear in found (BR-REG-04).
	user.ok("DELETE", "/recurring-rules/"+ruleID, nil)
	for _, shift := range []int{-2, -1, 0} {
		on := lastOn.Month().Add(shift).Day(lastOn.Day())
		user.ok("POST", "/transactions", object{
			"kind": "expense", "amount": "260000", "category_id": catID,
			"wallet_id": walletID, "occurred_on": on.String(), "note": "Định kỳ: Netflix",
		})
	}
	assert.NotContains(t, foundKeys(getRegular(user)), "netflix")

	// Adding one manual payment afterwards makes it appear again (BR-REG-04).
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "260000", "category_id": catID,
		"wallet_id": walletID, "occurred_on": lastOn.AddDays(1).String(), "note": "Netflix",
	})
	// Keep gaps valid: adjust the manual one to be one month after the last rule run?
	// Instead, test with 3 rule runs ending 1 month ago and 1 manual run today.
	for _, shift := range []int{-3, -2, -1} {
		on := lastOn.Month().Add(shift).Day(lastOn.Day())
		user.ok("POST", "/transactions", object{
			"kind": "expense", "amount": "199000", "category_id": catID,
			"wallet_id": walletID, "occurred_on": on.String(), "note": "Định kỳ: Spotify",
		})
	}
	assert.NotContains(t, foundKeys(getRegular(user)), "spotify")
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "199000", "category_id": catID,
		"wallet_id": walletID, "occurred_on": lastOn.String(), "note": "Spotify",
	})
	assert.Contains(t, foundKeys(getRegular(user)), "spotify")

	// Wipe clears ignored_payments as well.
	user.ok("POST", "/regular-payments/ignore", object{"key": "spotify"})
	assert.NotContains(t, foundKeys(getRegular(user)), "spotify")
	user.ok("POST", "/me/wipe", object{"confirm": "DELETE"})
	var count int
	require.NoError(t, h.pool.QueryRow(context.Background(), `SELECT count(*) FROM ignored_payments`).Scan(&count))
	assert.Equal(t, 0, count)
}

func foundKeys(reg analytics.RegularPayments) []string {
	keys := make([]string, len(reg.Found))
	for i, item := range reg.Found {
		keys[i] = item.Key
	}
	return keys
}
