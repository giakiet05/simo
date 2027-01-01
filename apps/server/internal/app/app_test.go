package app

import (
	"bufio"
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/config"
	"simo/server/internal/testdb"
)

// today is the current day of the default test user, who lives in Vietnam.
func today() time.Time {
	location, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		panic(err)
	}
	return time.Now().In(location)
}

func day(offset int) string { return today().AddDate(0, 0, offset).Format("2006-01-02") }

func month(offset int) string {
	now := today()
	return time.Date(now.Year(), now.Month()+time.Month(offset), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
}

func TestAccountLifecycle(t *testing.T) {
	h := start(t)
	anonymous := client{harness: h}
	anonymous.fails("UNAUTHENTICATED", "GET", "/me", nil)
	anonymous.fails("UNAUTHENTICATED", "POST", "/auth/google", object{"id_token": "nonsense", "platform": "mobile"})

	kiet := h.signIn("kiet")
	me := kiet.ok("GET", "/me", nil)
	assert.Equal(t, object{"has_wallet": false, "has_transaction": false}, me["onboarding"])
	assert.Equal(t, true, me["can_wipe"], "tests run outside production")
	assert.Len(t, items(kiet.ok("GET", "/categories", nil)), 9)

	me = kiet.ok("PATCH", "/me", object{"theme": "dark", "language": "en", "currency": "USD", "timezone": "Asia/Tokyo"})
	assert.Equal(t, "dark", me["theme"])
	assert.EqualValues(t, 540, me["utc_offset_minutes"])
	kiet.fails("VALIDATION_FAILED theme UNSUPPORTED timezone UNSUPPORTED", "PATCH", "/me", object{"theme": "pink", "timezone": "Local"})
	kiet.fails("MALFORMED_REQUEST", "PATCH", "/me", object{"email": "other@example.test"})

	again := h.signIn("kiet")
	assert.Equal(t, me["id"], again.ok("GET", "/me", nil)["id"], "the same person gets the same account")

	kiet.wallet("Cash", "100")
	kiet.spend("5", "Tea", nil)
	kiet.fails("VALIDATION_FAILED confirm REQUIRED", "POST", "/me/wipe", object{"confirm": "yes"})
	kiet.ok("POST", "/me/wipe", object{"confirm": "DELETE"})
	assert.Empty(t, items(kiet.ok("GET", "/wallets", nil)))
	assert.Len(t, items(kiet.ok("GET", "/categories", nil)), 9)
	assert.Equal(t, "dark", kiet.ok("GET", "/me", nil)["theme"], "settings survive a wipe")

	kiet.ok("POST", "/auth/logout", nil)
	kiet.fails("UNAUTHENTICATED", "GET", "/me", nil)
	again.ok("GET", "/me", nil)
	h.exec(`UPDATE sessions SET expires_at = now() - interval '1 second'`)
	again.fails("UNAUTHENTICATED", "GET", "/me", nil)
}

// TestWipeIsMissingInProduction keeps the development shortcut away from real accounts.
func TestWipeIsMissingInProduction(t *testing.T) {
	pool := testdb.Open(t)
	cfg := config.Config{DevLogin: true, Production: true, WebOrigins: []string{webOrigin}, GoogleClientIDs: []string{"test"}}
	server, err := New(cfg, pool, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	c := harness{t: t, app: server, pool: pool}.signIn("kiet")
	c.wallet("Cash", "100")
	assert.Equal(t, false, c.ok("GET", "/me", nil)["can_wipe"])
	c.fails("NOT_FOUND", "POST", "/me/wipe", object{"confirm": "DELETE"})
	assert.Len(t, items(c.ok("GET", "/wallets", nil)), 1)
}

func TestWebSessionUsesCookieAndOrigin(t *testing.T) {
	h := start(t)
	post := func(path, origin, body string, cookie *http.Cookie) reply {
		request := httptest.NewRequest("POST", "/api/v1"+path, strings.NewReader(body))
		request.Header.Set("Origin", origin)
		if cookie != nil {
			request.AddCookie(cookie)
		}
		return h.serve(request)
	}
	login := `{"id_token":"dev:web@example.test","platform":"web"}`
	assert.Equal(t, http.StatusForbidden, post("/auth/google", "https://evil.test", login, nil).Status)
	result := post("/auth/google", webOrigin, login, nil)
	require.Equal(t, http.StatusOK, result.Status)
	assert.NotContains(t, string(result.Raw), "token", "scripts must not see the session token")
	cookie, err := http.ParseSetCookie(result.Header.Get("Set-Cookie"))
	require.NoError(t, err)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)

	wallet := `{"name":"Cash","icon":"wallet","color":"#0B6F67"}`
	assert.Equal(t, "ORIGIN_REJECTED", post("/wallets", "https://evil.test", wallet, cookie).Body.Error.Code)
	assert.Equal(t, http.StatusCreated, post("/wallets", webOrigin, wallet, cookie).Status)
}

func TestUsersNeverSeeEachOther(t *testing.T) {
	h := start(t)
	kiet, other := h.signIn("kiet"), h.signIn("other")
	cash := kiet.wallet("Cash", "1000000")
	bank := kiet.wallet("Bank", "1000000")
	food := kiet.category("Ăn uống")
	lunch, undoID := kiet.changed("POST", "/transactions", object{"kind": "expense", "amount": "45000", "wallet_id": cash, "category_id": food})
	transfer := kiet.ok("POST", "/transfers", object{"from_wallet_id": cash, "to_wallet_id": bank, "amount": "1000"})
	adjustment := kiet.ok("POST", "/wallet-adjustments", object{"wallet_id": bank, "actual_balance": "5"})
	rule := kiet.ok("POST", "/recurring-rules", object{"kind": "expense", "name": "Rent", "amount": "1", "frequency": "month"})
	person := kiet.ok("POST", "/debt-people", object{"name": "Nam"})
	debt := kiet.ok("POST", "/debt-people/"+person["id"].(string)+"/entries", object{"direction": "gave", "amount": "1"})
	goal := kiet.ok("POST", "/goals", object{"name": "Phone", "icon": "phone", "color": "#0B6F67", "target_amount": "10"})
	quick := kiet.ok("POST", "/quick-entries", object{"name": "Tea", "amount": "10"})

	for path, id := range map[string]any{
		"/wallets/": cash, "/transactions/": lunch["id"], "/categories/": food, "/transfers/": transfer["id"],
		"/wallet-adjustments/": adjustment["id"], "/recurring-rules/": rule["id"], "/debt-people/": person["id"],
		"/debt-entries/": debt["id"], "/goals/": goal["id"], "/quick-entries/": quick["id"],
	} {
		if path != "/quick-entries/" {
			other.fails("NOT_FOUND", "GET", path+id.(string), nil)
		}
		other.fails("NOT_FOUND", "DELETE", path+id.(string), nil)
	}
	other.fails("NOT_FOUND", "POST", "/undo/"+undoID, nil)
	mine := other.wallet("Mine", "10")
	other.fails("VALIDATION_FAILED wallet_id NOT_FOUND", "POST", "/transactions", object{"kind": "expense", "amount": "1", "wallet_id": cash})
	other.fails("VALIDATION_FAILED category_id NOT_FOUND", "POST", "/transactions", object{"kind": "expense", "amount": "1", "category_id": food})
	other.fails("VALIDATION_FAILED to_wallet_id NOT_FOUND", "POST", "/transfers", object{"from_wallet_id": mine, "to_wallet_id": cash, "amount": "1"})
	other.fails("NOT_FOUND", "POST", "/transactions/bulk-delete", object{"ids": []any{lunch["id"]}})
	other.fails("ID_CONFLICT", "POST", "/transactions", object{"id": lunch["id"], "kind": "expense", "amount": "45000"})
	assert.Empty(t, items(other.ok("GET", "/transactions", nil)))
	assert.Equal(t, "0", other.ok("GET", "/overview", nil)["expense"])
}

func TestWalletsAndTotals(t *testing.T) {
	c := start(t).signIn("kiet")
	cash := c.wallet("Cash", "1000000")
	bank := c.wallet("Bank", "2000000")
	hidden := c.ok("POST", "/wallets", object{"name": "Company", "icon": "bank", "color": "#0B6F67", "initial_balance": "500", "exclude_from_total": true})["id"].(string)

	list := c.ok("GET", "/wallets", nil)
	assert.Equal(t, "3000000", list["total_assets"])
	assert.Equal(t, true, items(list)[0]["is_default"], "the first wallet is the default one")

	c.fails("WALLET_WOULD_BE_NEGATIVE", "POST", "/transfers", object{"from_wallet_id": cash, "to_wallet_id": bank, "amount": "1000001"})
	transfer, undoID := c.changed("POST", "/transfers", object{"from_wallet_id": cash, "to_wallet_id": bank, "amount": "1003300", "allow_negative": true})
	assert.Equal(t, "-3300", c.balance(cash))
	assert.Equal(t, "3003300", c.balance(bank))
	assert.Equal(t, "0", c.ok("GET", "/overview", nil)["expense"], "a transfer is not spending")
	c.fails("MALFORMED_REQUEST", "POST", "/transfers", object{"from_wallet_id": cash, "to_wallet_id": bank, "amount": "1", "fee": "1"})
	assert.Equal(t, "transfer_in", items(c.ok("GET", "/wallets/"+bank+"/movements", nil))[0]["source"])
	c.undo(undoID)
	c.undo(undoID)
	assert.Equal(t, "1000000", c.balance(cash))
	c.fails("NOT_FOUND", "GET", "/transfers/"+transfer["id"].(string), nil)

	adjustment := c.ok("POST", "/wallet-adjustments", object{"wallet_id": cash, "actual_balance": "950000", "expected_balance": "1000000"})
	assert.Equal(t, "-50000", adjustment["delta"])
	c.fails("VALIDATION_FAILED expected_balance BALANCE_CHANGED", "POST", "/wallet-adjustments", object{"wallet_id": cash, "actual_balance": "1", "expected_balance": "1000000"})
	c.fails("VALIDATION_FAILED actual_balance NO_DIFFERENCE", "POST", "/wallet-adjustments", object{"wallet_id": cash, "actual_balance": "950000"})
	c.ok("PATCH", "/wallet-adjustments/"+adjustment["id"].(string), object{"delta": "-60000"})
	assert.Equal(t, "940000", c.balance(cash))
	assert.Equal(t, "0", c.ok("GET", "/overview", nil)["expense"], "corrections are not spending")

	c.fails("VALIDATION_FAILED is_default DEFAULT_REQUIRED", "PATCH", "/wallets/"+cash, object{"is_default": false})
	c.ok("PATCH", "/wallets/"+bank, object{"is_default": true, "name": "Techcombank"})
	c.ok("POST", "/quick-entries", object{"name": "Tea", "amount": "10000", "wallet_id": bank})
	_, undoID = c.changed("DELETE", "/wallets/"+bank, nil)
	list = c.ok("GET", "/wallets", nil)
	assert.Equal(t, "Cash, Company", names(items(list), "name"))
	assert.Equal(t, true, items(list)[0]["is_default"], "another wallet takes over")
	assert.Equal(t, cash, items(c.ok("GET", "/quick-entries", nil))[0]["wallet_id"], "it moves to the new default wallet")
	c.fails("VALIDATION_FAILED wallet_id ARCHIVED", "POST", "/transactions", object{"kind": "expense", "amount": "1", "wallet_id": bank})
	untouched := c.ok("POST", "/quick-entries", object{"name": "Bread", "amount": "15000"})
	assert.Equal(t, cash, untouched["wallet_id"], "without a choice the default wallet is stored")
	c.undo(undoID)
	assert.Equal(t, cash, c.ok("GET", "/quick-entries", nil)["items"].([]any)[1].(object)["wallet_id"], "an undo moves back only what was moved")
	assert.Equal(t, "Techcombank, Cash, Company", names(items(c.ok("GET", "/wallets", nil)), "name"))
	assert.Equal(t, bank, items(c.ok("GET", "/quick-entries", nil))[0]["wallet_id"])
	_ = hidden
}

func TestMovementsPaginate(t *testing.T) {
	c := start(t).signIn("kiet")
	cash := c.wallet("Cash", "0")
	for _, amount := range []string{"1", "2", "3", "4", "5"} {
		c.spend(amount, "", object{"occurred_on": day(0)})
	}
	var seen []string
	path := "/wallets/" + cash + "/movements?limit=2"
	for range 5 {
		result := c.send("GET", path, nil)
		require.Equal(t, http.StatusOK, result.Status, string(result.Raw))
		var data struct{ Items []struct{ Delta string } }
		require.NoError(t, jsonDecode(result.Body.Data, &data))
		for _, item := range data.Items {
			seen = append(seen, item.Delta)
		}
		if result.Body.Meta.NextCursor == nil {
			break
		}
		path = "/wallets/" + cash + "/movements?limit=2&cursor=" + *result.Body.Meta.NextCursor
	}
	assert.Equal(t, []string{"-5", "-4", "-3", "-2", "-1"}, seen)
	c.fails("MALFORMED_REQUEST", "GET", "/wallets/"+cash+"/movements?cursor=zzz", nil)
	c.fails("MALFORMED_REQUEST", "GET", "/wallets/"+cash+"/movements?source=magic", nil)
}

func TestTransactions(t *testing.T) {
	c := start(t).signIn("kiet")
	c.fails("VALIDATION_FAILED wallet_id NO_WALLET", "POST", "/transactions", object{"kind": "expense", "amount": "1"})
	cash, bank := c.wallet("Tiền mặt", "1000000"), c.wallet("Techcombank", "0")
	food, salary := c.category("Ăn uống"), c.category("Lương")

	id := uuid.NewString()
	body := object{"id": id, "kind": "expense", "amount": "65000", "formula": "45000+20000", "note": " Cơm gà xối mỡ ", "category_id": food}
	require.Equal(t, http.StatusCreated, c.send("POST", "/transactions", body).Status)
	require.Equal(t, http.StatusOK, c.send("POST", "/transactions", body).Status, "a retry creates nothing")
	body["amount"] = "1"
	c.fails("ID_CONFLICT", "POST", "/transactions", body)
	assert.Equal(t, "935000", c.balance(cash))

	c.fails("VALIDATION_FAILED kind INVALID amount OUT_OF_RANGE", "POST", "/transactions", object{"kind": "gift", "amount": "-5"})
	c.fails("MALFORMED_REQUEST", "POST", "/transactions", object{"kind": "expense", "amount": 5.5})
	c.fails("VALIDATION_FAILED category_id WRONG_KIND", "POST", "/transactions", object{"kind": "expense", "amount": "1", "category_id": salary})

	updated := c.ok("PATCH", "/transactions/"+id, object{"amount": "70000", "wallet_id": bank})
	assert.Nil(t, updated["formula"], "an old formula would not match the new amount")
	assert.Equal(t, "-70000", c.balance(bank))
	assert.Equal(t, "1000000", c.balance(cash))
	updated = c.ok("PATCH", "/transactions/"+id, object{"kind": "income"})
	assert.Nil(t, updated["category_id"])

	_, undoID := c.changed("DELETE", "/transactions/"+id, nil)
	c.fails("NOT_FOUND", "GET", "/transactions/"+id, nil)
	c.undo(undoID)
	assert.Equal(t, "70000", c.ok("GET", "/transactions/"+id, nil)["amount"])

	_, undoID = c.changed("PATCH", "/transactions/"+id, object{"note": "A"})
	c.ok("PATCH", "/transactions/"+id, object{"note": "B"})
	c.fails("UNDO_STALE", "POST", "/undo/"+undoID, nil)
	assert.Equal(t, "B", c.ok("GET", "/transactions/"+id, nil)["note"])
}

func TestTransactionSearch(t *testing.T) {
	c := start(t).signIn("kiet")
	cash, bank := c.wallet("Tiền mặt", "0"), c.wallet("Techcombank", "0")
	food := c.category("Ăn uống")
	c.spend("45000", "Cơm gà", object{"category_id": food, "occurred_on": "2026-03-08"})
	c.spend("1500000", "Tai nghe", object{"wallet_id": bank, "occurred_on": "2026-03-09"})
	c.spend("20000", "100% cotton_socks", object{"occurred_on": "2026-04-01"})
	c.ok("POST", "/transactions", object{"kind": "income", "amount": "9000000", "note": "Đi làm thêm", "occurred_on": "2026-03-09"})

	for query, want := range map[string]string{
		"q=com+ga": "Cơm gà", "q=AN+UONG": "Cơm gà", "q=techcom": "Tai nghe", "q=1.5tr": "Tai nghe", "q=45k": "Cơm gà",
		"q=di+lam": "Đi làm thêm", "q=8/3": "Cơm gà", "q=8/3/2026": "Cơm gà", "q=8/3/2025": "", "q=100%25": "100% cotton_socks", "q=n_s": "100% cotton_socks",
		"month=2026-03&kind=expense":                            "Tai nghe, Cơm gà",
		"from=2026-03-09&to=2026-04-01":                         "100% cotton_socks, Đi làm thêm, Tai nghe",
		"wallet_id=" + bank:                                     "Tai nghe",
		"category_id=none&kind=expense":                         "100% cotton_socks, Tai nghe",
		"category_id=none&kind=expense&category_id=" + food:     "100% cotton_socks, Tai nghe, Cơm gà",
		"min_amount=45000&max_amount=1500000&wallet_id=" + cash: "Cơm gà",
	} {
		assert.Equal(t, want, names(items(c.ok("GET", "/transactions?"+query, nil)), "note"), query)
	}
	page := c.ok("GET", "/transactions?month=2026-03&limit=1", nil)
	assert.Equal(t, object{"count": 3.0, "income": "9000000", "expense": "1545000"}, page["summary"])
	assert.Equal(t, []any{object{"month": "2026-03", "income": "9000000", "expense": "1545000"}}, page["months"])

	// Totals follow the filter and cover whole months and years, however short the page is.
	c.spend("7000", "Bánh mì", object{"occurred_on": "2025-12-31"})
	page = c.ok("GET", "/transactions?kind=expense&limit=1", nil)
	assert.Equal(t, []any{
		object{"month": "2026-04", "income": "0", "expense": "20000"}, object{"month": "2026-03", "income": "0", "expense": "1545000"},
	}, page["months"])
	assert.Equal(t, []any{object{"year": 2026.0, "income": "0", "expense": "1565000"}}, page["years"])
	page = c.ok("GET", "/transactions?kind=expense", nil)
	assert.Len(t, page["months"], 3)
	assert.Equal(t, object{"year": 2025.0, "income": "0", "expense": "7000"}, page["years"].([]any)[1])
	empty := c.ok("GET", "/transactions?q=nothing", nil)
	assert.Equal(t, []any{}, empty["months"])
	assert.Equal(t, []any{}, empty["years"])
	c.fails("MALFORMED_REQUEST", "GET", "/transactions?limit=500", nil)
	c.fails("MALFORMED_REQUEST", "GET", "/transactions?from=yesterday", nil)
}

func TestBulkChangesAreAllOrNothing(t *testing.T) {
	c := start(t).signIn("kiet")
	c.wallet("Cash", "0")
	bank := c.wallet("Bank", "0")
	food, salary := c.category("Ăn uống"), c.category("Lương")
	ids := []any{c.spend("1", "a", nil), c.spend("2", "b", nil)}
	c.fails("NOT_FOUND", "POST", "/transactions/bulk-update", object{"ids": append([]any{uuid.NewString()}, ids...), "set": object{"category_id": food}})
	c.fails("VALIDATION_FAILED category_id WRONG_KIND", "POST", "/transactions/bulk-update", object{"ids": ids, "set": object{"category_id": salary, "wallet_id": bank}})
	c.fails("VALIDATION_FAILED set REQUIRED", "POST", "/transactions/bulk-update", object{"ids": ids, "set": object{}})
	assert.Equal(t, "0", c.balance(bank))
	_, undoID := c.changed("POST", "/transactions/bulk-update", object{"ids": ids, "set": object{"category_id": food, "wallet_id": bank, "occurred_on": day(-1)}})
	assert.Equal(t, "-3", c.balance(bank))
	c.undo(undoID)
	assert.Equal(t, "0", c.balance(bank))
	_, undoID = c.changed("POST", "/transactions/bulk-delete", object{"ids": ids})
	assert.Empty(t, items(c.ok("GET", "/transactions", nil)))
	c.undo(undoID)
	assert.Len(t, items(c.ok("GET", "/transactions", nil)), 2)
}

func TestCategoriesAndLimits(t *testing.T) {
	h := start(t)
	c := h.signIn("kiet")
	c.wallet("Cash", "0")
	c.fails("NAME_TAKEN", "POST", "/categories", object{"kind": "expense", "name": " ăn UỐNG ", "icon": "food", "color": "#112233"})
	c.fails("VALIDATION_FAILED limit EXPENSE_ONLY", "POST", "/categories", object{"kind": "income", "name": "Gift", "icon": "gift", "color": "#112233", "limit": "5"})
	pets := c.ok("POST", "/categories", object{"kind": "expense", "name": "Pets", "icon": "heart", "color": "#112233", "limit": "100000"})
	id := pets["id"].(string)
	lunch := c.spend("120000", "Vet", object{"category_id": id})
	got := c.ok("GET", "/categories/"+id, nil)
	assert.Equal(t, "-20000", got["left"])

	// Pretend the limit was set two months ago; the past must keep its own value.
	h.exec(`UPDATE category_limits SET effective_month = effective_month - interval '2 months'`)
	c.ok("PUT", "/categories/"+id+"/limit", object{"amount": "300000"})
	assert.Equal(t, "100000", c.ok("GET", "/categories/"+id+"?month="+month(-1), nil)["limit"])
	assert.Equal(t, "300000", c.ok("GET", "/categories/"+id, nil)["limit"])
	assert.Nil(t, c.ok("GET", "/categories/"+id+"?month="+month(-3), nil)["limit"])
	_, undoID := c.changed("PUT", "/categories/"+id+"/limit", object{"amount": nil})
	assert.Nil(t, c.ok("GET", "/categories/"+id, nil)["limit"])
	c.undo(undoID)

	overview := c.ok("GET", "/overview", nil)
	assert.Len(t, overview["expense_by_month"], 6)

	// The chart runs from the first month with data up to today, whichever month is on screen.
	c.spend("90000", "Old", object{"occurred_on": month(-8) + "-15"})
	past := c.ok("GET", "/overview?month="+month(-8), nil)
	assert.Equal(t, "90000", past["expense"])
	chart := past["expense_by_month"].([]any)
	assert.Len(t, chart, 9)
	assert.Equal(t, month(-8), chart[0].(object)["month"])
	assert.Equal(t, "120000", chart[8].(object)["expense"])
	assert.Equal(t, chart, c.ok("GET", "/stats/cash-flow", nil)["months"], "both charts show the same months")

	_, undoID = c.changed("DELETE", "/categories/"+id, nil)
	assert.Nil(t, c.ok("GET", "/transactions/"+lunch, nil)["category_id"])
	c.undo(undoID)
	assert.Equal(t, id, c.ok("GET", "/transactions/"+lunch, nil)["category_id"])
	assert.Equal(t, "300000", c.ok("GET", "/categories/"+id, nil)["limit"])

	stats := c.ok("GET", "/stats/categories?kind=expense", nil)
	assert.Equal(t, 100.0, items(stats)[0]["share"])
}

func TestRecurring(t *testing.T) {
	h := start(t)
	c := h.signIn("kiet")
	cash := c.wallet("Cash", "0")
	c.fails("VALIDATION_FAILED start_on IN_THE_PAST", "POST", "/recurring-rules", object{"kind": "expense", "name": "Bus", "amount": "7000", "frequency": "day", "start_on": day(-1)})
	rule := c.ok("POST", "/recurring-rules", object{"kind": "expense", "name": "Bus", "amount": "7000", "frequency": "day", "every": 1, "weekdays": []int{}, "month_day": nil})
	id := rule["id"].(string)
	assert.Equal(t, cash, rule["wallet_id"], "without a choice the default wallet is stored")
	assert.Equal(t, day(0), rule["next_run_on"])
	assert.Equal(t, "217000", c.ok("GET", "/recurring-rules", nil)["upcoming_expense"], "31 days including today")

	// The server was down for two days.
	h.exec(`UPDATE recurring_rules SET next_run_on = $1`, day(-2))
	created, err := h.app.Recurring.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 3, created)
	assert.Equal(t, "Định kỳ: Bus", items(c.ok("GET", "/transactions", nil))[0]["note"])
	h.exec(`UPDATE recurring_rules SET next_run_on = $1`, day(-2))
	created, err = h.app.Recurring.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, created, "a day is never recorded twice")
	assert.Equal(t, "-21000", c.balance(cash))
	assert.Equal(t, day(1), c.ok("GET", "/recurring-rules/"+id, nil)["next_run_on"])

	c.ok("PATCH", "/recurring-rules/"+id, object{"is_active": false})
	h.exec(`UPDATE recurring_rules SET next_run_on = $1`, day(-10))
	created, err = h.app.Recurring.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, created)
	assert.Equal(t, day(0), c.ok("PATCH", "/recurring-rules/"+id, object{"is_active": true})["next_run_on"], "time spent off is skipped")

	manual := uuid.NewString()
	_, runUndo := c.changed("POST", "/recurring-rules/"+id+"/run", object{"transaction_id": manual})
	require.Equal(t, http.StatusOK, c.send("POST", "/recurring-rules/"+id+"/run", object{"transaction_id": manual}).Status)
	assert.Equal(t, day(1), c.ok("GET", "/recurring-rules/"+id, nil)["next_run_on"], "running on the due day advances to tomorrow")
	assert.Equal(t, "Định kỳ: Bus", c.ok("GET", "/transactions/"+manual, nil)["note"])
	// Running a second time on the same day keeps tomorrow (Option A).
	second := uuid.NewString()
	c.ok("POST", "/recurring-rules/"+id+"/run", object{"transaction_id": second})
	assert.Equal(t, day(1), c.ok("GET", "/recurring-rules/"+id, nil)["next_run_on"])
	// Undoing the first manual run restores next_run_on back to today.
	c.undo(runUndo)
	assert.Equal(t, day(0), c.ok("GET", "/recurring-rules/"+id, nil)["next_run_on"])
	c.ok("POST", "/recurring-rules/"+id+"/run", object{"transaction_id": manual})

	updated := c.ok("PATCH", "/recurring-rules/"+id, object{"frequency": "month", "month_day": 31})
	assert.Equal(t, 31.0, updated["month_day"])
	preview := c.ok("POST", "/recurring-rules/preview", object{"frequency": "week", "every": 2, "weekdays": []int{1, 3}})
	assert.Len(t, preview["following"], 3)

	_, undoID := c.changed("DELETE", "/recurring-rules/"+id, nil)
	assert.Nil(t, c.ok("GET", "/transactions/"+manual, nil)["recurring_rule_id"])
	c.undo(undoID)
	assert.Equal(t, id, c.ok("GET", "/transactions/"+manual, nil)["recurring_rule_id"])
}

