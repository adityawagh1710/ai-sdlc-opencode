package watchmode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/outbound"
	"ott-tracker/internal/sources"

	"pgregory.net/rapid"
)

const testKey = "wm-test-key-0123456789"

var testNow = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)

type plainGetter struct{ c *http.Client }

func (g plainGetter) Get(ctx context.Context, rawURL string, h http.Header) (*outbound.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header = h.Clone()
	res, err := g.c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return &outbound.Response{Status: res.StatusCode, Header: res.Header, Body: body}, err
}

type fakeWM struct {
	mu       sync.Mutex
	hits     map[string]int
	urls     []string
	override map[string]func(w http.ResponseWriter, r *http.Request) bool
}

const sourcesJSON = `[
 {"id":203,"name":"Netflix","type":"sub"},
 {"id":204,"name":"Netflix","type":"rent"},
 {"id":26,"name":"Amazon Prime","type":"sub"},
 {"id":387,"name":"Hotstar","type":"sub"},
 {"id":300,"name":"Sony LIV","type":"sub"},
 {"id":301,"name":"Zee5","type":"sub"},
 {"id":500,"name":"Some Local Service","type":"sub"}
]`

func (f *fakeWM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits[r.URL.Path]++
	f.urls = append(f.urls, r.URL.String())
	f.mu.Unlock()
	if r.Header.Get("X-API-Key") != testKey {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"statusMessage":"Invalid API key."}`))
		return
	}
	if h, ok := f.override[r.URL.Path]; ok && h(w, r) {
		return
	}
	q := r.URL.Query()
	switch r.URL.Path {
	case "/v1/sources/":
		_, _ = w.Write([]byte(sourcesJSON))
	case "/v1/list-titles/":
		if q.Get("release_date_start") != "20261202" || q.Get("release_date_end") != "20270309" || q.Get("regions") != "IN" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if q.Get("source_ids") == "203" {
			_, _ = w.Write([]byte(`{"titles":[
			 {"id":1,"title":"Known Film","type":"movie","tmdb_id":101,"tmdb_type":"movie"},
			 {"id":2,"title":"Watchmode Only Film","type":"movie","tmdb_id":0,"tmdb_type":""},
			 {"id":3,"title":"Old Show","type":"tv_series","tmdb_id":301,"tmdb_type":"tv"}],"page":1,"total_pages":1}`))
			return
		}
		_, _ = w.Write([]byte(`{"titles":[],"page":1,"total_pages":1}`))
	case "/v1/title/2/details/":
		_, _ = w.Write([]byte(`{"id":2,"title":"Watchmode Only Film","type":"movie","release_date":"2026-12-20",
		 "plot_overview":"A plot.","original_language":"ta","genre_names":["Thriller","Science Fiction","Talk"]}`))
	case "/v1/title/3/details/":
		_, _ = w.Write([]byte(`{"id":3,"title":"Old Show","type":"tv_series","release_date":"2019-05-01","tmdb_id":301,"tmdb_type":"tv"}`))
	case "/v1/title/movie-103/sources/":
		_, _ = w.Write([]byte(`[{"source_id":301,"name":"Zee5","type":"sub","region":"IN"},
		 {"source_id":203,"name":"Netflix","type":"buy","region":"IN"},
		 {"source_id":300,"name":"Sony LIV","type":"sub","region":"US"}]`))
	case "/v1/releases/":
		_, _ = w.Write([]byte(`{"releases":[{"id":9,"title":"Paid Series","type":"tv_series","tmdb_id":0,"source_id":300,"source_release_date":"2027-01-05"},
		 {"id":10,"title":"Unmapped","type":"movie","source_id":999,"source_release_date":"2027-01-05"}]}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func setup(t *testing.T, cfg Config, f *fakeWM) (*Adapter, *db.Store) {
	t.Helper()
	if f.hits == nil {
		f.hits = map[string]int{}
	}
	store, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "wm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	if cfg.APIKey == "" {
		cfg.APIKey = testKey
	}
	a := New(cfg, store.Writer)
	a.base, a.get = srv.URL, plainGetter{srv.Client()}
	a.now = func() time.Time { return testNow }
	return a, store
}

var day = ist.Today(testNow).String()

func istStart(s string) time.Time {
	d, err := ist.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d.Start()
}

