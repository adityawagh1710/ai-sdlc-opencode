package catalogsync

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/releases"
	"ott-tracker/internal/sources"

	"pgregory.net/rapid"
)

var testNow = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)

func openStore(t testing.TB) *db.Store {
	t.Helper()
	s, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func day(s string) *time.Time {
	d, err := ist.ParseDate(s)
	if err != nil {
		panic(err)
	}
	t := d.Start()
	return &t
}

func title(key, name string) sources.TitleRecord {
	return sources.TitleRecord{Key: key, Name: name, Type: "movie", Languages: []string{"hi"}, Genres: []string{"drama"}, Synopsis: name + " synopsis"}
}

func rel(key, platform string, at *time.Time, precision string) sources.ReleaseRecord {
	return sources.ReleaseRecord{TitleKey: key, ExternalID: key, Platform: platform, ReleaseAt: at, Precision: precision}
}

func batch(src string, titles []sources.TitleRecord, rels ...sources.ReleaseRecord) sources.Batch {
	return sources.Batch{Source: src, Titles: titles, Releases: rels, Complete: true}
}

type releaseRow struct {
	Platform, At, Precision, Source, Status string
}

func releasesOf(t testing.TB, s *db.Store, key string) []releaseRow {
	t.Helper()
	rows, err := s.Writer.QueryContext(context.Background(), `SELECT r.platform, COALESCE(r.release_at, ''), r.date_precision, r.source, r.status
		FROM releases r JOIN titles t ON t.id = r.title_id WHERE t.title_key = ? ORDER BY r.platform`, key)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []releaseRow
	for rows.Next() {
		var r releaseRow
		if err := rows.Scan(&r.Platform, &r.At, &r.Precision, &r.Source, &r.Status); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// strings1 returns the first column of query as strings.
func strings1(t testing.TB, s *db.Store, query string, args ...any) []string {
	t.Helper()
	rows, err := s.Writer.Query(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func metaSource(t testing.TB, s *db.Store, key string) string {
	t.Helper()
	var src string
	if err := s.Writer.QueryRow("SELECT metadata_source FROM titles WHERE title_key = ?", key).Scan(&src); err != nil {
		t.Fatal(err)
	}
	return src
}

func dataVersion(t testing.TB, s *db.Store) int64 {
	t.Helper()
	v, err := db.DataVersion(context.Background(), s.Writer)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func apply(t testing.TB, s *db.Store, at time.Time, bs ...sources.Batch) Counts {
	t.Helper()
	c, _, err := Apply(context.Background(), s.Writer, bs, at)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMergedTitleProvenance(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:1"
	tm := title(k, "Kaala Sach")
	ours := title(k, "Kaala Sach (curated)")
	c := apply(t, s, testNow,
		batch("tmdb", []sources.TitleRecord{tm}, rel(k, "netflix", day("2026-12-19"), "day")),
		batch("ours", []sources.TitleRecord{ours}, rel(k, "zee5", day("2027-01-09"), "day")),
	)
	if c.Inserted != 3 { // one title, two releases
		t.Fatalf("counts = %+v", c)
	}
	if metaSource(t, s, k) != "tmdb" {
		t.Fatal("metadata must come from tmdb")
	}
	got := releasesOf(t, s, k)
	if len(got) != 2 || got[0].Platform != "netflix" || got[0].Source != "tmdb" || got[1].Platform != "zee5" || got[1].Source != "ours" {
		t.Fatalf("releases = %+v", got)
	}
}

func TestCuratedReferenceResync(t *testing.T) {
	s := openStore(t)
	const key = "tmdb:movie:1"
	b := batch("ours", []sources.TitleRecord{title(key, "Film")}, rel(key, "zee5", nil, "tba"))
	apply(t, s, testNow, b)
	for _, url := range []string{"https://www.zee5.com/announcement", "https://www.zee5.com/correction"} {
		version := dataVersion(t, s)
		b.Releases[0].Reference = url
		if !apply(t, s, testNow, b).Changed() {
			t.Fatal("reference-only change missed")
		}
		if dataVersion(t, s) <= version {
			t.Fatal("reference-only change reused the old cache revision")
		}
		d, err := releases.Get(context.Background(), s.Reader, 1, testNow)
		if err != nil || len(d.Releases) != 1 || d.Releases[0].ReferenceURL == nil || *d.Releases[0].ReferenceURL != url {
			t.Fatalf("reference after sync: %+v, %v", d.Releases, err)
		}
		if apply(t, s, testNow, b).Changed() {
			t.Fatal("identical reference treated as a change")
		}
	}
}

func TestOurDateWins(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:2"
	dec := time.Date(2026, 12, 1, 0, 0, 0, 0, ist.Location).UTC()
	apply(t, s, testNow,
		batch("tmdb", []sources.TitleRecord{title(k, "X")}, rel(k, "netflix", &dec, "month")),
		batch("ours", []sources.TitleRecord{title(k, "X")}, rel(k, "netflix", day("2026-12-19"), "day")),
		batch("watchmode", nil, rel(k, "netflix", day("2026-12-25"), "day")),
	)
	got := releasesOf(t, s, k)
	if len(got) != 1 || got[0].Precision != "day" || got[0].At != ist.FormatUTC(*day("2026-12-19")) || got[0].Source != "ours" {
		t.Fatalf("releases = %+v", got)
	}
	var n int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM release_sources").Scan(&n)
	if n != 3 {
		t.Fatalf("source records = %d, want one per source", n)
	}
}

func TestSameReleaseFromTwoSources(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:3"
	apply(t, s, testNow,
		batch("watchmode", nil, rel(k, "netflix", day("2026-12-25"), "day")),
		batch("tmdb", []sources.TitleRecord{title(k, "Y")}, rel(k, "netflix", day("2026-12-20"), "day")),
	)
	got := releasesOf(t, s, k)
	if len(got) != 1 || got[0].Source != "tmdb" || got[0].At != ist.FormatUTC(*day("2026-12-20")) {
		t.Fatalf("releases = %+v", got)
	}
}

func TestRerunIsIdempotentAndChangesAreLogged(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:4"
	b := []sources.Batch{
		batch("tmdb", []sources.TitleRecord{title(k, "Z")}, rel(k, "netflix", day("2026-12-12"), "day")),
		batch("ours", nil, rel(k, "prime-video", nil, "tba")),
	}
	first := apply(t, s, testNow, b...)
	v := dataVersion(t, s)
	second := apply(t, s, testNow.Add(24*time.Hour), b...)
	if !first.Changed() || second.Changed() || dataVersion(t, s) != v {
		t.Fatalf("first=%+v second=%+v version %d -> %d", first, second, v, dataVersion(t, s))
	}
	// Postponed 12 Dec -> 26 Dec: one change row, release shows the new date.
	b[0].Releases[0].ReleaseAt = day("2026-12-26")
	third := apply(t, s, testNow.Add(48*time.Hour), b...)
	if third.Updated != 1 || dataVersion(t, s) != v+1 {
		t.Fatalf("third = %+v", third)
	}
	var oldAt, newAt string
	if err := s.Writer.QueryRow("SELECT old_release_at, new_release_at FROM release_changes").Scan(&oldAt, &newAt); err != nil {
		t.Fatal(err)
	}
	if oldAt != ist.FormatUTC(*day("2026-12-12")) || newAt != ist.FormatUTC(*day("2026-12-26")) {
		t.Fatalf("change = %s -> %s", oldAt, newAt)
	}
	var n int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM release_changes").Scan(&n)
	if n != 1 {
		t.Fatalf("change rows = %d (inserts must not log changes)", n)
	}
}

func TestMetadataPrecedenceAndSets(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:5"
	apply(t, s, testNow, batch("tmdb", []sources.TitleRecord{title(k, "Tmdb Name")}, rel(k, "netflix", day("2026-12-20"), "day")))
	// A lower-ranked source can't overwrite TMDB metadata.
	low := title(k, "Ours Name")
	low.Genres = []string{"comedy"}
	if c := apply(t, s, testNow, batch("ours", []sources.TitleRecord{low})); c.Changed() {
		t.Fatalf("ours overwrote tmdb metadata: %+v", c)
	}
	// The same source with new genres and an empty synopsis keeps the synopsis.
	upd := title(k, "Tmdb Name")
	upd.Genres, upd.Synopsis = []string{"thriller", "crime", "thriller"}, ""
	if c := apply(t, s, testNow, batch("tmdb", []sources.TitleRecord{upd})); c.Updated != 1 {
		t.Fatalf("genre change not applied: %+v", c)
	}
	var syn string
	_ = s.Writer.QueryRow("SELECT synopsis FROM titles WHERE title_key = ?", k).Scan(&syn)
	gs := strings1(t, s, "SELECT genre FROM title_genres ORDER BY genre")
	if syn != "Tmdb Name synopsis" || fmt.Sprint(gs) != "[crime thriller]" {
		t.Fatalf("synopsis=%q genres=%v", syn, gs)
	}
	// Releases for unknown titles are skipped rather than failing the run.
	if c := apply(t, s, testNow, batch("watchmode", nil, rel("tmdb:movie:999", "netflix", day("2026-12-20"), "day"))); c.Changed() {
		t.Fatal("release without a title was written")
	}
}

func TestApplyMetadata(t *testing.T) {
	s := openStore(t)
	k := "tmdb:movie:6"
	apply(t, s, testNow, batch("ours", []sources.TitleRecord{title(k, "M")}, rel(k, "zee5", day("2026-12-20"), "day")))
	md := []sources.Metadata{{TitleKey: k, Synopsis: "Rich synopsis.", Cast: []string{"A", "B"},
		PosterURL: "https://image.tmdb.org/t/p/w500/p.jpg", TrailerURL: "https://www.youtube.com/watch?v=abcdef", Popularity: 9}}
	c, err := ApplyMetadata(context.Background(), s.Writer, md, testNow)
	if err != nil || c.Updated != 1 {
		t.Fatalf("c=%+v err=%v", c, err)
	}
	if metaSource(t, s, k) != "tmdb" {
		t.Fatal("enrichment must set metadata_source tmdb")
	}
	c, err = ApplyMetadata(context.Background(), s.Writer, md, testNow.Add(time.Hour))
	if err != nil || c.Changed() {
		t.Fatalf("identical metadata counted as a change: %+v %v", c, err)
	}
	var cast, refreshed string
	var backdrop sql.NullString
	_ = s.Writer.QueryRow("SELECT cast_json, backdrop_url, metadata_refreshed_at FROM titles WHERE title_key = ?", k).Scan(&cast, &backdrop, &refreshed)
	if cast != `["A","B"]` || backdrop.Valid || refreshed != ist.FormatUTC(testNow.Add(time.Hour)) {
		t.Fatalf("cast=%s backdrop=%v refreshed=%s", cast, backdrop, refreshed)
	}
	if _, err := ApplyMetadata(context.Background(), s.Writer, []sources.Metadata{{TitleKey: k}}, testNow); err != nil {
		t.Fatal(err)
	}
	_ = s.Writer.QueryRow("SELECT cast_json FROM titles WHERE title_key = ?", k).Scan(&cast)
	if cast != "[]" {
		t.Fatalf("nil cast stored as %s", cast)
	}
}

// --- properties ---

var (
	platformGen = rapid.SampledFrom([]string{"netflix", "zee5", "sonyliv"})
	keyGen      = rapid.SampledFrom([]string{"tmdb:movie:1", "tmdb:movie:2", "ours:a", "wm:3"})
)

func genBatches(rt *rapid.T) []sources.Batch {
	var bs []sources.Batch
	for _, src := range []string{"tmdb", "watchmode", "ours"} {
		if !rapid.Bool().Draw(rt, "include "+src) {
			continue
		}
		b := sources.Batch{Source: src, Complete: true}
		seen := map[string]bool{}
		for range rapid.IntRange(0, 6).Draw(rt, "n") {
			k, p := keyGen.Draw(rt, "key"), platformGen.Draw(rt, "platform")
			if seen[k+p] {
				continue
			}
			seen[k+p] = true
			b.Titles = append(b.Titles, title(k, "Title "+k))
			var at *time.Time
			precision := rapid.SampledFrom([]string{"day", "month", "tba"}).Draw(rt, "precision")
			if precision != "tba" {
				t := ist.Today(testNow).AddDays(rapid.IntRange(-5, 80).Draw(rt, "offset")).Start()
				at = &t
			}
			b.Releases = append(b.Releases, rel(k, p, at, precision))
		}
		bs = append(bs, b)
	}
	return bs
}

func TestApplyTwiceIsIdempotentProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		s := openStore(t)
		bs := genBatches(rt)
		apply(t, s, testNow, bs...)
		v := dataVersion(t, s)
		if c := apply(t, s, testNow.Add(time.Hour), bs...); c.Changed() || dataVersion(t, s) != v {
			rt.Fatalf("second apply changed the catalog: %+v", c)
		}
	})
}

// Every release takes its date, precision and source from its
// highest-precedence non-stale source record.
func TestReleaseTakesHighestPrecedenceProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		s := openStore(t)
		for range rapid.IntRange(1, 3).Draw(rt, "runs") {
			apply(t, s, testNow, genBatches(rt)...)
		}
		for _, r := range strings1(t, s, `SELECT id || '|' || COALESCE(release_at, '') || '|' || date_precision || '|' || source FROM releases`) {
			f := strings.SplitN(r, "|", 4)
			type rec struct{ source, ext, at, precision string }
			var live []rec
			for _, x := range strings1(t, s, `SELECT source || '|' || external_id || '|' || COALESCE(release_at, '') || '|' || date_precision
				FROM release_sources WHERE release_id = ? AND stale = 0`, f[0]) {
				p := strings.SplitN(x, "|", 4)
				live = append(live, rec{p[0], p[1], p[2], p[3]})
			}
			sort.Slice(live, func(i, j int) bool {
				if releaseRank[live[i].source] != releaseRank[live[j].source] {
					return releaseRank[live[i].source] > releaseRank[live[j].source]
				}
				return live[i].ext < live[j].ext
			})
			w := live[0]
			if f[3] != w.source || f[1] != w.at || f[2] != w.precision {
				rt.Fatalf("release %s = %s %s %s, want %s %s %s", f[0], f[3], f[1], f[2], w.source, w.at, w.precision)
			}
		}
	})
}
