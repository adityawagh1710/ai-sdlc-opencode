package tmdb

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

	"ott-tracker/internal/ist"
	"ott-tracker/internal/outbound"
	"ott-tracker/internal/sources"

	"pgregory.net/rapid"
)

const testToken = "test-read-token-0123456789"

// plainGetter adapts http.Client to Getter for httptest servers.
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
	if err != nil {
		return nil, err
	}
	return &outbound.Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
}

type fakeTMDB struct {
	t        *testing.T
	mu       sync.Mutex
	urls     []string
	override map[string]func(w http.ResponseWriter, r *http.Request) bool
}

func (f *fakeTMDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.urls = append(f.urls, r.URL.String())
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if h, ok := f.override[r.URL.Path]; ok && h(w, r) {
		return
	}
	var file string
	switch {
	case r.URL.Path == "/3/discover/movie":
		file = "discover_movie.json"
	case r.URL.Path == "/3/discover/tv":
		file = "discover_tv.json"
	case strings.HasPrefix(r.URL.Path, "/3/movie/"):
		file = "movie_" + strings.TrimPrefix(r.URL.Path, "/3/movie/") + ".json"
	case strings.HasPrefix(r.URL.Path, "/3/tv/"):
		file = "tv_" + strings.TrimPrefix(r.URL.Path, "/3/tv/") + ".json"
	}
	body, err := os.ReadFile(filepath.Join("testdata", filepath.Base(file)))
	if file == "" || err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write(body)
}

func newTestAdapter(t *testing.T, f *fakeTMDB) *Adapter {
	t.Helper()
	f.t = t
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &Adapter{
		token: testToken, base: srv.URL, get: plainGetter{srv.Client()},
		pace: sources.NewPacer(0, 4), maxPages: defaultMaxPages,
		sleep: func(context.Context, time.Duration) error { return nil },
	}
}

var testNow = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC) // 9 Dec 2026, 11:30 IST

func istDay(s string) time.Time {
	d, err := ist.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d.Start()
}

