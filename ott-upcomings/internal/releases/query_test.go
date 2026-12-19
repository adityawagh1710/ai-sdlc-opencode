package releases

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"ott-tracker/internal/db"
	"ott-tracker/internal/db/dbtest"
	"ott-tracker/internal/textnorm"
)

// now is 9 Dec 2026 11:30 IST; today starts at 2026-12-08T18:30:00Z.
var now = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)

type fx struct {
	t  *testing.T
	s  *db.Store
	id map[string]int64
}

func newFx(t *testing.T) *fx {
	t.Helper()
	s := dbtest.Open(t)
	return &fx{t: t, s: s, id: map[string]int64{}}
}

type rel struct {
	platform, at, precision, status, source string
	extraSources                            []string
}

func (f *fx) title(key, name, typ string, season any, pop float64, genres, langs []string, rels ...rel) int64 {
	f.t.Helper()
	ctx := context.Background()
	res, err := f.s.Writer.ExecContext(ctx, `INSERT INTO titles (title_key, name, name_norm, type, season, popularity,
		metadata_source, poster_url, trailer_url, cast_json) VALUES (?, ?, ?, ?, ?, ?, 'tmdb', ?, ?, '["A","B"]')`,
		key, name, textnorm.Normalize(name), typ, season, pop,
		"https://image.tmdb.org/t/p/w500/"+strings.ReplaceAll(key, ":", "_")+".jpg", "http://example.com/t")
	if err != nil {
		f.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	for _, g := range genres {
		_, _ = f.s.Writer.ExecContext(ctx, "INSERT INTO title_genres VALUES (?, ?)", id, g)
	}
	for _, l := range langs {
		_, _ = f.s.Writer.ExecContext(ctx, "INSERT INTO title_languages VALUES (?, ?)", id, l)
	}
	for _, r := range rels {
		var at any
		if r.at != "" {
			at = r.at
		}
		st, src := r.status, r.source
		if st == "" {
			st = "upcoming"
		}
		if src == "" {
			src = "tmdb"
		}
		res, err := f.s.Writer.ExecContext(ctx, `INSERT INTO releases (title_id, platform, release_at, date_precision, status, source)
			VALUES (?, ?, ?, ?, ?, ?)`, id, r.platform, at, r.precision, st, src)
		if err != nil {
			f.t.Fatal(err)
		}
		rid, _ := res.LastInsertId()
		for _, s := range append([]string{src}, r.extraSources...) {
			if _, err := f.s.Writer.ExecContext(ctx, `INSERT INTO release_sources (release_id, source, external_id, platform, release_at, date_precision)
				VALUES (?, ?, ?, ?, ?, ?)`, rid, s, key, r.platform, at, r.precision); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	f.id[key] = id
	return id
}

func day(platform, at string) rel { return rel{platform: platform, at: at, precision: "day"} }

func (f *fx) list(raw string) ListResult {
	f.t.Helper()
	v, _ := url.ParseQuery(raw)
	q, err := ParseList(v)
	if err != nil {
		f.t.Fatalf("parse %q: %v", raw, err)
	}
	res, err := List(context.Background(), f.s.Reader, q, now)
	if err != nil {
		f.t.Fatalf("list %q: %v", raw, err)
	}
	return res
}

func names(r ListResult) []string {
	var out []string
	for _, it := range r.Items {
		n := it.Name
		if it.Season != nil {
			n += fmt.Sprintf(" S%d", *it.Season)
		}
		out = append(out, n)
	}
	return out
}

// standard builds a small catalog covering the spec scenarios.
func standard(t *testing.T) *fx {
	f := newFx(t)
	f.title("m1", "Pushpa 3", "movie", nil, 50, []string{"action"}, []string{"te", "hi"},
		day("netflix", "2026-12-12T06:30:00Z"), day("prime-video", "2026-12-14T00:00:00Z"))
	f.title("s5", "Panchayat", "series", 5, 80, []string{"comedy"}, []string{"hi"},
		day("prime-video", "2026-12-20T00:00:00Z"))
	f.title("s4", "Panchayat", "series", 4, 10, []string{"comedy"}, []string{"hi"},
		day("prime-video", "2026-12-01T00:00:00Z")) // released
	f.title("d31", "Dec Last", "movie", nil, 5, []string{"drama"}, []string{"ta"},
		day("zee5", "2026-12-31T17:30:00Z"))
	f.title("mon", "Month Only", "movie", nil, 5, []string{"drama"}, []string{"ta"},
		rel{platform: "zee5", at: "2026-11-30T18:30:00Z", precision: "month"})
	f.title("tba", "Someday", "movie", nil, 5, []string{"drama"}, []string{"ta"},
		rel{platform: "zee5", precision: "tba"})
	f.title("nye", "New Year Eve", "movie", nil, 30, []string{"thriller"}, []string{"ml", "ta"},
		day("sonyliv", "2026-12-31T19:00:00Z")) // 1 Jan 00:30 IST
	f.title("stale", "Gone Title", "movie", nil, 99, []string{"thriller"}, []string{"hi"},
		rel{platform: "netflix", at: "2026-12-15T00:00:00Z", precision: "day", status: "stale"})
	f.title("multi", "Lokah Chapter", "movie", nil, 40, []string{"fantasy"}, []string{"ml"},
		rel{platform: "jiohotstar", at: "2026-12-11T00:00:00Z", precision: "day", source: "ours", extraSources: []string{"tmdb"}})
	return f
}

func TestDefaultListing(t *testing.T) {
	f := standard(t)
	r := f.list("")
	if r.Page != 1 || r.PageSize != 20 || r.Total != 7 {
		t.Fatalf("page=%d size=%d total=%d names=%v", r.Page, r.PageSize, r.Total, names(r))
	}
	want := "Lokah Chapter,Pushpa 3,Panchayat S5,Dec Last,Month Only,New Year Eve,Someday"
	if got := strings.Join(names(r), ","); got != want {
		t.Fatalf("order\n got %s\nwant %s", got, want)
	}
	if r.LastUpdated != nil {
		t.Fatal("last_updated should be null before any sync")
	}
	// Same title on two platforms: one item with two releases.
	p := r.Items[1]
	if len(p.Releases) != 2 || p.Releases[0].Platform != "netflix" || p.Releases[1].Platform != "prime-video" {
		t.Fatalf("grouping wrong: %+v", p.Releases)
	}
	if strings.Join(p.Languages, ",") != "hi,te" || p.Genres[0] != "action" || p.MetadataSource != "tmdb" || p.Releases[0].Source != "tmdb" {
		t.Fatalf("summary fields wrong: %+v", p)
	}
	if p.PosterURL == nil || !strings.HasPrefix(*p.PosterURL, "https://image.tmdb.org/t/p/") {
		t.Fatalf("poster: %v", p.PosterURL)
	}
	for _, it := range r.Items {
		for _, rl := range it.Releases {
			if rl.Status != "upcoming" {
				t.Fatalf("non-upcoming in default listing: %+v", rl)
			}
		}
	}
}

func TestSeasonsAreSeparateTitles(t *testing.T) {
	f := standard(t)
	r := f.list("from=2026-12-01&to=2026-12-31&q=panchayat")
	if strings.Join(names(r), ",") != "Panchayat S4,Panchayat S5" {
		t.Fatalf("got %v", names(r))
	}
	if r.Items[0].Releases[0].Status != "released" {
		t.Fatalf("past release should be released: %+v", r.Items[0].Releases[0])
	}
}

func TestSortOrders(t *testing.T) {
	f := standard(t)
	got := names(f.list("sort=date_desc"))
	// tba first, then 1 Jan 00:30 IST, then the December month-only title.
	if strings.Join(got[:3], ",") != "Someday,New Year Eve,Month Only" {
		t.Fatalf("date_desc: %v", got)
	}
	if got := names(f.list("sort=popularity")); got[0] != "Panchayat S5" || got[1] != "Pushpa 3" {
		t.Fatalf("popularity: %v", got)
	}
	if got := names(f.list("sort=title_asc")); got[0] != "Dec Last" || got[len(got)-1] != "Someday" {
		t.Fatalf("title_asc: %v", got)
	}
}

func TestMonthAndTBAOrdering(t *testing.T) {
	f := standard(t)
	got := names(f.list("platform=zee5"))
	if strings.Join(got, ",") != "Dec Last,Month Only,Someday" {
		t.Fatalf("got %v", got)
	}
}

func TestFilters(t *testing.T) {
	f := standard(t)
	r := f.list("platform=netflix&type=movie")
	if strings.Join(names(r), ",") != "Pushpa 3" || len(r.Items[0].Releases) != 1 || r.Items[0].Releases[0].Platform != "netflix" {
		t.Fatalf("platform+type: %v %+v", names(r), r.Items)
	}
	if got := names(f.list("platform=netflix&platform=sonyliv")); strings.Join(got, ",") != "Pushpa 3,New Year Eve" {
		t.Fatalf("multi platform: %v", got)
	}
	if got := names(f.list("language=ta&genre=thriller")); strings.Join(got, ",") != "New Year Eve" {
		t.Fatalf("multi-language title: %v", got)
	}
	if got := names(f.list("type=series")); strings.Join(got, ",") != "Panchayat S5" {
		t.Fatalf("type: %v", got)
	}
	if r := f.list("genre=war"); r.Total != 0 || len(r.Items) != 0 {
		t.Fatalf("no match: %+v", r)
	}
}

func TestSearch(t *testing.T) {
	f := standard(t)
	if got := names(f.list("q=USHPA")); strings.Join(got, ",") != "Pushpa 3" {
		t.Fatalf("substring: %v", got)
	}
	if got := names(f.list("q=pu")); strings.Join(got, ",") != "Pushpa 3" {
		t.Fatalf("2-char contains: %v", got)
	}
	if got := names(f.list("q=sh")); strings.Join(got, ",") != "Pushpa 3" {
		t.Fatalf("2-char contains (middle): %v", got)
	}
	for _, raw := range []string{`"a" OR title:*`, `NEAR(x)`, `%_'`, `x'); DROP TABLE releases;--`, `""""`, `*`} {
		v := url.Values{"q": {raw}}
		q, err := ParseList(v)
		if err != nil {
			continue // too short after trimming is a 400, also fine
		}
		r, err := List(context.Background(), f.s.Reader, q, now)
		if err != nil {
			t.Fatalf("q=%q errored: %v", raw, err)
		}
		if r.Total != 0 {
			t.Fatalf("q=%q matched %v", raw, names(r))
		}
	}
	var n int
	_ = f.s.Reader.QueryRow("SELECT COUNT(*) FROM releases").Scan(&n)
	if n != 10 {
		t.Fatal("releases table changed")
	}
	// Combining marks only: normalises to nothing and matches nothing.
	q, err := ParseList(url.Values{"q": {"\u0301\u0301"}})
	if err == nil {
		if r, _ := List(context.Background(), f.s.Reader, q, now); r.Total != 0 {
			t.Fatal("empty normalised search matched")
		}
	}
}

func TestDateWindow(t *testing.T) {
	f := standard(t)
	got := names(f.list("from=2026-12-01&to=2026-12-31"))
	for _, n := range got {
		if n == "Month Only" || n == "Someday" || n == "New Year Eve" || n == "Gone Title" {
			t.Fatalf("window included %s: %v", n, got)
		}
	}
	if len(got) != 5 {
		t.Fatalf("got %v", got)
	}
	if got := names(f.list("from=2027-01-01&to=2027-01-01")); strings.Join(got, ",") != "New Year Eve" {
		t.Fatalf("IST boundary: %v", got)
	}
}

func TestPagination(t *testing.T) {
	f := standard(t)
	r := f.list("page_size=2&page=2")
	if r.Total != 7 || len(r.Items) != 2 || names(r)[0] != "Panchayat S5" {
		t.Fatalf("page 2: %v total=%d", names(r), r.Total)
	}
	r = f.list("page=99")
	if r.Total != 7 || len(r.Items) != 0 || r.Items == nil {
		t.Fatalf("beyond end: %+v", r)
	}
}

func TestLastUpdated(t *testing.T) {
	f := standard(t)
	at := time.Date(2026, 12, 8, 20, 33, 0, 0, time.UTC)
	if err := db.SetLastSyncAt(context.Background(), f.s.Writer, at); err != nil {
		t.Fatal(err)
	}
	if r := f.list(""); r.LastUpdated == nil || !r.LastUpdated.Equal(at) {
		t.Fatalf("last_updated = %v", r.LastUpdated)
	}
}

func TestGet(t *testing.T) {
	f := standard(t)
	d, err := Get(context.Background(), f.s.Reader, f.id["m1"], now)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Pushpa 3" || len(d.Releases) != 2 || len(d.Cast) != 2 || d.TrailerURL != nil || d.PosterURL == nil {
		t.Fatalf("detail: %+v", d)
	}
	d, _ = Get(context.Background(), f.s.Reader, f.id["stale"], now)
	if len(d.Releases) != 1 || d.Releases[0].Status != "stale" {
		t.Fatalf("stale detail: %+v", d.Releases)
	}
	d, _ = Get(context.Background(), f.s.Reader, f.id["multi"], now)
	if d.Releases[0].Source != "ours" || strings.Join(d.Releases[0].Sources, ",") != "ours,tmdb" {
		t.Fatalf("provenance: %+v", d.Releases[0])
	}
	if _, err := Get(context.Background(), f.s.Reader, 999999, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if _, err := f.s.Writer.Exec("UPDATE titles SET cast_json = 'nope' WHERE id = ?", f.id["m1"]); err != nil {
		t.Fatal(err)
	}
	if d, err = Get(context.Background(), f.s.Reader, f.id["m1"], now); err != nil || d.Cast == nil || len(d.Cast) != 0 {
		t.Fatalf("bad cast json not tolerated: %v %v", d.Cast, err)
	}
	// Unsafe reference_url is nulled by Get(); valid allow-listed https URL passes through.
	if _, err := f.s.Writer.Exec(`UPDATE release_sources SET reference_url = 'javascript:alert(1)'
		WHERE release_id = (SELECT id FROM releases WHERE title_id = ? AND source = 'ours') AND source = 'ours'`, f.id["multi"]); err != nil {
		t.Fatal(err)
	}
	if d, err = Get(context.Background(), f.s.Reader, f.id["multi"], now); err != nil || d.Releases[0].ReferenceURL != nil {
		t.Fatalf("unsafe reference_url leaked from Get(): %+v %v", d.Releases[0].ReferenceURL, err)
	}
	const validRef = "https://about.netflix.com/en/news/sample"
	if _, err := f.s.Writer.Exec(`UPDATE release_sources SET reference_url = ?
		WHERE release_id = (SELECT id FROM releases WHERE title_id = ? AND source = 'ours') AND source = 'ours'`, validRef, f.id["multi"]); err != nil {
		t.Fatal(err)
	}
	if d, err = Get(context.Background(), f.s.Reader, f.id["multi"], now); err != nil || d.Releases[0].ReferenceURL == nil || *d.Releases[0].ReferenceURL != validRef {
		t.Fatalf("valid reference_url dropped by Get(): %+v %v", d.Releases[0].ReferenceURL, err)
	}
}

func TestSuggest(t *testing.T) {
	f := standard(t)
	for i := 0; i < 10; i++ {
		f.title(fmt.Sprintf("pan%d", i), fmt.Sprintf("Pan Story %d", i), "movie", nil, float64(i), nil, nil,
			day("netflix", "2026-12-20T00:00:00Z"))
	}
	s, err := Suggest(context.Background(), f.s.Reader, "pan")
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != MaxSuggestions {
		t.Fatalf("len=%d", len(s))
	}
	// Prefix matches rank before substring ones; among prefix matches, popularity wins.
	if s[0].Name != "Panchayat" || s[0].Season == nil || *s[0].Season != 5 {
		t.Fatalf("first suggestion: %+v", s[0])
	}
	exact, _ := Suggest(context.Background(), f.s.Reader, "pan story 3")
	if len(exact) == 0 || exact[0].Name != "Pan Story 3" {
		t.Fatalf("exact first: %+v", exact)
	}
	if s, _ := Suggest(context.Background(), f.s.Reader, "pu"); len(s) != 1 || s[0].Name != "Pushpa 3" {
		t.Fatalf("2-char: %+v", s)
	}
	if s, _ := Suggest(context.Background(), f.s.Reader, "gone"); len(s) != 0 {
		t.Fatalf("stale-only title suggested: %+v", s)
	}
	// Regression (found by TestSearchProperty): NUL ended the FTS5 literal early.
	for _, raw := range []string{"\x00Aa", "pus\x00hpa", "\tpush\npa"} {
		if _, err := Suggest(context.Background(), f.s.Reader, raw); err != nil {
			t.Fatalf("suggest %q: %v", raw, err)
		}
		if _, err := List(context.Background(), f.s.Reader, Query{Q: raw, Sort: "date_asc", Page: 1, PageSize: 20}, now); err != nil {
			t.Fatalf("list %q: %v", raw, err)
		}
	}
	if s, err := Suggest(context.Background(), f.s.Reader, "\u0301\u0301"); err != nil || len(s) != 0 {
		t.Fatalf("empty norm: %v %v", s, err)
	}
}

// Any generated name is found by searching for any 3+ rune substring of its
// normalised form, and no input raises an FTS syntax error.
func TestSearchProperty(t *testing.T) {
	f := newFx(t)
	alphabet := []rune("abcdeé xyz\"'*%_()-:^ OR NEAR")
	rapid.Check(t, func(rt *rapid.T) {
		name := string(rapid.SliceOfN(rapid.SampledFrom(alphabet), 3, 20).Draw(rt, "name"))
		norm := textnorm.Normalize(name)
		if len([]rune(norm)) < 3 {
			return
		}
		key := fmt.Sprintf("p%d", len(f.id))
		id := f.title(key, name, "movie", nil, 1, nil, nil, day("netflix", "2026-12-20T00:00:00Z"))
		rn := []rune(norm)
		i := rapid.IntRange(0, len(rn)-3).Draw(rt, "i")
		j := rapid.IntRange(i+3, len(rn)).Draw(rt, "j")
		sub := strings.TrimSpace(string(rn[i:j]))
		if len([]rune(sub)) < 2 {
			return
		}
		q := Query{Q: sub, Sort: "date_asc", Page: 1, PageSize: 50}
		found := false
		for page := 1; ; page++ {
			q.Page = page
			r, err := List(context.Background(), f.s.Reader, q, now)
			if err != nil {
				rt.Fatalf("search %q errored: %v", sub, err)
			}
			for _, it := range r.Items {
				if it.ID == id {
					found = true
				}
			}
			if found || len(r.Items) < q.PageSize {
				break
			}
		}
		if !found {
			rt.Fatalf("name %q (norm %q) not found by %q", name, norm, sub)
		}
		if _, err := Suggest(context.Background(), f.s.Reader, rapid.String().Draw(rt, "garbage")); err != nil {
			rt.Fatalf("suggest error: %v", err)
		}
	})
}

// Sort keys order day < month (same IST month) < tba for any month.
func TestSortKeyProperty(t *testing.T) {
	f := newFx(t)
	rapid.Check(t, func(rt *rapid.T) {
		y := rapid.IntRange(2024, 2030).Draw(rt, "y")
		m := time.Month(rapid.IntRange(1, 12).Draw(rt, "m"))
		ist := time.FixedZone("IST", 19800)
		first := time.Date(y, m, 1, 0, 0, 0, 0, ist)
		last := first.AddDate(0, 1, 0).Add(-time.Duration(rapid.IntRange(1, 86400).Draw(rt, "s")) * time.Second)
		dayAt := last.UTC().Format("2006-01-02T15:04:05Z")
		monthAt := first.UTC().Format("2006-01-02T15:04:05Z")
		k := fmt.Sprintf("k%d", len(f.id))
		id := f.title(k, "T "+k, "movie", nil, 1, nil, nil,
			rel{platform: "netflix", at: dayAt, precision: "day"},
			rel{platform: "zee5", at: monthAt, precision: "month"},
			rel{platform: "sonyliv", precision: "tba"})
		var joined string
		if err := f.s.Reader.QueryRow(`SELECT group_concat(date_precision, ',') FROM
			(SELECT date_precision FROM releases WHERE title_id = ? ORDER BY sort_key)`, id).Scan(&joined); err != nil {
			rt.Fatal(err)
		}
		order := strings.Split(joined, ",")
		if strings.Join(order, ",") != "day,month,tba" {
			rt.Fatalf("order %v for day %s month %s", order, dayAt, monthAt)
		}
	})
}

func TestQueryErrorsSurface(t *testing.T) {
	f := standard(t)
	_ = f.s.Reader.Close()
	if _, err := List(context.Background(), f.s.Reader, Query{Sort: "date_asc", Page: 1, PageSize: 20}, now); err == nil {
		t.Fatal("list on closed db succeeded")
	}
	if _, err := Suggest(context.Background(), f.s.Reader, "pushpa"); err == nil {
		t.Fatal("suggest on closed db succeeded")
	}
	if _, err := Get(context.Background(), f.s.Reader, 1, now); err == nil || errors.Is(err, sql.ErrNoRows) {
		t.Fatal("get on closed db succeeded")
	}
}

func TestCardsFallBackToTheBackdrop(t *testing.T) {
	f := standard(t)
	ctx := context.Background()
	backdrop := "https://image.tmdb.org/t/p/w780/backdrop.jpg"
	if _, err := f.s.Writer.ExecContext(ctx, "UPDATE titles SET poster_url = NULL, backdrop_url = ? WHERE id = ?", backdrop, f.id["m1"]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Writer.ExecContext(ctx, "UPDATE titles SET poster_url = NULL, backdrop_url = NULL WHERE id = ?", f.id["s5"]); err != nil {
		t.Fatal(err)
	}
	for _, it := range f.list("").Items {
		switch it.ID {
		case f.id["m1"]:
			if it.PosterURL == nil || *it.PosterURL != backdrop {
				t.Fatalf("no poster: want the backdrop, got %v", it.PosterURL)
			}
		case f.id["s5"]:
			if it.PosterURL != nil {
				t.Fatalf("no poster or backdrop: want nil, got %v", *it.PosterURL)
			}
		}
	}
}