func input() Input {
	return Input{
		Candidates: []sources.Candidate{{TitleKey: "tmdb:movie:103", TMDBID: 103, TMDBType: "movie", ReleaseAt: istStart("2026-12-18"), Precision: "day"}},
		Known: map[string]sources.Candidate{
			"tmdb:movie:101": {TitleKey: "tmdb:movie:101", ReleaseAt: istStart("2026-12-23"), Precision: "day"},
		},
	}
}

func TestDiscoveryAndResolution(t *testing.T) {
	f := &fakeWM{}
	a, store := setup(t, Config{}, f)
	b, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), input())
	if err != nil {
		t.Fatal(err)
	}
	if !b.Complete || b.Status != "" || b.Source != "watchmode" {
		t.Fatalf("batch = %+v", b)
	}
	var got []string
	for _, r := range b.Releases {
		got = append(got, fmt.Sprintf("%s %s %s %s", r.TitleKey, r.Platform, ist.FormatUTC(*r.ReleaseAt), r.Precision))
	}
	want := []string{
		"tmdb:movie:101 netflix " + ist.FormatUTC(istStart("2026-12-23")) + " day",
		"tmdb:movie:103 zee5 " + ist.FormatUTC(istStart("2026-12-18")) + " day",
		"wm:2 netflix " + ist.FormatUTC(istStart("2026-12-20")) + " day",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("releases:\n got %v\nwant %v", got, want)
	}
	if len(b.Titles) != 1 || b.Titles[0].Key != "wm:2" || fmt.Sprint(b.Titles[0].Languages) != "[ta]" ||
		fmt.Sprint(b.Titles[0].Genres) != "[sci-fi thriller]" || b.Titles[0].Synopsis != "A plot." {
		t.Fatalf("titles = %+v", b.Titles)
	}
	// 1 sources + 5 platforms x 1 page + 2 details + 1 resolution.
	used, _ := CreditsUsed(context.Background(), store.Writer, day)
	if b.Requests != 9 || used != 9 {
		t.Fatalf("requests = %d, credits = %d, want 9", b.Requests, used)
	}
	if f.hits["/v1/releases/"] != 0 {
		t.Fatal("paid endpoint called on the free plan")
	}
	for _, u := range f.urls {
		if strings.Contains(u, testKey) || strings.Contains(strings.ToLower(u), "apikey") {
			t.Fatalf("credential in URL: %s", u)
		}
	}
}

func TestSourceMapIsCachedForSevenDays(t *testing.T) {
	f := &fakeWM{}
	a, _ := setup(t, Config{}, f)
	for range 2 {
		if _, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), Input{}); err != nil {
			t.Fatal(err)
		}
	}
	if f.hits["/v1/sources/"] != 1 {
		t.Fatalf("sources fetched %d times within the TTL", f.hits["/v1/sources/"])
	}
	a.now = func() time.Time { return testNow.Add(8 * 24 * time.Hour) }
	if _, err := a.FetchWith(context.Background(), sources.SyncWindow(a.now()), Input{}); err != nil {
		t.Fatal(err)
	}
	if f.hits["/v1/sources/"] != 2 {
		t.Fatal("expired source map was not refreshed")
	}
}

func TestBudgetExhaustion(t *testing.T) {
	f := &fakeWM{}
	a, store := setup(t, Config{DailyCredits: 3}, f)
	b, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), input())
	if err != nil {
		t.Fatal(err)
	}
	used, _ := CreditsUsed(context.Background(), store.Writer, day)
	total := 0
	for _, n := range f.hits {
		total += n
	}
	if b.Complete || b.Status != StatusBudgetExhausted || used != 3 || total != 3 || b.Requests != 3 {
		t.Fatalf("complete=%v status=%q credits=%d requests=%d server hits=%d", b.Complete, b.Status, used, b.Requests, total)
	}
	// Spent for today: a second run makes no request at all.
	before := total
	if _, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), input()); err != nil {
		t.Fatal(err)
	}
	after := 0
	for _, n := range f.hits {
		after += n
	}
	if after != before {
		t.Fatalf("requests made after the budget was spent: %d", after-before)
	}
}

