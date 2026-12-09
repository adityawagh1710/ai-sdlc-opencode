package releases

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"ott-tracker/internal/ist"
)

func (f *fx) month(raw string) CalendarResult {
	f.t.Helper()
	v, _ := url.ParseQuery(raw)
	q, err := ParseCalendar(v, now)
	if err != nil {
		f.t.Fatalf("parse %q: %v", raw, err)
	}
	res, err := MonthCounts(context.Background(), f.s.Reader, q)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func days(r CalendarResult) map[string]int {
	out := map[string]int{}
	for _, d := range r.Days {
		out[d.Date] = d.Count
	}
	return out
}

func TestMonthCounts(t *testing.T) {
	f := standard(t)
	r := f.month("month=2026-12")
	want := map[string]int{
		"2026-12-01": 1, // Panchayat S4, released but still in the month
		"2026-12-11": 1, // Lokah at 05:30 IST
		"2026-12-12": 1, // Pushpa 3 on Netflix at 12:00 IST
		"2026-12-14": 1, // Pushpa 3 on Prime Video at 05:30 IST
		"2026-12-20": 1,
		"2026-12-31": 1, // Dec Last at 23:00 IST; New Year Eve (00:30 IST on 1 Jan) is January
	}
	got := days(r)
	if len(got) != len(want) {
		t.Fatalf("days = %v, want %v", got, want)
	}
	for d, n := range want {
		if got[d] != n {
			t.Errorf("%s = %d, want %d (all %v)", d, got[d], n, got)
		}
	}
	if r.Month != "2026-12" || r.MonthOnlyCount != 1 || r.LastUpdated != nil {
		t.Fatalf("month=%s month_only=%d last=%v", r.Month, r.MonthOnlyCount, r.LastUpdated)
	}
	if jan := days(f.month("month=2027-01")); jan["2027-01-01"] != 1 {
		t.Fatalf("IST boundary: New Year Eve belongs on 1 Jan, got %v", jan)
	}
}

func TestMonthCountsCountsATitleOncePerDay(t *testing.T) {
	f := newFx(t)
	f.title("both", "Two Platforms", "movie", nil, 1, nil, []string{"hi"},
		day("netflix", "2026-12-19T04:00:00Z"), day("prime-video", "2026-12-19T10:00:00Z"))
	if got := days(f.month("month=2026-12")); got["2026-12-19"] != 1 {
		t.Fatalf("a title on two platforms the same day counts once, got %v", got)
	}
	if got := days(f.month("month=2026-12&platform=netflix")); got["2026-12-19"] != 1 {
		t.Fatalf("platform filter: %v", got)
	}
}

func TestMonthCountsFiltersAndEmptyMonth(t *testing.T) {
	f := standard(t)
	if got := days(f.month("month=2026-12&platform=netflix")); len(got) != 1 || got["2026-12-12"] != 1 {
		t.Fatalf("netflix = %v (stale releases must not count)", got)
	}
	if got := days(f.month("month=2026-12&genre=comedy&language=hi")); len(got) != 2 || got["2026-12-20"] != 1 {
		t.Fatalf("comedy/hi = %v", got)
	}
	if r := f.month("month=2026-12&type=series&genre=drama"); len(r.Days) != 0 || r.MonthOnlyCount != 0 {
		t.Fatalf("no match: %+v", r)
	}
	if r := f.month("month=2027-06"); len(r.Days) != 0 || r.Days == nil || r.MonthOnlyCount != 0 {
		t.Fatalf("empty month: %+v", r)
	}
}

func TestParseCalendar(t *testing.T) {
	good := []string{"month=2026-12", "month=2028-12", "month=2024-12", "month=2026-12&platform=netflix&platform=zee5&type=movie"}
	for _, raw := range good {
		v, _ := url.ParseQuery(raw)
		if _, err := ParseCalendar(v, now); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
	bad := map[string]string{
		"":                               "month",
		"month=2026-13":                  "month",
		"month=26-12":                    "month",
		"month=2029-01":                  "month",
		"month=2024-11":                  "month",
		"month=2026-12&month=2027-01":    "month",
		"month=2026-12&from=2026-12-01":  "from",
		"month=2026-12&sort=title_asc":   "sort",
		"month=2026-12&platform=hulu":    "platform",
		"month=2026-12&unknown=1":        "unknown",
		"month=2026-12&q=pushpa":         "q",
		"month=2026-12&page=2":           "page",
		"month=2026-12&page_size=10":     "page_size",
		"month=2026-12&genre=not-a-real": "genre",
	}
	for raw, param := range bad {
		v, _ := url.ParseQuery(raw)
		_, err := ParseCalendar(v, now)
		var pe *ParamError
		if !errors.As(err, &pe) || pe.Param != param {
			t.Errorf("%q: got %v, want a %s error", raw, err, param)
		}
	}
	v, _ := url.ParseQuery("platform=zee5&month=2026-12&platform=netflix")
	q, _ := ParseCalendar(v, now)
	v2, _ := url.ParseQuery("month=2026-12&platform=netflix&platform=zee5")
	q2, _ := ParseCalendar(v2, now)
	if q.CanonicalKey() != q2.CanonicalKey() {
		t.Fatalf("canonical keys differ: %q vs %q", q.CanonicalKey(), q2.CanonicalKey())
	}
}

// Sum of daily counts equals the number of distinct (title, IST day) pairs in
// the month, computed independently in Go, for any generated set of releases.
func TestMonthCountsProperty(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	m := ist.Month{Year: 2026, Month: time.December}
	start, _ := ist.MonthBounds(m)
	platformsUsed := []string{"netflix", "prime-video", "zee5"}
	rapid.Check(t, func(rt *rapid.T) {
		if _, err := f.s.Writer.ExecContext(ctx, "DELETE FROM titles"); err != nil {
			rt.Fatal(err)
		}
		pairs := map[string]bool{}
		nTitles := rapid.IntRange(1, 8).Draw(rt, "titles")
		for i := 0; i < nTitles; i++ {
			var rels []rel
			for j, p := range platformsUsed {
				if !rapid.Bool().Draw(rt, "has"+strconv.Itoa(i)+"-"+strconv.Itoa(j)) {
					continue
				}
				// Instants from two days before the month to two days after it, to the minute.
				at := start.Add(time.Duration(rapid.IntRange(-2*24*60, 33*24*60).Draw(rt, "minute")) * time.Minute)
				stale := rapid.IntRange(0, 4).Draw(rt, "stale") == 0
				r := day(p, ist.FormatUTC(at))
				if stale {
					r.status = "stale"
				} else if m.Contains(ist.DateOf(at)) {
					pairs[strconv.Itoa(i)+"/"+ist.DateOf(at).String()] = true
				}
				rels = append(rels, r)
			}
			f.title("p"+strconv.Itoa(i), "Prop "+strconv.Itoa(i), "movie", nil, 1, nil, nil, rels...)
		}
		v, _ := url.ParseQuery("month=2026-12")
		q, _ := ParseCalendar(v, now)
		res, err := MonthCounts(ctx, f.s.Reader, q)
		if err != nil {
			rt.Fatal(err)
		}
		sum := 0
		for _, d := range res.Days {
			if d.Count <= 0 {
				rt.Fatalf("day %s has count %d", d.Date, d.Count)
			}
			sum += d.Count
		}
		if sum != len(pairs) {
			rt.Fatalf("sum of daily counts %d, want %d distinct (title, IST day) pairs", sum, len(pairs))
		}
	})
}