func TestDebts(t *testing.T) {
	c := start(t).signIn("kiet")
	cash := c.wallet("Cash", "10000000")
	nam := c.ok("POST", "/debt-people", object{"name": "Anh Nam"})["id"].(string)
	lan := c.ok("POST", "/debt-people", object{"name": "Lan"})["id"].(string)
	entries := "/debt-people/" + nam + "/entries"
	gave := c.ok("POST", entries, object{"direction": "gave", "amount": "2000000", "wallet_id": cash})
	assert.Equal(t, "8000000", c.balance(cash))
	c.ok("POST", entries, object{"direction": "received", "amount": "2500000", "wallet_id": cash})
	c.ok("POST", "/debt-people/"+lan+"/entries", object{"direction": "gave", "amount": "100000"})
	list := c.ok("GET", "/debt-people", nil)
	assert.Equal(t, "100000", list["owed_to_me"])
	assert.Equal(t, "500000", list["owed_by_me"], "the balance changes side on its own")
	assert.Equal(t, "10500000", c.balance(cash))
	assert.Equal(t, "0", c.ok("GET", "/overview", nil)["income"], "debts are not income")

	c.ok("PATCH", "/debt-entries/"+gave["id"].(string), object{"amount": "3000000", "wallet_id": nil})
	assert.Equal(t, "500000", c.ok("GET", "/debt-people/"+nam, nil)["balance"])
	assert.Equal(t, "12500000", c.balance(cash))
	_, undoID := c.changed("DELETE", "/debt-people/"+nam, nil)
	assert.Equal(t, "Lan", names(items(c.ok("GET", "/debt-people", nil)), "name"))
	c.fails("NOT_FOUND", "DELETE", "/debt-entries/"+gave["id"].(string), nil)
	assert.Equal(t, "12500000", c.balance(cash))
	c.undo(undoID)
	assert.Len(t, c.ok("GET", "/debt-people/"+nam, nil)["entries"], 2)
}