func TestPlanRejectionKeepsOtherEndpoints(t *testing.T) {
	f := &fakeWM{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/v1/list-titles/": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"success":false,"statusMessage":"Your plan does not include access to this endpoint."}`))
			return true
		},
	}}
	a, _ := setup(t, Config{}, f)
	b, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), input())
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != StatusPlanUnsupported || b.Complete {
		t.Fatalf("status = %q complete = %v", b.Status, b.Complete)
	}
	if f.hits["/v1/list-titles/"] != 1 {
		t.Fatalf("rejected endpoint called %d times, want 1", f.hits["/v1/list-titles/"])
	}
	if len(b.Releases) != 1 || b.Releases[0].Platform != "zee5" {
		t.Fatalf("resolution should still run: %+v", b.Releases)
	}
}

func TestPaidReleasesOnlyWhenEnabled(t *testing.T) {
	f := &fakeWM{}
	a, _ := setup(t, Config{Paid: true}, f)
	b, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), Input{})
	if err != nil {
		t.Fatal(err)
	}
	if f.hits["/v1/releases/"] != 1 || f.hits["/v1/list-titles/"] != 0 {
		t.Fatalf("hits = %v", f.hits)
	}
	if len(b.Releases) != 1 || b.Releases[0].TitleKey != "wm:9" || b.Releases[0].Platform != "sonyliv" ||
		len(b.Titles) != 1 || b.Titles[0].Type != "series" || b.Titles[0].Season != 1 {
		t.Fatalf("paid batch = %+v", b)
	}
}

func TestErrorsAndStops(t *testing.T) {
	ctx := context.Background()
	w := sources.SyncWindow(testNow)

	a, _ := setup(t, Config{APIKey: "wrong"}, &fakeWM{})
	if _, err := a.FetchWith(ctx, w, Input{}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("bad key: err = %v", err)
	}

	limited := &fakeWM{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/v1/list-titles/": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusTooManyRequests)
			return true
		},
	}}
	a, _ = setup(t, Config{}, limited)
	b, err := a.FetchWith(ctx, w, input())
	if err != nil || b.Complete || limited.hits["/v1/list-titles/"] != 1 || limited.hits["/v1/title/movie-103/sources/"] != 0 {
		t.Fatalf("rate limit: complete=%v hits=%v err=%v", b.Complete, limited.hits, err)
	}

	broken := &fakeWM{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/v1/title/2/details/": func(w http.ResponseWriter, _ *http.Request) bool {
			_, _ = w.Write([]byte("not json"))
			return true
		},
		"/v1/title/movie-103/sources/": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusInternalServerError)
			return true
		},
	}}
	a, _ = setup(t, Config{}, broken)
	b, err = a.FetchWith(ctx, w, input())
	if err != nil || b.Complete || len(b.Releases) != 1 {
		t.Fatalf("broken endpoints: complete=%v releases=%v err=%v", b.Complete, b.Releases, err)
	}
	// Each reason the batch is incomplete is reported.
	if got := fmt.Sprint(b.Skipped); !strings.Contains(got, "watchmode details: unexpected response shape 1x") ||
		!strings.Contains(got, "watchmode title-sources: HTTP 500 1x") {
		t.Fatalf("issues not reported: %v", got)
	}

	noSources := &fakeWM{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/v1/sources/": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusInternalServerError)
			return true
		},
	}}
	a, _ = setup(t, Config{}, noSources)
	if b, err := a.FetchWith(ctx, w, input()); err != nil || b.Complete || len(b.Releases) != 0 {
		t.Fatalf("no source map: %+v %v", b, err)
	}

	b, err = New(Config{}, nil).Fetch(ctx, w)
	if err != nil || b.Status != "not_configured" || b.Complete {
		t.Fatalf("not configured: %+v %v", b, err)
	}
	if New(Config{APIKey: "x"}, nil).cfg.DailyCredits != DefaultDailyCredits || New(Config{}, nil).Name() != "watchmode" {
		t.Fatal("defaults")
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	a, _ = setup(t, Config{}, &fakeWM{})
	if _, err := a.FetchWith(cancelled, w, input()); err == nil {
		t.Fatal("cancelled fetch succeeded")
	}
}

func TestReserveCreditBasics(t *testing.T) {
	_, store := setup(t, Config{}, &fakeWM{})
	ctx := context.Background()
	if ok, err := ReserveCredit(ctx, store.Writer, day, 0); ok || err != nil {
		t.Fatal("zero budget granted a credit")
	}
	if used, err := CreditsUsed(ctx, store.Writer, "2020-01-01"); used != 0 || err != nil {
		t.Fatal("unused day")
	}
	_ = store.Close()
	if _, err := ReserveCredit(ctx, store.Writer, day, 5); err == nil {
		t.Fatal("closed DB accepted")
	}
}

