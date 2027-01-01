package recurring

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
)

func date(t *testing.T, text string) calendar.Date {
	t.Helper()
	value, err := calendar.ParseDate(text)
	require.NoError(t, err)
	return value
}

func day(value int16) *int16 { return &value }

func TestSchedule(t *testing.T) {
	for name, test := range map[string]struct {
		schedule Schedule
		start    string
		want     []string
	}{
		"every day":           {Schedule{Frequency: Daily, Every: 1}, "2026-12-30", []string{"2026-12-30", "2026-12-31", "2027-01-01"}},
		"every 3 days":        {Schedule{Frequency: Daily, Every: 3}, "2026-12-30", []string{"2026-12-30", "2027-01-02", "2027-01-05"}},
		"working days":        {Schedule{Frequency: Daily, Every: 1, Weekdays: []int16{1, 2, 3, 4, 5}}, "2026-12-25", []string{"2026-12-25", "2026-12-28", "2026-12-29"}},
		"weekend from Friday": {Schedule{Frequency: Daily, Every: 1, Weekdays: []int16{6, 7}}, "2026-12-25", []string{"2026-12-26", "2026-12-27", "2027-01-02"}},
		"every 2 weeks":       {Schedule{Frequency: Weekly, Every: 2}, "2026-12-25", []string{"2026-12-25", "2027-01-08"}},
		"every 2 weeks on Mon and Thu": {
			Schedule{Frequency: Weekly, Every: 2, Weekdays: []int16{1, 4}}, "2026-12-21",
			[]string{"2026-12-21", "2026-12-24", "2027-01-04", "2027-01-07"},
		},
		"weekly on Sunday": {Schedule{Frequency: Weekly, Every: 1, Weekdays: []int16{7}}, "2026-12-25", []string{"2026-12-27", "2027-01-03"}},
		"31st of short months": {
			Schedule{Frequency: Monthly, Every: 1, MonthDay: day(31)}, "2027-01-15",
			[]string{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30"},
		},
		"month day already passed": {Schedule{Frequency: Monthly, Every: 1, MonthDay: day(5)}, "2026-12-25", []string{"2027-01-05", "2027-02-05"}},
		"every 3 months":           {Schedule{Frequency: Monthly, Every: 3, MonthDay: day(1)}, "2026-12-01", []string{"2026-12-01", "2027-03-01"}},
		"leap day every year": {
			Schedule{Frequency: Yearly, Every: 1, MonthDay: day(29)}, "2028-02-29",
			[]string{"2028-02-29", "2029-02-28", "2030-02-28", "2031-02-28", "2032-02-29"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			next := test.schedule.First(date(t, test.start))
			for _, want := range test.want {
				assert.Equal(t, want, next.String())
				next = test.schedule.Next(next)
			}
		})
	}
}

func TestCatchUpKeepsRhythm(t *testing.T) {
	everyTwoWeeks := Schedule{Frequency: Weekly, Every: 2}
	assert.Equal(t, "2026-12-29", everyTwoWeeks.CatchUp(date(t, "2026-12-01"), date(t, "2026-12-25")).String())
	assert.Equal(t, "2026-12-30", everyTwoWeeks.CatchUp(date(t, "2026-12-30"), date(t, "2026-12-25")).String())
}

func TestNextAfterManualRun(t *testing.T) {
	monthly1 := Schedule{Frequency: Monthly, Every: 1, MonthDay: day(1)}
	monthly2 := Schedule{Frequency: Monthly, Every: 1, MonthDay: day(2)}
	everyTwoMonths := Schedule{Frequency: Monthly, Every: 2, MonthDay: day(15)}
	yearly := Schedule{Frequency: Yearly, Every: 1, MonthDay: day(15)}
	weeklyFri := Schedule{Frequency: Weekly, Every: 1, Weekdays: []int16{5}}
	weeklyMWF := Schedule{Frequency: Weekly, Every: 1, Weekdays: []int16{1, 3, 5}}
	daily := Schedule{Frequency: Daily, Every: 1}

	// Monthly day 1, run on Dec 31 -> different month, keep Jan 1.
	assert.Equal(t, "2027-01-01", monthly1.NextAfterManualRun(date(t, "2027-01-01"), date(t, "2026-12-31")).String())
	// Monthly day 2, run on Jan 1 -> same month, advance to Feb 2.
	assert.Equal(t, "2027-02-02", monthly2.NextAfterManualRun(date(t, "2027-01-02"), date(t, "2027-01-01")).String())
	// Option A: second click in Jan (Jan 5) when next is already Feb 2 -> keep Feb 2.
	assert.Equal(t, "2027-02-02", monthly2.NextAfterManualRun(date(t, "2027-02-02"), date(t, "2027-01-05")).String())
	// Every 2 months: same month advances by 2 months.
	assert.Equal(t, "2027-03-15", everyTwoMonths.NextAfterManualRun(date(t, "2027-01-15"), date(t, "2027-01-10")).String())
	// Yearly: same year advances; previous year keeps.
	assert.Equal(t, "2028-06-15", yearly.NextAfterManualRun(date(t, "2027-06-15"), date(t, "2027-01-01")).String())
	assert.Equal(t, "2027-01-01", yearly.NextAfterManualRun(date(t, "2027-01-01"), date(t, "2026-12-31")).String())
	// Weekly: same ISO week advances; previous ISO week keeps.
	assert.Equal(t, "2027-01-15", weeklyFri.NextAfterManualRun(date(t, "2027-01-08"), date(t, "2027-01-04")).String())
	assert.Equal(t, "2027-01-04", weeklyMWF.NextAfterManualRun(date(t, "2027-01-04"), date(t, "2027-01-03")).String())
	assert.Equal(t, "2027-01-08", weeklyMWF.NextAfterManualRun(date(t, "2027-01-06"), date(t, "2027-01-05")).String())
	// Daily: same day advances; second click keeps tomorrow.
	assert.Equal(t, "2027-01-02", daily.NextAfterManualRun(date(t, "2027-01-01"), date(t, "2027-01-01")).String())
	assert.Equal(t, "2027-01-02", daily.NextAfterManualRun(date(t, "2027-01-02"), date(t, "2027-01-01")).String())
}

func TestScheduleRejectsContradictions(t *testing.T) {
	for name, schedule := range map[string]Schedule{
		"unknown frequency":      {Frequency: "hour", Every: 1},
		"weekdays every 2 days":  {Frequency: Daily, Every: 2, Weekdays: []int16{1}},
		"weekdays with months":   {Frequency: Monthly, Every: 1, MonthDay: day(1), Weekdays: []int16{1}},
		"month day with weeks":   {Frequency: Weekly, Every: 1, MonthDay: day(1)},
		"weekday 8":              {Frequency: Weekly, Every: 1, Weekdays: []int16{8}},
		"negative interval":      {Frequency: Daily, Every: -1},
		"month day out of range": {Frequency: Monthly, Every: 1, MonthDay: day(32)},
	} {
		var check apperr.Checker
		schedule.check(&check)
		assert.Error(t, check.Err(), name)
	}
}
