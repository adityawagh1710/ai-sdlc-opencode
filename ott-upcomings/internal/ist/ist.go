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
