// Package calendar holds dates and months without a time of day or time zone.
package calendar

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrInvalid reports text that is not a calendar date or month.
var ErrInvalid = errors.New("invalid date")

const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"
)

// Date is a day on the user's calendar.
type Date struct{ t time.Time }

// NewDate builds a date. Out-of-range values roll over, as in time.Date.
func NewDate(year int, month time.Month, day int) Date {
	return Date{time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// DateOf returns the day a moment falls on in its own location.
func DateOf(moment time.Time) Date { return NewDate(moment.Date()) }

// ParseDate reads YYYY-MM-DD.
func ParseDate(text string) (Date, error) {
	parsed, err := time.Parse(dateLayout, text)
	if err != nil || parsed.Year() < 1970 || parsed.Year() > 9999 {
		return Date{}, ErrInvalid
	}
	return Date{parsed}, nil
}

// String formats the date as YYYY-MM-DD.
func (d Date) String() string { return d.t.Format(dateLayout) }

// Format formats the date with a time layout.
func (d Date) Format(layout string) string { return d.t.Format(layout) }

// Time returns midnight UTC of the date.
func (d Date) Time() time.Time { return d.t }

// IsZero reports an unset date.
func (d Date) IsZero() bool { return d.t.IsZero() }

// Year returns the year.
func (d Date) Year() int { return d.t.Year() }

// Day returns the day of the month.
func (d Date) Day() int { return d.t.Day() }

// ISOWeekday returns 1 for Monday to 7 for Sunday.
func (d Date) ISOWeekday() int {
	if day := int(d.t.Weekday()); day != 0 {
		return day
	}
	return 7
}

// AddDays moves the date by a number of days.
func (d Date) AddDays(days int) Date { return Date{d.t.AddDate(0, 0, days)} }

// DaysSince returns the number of days from other to d.
func (d Date) DaysSince(other Date) int { return int(d.t.Sub(other.t).Hours() / 24) }

// Before reports whether d is earlier than other.
func (d Date) Before(other Date) bool { return d.t.Before(other.t) }

// After reports whether d is later than other.
func (d Date) After(other Date) bool { return d.t.After(other.t) }

// Month returns the month containing the date.
func (d Date) Month() Month { return NewMonth(d.t.Year(), d.t.Month()) }

// MarshalJSON encodes YYYY-MM-DD.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON decodes YYYY-MM-DD.
func (d *Date) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return ErrInvalid
	}
	parsed, err := ParseDate(text)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// Value stores the date in a DATE column.
func (d Date) Value() (driver.Value, error) { return d.String(), nil }

// Scan reads a DATE column.
func (d *Date) Scan(source any) error {
	moment, ok := source.(time.Time)
	if !ok {
		return fmt.Errorf("cannot scan %T into calendar.Date", source)
	}
	*d = DateOf(moment)
	return nil
}

// Month is a calendar month.
type Month struct{ first Date }

// NewMonth builds a month. Out-of-range months roll over into other years.
func NewMonth(year int, month time.Month) Month { return Month{NewDate(year, month, 1)} }

// ParseMonth reads YYYY-MM.
func ParseMonth(text string) (Month, error) {
	parsed, err := time.Parse(monthLayout, text)
	if err != nil || parsed.Year() < 1970 || parsed.Year() > 9999 {
		return Month{}, ErrInvalid
	}
	return DateOf(parsed).Month(), nil
}

// String formats the month as YYYY-MM.
func (m Month) String() string { return m.first.Format(monthLayout) }

// First returns the first day.
func (m Month) First() Date { return m.first }

// Last returns the last day.
func (m Month) Last() Date { return m.Add(1).first.AddDays(-1) }

// Days returns the number of days in the month.
func (m Month) Days() int { return m.Last().Day() }

// Day returns a day of this month, using the last day when the month is shorter.
func (m Month) Day(day int) Date { return m.first.AddDays(min(day, m.Days()) - 1) }

// Add moves by a number of months.
func (m Month) Add(months int) Month {
	return NewMonth(m.first.Year(), m.first.t.Month()+time.Month(months))
}

// Sub returns the number of months from other to m.
func (m Month) Sub(other Month) int {
	return (m.first.Year()-other.first.Year())*12 + int(m.first.t.Month()) - int(other.first.t.Month())
}

// MarshalJSON encodes YYYY-MM.
func (m Month) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

// UnmarshalJSON decodes YYYY-MM.
func (m *Month) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return ErrInvalid
	}
	parsed, err := ParseMonth(text)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// Value stores the month as its first day.
func (m Month) Value() (driver.Value, error) { return m.first.Value() }

// Scan reads a DATE column holding the first day of a month.
func (m *Month) Scan(source any) error {
	var date Date
	if err := date.Scan(source); err != nil {
		return err
	}
	*m = date.Month()
	return nil
}