func TestGoals(t *testing.T) {
	c := start(t).signIn("kiet")
	cash := c.wallet("Cash", "30000000")
	goal := c.ok("POST", "/goals", object{"name": "iPhone", "icon": "phone", "color": "#0B6F67", "target_amount": "35000000", "target_date": day(400)})["id"].(string)
	entries := "/goals/" + goal + "/entries"
	c.fails("VALIDATION_FAILED amount EXCEEDS_SAVED", "POST", entries, object{"direction": "withdraw", "amount": "1"})
	state, depositUndo := c.changed("POST", entries, object{"direction": "deposit", "amount": "25000000"})
	assert.Equal(t, "10000000", state["missing"])
	assert.NotNil(t, state["monthly_needed"])
	assert.Equal(t, "30000000", c.balance(cash), "the money stays in its wallet")
	assert.Equal(t, "30000000", c.ok("GET", "/wallets", nil)["total_assets"])
	assert.Empty(t, items(c.ok("GET", "/wallets/"+cash+"/movements", nil)), "saving is not wallet history")
	c.ok("POST", entries, object{"direction": "withdraw", "amount": "20000000"})
	c.fails("UNDO_STALE", "POST", "/undo/"+depositUndo, nil)
	state = c.ok("POST", entries, object{"direction": "deposit", "amount": "30000000"})
	assert.Equal(t, day(0), state["completed_on"])
	assert.Equal(t, "0", state["missing"])
	assert.Nil(t, state["monthly_needed"])

	_, undoID := c.changed("DELETE", "/goals/"+goal, nil)
	assert.Equal(t, "30000000", c.balance(cash))
	c.undo(undoID)
	detail := c.ok("GET", "/goals/"+goal, nil)
	assert.Len(t, detail["entries"], 3)
	assert.Equal(t, "35000000", detail["saved"])
}

