package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/actor"
	"simo/server/internal/analytics"
	"simo/server/internal/calendar"
	"simo/server/internal/events"
	"simo/server/internal/notice"
)

func TestNoticesEndToEndConcurrencyReadAndSettings(t *testing.T) {
	h := start(t) // AI is disabled
	user := h.signIn("notices-main")
	other := h.signIn("notices-other")

	// Set clock to Monday 2027-01-11 08:00 Asia/Ho_Chi_Minh (+07:00).
	hcm, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	morning := time.Date(2027, 1, 11, 8, 0, 0, 0, hcm)
	h.app.Notices.SetClock(func() time.Time { return morning })
	h.exec(`UPDATE sessions SET last_used_at = $1`, morning.Add(-time.Hour))

	// Create wallets and category. Limit set today carries forward to 2027-01.
	momo := user.wallet("MoMo", "180000")
	food := user.category("Ăn uống")
	user.ok("PUT", "/categories/"+food+"/limit", object{"amount": "6000000"})

	// Build 90 days of history (260k/day) plus 4,550,000 spent in Jan 2027.
	// Also put 3,420,000 in previous week (Jan 4..10) and 4,180,000 in the week before (Dec 28..Jan 3).
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "15650000", "category_id": food, "wallet_id": momo,
		"occurred_on": "2026-10-14", "note": "History",
	})
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "4180000", "category_id": food, "wallet_id": momo,
		"occurred_on": "2026-12-30", "note": "Week before",
	})
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "3420000", "category_id": food, "wallet_id": momo,
		"occurred_on": "2027-01-07", "note": "Last week",
	})
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "1130000", "category_id": food, "wallet_id": momo,
		"occurred_on": "2027-01-11", "note": "Today",
	})
	// Restore MoMo balance to 180,000 via income so shortfall test matches 180k vs 260k Netflix.
	user.ok("POST", "/transactions", object{
		"kind": "income", "amount": "24380000", "wallet_id": momo,
		"occurred_on": "2027-01-11", "note": "Top up",
	})

	// Recurring Netflix 260,000 tomorrow (Jan 12) on MoMo -> shortfall of 80,000.
	user.ok("POST", "/recurring-rules", object{
		"kind": "expense", "name": "Netflix", "amount": "260000",
		"wallet_id": momo, "frequency": "month", "every": 1, "start_on": "2027-01-12",
	})

	// Run two concurrent RunDue calls: must produce exactly one set of notices.
	var wg sync.WaitGroup
	counts := make([]int, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			counts[idx], errs[idx] = h.app.Notices.RunDue(context.Background())
		}(i)
	}
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, 3, counts[0]+counts[1], "short + limit_soon + week")

	// Running again on the same morning creates nothing extra.
	extra, err := h.app.Notices.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, extra)

	getNotices := func(c client) notice.List {
		t.Helper()
		res := c.send("GET", "/notices", nil)
		require.Equal(t, http.StatusOK, res.Status, string(res.Raw))
		var out notice.List
		require.NoError(t, json.Unmarshal(res.Body.Data, &out))
		return out
	}

	list := getNotices(user)
	require.Len(t, list.Items, 3)
	assert.Equal(t, 3, list.Unread)
	assert.Empty(t, getNotices(other).Items)

	// Mark read through the oldest notice: newer two stay unread.
	oldestID := list.Items[2].ID
	user.ok("POST", "/notices/read", object{"through": oldestID.String()})
	afterOne := getNotices(user)
	assert.Equal(t, 2, afterOne.Unread)
	assert.True(t, afterOne.Items[2].Read)
	assert.False(t, afterOne.Items[0].Read)

	// Another user's notice ID must not mark anything for other (nor vice versa).
	newestID := list.Items[0].ID
	other.ok("POST", "/notices/read", object{"through": newestID.String()})
	assert.Equal(t, 2, getNotices(user).Unread)

	// Mark read through newest marks all as read.
	user.ok("POST", "/notices/read", object{"through": newestID.String()})
	assert.Equal(t, 0, getNotices(user).Unread)

	// Undo still works normally after notices exist (notices are not in undo tables).
	_, undoID := user.changed("POST", "/transactions", object{
		"kind": "expense", "amount": "15000", "wallet_id": momo, "occurred_on": "2026-12-14", "note": "Coffee",
	})
	user.undo(undoID)

	// Invalid muted_notices value returns VALIDATION_FAILED muted_notices UNSUPPORTED.
	user.fails("VALIDATION_FAILED muted_notices UNSUPPORTED", "PATCH", "/me", object{"muted_notices": []string{"bogus"}})

	// Valid muted_notices updates profile and persists.
	profile := user.ok("PATCH", "/me", object{"muted_notices": []string{"limit", "week"}})
	assert.Equal(t, []any{"limit", "week"}, profile["muted_notices"])

	// Wipe clears notices, notice_keys, and notices_checked_on.
	user.ok("POST", "/me/wipe", object{"confirm": "DELETE"})
	assert.Empty(t, getNotices(user).Items)
}

