// Package recurring manages repeating income and expenses and records them when due.
package recurring

import (
	"slices"

	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
)

// Frequencies of a schedule.
const (
	Daily          = "day"
	Weekly         = "week"
	Monthly        = "month"
	Yearly         = "year"
	DefaultRunTime = "00:00"
)

// ValidRunTime reports whether value is a 24-hour HH:MM clock string.
func ValidRunTime(value string) bool {
	if len(value) != 5 || value[2] != ':' {
		return false
	}
	for _, index := range []int{0, 1, 3, 4} {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	hour := int(value[0]-'0')*10 + int(value[1]-'0')
	minute := int(value[3]-'0')*10 + int(value[4]-'0')
	return hour >= 0 && hour <= 23 && minute >= 0 && minute <= 59
}

// Schedule says on which days a rule runs.
type Schedule struct {
	Frequency string  `json:"frequency"`
	Every     int16   `json:"every"`
	Weekdays  []int16 `json:"weekdays"`  // ISO weekdays, only for day and week
	MonthDay  *int16  `json:"month_day"` // only for month and year, clamped to short months
}

// normalize sorts weekdays, treats an empty list as none and fills the month day
// from the start date.
func (s *Schedule) normalize(start calendar.Date) {
	if len(s.Weekdays) == 0 {
		s.Weekdays = nil
	} else {
		s.Weekdays = slices.Clone(s.Weekdays)
		slices.Sort(s.Weekdays)
		s.Weekdays = slices.Compact(s.Weekdays)
	}
	if s.Every == 0 {
		s.Every = 1
	}
	if s.MonthDay == nil && s.byMonth() {
		day := int16(start.Day())
		s.MonthDay = &day
	}
}

func (s Schedule) byMonth() bool { return s.Frequency == Monthly || s.Frequency == Yearly }

// check records schedule fields that contradict each other.
func (s Schedule) check(check *apperr.Checker) {
	check.Require(slices.Contains([]string{Daily, Weekly, Monthly, Yearly}, s.Frequency), "frequency", "INVALID")
	check.Require(s.Every >= 1 && s.Every <= 365, "every", "OUT_OF_RANGE")
	check.Require(!slices.ContainsFunc(s.Weekdays, func(day int16) bool { return day < 1 || day > 7 }), "weekdays", "INVALID")
	check.Require(s.Weekdays == nil || !s.byMonth(), "weekdays", "NOT_ALLOWED")
	// "Every 3 days, but only on Mondays" has no sensible meaning.
	check.Require(s.Weekdays == nil || s.Frequency != Daily || s.Every == 1, "every", "NOT_ALLOWED")
	check.Require(s.MonthDay == nil || s.byMonth(), "month_day", "NOT_ALLOWED")
	check.Require(s.MonthDay == nil || (*s.MonthDay >= 1 && *s.MonthDay <= 31), "month_day", "OUT_OF_RANGE")
}

// First returns the first run on or after start.
func (s Schedule) First(start calendar.Date) calendar.Date {
	if s.byMonth() {
		if date := start.Month().Day(int(*s.MonthDay)); !date.Before(start) {
			return date
		}
		step := 1
		if s.Frequency == Yearly {
			step = 12
		}
		return start.Month().Add(step).Day(int(*s.MonthDay))
	}
	for s.Weekdays != nil && !s.on(start) {
		start = start.AddDays(1)
	}
	return start
}

// Next returns the run after the one on date.
func (s Schedule) Next(date calendar.Date) calendar.Date {
	every := int(s.Every)
	switch s.Frequency {
	case Monthly:
		return date.Month().Add(every).Day(int(*s.MonthDay))
	case Yearly:
		return date.Month().Add(12 * every).Day(int(*s.MonthDay))
	case Weekly:
		if s.Weekdays == nil {
			return date.AddDays(7 * every)
		}
		// Finish the chosen days of this week before skipping weeks.
		for next := date.AddDays(1); next.ISOWeekday() != 1; next = next.AddDays(1) {
			if s.on(next) {
				return next
			}
		}
		monday := date.AddDays(1 - date.ISOWeekday() + 7*every)
		return s.First(monday)
	default:
		if s.Weekdays == nil {
			return date.AddDays(every)
		}
		return s.First(date.AddDays(1))
	}
}

// CatchUp moves a paused run forward to today or later without breaking the rhythm.
func (s Schedule) CatchUp(next, today calendar.Date) calendar.Date {
	for next.Before(today) {
		next = s.Next(next)
	}
	return next
}

// SamePeriod reports whether a and b fall inside the same schedule period
// (same day for daily, same ISO week for weekly, same month for monthly, same year for yearly).
func (s Schedule) SamePeriod(a, b calendar.Date) bool {
	switch s.Frequency {
	case Monthly:
		return a.Month() == b.Month()
	case Yearly:
		return a.Year() == b.Year()
	case Weekly:
		return a.AddDays(1-a.ISOWeekday()) == b.AddDays(1-b.ISOWeekday())
	default:
		return a == b
	}
}

// NextAfterManualRun returns the next scheduled run after manually running the rule on today.
// Running inside the same period as nextRunOn consumes that run and moves the schedule forward;
// running in an earlier period leaves nextRunOn untouched.
func (s Schedule) NextAfterManualRun(nextRunOn, today calendar.Date) calendar.Date {
	if s.SamePeriod(nextRunOn, today) {
		return s.Next(nextRunOn)
	}
	return nextRunOn
}

// Between lists the runs from next up to and including last.
func (s Schedule) Between(next, last calendar.Date) []calendar.Date {
	var dates []calendar.Date
	for ; !next.After(last); next = s.Next(next) {
		dates = append(dates, next)
	}
	return dates
}

func (s Schedule) on(date calendar.Date) bool {
	return slices.Contains(s.Weekdays, int16(date.ISOWeekday()))
}

// NewSchedule builds a plain schedule that repeats every day, week, month or year.
func NewSchedule(frequency string, start calendar.Date) (Schedule, error) {
	schedule := Schedule{Frequency: frequency}
	schedule.normalize(start)
	var check apperr.Checker
	schedule.check(&check)
	return schedule, check.Err()
}