func TestFetchFixtures(t *testing.T) {
	f := &fakeTMDB{}
	a := newTestAdapter(t, f)
	b, err := a.Fetch(context.Background(), sources.SyncWindow(testNow))
	if err != nil {
		t.Fatal(err)
	}
	if !b.Complete || b.Source != "tmdb" || b.Status != "" {
		t.Fatalf("batch header = %+v", b)
	}

	type rel struct{ key, platform, at, precision, ext string }
	var got []rel
	for _, r := range b.Releases {
		got = append(got, rel{r.TitleKey, r.Platform, ist.FormatUTC(*r.ReleaseAt), r.Precision, r.ExternalID})
	}
	want := []rel{
		{"tmdb:movie:101", "netflix", ist.FormatUTC(istDay("2026-12-23")), "day", "movie:101"},
		{"tmdb:movie:102", "zee5", ist.FormatUTC(istDay("2026-12-11")), "day", "movie:102"},
		{"tmdb:movie:105", "jiohotstar", ist.FormatUTC(istDay("2027-01-02")), "day", "movie:105"},
		{"tmdb:movie:105", "prime-video", ist.FormatUTC(istDay("2026-12-19")), "day", "movie:105"},
		{"tmdb:movie:106", "netflix", ist.FormatUTC(istDay("2027-01-01")), "month", "movie:106"},
		{"tmdb:tv:201:s2", "netflix", ist.FormatUTC(istDay("2026-12-24")), "day", "tv:201:s2"},
		{"tmdb:tv:202:s1", "jiohotstar", ist.FormatUTC(istDay("2027-02-14")), "day", "tv:202:s1"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("releases:\n got %v\nwant %v", got, want)
	}

	var unresolved []string
	for _, c := range b.Unresolved {
		unresolved = append(unresolved, c.TitleKey)
	}
	if fmt.Sprint(unresolved) != "[tmdb:movie:103 tmdb:tv:203:s1]" || b.Unmapped != 2 {
		t.Fatalf("unresolved = %v, unmapped = %d", unresolved, b.Unmapped)
	}

	titles := map[string]sources.TitleRecord{}
	for _, tr := range b.Titles {
		titles[tr.Key] = tr
	}
	for _, absent := range []string{"tmdb:movie:104", "tmdb:movie:107", "tmdb:tv:201:s0", "tmdb:tv:201:s1", "tmdb:tv:204:s1"} {
		if _, ok := titles[absent]; ok {
			t.Errorf("%s should not be imported", absent)
		}
	}
	m := titles["tmdb:movie:101"]
	if m.Name != "Netflix Film" || m.Type != "movie" || m.TMDBID != 101 || m.TMDBType != "movie" ||
		fmt.Sprint(m.Languages) != "[hi ta]" || fmt.Sprint(m.Genres) != "[crime thriller]" {
		t.Errorf("movie title = %+v", m)
	}
	s := titles["tmdb:tv:201:s2"]
	if s.Season != 2 || s.Type != "series" || s.Synopsis != "Season two story." || fmt.Sprint(s.Genres) != "[action adventure]" ||
		fmt.Sprint(s.Languages) != "[hi en]" {
		t.Errorf("season title = %+v", s)
	}
	if titles["tmdb:tv:202:s1"].Synopsis != "Show Hotstar Show." {
		t.Error("empty season overview should fall back to the show overview")
	}
	// 2 discover pages + 7 movies + 4 shows.
	if b.Requests != 13 {
		t.Errorf("requests = %d, want 13", b.Requests)
	}
}

func TestCredentialsOnlyInHeader(t *testing.T) {
	f := &fakeTMDB{}
	a := newTestAdapter(t, f)
	if _, err := a.Fetch(context.Background(), sources.SyncWindow(testNow)); err != nil {
		t.Fatal(err)
	}
	if len(f.urls) == 0 {
		t.Fatal("no requests made")
	}
	for _, u := range f.urls {
		if strings.Contains(u, testToken) || strings.Contains(strings.ToLower(u), "api_key") {
			t.Fatalf("credential in URL: %s", u)
		}
	}
}

func TestPaginationCapMarksIncomplete(t *testing.T) {
	pages := 0
	f := &fakeTMDB{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/3/discover/movie": func(w http.ResponseWriter, r *http.Request) bool {
			pages++
			_, _ = fmt.Fprintf(w, `{"page":%s,"total_pages":12,"results":[]}`, r.URL.Query().Get("page"))
			return true
		},
	}}
	a := newTestAdapter(t, f)
	a.maxPages = 3
	b, err := a.Fetch(context.Background(), sources.SyncWindow(testNow))
	if err != nil {
		t.Fatal(err)
	}
	if pages != 3 || b.Complete {
		t.Fatalf("pages = %d, complete = %v", pages, b.Complete)
	}
}

func TestDetailFailureKeepsOthersButIncomplete(t *testing.T) {
	f := &fakeTMDB{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/3/movie/101": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusInternalServerError)
			return true
		},
	}}
	a := newTestAdapter(t, f)
	b, err := a.Fetch(context.Background(), sources.SyncWindow(testNow))
	if err != nil {
		t.Fatal(err)
	}
	if b.Complete {
		t.Fatal("a failed detail request must make the batch incomplete")
	}
	for _, r := range b.Releases {
		if r.TitleKey == "tmdb:movie:101" {
			t.Fatal("failed title imported")
		}
	}
	if len(b.Releases) != 6 {
		t.Fatalf("other releases = %d, want 6", len(b.Releases))
	}
}

func TestUnauthorizedAndBadJSON(t *testing.T) {
	f := &fakeTMDB{}
	a := newTestAdapter(t, f)
	a.token = "wrong-token"
	if _, err := a.Fetch(context.Background(), sources.SyncWindow(testNow)); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v", err)
	}
	f2 := &fakeTMDB{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/3/discover/movie": func(w http.ResponseWriter, _ *http.Request) bool {
			_, _ = w.Write([]byte("not json"))
			return true
		},
	}}
	a2 := newTestAdapter(t, f2)
	if _, err := a2.Fetch(context.Background(), sources.SyncWindow(testNow)); err == nil || strings.Contains(err.Error(), testToken) {
		t.Fatalf("err = %v", err)
	}
	f3 := &fakeTMDB{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/3/discover/tv": func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(http.StatusNotFound)
			return true
		},
	}}
	a3 := newTestAdapter(t, f3)
	if _, err := a3.Fetch(context.Background(), sources.SyncWindow(testNow)); err == nil {
		t.Fatal("discover failure should fail the source")
	}
}