func TestNoticesTimezoneHourAndInactivity(t *testing.T) {
	h := start(t)
	hcmUser := h.signIn("tz-hcm")
	utcUser := h.signIn("tz-utc")
	inactiveUser := h.signIn("tz-inactive")

	utcUser.ok("PATCH", "/me", object{"timezone": "UTC"})

	// Give every user a shortfall so RunDue would emit a notice if eligible.
	for _, u := range []client{hcmUser, utcUser, inactiveUser} {
		w := u.wallet("Cash", "0")
		u.ok("POST", "/recurring-rules", object{
			"kind": "expense", "name": "Bill", "amount": "100000",
			"wallet_id": w, "frequency": "month", "every": 1, "start_on": "2027-01-12",
		})
	}

	hcm, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	// 06:59 in Ho Chi Minh (= 23:59 UTC the previous day).
	at0659 := time.Date(2027, 1, 11, 6, 59, 0, 0, hcm)
	// Set active sessions for hcmUser and utcUser, stale (>14 days) for inactiveUser.
	h.exec(`UPDATE sessions SET last_used_at = $1`, at0659.Add(-time.Hour))
	h.exec(`UPDATE sessions SET last_used_at = $1 WHERE user_id = (SELECT id FROM users WHERE email = 'tz-inactive@example.test')`,
		at0659.AddDate(0, 0, -15))

	// At 06:59 HCM (23:59 UTC Jan 10): utcUser IS >= 07:00 on Jan 10, hcmUser is NOT >= 07:00.
	h.app.Notices.SetClock(func() time.Time { return at0659 })
	created, err := h.app.Notices.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, created)
	assert.Empty(t, items(hcmUser.ok("GET", "/notices", nil)))
	assert.Len(t, items(utcUser.ok("GET", "/notices", nil)), 1)
	assert.Empty(t, items(inactiveUser.ok("GET", "/notices", nil)))

	// At 07:00 HCM: hcmUser runs, inactiveUser is still skipped.
	at0700 := time.Date(2027, 1, 11, 7, 0, 0, 0, hcm)
	h.app.Notices.SetClock(func() time.Time { return at0700 })
	created, err = h.app.Notices.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, created)
	assert.Len(t, items(hcmUser.ok("GET", "/notices", nil)), 1)
	assert.Empty(t, items(inactiveUser.ok("GET", "/notices", nil)))
}

func TestNoticesPruneKeepsRegularKeys(t *testing.T) {
	h := start(t)
	user := h.signIn("prune-reg")
	w := user.wallet("Cash", "10000000")

	hcm, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	// Thursday so no weekly summary is created alongside the regular notice.
	day1 := time.Date(2026, 12, 17, 8, 0, 0, 0, hcm)
	h.exec(`UPDATE sessions SET last_used_at = $1`, day1.Add(-time.Hour))

	// Record 3 monthly payments so "ChatGPT Plus" is detected as a regular payment.
	for _, on := range []string{"2026-10-10", "2026-11-10", "2026-12-10"} {
		user.ok("POST", "/transactions", object{
			"kind": "expense", "amount": "499000", "wallet_id": w,
			"occurred_on": on, "note": "ChatGPT Plus",
		})
	}

	h.app.Notices.SetClock(func() time.Time { return day1 })
	created, err := h.app.Notices.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, created)
	assert.Len(t, items(user.ok("GET", "/notices", nil)), 1)

	// Advance 63 days (Thursday), prune notices, keep session active, and add payments so detection stays fresh.
	day64 := day1.AddDate(0, 0, 63)
	h.exec(`UPDATE sessions SET last_used_at = $1`, day64.Add(-time.Hour))
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "499000", "wallet_id": w,
		"occurred_on": "2027-01-10", "note": "ChatGPT Plus",
	})
	user.ok("POST", "/transactions", object{
		"kind": "expense", "amount": "499000", "wallet_id": w,
		"occurred_on": "2027-02-10", "note": "ChatGPT Plus",
	})

	h.app.Notices.SetClock(func() time.Time { return day64 })
	require.NoError(t, h.app.Notices.Prune(context.Background()))
	assert.Empty(t, items(user.ok("GET", "/notices", nil)))

	// Running again must NOT re-emit the old regular payment notice.
	created, err = h.app.Notices.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, created)
	assert.Empty(t, items(user.ok("GET", "/notices", nil)))
}

type failingFirstAnalyzer struct {
	failUserID uuid.UUID
}

func (f failingFirstAnalyzer) ForecastLimits(_ context.Context, a actor.Actor) ([]analytics.LimitForecast, error) {
	if a.UserID == f.failUserID {
		return nil, errors.New("boom")
	}
	return nil, nil
}

func (f failingFirstAnalyzer) Shortfalls(_ context.Context, a actor.Actor, _ int) ([]analytics.Shortfall, error) {
	if a.UserID == f.failUserID {
		return nil, errors.New("boom")
	}
	return []analytics.Shortfall{{
		RuleID: uuid.New(), RuleName: "Rent", WalletID: uuid.New(), WalletName: "Bank",
		On: a.Today().AddDays(1), Missing: 100000,
	}}, nil
}

func (f failingFirstAnalyzer) SummarizeWeek(_ context.Context, _ actor.Actor, monday calendar.Date) (analytics.Week, error) {
	return analytics.Week{From: monday, To: monday.AddDays(6)}, nil
}

func (f failingFirstAnalyzer) RegularPayments(_ context.Context, _ actor.Actor) (analytics.RegularPayments, error) {
	return analytics.RegularPayments{}, nil
}

func TestNoticesOneFailingUserDoesNotStopOthers(t *testing.T) {
	h := start(t)
	first := h.signIn("fail-first")
	second := h.signIn("ok-second")

	firstID, err := uuid.Parse(first.ok("GET", "/me", nil)["id"].(string))
	require.NoError(t, err)

	hcm, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	morning := time.Date(2026, 12, 14, 8, 0, 0, 0, hcm)
	h.exec(`UPDATE sessions SET last_used_at = $1`, morning.Add(-time.Hour))

	svc := notice.NewService(h.pool, failingFirstAnalyzer{failUserID: firstID}, events.NewHub())
	svc.SetClock(func() time.Time { return morning })

	created, err := svc.RunDue(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, created)
	assert.Empty(t, items(first.ok("GET", "/notices", nil)))
	assert.Len(t, items(second.ok("GET", "/notices", nil)), 1)
}
