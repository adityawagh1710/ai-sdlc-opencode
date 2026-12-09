// Package ist converts between UTC instants and India Standard Time calendar
// days. IST is a fixed UTC+05:30 with no daylight saving.
package ist

import (
	"fmt"
	"time"
)

// Offset is IST's fixed offset from UTC.
const Offset = 5*time.Hour + 30*time.Minute

// Location is the fixed IST zone.
var Location = time.FixedZone("IST", int(Offset/time.Second))

// Date is a calendar day in IST.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// ParseDate parses "YYYY-MM-DD" strictly.
func ParseDate(s string) (Date, error) {
	t, err := time.ParseInLocation("2006-01-02", s, Location)
	if err != nil || t.Format("2006-01-02") != s {
		return Date{}, fmt.Errorf("ist: invalid date %q", s)
	}
	return Date{t.Year(), t.Month(), t.Day()}, nil
}

// String formats the date as "YYYY-MM-DD".
func (d Date) String() string { return d.Start().In(Location).Format("2006-01-02") }

// Start is 00:00 IST of the day, as a UTC instant.
func (d Date) Start() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, Location).UTC()
}

// AddDays returns the date n days later (n may be negative).
func (d Date) AddDays(n int) Date {
	t := time.Date(d.Year, d.Month, d.Day+n, 0, 0, 0, 0, Location)
	return Date{t.Year(), t.Month(), t.Day()}
}

// Before reports whether d is strictly earlier than o.
func (d Date) Before(o Date) bool { return d.Start().Before(o.Start()) }

// DaysUntil returns the number of days from d to o (o - d).
func (d Date) DaysUntil(o Date) int {
	return int(o.Start().Sub(d.Start()).Hours() / 24)
}

// DateOf returns the IST calendar date of instant t.
func DateOf(t time.Time) Date {
	l := t.In(Location)
	return Date{l.Year(), l.Month(), l.Day()}
}

// Today returns the IST date of now.
func Today(now time.Time) Date { return DateOf(now) }

// MonthStart is 00:00 IST on the first day of the month containing t, in UTC.
func MonthStart(t time.Time) time.Time {
	l := t.In(Location)
	return time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, Location).UTC()
}

// Window returns the UTC half-open bounds [from 00:00 IST, to+1 00:00 IST).
func Window(from, to Date) (start, end time.Time) {
	return from.Start(), to.AddDays(1).Start()
}

// FormatUTC renders an instant in the canonical stored form "2006-01-02T15:04:05Z".
func FormatUTC(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// Month is a calendar month in IST.
type Month struct {
	Year  int
	Month time.Month
}

// ParseMonth parses "YYYY-MM" strictly.
func ParseMonth(s string) (Month, error) {
	t, err := time.ParseInLocation("2006-01", s, Location)
	if err != nil || t.Format("2006-01") != s {
		return Month{}, fmt.Errorf("ist: invalid month %q", s)
	}
	return Month{t.Year(), t.Month()}, nil
}

// MonthOf returns the IST month containing instant t.
func MonthOf(t time.Time) Month {
	l := t.In(Location)
	return Month{l.Year(), l.Month()}
}

// String formats the month as "YYYY-MM".
func (m Month) String() string { return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month)) }

// AddMonths returns the month n months later (n may be negative).
func (m Month) AddMonths(n int) Month {
	t := time.Date(m.Year, m.Month+time.Month(n), 1, 0, 0, 0, 0, Location)
	return Month{t.Year(), t.Month()}
}

// MonthsUntil returns the number of months from m to o (o - m).
func (m Month) MonthsUntil(o Month) int {
	return (o.Year-m.Year)*12 + int(o.Month-m.Month)
}

// First is the first day of the month.
func (m Month) First() Date { return Date{m.Year, m.Month, 1} }

// Contains reports whether d falls in the month.
func (m Month) Contains(d Date) bool { return d.Year == m.Year && d.Month == m.Month }

// DaysInMonth returns the number of days in the month.
func DaysInMonth(m Month) int {
	return time.Date(m.Year, m.Month+1, 0, 0, 0, 0, 0, Location).Day()
}

// MonthBounds returns the UTC half-open bounds [first 00:00 IST, next month's first 00:00 IST).
func MonthBounds(m Month) (start, end time.Time) {
	return m.First().Start(), m.AddMonths(1).First().Start()
}
