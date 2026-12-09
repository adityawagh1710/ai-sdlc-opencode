package ist

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestMonths(t *testing.T) {
	m, err := ParseMonth("2026-12")
	if err != nil || m != (Month{2026, time.December}) || m.String() != "2026-12" {
		t.Fatalf("parse: %v %v", m, err)
	}
	for _, bad := range []string{"2026-13", "26-12", "2026-1", "2026-12-01", ""} {
		if _, err := ParseMonth(bad); err == nil {
			t.Errorf("ParseMonth(%q) should fail", bad)
		}
	}
	if got := m.AddMonths(1); got != (Month{2027, time.January}) {
		t.Errorf("AddMonths(1) = %v", got)
	}
	if got := m.AddMonths(-12); got != (Month{2025, time.December}) {
		t.Errorf("AddMonths(-12) = %v", got)
	}
	if m.MonthsUntil(Month{2028, time.December}) != 24 || m.MonthsUntil(Month{2026, time.November}) != -1 {
		t.Error("MonthsUntil")
	}
	for in, want := range map[Month]int{{2026, time.February}: 28, {2028, time.February}: 29, {2026, time.December}: 31, {2026, time.April}: 30} {
		if got := DaysInMonth(in); got != want {
			t.Errorf("DaysInMonth(%v) = %d, want %d", in, got, want)
		}
	}
	start, end := MonthBounds(m)
	if FormatUTC(start) != "2026-11-30T18:30:00Z" || FormatUTC(end) != "2026-12-31T18:30:00Z" {
		t.Errorf("bounds %v %v", start, end)
	}
	if MonthOf(time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC)) != m {
		t.Error("00:30 IST on 1 Dec is in December")
	}
	if !m.Contains(Date{2026, time.December, 19}) || m.Contains(Date{2027, time.January, 3}) || m.First() != (Date{2026, time.December, 1}) {
		t.Error("Contains/First")
	}
}

func TestParseDate(t *testing.T) {
	good := []string{"2026-12-01", "2027-02-28", "2028-02-29"}
	for _, s := range good {
		d, err := ParseDate(s)
		if err != nil || d.String() != s {
			t.Errorf("ParseDate(%q) = %v, %v", s, d, err)
		}
	}
	bad := []string{"", "2026-13-01", "2027-02-29", "26-12-01", "2026-1-01", "2026-12-01T00:00", "2026/12/01"}
	for _, s := range bad {
		if _, err := ParseDate(s); err == nil {
			t.Errorf("ParseDate(%q) accepted", s)
		}
	}
}

func TestBoundary(t *testing.T) {
	// 2026-12-31T19:00:00Z is 01 Jan 2027 00:30 IST.
	inst := time.Date(2026, 12, 31, 19, 0, 0, 0, time.UTC)
	if got := DateOf(inst).String(); got != "2027-01-01" {
		t.Fatalf("DateOf = %s", got)
	}
	d, _ := ParseDate("2027-01-01")
	start, end := Window(d, d)
	if inst.Before(start) || !inst.Before(end) {
		t.Fatalf("instant not in window [%s,%s)", start, end)
	}
	d31, _ := ParseDate("2026-12-31")
	_, end31 := Window(d31, d31)
	if inst.Before(end31) {
		t.Fatal("instant wrongly inside window ending 2026-12-31")
	}
	if FormatUTC(start) != "2026-12-31T18:30:00Z" {
		t.Fatalf("start = %s", FormatUTC(start))
	}
}

func TestMonthStartAndHelpers(t *testing.T) {
	inst := time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC) // 1 Dec 00:30 IST
	if got := FormatUTC(MonthStart(inst)); got != "2026-11-30T18:30:00Z" {
		t.Fatalf("MonthStart = %s", got)
	}
	a, _ := ParseDate("2026-12-01")
	b := a.AddDays(31)
	if b.String() != "2027-01-01" || a.DaysUntil(b) != 31 || !a.Before(b) || b.Before(a) {
		t.Fatalf("helpers wrong: %s %d", b, a.DaysUntil(b))
	}
	if Today(inst) != DateOf(inst) {
		t.Fatal("Today mismatch")
	}
}

// Every valid window spans exactly (to - from + 1) whole IST days.
func TestWindowProperty(t *testing.T) {
	base, _ := ParseDate("2020-01-01")
	rapid.Check(t, func(t *rapid.T) {
		from := base.AddDays(rapid.IntRange(0, 5000).Draw(t, "from"))
		to := from.AddDays(rapid.IntRange(0, 61).Draw(t, "span"))
		start, end := Window(from, to)
		days := end.Sub(start).Hours() / 24
		if days != float64(from.DaysUntil(to)+1) {
			t.Fatalf("window %s..%s spans %v days", from, to, days)
		}
		if DateOf(start) != from || DateOf(end.Add(-time.Second)) != to {
			t.Fatalf("bounds not aligned to IST days")
		}
	})
}