func TestCategoryOrder(t *testing.T) {
	c := start(t).signIn("kiet")
	expenses := func() []object {
		return slices.DeleteFunc(items(c.ok("GET", "/categories", nil)), func(item object) bool { return item["kind"] != "expense" })
	}
	before := expenses()
	ids := []any{}
	for _, item := range slices.Backward(before) {
		ids = append(ids, item["id"])
	}
	_, undoID := c.changed("PUT", "/categories/order", object{"kind": "expense", "ids": ids})
	assert.Equal(t, before[len(before)-1]["name"], expenses()[0]["name"])
	c.undo(undoID)
	assert.Equal(t, names(before, "name"), names(expenses(), "name"))

	c.fails("VALIDATION_FAILED ids INCOMPLETE", "PUT", "/categories/order", object{"kind": "expense", "ids": ids[1:]})
	c.fails("VALIDATION_FAILED ids INCOMPLETE", "PUT", "/categories/order", object{"kind": "expense", "ids": append([]any{ids[1]}, ids[1:]...)})
	c.fails("VALIDATION_FAILED ids INCOMPLETE", "PUT", "/categories/order", object{"kind": "income", "ids": ids})
	c.fails("VALIDATION_FAILED kind INVALID", "PUT", "/categories/order", object{"kind": "gift", "ids": ids})
}

