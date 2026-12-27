package notice

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/analytics"
	"simo/server/internal/calendar"
	"simo/server/internal/money"
)

func date(t *testing.T, text string) calendar.Date {
	t.Helper()
	value, err := calendar.ParseDate(text)
	require.NoError(t, err)
	return value
}

func vnd(units int64) money.Amount { return money.FromUnits(units) }

func TestChoosePriorityCapAndWeek(t *testing.T) {
	today := date(t, "2026-12-14")
	passes := date(t, "2026-12-20")
	prevPrice := vnd(59_000)
	prevWeek := vnd(4_180_000)

	findings := Findings{
		Shortfalls: []analytics.Shortfall{
			{RuleID: uuid.New(), RuleName: "Netflix", WalletID: uuid.New(), WalletName: "MoMo", On: date(t, "2026-12-15"), Missing: vnd(80_000)},
		},
		Limits: []analytics.LimitForecast{
			{
				Status: analytics.Status{CategoryID: uuid.New(), Name: "Shopping", Spent: vnd(2_320_000), Limit: vnd(2_000_000)},
			},
			{
				Status:   analytics.Status{CategoryID: uuid.New(), Name: "Food", Spent: vnd(4_550_000), Limit: vnd(6_000_000)},
				PassesOn: &passes,
			},
		},
		Regular: []analytics.Repetition{
			{Key: "icloud", Name: "iCloud", Amount: vnd(79_000), PreviousAmount: &prevPrice, Frequency: "monthly"},
			{Key: "chatgpt", Name: "ChatGPT Plus", Amount: vnd(499_000), Frequency: "monthly"},
		},
		Week: &analytics.Week{
			From: date(t, "2026-12-07"), To: date(t, "2026-12-13"),
			Spent: vnd(3_420_000), Previous: &prevWeek,
		},
	}

	// Cap is 3 daily notices (short, limit_over, limit_soon) plus the weekly summary.
	got := choose(today, findings, nil, map[string]bool{})
	require.Len(t, got, 4)
	assert.Equal(t, KindShort, got[0].Kind)
	assert.Equal(t, KindLimitOver, got[1].Kind)
	assert.Equal(t, KindLimitSoon, got[2].Kind)
	assert.Equal(t, KindWeek, got[3].Kind)

	// Muting limit frees slots for price and regular notices.
	muted := choose(today, findings, []string{GroupLimit}, map[string]bool{})
	require.Len(t, muted, 4)
	assert.Equal(t, KindShort, muted[0].Kind)
	assert.Equal(t, KindPrice, muted[1].Kind)
	assert.Equal(t, KindRegular, muted[2].Kind)
	assert.Equal(t, KindWeek, muted[3].Kind)
}

func TestChooseGroupsRegularPaymentsAndRespectsTold(t *testing.T) {
	today := date(t, "2026-12-14")
	findings := Findings{
		Regular: []analytics.Repetition{
			{Key: "chatgpt", Name: "ChatGPT Plus", Amount: vnd(499_000), Frequency: "monthly"},
			{Key: "spotify", Name: "Spotify", Amount: vnd(59_000), Frequency: "monthly"},
			{Key: "youtube", Name: "YouTube", Amount: vnd(79_000), Frequency: "monthly"},
		},
	}

	grouped := choose(today, findings, nil, map[string]bool{})
	require.Len(t, grouped, 1)
	assert.Equal(t, KindRegular, grouped[0].Kind)
	assert.Equal(t, []string{"regular:chatgpt", "regular:spotify", "regular:youtube"}, grouped[0].Keys)
	var payload regularData
	require.NoError(t, json.Unmarshal(grouped[0].Data, &payload))
	assert.Equal(t, 3, payload.Count)
	assert.Empty(t, payload.Name)

	// When two are already told, the remaining one is emitted individually with its name.
	told := map[string]bool{"regular:chatgpt": true, "regular:spotify": true}
	single := choose(today, findings, nil, told)
	require.Len(t, single, 1)
	assert.Equal(t, []string{"regular:youtube"}, single[0].Keys)
	payload = regularData{}
	require.NoError(t, json.Unmarshal(single[0].Data, &payload))
	assert.Equal(t, 1, payload.Count)
	assert.Equal(t, "YouTube", payload.Name)
	assert.Equal(t, "monthly", payload.Frequency)
}

func TestSummaryMondayWindow(t *testing.T) {
	// Monday Dec 14 -> Dec 7
	m := summaryMonday(date(t, "2026-12-14"))
	require.NotNil(t, m)
	assert.Equal(t, "2026-12-07", m.String())

	// Wednesday Dec 16 -> Dec 7 (catch-up window)
	w := summaryMonday(date(t, "2026-12-16"))
	require.NotNil(t, w)
	assert.Equal(t, "2026-12-07", w.String())

	// Thursday Dec 17 -> nil
	assert.Nil(t, summaryMonday(date(t, "2026-12-17")))
}