// Watchmode answers 404 for titles it doesn't know; that is not a failure.
func TestUnknownTitleIsNotAFailure(t *testing.T) {
	f := &fakeWM{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/v1/title/movie-103/sources/": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"success":false,"statusCode":404,"statusMessage":"Title not found."}`))
			return true
		},
		"/v1/title/2/details/": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusNotFound)
			return true
		},
	}}
	a, _ := setup(t, Config{}, f)
	b, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), input())
	if err != nil || !b.Complete || len(b.Skipped) != 0 || len(b.Releases) != 1 {
		t.Fatalf("complete=%v skipped=%v releases=%v err=%v", b.Complete, b.Skipped, b.Releases, err)
	}
}

func TestMapGenreNames(t *testing.T) {
	if got := fmt.Sprint(mapGenreNames([]string{" Sports ", "Musical", "Music", "News"})); got != "[music sport]" {
		t.Fatal(got)
	}
}

// For any budget and any interleaving of concurrent reservations across days,
// credits granted per day never exceed the budget, and the stored count matches.
func TestCreditsNeverExceedBudgetProperty(t *testing.T) {
	store, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "credits.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	run := 0
	rapid.Check(t, func(rt *rapid.T) {
		run++
		budget := rapid.IntRange(0, 12).Draw(rt, "budget")
		calls := rapid.SliceOfN(rapid.IntRange(0, 2), 0, 40).Draw(rt, "days")
		granted := map[string]int{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, d := range calls {
			dayKey := fmt.Sprintf("run%d-day%d", run, d)
			wg.Add(1)
			go func() {
				defer wg.Done()
				ok, err := ReserveCredit(context.Background(), store.Writer, dayKey, budget)
				if err != nil {
					rt.Error(err)
					return
				}
				if ok {
					mu.Lock()
					granted[dayKey]++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		requested := map[string]int{}
		for _, d := range calls {
			requested[fmt.Sprintf("run%d-day%d", run, d)]++
		}
		for dayKey, n := range requested {
			used, err := CreditsUsed(context.Background(), store.Writer, dayKey)
			if err != nil {
				rt.Fatal(err)
			}
			want := min(n, budget)
			if granted[dayKey] != want || used != want {
				rt.Fatalf("%s: requested %d, budget %d, granted %d, stored %d", dayKey, n, budget, granted[dayKey], used)
			}
		}
	})
}

// The real Watchmode India source list (2026-12-09) maps each platform to its
// own sources only: channels resold via Amazon must not count as Prime Video.
func TestRealIndiaSourceMapping(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "sources_in.json"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeWM{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/v1/sources/": func(w http.ResponseWriter, _ *http.Request) bool {
			_, _ = w.Write(data)
			return true
		},
	}}
	a, _ := setup(t, Config{}, f)
	r := &run{a: a, day: day, b: &sources.Batch{}, plan: map[string]bool{}}
	if err := r.loadSources(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := map[int]string{203: "netflix", 26: "prime-video", 365: "prime-video", 371: "apple-tv", 447: "jiohotstar",
		459: "sonyliv", 450: "zee5", 433: "sunnxt", 461: "mx-player"}
	if fmt.Sprint(r.sources) != fmt.Sprint(want) {
		t.Fatalf("mapping:\n got %v\nwant %v", r.sources, want)
	}
}

// A source list that is empty, or maps to no catalog platform, leaves the batch incomplete with a note, so nothing is staled.
func TestUnusableSourceListIsIncomplete(t *testing.T) {
	for name, body := range map[string]string{
		"empty":    `[]`,
		"unmapped": `[{"id":900,"name":"Some Local Service","type":"sub"},{"id":901,"name":"Netflix","type":"buy"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeWM{override: map[string]func(http.ResponseWriter, *http.Request) bool{
				"/v1/sources/": func(w http.ResponseWriter, _ *http.Request) bool {
					_, _ = w.Write([]byte(body))
					return true
				},
			}}
			a, _ := setup(t, Config{}, f)
			b, err := a.FetchWith(context.Background(), sources.SyncWindow(testNow), input())
			if err != nil || b.Complete || !strings.Contains(fmt.Sprint(b.Skipped), "watchmode sources: no mapped platforms") {
				t.Fatalf("complete=%v skipped=%v err=%v", b.Complete, b.Skipped, err)
			}
		})
	}
}