// TestFlexibleSearch looks for the same few transactions in every way people type.
func TestFlexibleSearch(t *testing.T) {
	c := start(t).signIn("kiet")
	cash, bank := c.wallet("Tiền mặt", "0"), c.wallet("Techcombank", "0")
	food, year := c.category("Ăn uống"), today().Year()
	add := func(kind, amount, note, on string, more object) {
		body := object{"kind": kind, "amount": amount, "note": note, "occurred_on": on, "wallet_id": cash}
		maps.Copy(body, more)
		c.ok("POST", "/transactions", body)
	}
	add("expense", "25000", "Cà phê sáng", day(0), object{"category_id": food})
	add("expense", "4530000", "Shopee khách sạn", day(-1), object{"wallet_id": bank})
	add("income", "18000000", "Lương", "2025-12-05", nil)
	add("expense", "25500", "Bánh mì", "2025-11-29", nil)
	c.ok("POST", "/transfers", object{"from_wallet_id": cash, "to_wallet_id": bank, "amount": "70000", "note": "Rút", "occurred_on": "2025-12-20", "allow_negative": true})

	const coffee, shopee, salary, bread, moved = "Cà phê sáng", "Shopee khách sạn", "Lương", "Bánh mì", "Rút"
	for query, want := range map[string][]string{
		// Words: accents, spaces and spelling by sound do not matter.
		"cafe": {coffee}, "CAPHE": {coffee}, "kà phê": {coffee}, "ca phe sang": {coffee}, "sang ca phe": {coffee}, "an uong": {coffee},
		"khach": {shopee}, "tien mat luong": {salary}, "chưa phân loại techcom": {shopee},
		// Mistakes count only when nothing else fits.
		"shoppe": {shopee}, "techcombnak": {shopee, moved}, "loung": {}, "luongg": {salary}, "zzzz": {},
		// Kinds, also while typing.
		"chuyển": {moved}, "chuyển ti": {moved}, "chuyển tiền": {moved}, "transfer": {moved}, "thu nhập": {salary}, "chi tiêu bánh": {bread},
		// Amounts.
		"25k": {coffee}, "25": {coffee, bread}, "25,0": {coffee}, "-25,000đ": {coffee}, "25000 đồng": {coffee}, "4,530": {shopee}, "18 triệu": {salary}, "18tr": {salary},
		// Times.
		"hôm nay": {coffee}, "hôm qua": {shopee}, "2 ngày qua": {coffee, shopee}, "1 ngày trước": {shopee}, "tháng 12 2025": {salary, moved}, "12/2025": {salary, moved},
		"2025-11": {bread}, "tháng 11 năm 2025": {bread}, "ngày 29 tháng 11": {bread}, "29/11": {bread}, "thứ bảy 2025": {bread, moved}, "Thứ Sáu, 5/12": {salary}, "t12 2025": {salary, moved},
		// Times still being typed.
		"hôm": {coffee, shopee}, "hôm q": {shopee}, "hôm n": {coffee}, "cà phê hôm": {coffee}, "hôm cà phê": {},
		// All together.
		"cà phê 25k hôm nay": {coffee}, "cà phê 25k hôm qua": {}, "lương tháng 12": {salary}, "chuyển techcom 70k 2025": {moved},
	} {
		got := []string{}
		for _, item := range items(c.ok("GET", "/transactions?q="+url.QueryEscape(query), nil)) {
			got = append(got, item["note"].(string))
		}
		assert.ElementsMatch(t, want, got, query)
	}
	assert.NotEmpty(t, items(c.ok("GET", "/transactions?q="+strconv.Itoa(year), nil)))
	c.ok("GET", "/transactions?q="+strings.Repeat("a+1+thang+", 500), nil)
}

