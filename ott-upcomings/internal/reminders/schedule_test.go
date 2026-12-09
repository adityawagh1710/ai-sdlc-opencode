package reminders

import (
	"errors"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"ott-tracker/internal/ist"
)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

var now0 = time.Date(2026, 12, 10, 6, 0, 0, 0, time.UTC)

func TestParseLeads(t *testing.T) {
	got, err := ParseLeads([]string{"release_day", "1d", "1d"})
	if err != nil || !slices.Equal(got, []Lead{LeadOneDay, LeadReleaseDay}) {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range [][]string{nil, {}, {"2h"}, {"1d", "1m"}} {
		if _, err := ParseLeads(bad); !errors.Is(err, ErrInvalidLeads) {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

func TestDueAt(t *testing.T) {
	cases := []struct {
		target string
		lead   Lead
		want   string
	}{
		// The spec's example: 19 Dec 2026, 1d -> 09:00 IST on 18 Dec (03:30 UTC).
		{"2026-12-19T00:00:00Z", LeadOneDay, "2026-12-18T03:30:00Z"},
		{"2026-12-19T00:00:00Z", LeadReleaseDay, "2026-12-19T03:30:00Z"},
		{"2026-12-19T00:00:00Z", LeadOneWeek, "2026-12-12T03:30:00Z"},
		// 20:00 UTC on 18 Dec is 01:30 IST on 19 Dec, so the IST date is the 19th.
		{"2026-12-18T20:00:00Z", LeadReleaseDay, "2026-12-19T03:30:00Z"},
	}
	for _, c := range cases {
		if got := DueAt(*at(c.target), c.lead).Format(time.RFC3339); got != c.want {
			t.Errorf("DueAt(%s, %s) = %s, want %s", c.target, c.lead, got, c.want)
		}
	}
}

func TestPickTarget(t *testing.T) {
	rels := []Release{
		{ID: 1, Platform: "netflix", At: at("2026-12-20T00:00:00Z"), Precision: "day"},
		{ID: 2, Platform: "zee5", At: at("2026-12-15T00:00:00Z"), Precision: "day"},
		{ID: 3, Platform: "aha", At: at("2026-12-12T00:00:00Z"), Precision: "day", Stale: true},
		{ID: 4, Platform: "sonyliv", At: at("2026-12-01T00:00:00Z"), Precision: "month"},
		{ID: 5, Platform: "apple-tv", At: at("2026-12-01T00:00:00Z"), Precision: "day"}, // released
	}
	cases := []struct {
		name      string
		rels      []Release
		preferred string
		wantID    int64
		wantState string
	}{
		{"earliest across platforms", rels, "", 2, StateScheduled},
		{"preferred platform wins", rels, "netflix", 1, StateScheduled},
		{"preferred platform gone falls back", rels, "hoichoi", 2, StateScheduled},
		{"preferred with month only waits", rels, "sonyliv", 0, StateWaiting},
		{"preferred stale pauses", rels, "aha", 0, StatePaused},
		{"month and tba wait", []Release{{ID: 4, Platform: "sonyliv", At: at("2027-01-01T00:00:00Z"), Precision: "month"}, {ID: 6, Platform: "zee5", Precision: "tba"}}, "", 0, StateWaiting},
		{"all stale pauses", []Release{{ID: 3, Platform: "aha", At: at("2026-12-20T00:00:00Z"), Precision: "day", Stale: true}}, "", 0, StatePaused},
		{"no releases waits", nil, "", 0, StateWaiting},
		{"release today still counts", []Release{{ID: 9, Platform: "zee5", At: at("2026-12-09T19:00:00Z"), Precision: "day"}}, "", 9, StateScheduled},
	}
	for _, c := range cases {
		tg, state, ok := PickTarget(c.rels, c.preferred, now0)
		if state != c.wantState || ok != (c.wantID != 0) || tg.ReleaseID != c.wantID {
			t.Errorf("%s: got %+v %s %v", c.name, tg, state, ok)
		}
	}
}

var platformsGen = rapid.SampledFrom([]string{"netflix", "zee5", "aha", "sonyliv"})

func releaseGen() *rapid.Generator[Release] {
	return rapid.Custom(func(t *rapid.T) Release {
		r := Release{
			ID:        rapid.Int64Range(1, 1000).Draw(t, "id"),
			Platform:  platformsGen.Draw(t, "platform"),
			Precision: rapid.SampledFrom([]string{"day", "day", "month", "tba"}).Draw(t, "precision"),
			Stale:     rapid.Bool().Draw(t, "stale"),
		}
		if r.Precision != "tba" {
			v := now0.Add(time.Duration(rapid.IntRange(-30*24, 90*24).Draw(t, "hours")) * time.Hour)
			r.At = &v
		}
		return r
	})
}

// A target is always a day-precision, non-stale, not-yet-past release, and it
// is on the preferred platform whenever that platform has any release.
func TestPickTargetProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		rels := rapid.SliceOf(releaseGen()).Draw(t, "releases")
		for i := range rels {
			rels[i].ID = int64(i + 1) // release ids are unique
		}
		preferred := rapid.SampledFrom([]string{"", "netflix", "zee5", "hoichoi"}).Draw(t, "preferred")
		tg, _, ok := PickTarget(rels, preferred, now0)
		if !ok {
			return
		}
		var chosen *Release
		onPreferred := false
		for i := range rels {
			if rels[i].ID == tg.ReleaseID && rels[i].Platform == tg.Platform {
				chosen = &rels[i]
			}
			if rels[i].Platform == preferred {
				onPreferred = true
			}
		}
		if chosen == nil || chosen.Stale || chosen.Precision != "day" || chosen.At.Before(ist.Today(now0).Start()) {
			t.Fatalf("bad target %+v from %+v", tg, rels)
		}
		if onPreferred && tg.Platform != preferred {
			t.Fatalf("target on %s although %s has releases", tg.Platform, preferred)
		}
	})
}

// due_at is always 09:00 IST, exactly lead days before the target's IST date.
func TestDueAtProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		target := time.Unix(rapid.Int64Range(1_700_000_000, 2_000_000_000).Draw(t, "unix"), 0).UTC()
		l := rapid.SampledFrom([]Lead{LeadReleaseDay, LeadOneDay, LeadOneWeek}).Draw(t, "lead")
		due := DueAt(target, l).In(ist.Location)
		if due.Hour() != SendHourIST || due.Minute() != 0 || due.Second() != 0 {
			t.Fatalf("due %s is not 09:00 IST", due)
		}
		if days := ist.DateOf(due).DaysUntil(ist.DateOf(target)); days != l.Days() {
			t.Fatalf("due %s is %d days before %s, want %d", due, days, target, l.Days())
		}
	})
}
