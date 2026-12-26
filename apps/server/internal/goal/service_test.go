package goal

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"simo-online/server/internal/calendar"
	"simo-online/server/internal/money"
)

func TestMonthlyNeeded(t *testing.T) {
	today := calendar.NewDate(2026, time.December, 25)
	march := calendar.NewDate(2027, time.March, 31)
	assert.Equal(t, money.FromUnits(3_340_000), MonthlyNeeded(money.FromUnits(10_000_000), today, march, "VND"))
	assert.Equal(t, money.FromUnits(3_000_000), MonthlyNeeded(money.FromUnits(9_000_000), today, march, "VND"), "exact amounts are not raised")
	assert.Equal(t, money.FromUnits(34), MonthlyNeeded(money.FromUnits(100), today, march, "USD"))
	assert.Equal(t, money.FromUnits(500_000), MonthlyNeeded(money.FromUnits(500_000), today, today, "VND"), "due this month")
	assert.Equal(t, money.FromUnits(500_000), MonthlyNeeded(money.FromUnits(500_000), march, today, "VND"), "overdue")
}