func TestTransfersInTheTransactionList(t *testing.T) {
	c := start(t).signIn("kiet")
	cash, bank, spare := c.wallet("Tiền mặt", "1000000"), c.wallet("Techcombank", "0"), c.wallet("Ví phụ", "0")
	c.spend("45000", "Cơm gà", object{"occurred_on": "2026-03-08"})
	created := c.ok("POST", "/transfers", object{"from_wallet_id": cash, "to_wallet_id": bank, "amount": "200000", "note": "Gửi ngân hàng", "occurred_on": "2026-03-09"})
	path := "/transfers/" + created["id"].(string)

	page := c.ok("GET", "/transactions", nil)
	row := items(page)[0]
	assert.Equal(t, []any{"transfer", "Tiền mặt", "Techcombank", nil}, []any{row["kind"], row["wallet_name"], row["to_wallet_name"], row["category_id"]})
	assert.Equal(t, object{"count": 2.0, "income": "0", "expense": "45000"}, page["summary"], "a transfer adds nothing")
	for query, want := range map[string]string{
		"kind=transfer": "Gửi ngân hàng", "kind=expense": "Cơm gà", "category_id=none": "Cơm gà", "q=techcom": "Gửi ngân hàng",
		"wallet_id=" + bank: "Gửi ngân hàng", "wallet_id=" + cash: "Gửi ngân hàng, Cơm gà", "wallet_id=" + spare: "", "min_amount=100000": "Gửi ngân hàng",
	} {
		assert.Equal(t, want, names(items(c.ok("GET", "/transactions?"+query, nil)), "note"), query)
	}
	assert.Len(t, c.ok("GET", "/overview?month=2026-03", nil)["recent_transactions"], 2)
	c.fails("NOT_FOUND", "GET", "/transactions/"+created["id"].(string), nil)
	c.fails("NOT_FOUND", "DELETE", "/transactions/"+created["id"].(string), nil)

	// A selection may mix transfers with the rest.
	all := []any{created["id"], items(page)[1]["id"]}
	c.fails("VALIDATION_FAILED ids NOT_ALLOWED", "POST", "/transactions/bulk-update", object{"ids": all, "set": object{"wallet_id": spare}})
	_, moved := c.changed("POST", "/transactions/bulk-update", object{"ids": all, "set": object{"occurred_on": "2026-01-01"}})
	assert.Len(t, items(c.ok("GET", "/transactions?month=2026-01", nil)), 2)
	c.undo(moved)
	_, removed := c.changed("POST", "/transactions/bulk-delete", object{"ids": all})
	assert.Equal(t, []string{"1000000", "0"}, []string{c.balance(cash), c.balance(bank)})
	c.undo(removed)
	assert.Equal(t, []string{"755000", "200000"}, []string{c.balance(cash), c.balance(bank)})

	_, undoID := c.changed("PATCH", path, object{"amount": "300000", "to_wallet_id": spare, "note": " Để dành ", "occurred_on": "2026-03-10"})
	assert.Equal(t, []string{"655000", "0", "300000"}, []string{c.balance(cash), c.balance(bank), c.balance(spare)})
	assert.Equal(t, "Để dành", c.ok("GET", path, nil)["note"])
	c.undo(undoID)
	assert.Equal(t, []string{"755000", "200000", "0"}, []string{c.balance(cash), c.balance(bank), c.balance(spare)})

	c.fails("VALIDATION_FAILED to_wallet_id SAME_WALLET", "PATCH", path, object{"to_wallet_id": cash})
	c.fails("WALLET_WOULD_BE_NEGATIVE", "PATCH", path, object{"amount": "955001"})
	c.ok("PATCH", path, object{"amount": "955000"})
	c.fails("WALLET_WOULD_BE_NEGATIVE", "PATCH", path, object{"from_wallet_id": spare})
	c.ok("PATCH", path, object{"amount": "955001", "allow_negative": true})
	assert.Equal(t, "-1", c.balance(cash))
	c.ok("PATCH", path, object{"note": "Sổ sách"})
	c.fails("NOT_FOUND", "PATCH", "/transfers/"+uuid.NewString(), object{"note": "x"})
}