func TestRetriesRateLimit(t *testing.T) {
	calls := 0
	f := &fakeTMDB{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/3/movie/101": func(w http.ResponseWriter, _ *http.Request) bool {
			calls++
			if calls == 1 {
				w.Header().Set("Retry-After", "2")
				w.WriteHeader(http.StatusTooManyRequests)
				return true
			}
			return false
		},
	}}
	a := newTestAdapter(t, f)
	var waits []time.Duration
	a.sleep = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	b, err := a.Fetch(context.Background(), sources.SyncWindow(testNow))
	if err != nil || !b.Complete {
		t.Fatalf("err = %v complete = %v", err, b.Complete)
	}
	if calls != 2 || len(waits) != 1 || waits[0] != 2*time.Second {
		t.Fatalf("calls = %d waits = %v", calls, waits)
	}
}

func TestNotConfigured(t *testing.T) {
	b, err := New("").Fetch(context.Background(), sources.SyncWindow(testNow))
	if err != nil || b.Status != "not_configured" || b.Complete || b.Requests != 0 {
		t.Fatalf("b = %+v err = %v", b, err)
	}
	if New("x").Name() != "tmdb" || !New("x").Configured() {
		t.Fatal("name or configured")
	}
}

func TestCancelledContext(t *testing.T) {
	a := newTestAdapter(t, &fakeTMDB{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Fetch(ctx, sources.SyncWindow(testNow)); err == nil {
		t.Fatal("cancelled fetch succeeded")
	}
	if err := sleepCtx(ctx, time.Hour); err == nil {
		t.Fatal("sleepCtx ignored cancellation")
	}
	if err := sleepCtx(context.Background(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

func TestParseHelpers(t *testing.T) {
	if _, ok := parseDay("bad"); ok {
		t.Error("short date parsed")
	}
	if _, ok := parseDay("2026-13-45T00:00:00Z"); ok {
		t.Error("invalid date parsed")
	}
	if at, ok := noteMonth("Prime Video - Sept 2027"); !ok || ist.FormatUTC(at) != "2027-08-31T18:30:00Z" {
		t.Errorf("noteMonth = %v %v", at, ok)
	}
	for _, n := range []string{"Netflix", "", "December 99999", "May 1999"} {
		if _, ok := noteMonth(n); ok {
			t.Errorf("noteMonth(%q) matched", n)
		}
	}
	if fmt.Sprint(mapGenres([]int{10765, 878, 10770, 10763})) != "[fantasy sci-fi]" {
		t.Error("genre mapping")
	}
	if fmt.Sprint(mapLanguages("", []string{"hi", "hi", "klingon"})) != "[hi]" {
		t.Error("language mapping")
	}
}

// A film is imported exactly when its IN digital date falls inside [today-7, today+90].
func TestWindowFilteringProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		offset := rapid.IntRange(-200, 300).Draw(rt, "offset")
		date := ist.Today(testNow).AddDays(offset).String()
		f := &fakeTMDB{override: map[string]func(http.ResponseWriter, *http.Request) bool{
			"/3/discover/movie": func(w http.ResponseWriter, _ *http.Request) bool {
				_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"results":[{"id":1}]}`))
				return true
			},
			"/3/discover/tv": func(w http.ResponseWriter, _ *http.Request) bool {
				_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"results":[]}`))
				return true
			},
			"/3/movie/1": func(w http.ResponseWriter, _ *http.Request) bool {
				_, _ = fmt.Fprintf(w, `{"id":1,"title":"X","release_dates":{"results":[{"iso_3166_1":"IN","release_dates":[{"release_date":"%sT00:00:00.000Z","type":4,"note":"Netflix"}]}]}}`, date)
				return true
			},
		}}
		a := newTestAdapter(t, f)
		b, err := a.Fetch(context.Background(), sources.SyncWindow(testNow))
		if err != nil {
			rt.Fatal(err)
		}
		inWindow := offset >= -7 && offset <= 90
		if (len(b.Releases) == 1) != inWindow {
			rt.Fatalf("offset %d (%s): releases = %d, in window = %v", offset, date, len(b.Releases), inWindow)
		}
	})
}
