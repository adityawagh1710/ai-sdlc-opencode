package catalogsync

import (
	"context"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/sources"
)

func markStale(t *testing.T, s *db.Store, src string, runStart time.Time) Counts {
	t.Helper()
	c, err := MarkStale(context.Background(), s.Writer, src, runStart, sources.SyncWindow(runStart))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func status(t *testing.T, s *db.Store, key, platform string) string {
	t.Helper()
	for _, r := range releasesOf(t, s, key) {
		if r.Platform == platform {
			return r.Status
		}
	}
	t.Fatalf("no %s release for %s", platform, key)
	return ""
}

func TestVanishedReleaseGoesStaleAndRevives(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:10"
	day1, day2, day3 := testNow, testNow.Add(24*time.Hour), testNow.Add(48*time.Hour)
	b := batch("tmdb", []sources.TitleRecord{title(k, "Gone")}, rel(k, "netflix", day("2026-12-20"), "day"))
	apply(t, s, day1, b)

	// Day 2: a complete TMDB fetch without it marks it stale; it stays in the DB.
	apply(t, s, day2, batch("tmdb", nil))
	v := dataVersion(t, s)
	if c := markStale(t, s, "tmdb", day2); c.Staled != 1 {
		t.Fatalf("counts = %+v", c)
	}
	if status(t, s, k, "netflix") != "stale" || dataVersion(t, s) != v+1 {
		t.Fatal("release not stale, or data_version not bumped")
	}
	// Marking again changes nothing.
	if c := markStale(t, s, "tmdb", day2); c.Changed() {
		t.Fatalf("second mark = %+v", c)
	}
	// Day 3: it reappears and goes back to upcoming.
	if c := apply(t, s, day3, b); c.Updated != 1 {
		t.Fatalf("revival counts = %+v", c)
	}
	if status(t, s, k, "netflix") != "upcoming" {
		t.Fatal("release did not revive")
	}
}

func TestStaleOnlyWhenAllRecordsStale(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:11"
	apply(t, s, testNow,
		batch("tmdb", []sources.TitleRecord{title(k, "Kept")}, rel(k, "netflix", day("2026-12-20"), "day")),
		batch("ours", nil, rel(k, "netflix", day("2026-12-22"), "day")),
	)
	later := testNow.Add(24 * time.Hour)
	if c := markStale(t, s, "tmdb", later); c.Staled != 0 {
		t.Fatalf("release with a live ours record went stale: %+v", c)
	}
	got := releasesOf(t, s, k)
	if got[0].Status != "upcoming" || got[0].Source != "ours" || got[0].At != ist.FormatUTC(*day("2026-12-22")) {
		t.Fatalf("release = %+v", got[0])
	}
}

func TestOtherSourcesAndOutOfWindowUntouched(t *testing.T) {
	s := openStore(t)
	apply(t, s, testNow,
		batch("ours", []sources.TitleRecord{title("ours:a", "A")}, rel("ours:a", "zee5", day("2026-12-20"), "day")),
		batch("tmdb", []sources.TitleRecord{title("tmdb:movie:12", "Far"), title("tmdb:movie:13", "Tba")},
			rel("tmdb:movie:12", "netflix", day("2027-08-01"), "day"),
			rel("tmdb:movie:13", "netflix", nil, "tba")),
	)
	later := testNow.Add(24 * time.Hour)
	c := markStale(t, s, "tmdb", later)
	// Only the in-window TBA record goes stale; the far-future one is outside the window.
	if c.Staled != 1 || status(t, s, "tmdb:movie:13", "netflix") != "stale" || status(t, s, "tmdb:movie:12", "netflix") != "upcoming" {
		t.Fatalf("counts = %+v", c)
	}
	if status(t, s, "ours:a", "zee5") != "upcoming" {
		t.Fatal("marking tmdb records touched ours")
	}
}

func TestWatchmodePurge(t *testing.T) {
	s := openStore(t)
	old := testNow.Add(-31 * 24 * time.Hour)
	apply(t, s, old,
		batch("watchmode", []sources.TitleRecord{title("wm:1", "Alone"), title("tmdb:movie:14", "Shared")},
			rel("wm:1", "sonyliv", day("2026-12-20"), "day"),
			rel("tmdb:movie:14", "netflix", day("2026-12-21"), "day")),
	)
	apply(t, s, testNow, batch("ours", nil, rel("tmdb:movie:14", "netflix", day("2026-12-24"), "day")))
	c, err := PurgeWatchmode(context.Background(), s.Writer, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if c.SourceChanges != 2 || c.Staled != 1 {
		t.Fatalf("purge counts = %+v", c)
	}
	var n int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM release_sources WHERE source = 'watchmode'").Scan(&n)
	if n != 0 {
		t.Fatalf("watchmode records left: %d", n)
	}
	// The release backed only by Watchmode is kept but stale; the one ours backs stays upcoming.
	if status(t, s, "wm:1", "sonyliv") != "stale" {
		t.Fatal("watchmode-only release should be stale, not deleted")
	}
	got := releasesOf(t, s, "tmdb:movie:14")
	if got[0].Status != "upcoming" || got[0].Source != "ours" {
		t.Fatalf("release kept alive by ours = %+v", got[0])
	}
	// A recent Watchmode record is kept.
	apply(t, s, testNow, batch("watchmode", nil, rel("wm:1", "sonyliv", day("2026-12-20"), "day")))
	if c, _ := PurgeWatchmode(context.Background(), s.Writer, testNow.Add(29*24*time.Hour)); c.Changed() {
		t.Fatalf("fresh record purged: %+v", c)
	}
}

func TestLifecycleErrors(t *testing.T) {
	s := openStore(t)
	_ = s.Close()
	if _, err := MarkStale(context.Background(), s.Writer, "tmdb", testNow, sources.SyncWindow(testNow)); err == nil {
		t.Fatal("closed DB accepted")
	}
	if _, err := PurgeWatchmode(context.Background(), s.Writer, testNow); err == nil {
		t.Fatal("closed DB accepted")
	}
}