func TestQuickEntries(t *testing.T) {
	c := start(t).signIn("kiet")
	cash := c.wallet("Cash", "0")
	var ids []any
	for _, name := range []string{"Tea", "Bus", "Lunch", "Gym", "Rice", "Gas"} {
		ids = append(ids, c.ok("POST", "/quick-entries", object{"name": name, "amount": "10000", "category_id": c.category("Ăn uống")})["id"])
	}
	assert.Equal(t, "Tea, Bus, Lunch, Gym, Rice", names(quickEntries(c), "name"), "the first five are pinned")
	c.ok("PUT", "/quick-entries/pins", object{"ids": []any{ids[3], ids[0]}})
	assert.Equal(t, "Gym, Tea", names(quickEntries(c), "name"))
	c.fails("VALIDATION_FAILED ids OUT_OF_RANGE", "PUT", "/quick-entries/pins", object{"ids": ids})
	c.fails("VALIDATION_FAILED ids NOT_FOUND", "PUT", "/quick-entries/pins", object{"ids": []any{ids[0], ids[0]}})
	_, undoID := c.changed("POST", "/quick-entries/"+ids[0].(string)+"/record", object{"transaction_id": uuid.NewString()})
	assert.Equal(t, "-10000", c.balance(cash))
	c.undo(undoID)
	assert.Equal(t, "0", c.balance(cash))
}

