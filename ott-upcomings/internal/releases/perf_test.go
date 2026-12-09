package releases

import (
	"context"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/textnorm"
)

// Budgets from specs/release-catalog "Read latency budget". CI runners get 2x
// headroom via PERF_BUDGET_FACTOR (default 1 locally, set to 2 in CI).
const (
	perfTitles      = 10000
	perfReleases    = 20000
	perfQueries     = 500
	listBudget      = 50 * time.Millisecond
	suggestBudget   = 20 * time.Millisecond
	calendarBudget  = 30 * time.Millisecond
	perfSeed        = 20261209
	perfWarmupCount = 50
)

var words = []string{"monsoon", "river", "shadow", "dil", "raja", "kahani", "city", "night", "gold", "storm",
	"pyaar", "khel", "mission", "dhoom", "sapna", "jungle", "code", "sky", "salt", "neon"}

func buildPerfDB(t *testing.T) *db.Store {
	t.Helper()
	ctx := context.Background()
	s, err := db.Open(ctx, filepath.Join(t.TempDir(), "perf.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rng := rand.New(rand.NewSource(perfSeed)) // #nosec G404 -- deterministic test data
	tx, err := s.Writer.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	insT, _ := tx.PrepareContext(ctx, `INSERT INTO titles (title_key, name, name_norm, type, season, popularity, metadata_source)
		VALUES (?, ?, ?, ?, ?, ?, 'tmdb')`)
	insG, _ := tx.PrepareContext(ctx, `INSERT INTO title_genres VALUES (?, ?)`)
	insL, _ := tx.PrepareContext(ctx, `INSERT INTO title_languages VALUES (?, ?)`)
	insR, _ := tx.PrepareContext(ctx, `INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (?, ?, ?, ?, 'tmdb')`)
	defer func() { _, _, _, _ = insT.Close(), insG.Close(), insL.Close(), insR.Close() }()
	base := ist.Today(now).AddDays(-7)
	made := 0
	for i := 1; i <= perfTitles; i++ {
		name := fmt.Sprintf("%s %s %d", words[rng.Intn(len(words))], words[rng.Intn(len(words))], i)
		typ, season := "movie", any(nil)
		if rng.Intn(3) == 0 {
			typ, season = "series", 1+rng.Intn(5)
		}
		if _, err := insT.ExecContext(ctx, "perf:"+strconv.Itoa(i), name, textnorm.Normalize(name), typ, season, rng.Float64()*100); err != nil {
			t.Fatal(err)
		}
		_, _ = insG.ExecContext(ctx, i, genreList[rng.Intn(len(genreList))])
		_, _ = insL.ExecContext(ctx, i, languageList[rng.Intn(13)])
		n := 2
		if i > perfReleases-perfTitles { // keep the total at exactly perfReleases
			n = 1
		}
		perm := rng.Perm(len(platformList))
		for j := 0; j < n && made < perfReleases; j++ {
			p := platformList[perm[j]]
			prec, at := "day", any(ist.FormatUTC(base.AddDays(rng.Intn(100)).Start().Add(time.Duration(rng.Intn(24))*time.Hour)))
			switch rng.Intn(20) {
			case 0:
				prec, at = "tba", nil
			case 1:
				prec = "month"
				at = ist.FormatUTC(ist.MonthStart(base.AddDays(rng.Intn(100)).Start().Add(12 * time.Hour)))
			}
			if _, err := insR.ExecContext(ctx, i, p, at, prec); err != nil {
				t.Fatal(err)
			}
			made++
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Writer.ExecContext(ctx, "ANALYZE; PRAGMA optimize"); err != nil {
		t.Fatal(err)
	}
	return s
}

func p95(ds []time.Duration) time.Duration {
	slices.Sort(ds)
	return ds[(len(ds)*95)/100]
}

// TestPerfBudget runs only when PERF_BUDGET=1 (CI perf job, npm run perf:go),
// never under the race detector used for unit tests.
func TestPerfBudget(t *testing.T) {
	if os.Getenv("PERF_BUDGET") != "1" {
		t.Skip("set PERF_BUDGET=1 to run the performance guard")
	}
	factor := 1.0
	if f, err := strconv.ParseFloat(os.Getenv("PERF_BUDGET_FACTOR"), 64); err == nil && f >= 1 {
		factor = f
	}
	s := buildPerfDB(t)
	ctx := context.Background()
	var n int
	_ = s.Reader.QueryRow("SELECT (SELECT COUNT(*) FROM titles) + (SELECT COUNT(*) FROM releases)").Scan(&n)
	t.Logf("dataset: %d rows (titles + releases)", n)

	rng := rand.New(rand.NewSource(perfSeed + 1)) // #nosec G404 -- deterministic test data
	kinds := []string{"platform", "genre+language", "fts", "window", "contains", "unfiltered"}
	randomQuery := func() (url.Values, string) {
		v := url.Values{}
		k := rng.Intn(6)
		switch k {
		case 0:
			v.Add("platform", platformList[rng.Intn(len(platformList))])
		case 1:
			v.Add("genre", genreList[rng.Intn(len(genreList))])
			v.Add("language", languageList[rng.Intn(13)])
		case 2:
			w := words[rng.Intn(len(words))]
			v.Set("q", w[:min(len(w), 3+rng.Intn(2))])
		case 3:
			from := ist.Today(now).AddDays(rng.Intn(60))
			v.Set("from", from.String())
			v.Set("to", from.AddDays(rng.Intn(31)).String())
		case 4:
			v.Set("q", words[rng.Intn(len(words))][:2])
		}
		v.Set("sort", sortList[rng.Intn(len(sortList))])
		v.Set("page", strconv.Itoa(1+rng.Intn(5)))
		return v, kinds[k] + "/" + v.Get("sort")
	}
	byKind := map[string][]time.Duration{}
	var listDur, suggestDur []time.Duration
	for i := 0; i < perfWarmupCount+perfQueries; i++ {
		qv, kind := randomQuery()
		q, err := ParseList(qv)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := List(ctx, s.Reader, q, now); err != nil {
			t.Fatal(err)
		}
		d := time.Since(start)
		sw := words[rng.Intn(len(words))]
		sq := sw[:min(len(sw), 2+rng.Intn(3))]
		start = time.Now()
		if _, err := Suggest(ctx, s.Reader, sq); err != nil {
			t.Fatal(err)
		}
		if i >= perfWarmupCount {
			listDur = append(listDur, d)
			byKind[kind] = append(byKind[kind], d)
			suggestDur = append(suggestDur, time.Since(start))
		}
	}
	keys := make([]string, 0, len(byKind))
	for k := range byKind {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		t.Logf("  %-28s n=%3d p95=%v", k, len(byKind[k]), p95(byKind[k]))
	}
	lp, sp := p95(listDur), p95(suggestDur)
	lb, sb := time.Duration(float64(listBudget)*factor), time.Duration(float64(suggestBudget)*factor)
	t.Logf("list/search p95 = %v (budget %v); suggest p95 = %v (budget %v)", lp, lb, sp, sb)
	if lp > lb {
		t.Errorf("list/search p95 %v exceeds budget %v", lp, lb)
	}
	if sp > sb {
		t.Errorf("suggest p95 %v exceeds budget %v", sp, sb)
	}

	calDur := calendarDurations(t, s, rng)
	cp, cb := p95(calDur), time.Duration(float64(calendarBudget)*factor)
	t.Logf("calendar month counts p95 = %v (budget %v)", cp, cb)
	if cp > cb {
		t.Errorf("calendar p95 %v exceeds budget %v", cp, cb)
	}
}

// calendarDurations times month-count queries for the months the dataset
// covers, each under a random facet filter (or none).
func calendarDurations(t *testing.T, s *db.Store, rng *rand.Rand) []time.Duration {
	t.Helper()
	ctx := context.Background()
	var out []time.Duration
	byKind := map[string][]time.Duration{}
	kinds := []string{"platform", "genre", "language+type", "unfiltered"}
	defer func() {
		for _, k := range kinds {
			if len(byKind[k]) > 0 {
				t.Logf("  calendar %-14s n=%3d p95=%v", k, len(byKind[k]), p95(byKind[k]))
			}
		}
	}()
	for i := 0; i < perfWarmupCount+perfQueries; i++ {
		v := url.Values{}
		v.Set("month", ist.MonthOf(now).AddMonths(rng.Intn(4)).String())
		k := rng.Intn(4)
		switch k {
		case 0:
			v.Add("platform", platformList[rng.Intn(len(platformList))])
		case 1:
			v.Add("genre", genreList[rng.Intn(len(genreList))])
		case 2:
			v.Add("language", languageList[rng.Intn(13)])
			v.Add("type", "series")
		}
		q, err := ParseCalendar(v, now)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := MonthCounts(ctx, s.Reader, q); err != nil {
			t.Fatal(err)
		}
		if i >= perfWarmupCount {
			d := time.Since(start)
			out = append(out, d)
			byKind[kinds[k]] = append(byKind[kinds[k]], d)
		}
	}
	return out
}
