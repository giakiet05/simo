package calendar

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMonthDayUsesLastDayOfShortMonths(t *testing.T) {
	february, err := ParseMonth("2027-02")
	require.NoError(t, err)
	assert.Equal(t, "2027-02-28", february.Day(31).String())
	assert.Equal(t, "2028-02-29", NewMonth(2028, time.February).Day(30).String())
	assert.Equal(t, 28, february.Days())
}

func TestMonthArithmeticCrossesYears(t *testing.T) {
	december := NewMonth(2026, time.December)
	assert.Equal(t, "2027-03", december.Add(3).String())
	assert.Equal(t, "2025-12", december.Add(-12).String())
	assert.Equal(t, 3, december.Add(3).Sub(december))
}

func TestDateDependsOnTheUsersTimeZone(t *testing.T) {
	saigon, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	moment := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	assert.Equal(t, "2026-11-30", DateOf(moment).String())
	assert.Equal(t, "2026-12-01", DateOf(moment.In(saigon)).String())
}

func TestDateParsing(t *testing.T) {
	for _, text := range []string{"", "2026-2-1", "2026-02-30", "25/12/2026", "0001-01-01"} {
		_, err := ParseDate(text)
		assert.Error(t, err, text)
	}
	sunday, err := ParseDate("2026-12-27")
	require.NoError(t, err)
	assert.Equal(t, 7, sunday.ISOWeekday())
	assert.Equal(t, 2, sunday.DaysSince(NewDate(2026, 12, 25)))
}