func quickEntries(c client) []object {
	return items(object{"items": c.ok("GET", "/overview", nil)["quick_entries"]})
}

func TestExports(t *testing.T) {
	c := start(t).signIn("kiet")
	c.wallet("Cash", "0")
	c.spend("45000", "Cơm gà", nil)
	for format, prefix := range map[string]string{"xlsx": "PK", "pdf": "%PDF", "csv": "\uFEFFNgày"} {
		result := c.send("GET", "/exports?format="+format, nil)
		require.Equal(t, http.StatusOK, result.Status)
		assert.True(t, strings.HasPrefix(string(result.Raw), prefix), format)
		assert.Contains(t, result.Header.Get("Content-Disposition"), "."+format)
	}
	c.fails("VALIDATION_FAILED format INVALID", "GET", "/exports?format=doc", nil)
}

func TestWritesOfOneUserDoNotRace(t *testing.T) {
	c := start(t).signIn("kiet")
	cash, bank := c.wallet("Cash", "100"), c.wallet("Bank", "0")
	var group sync.WaitGroup
	for range 10 {
		group.Go(func() {
			c.send("POST", "/transfers", object{"from_wallet_id": cash, "to_wallet_id": bank, "amount": "30"})
		})
	}
	group.Wait()
	assert.Equal(t, "10", c.balance(cash), "exactly three transfers fit")
	assert.Equal(t, "90", c.balance(bank))
}

func TestEventsReachOtherDevices(t *testing.T) {
	h := start(t)
	c, other := h.signIn("kiet"), h.signIn("other")
	server := httptest.NewServer(h.app.Handler)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/events", nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+c.token)
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	other.wallet("Not mine", "0")
	c.wallet("Cash", "0")
	lines := bufio.NewScanner(response.Body)
	require.True(t, lines.Scan())
	assert.Equal(t, "event: changed", lines.Text())
	require.True(t, lines.Scan())
	assert.Equal(t, `data: {"resources":["wallets"]}`, lines.Text())
}
