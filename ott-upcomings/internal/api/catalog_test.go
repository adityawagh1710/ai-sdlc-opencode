package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/db/dbtest"
	"ott-tracker/internal/httpx"
)

var fixedNow = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)

// setNow makes now() return f until the test ends.
func setNow(t *testing.T, f func() time.Time) {
	t.Helper()
	old := clockFn.Load()
	clockFn.Store(&f)
	t.Cleanup(func() { clockFn.Store(old) })
}

func setup(t *testing.T) *db.Store {
	t.Helper()
	s := dbtest.Open(t)
	if _, err := db.SeedIfEmpty(context.Background(), s.Writer, fixedNow); err != nil {
		t.Fatal(err)
	}
	oldStore, oldTrusted := storeFn, trusted
	oldRead, oldSuggest, oldHealth := readLimiter, suggestLimiter, healthLimiter
	setNow(t, func() time.Time { return fixedNow })
	storeFn = func() (*db.Store, error) { return s, nil }
	trusted = func() httpx.TrustedProxies { return nil }
	readLimiter, suggestLimiter, healthLimiter = httpx.NewLimiter(6000, 1000), httpx.NewLimiter(6000, 1000), httpx.NewLimiter(6000, 1000)
	t.Cleanup(func() {
		storeFn, trusted = oldStore, oldTrusted
		readLimiter, suggestLimiter, healthLimiter = oldRead, oldSuggest, oldHealth
	})
	return s
}

func do(h func(http.ResponseWriter, *http.Request), target string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, nil)
	r.RemoteAddr = "10.1.1.1:1234"
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h(rec, r)
	return rec
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var b struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return b.Error.Code
}

func TestListAndConditional(t *testing.T) {
	setup(t)
	rec := do(ListReleases, "/api/releases")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != httpx.PublicCache || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	var body struct {
		Items    []map[string]any `json:"items"`
		Total    int              `json:"total"`
		PageSize int              `json:"page_size"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.PageSize != 20 || len(body.Items) != 20 || body.Total < 20 {
		t.Fatalf("body: %v %+v", err, body)
	}
	etag := rec.Header().Get("ETag")
	if !strings.HasPrefix(etag, `W/"v1-20261209-`) {
		t.Fatalf("etag %q", etag)
	}
	rec = do(ListReleases, "/api/releases", "If-None-Match", etag)
	if rec.Code != 304 || rec.Body.Len() != 0 {
		t.Fatalf("conditional: %d %q", rec.Code, rec.Body.String())
	}
	if rec = do(ListReleases, "/api/releases?platform=netflix", "If-None-Match", etag); rec.Code != 200 {
		t.Fatalf("different query matched old etag: %d", rec.Code)
	}
}

func TestListErrors(t *testing.T) {
	setup(t)
	for target, want := range map[string]int{
		"/api/releases?platform=hulu-fake":             400,
		"/api/releases?orderBy=title":                  400,
		"/api/releases?page_size=500":                  400,
		"/api/releases?page_size=0":                    400,
		"/api/releases?q=%zz":                          400,
		"/api/releases?q=" + strings.Repeat("a", 3000): 414,
	} {
		rec := do(ListReleases, target)
		if rec.Code != want || rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %v", target, rec.Code, rec.Header())
		}
		if want == 400 && errCode(t, rec) != httpx.CodeInvalidParam {
			t.Errorf("%s: code %s", target, errCode(t, rec))
		}
		if strings.Contains(rec.Body.String(), "hulu-fake") {
			t.Errorf("%s: raw input echoed", target)
		}
	}
}

func TestDetail(t *testing.T) {
	setup(t)
	rec := do(func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, "1") }, "/api/releases/1")
	if rec.Code != 200 || rec.Header().Get("ETag") == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var d struct {
		Name     string           `json:"name"`
		Releases []map[string]any `json:"releases"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if d.Name != "Monsoon Protocol" || len(d.Releases) != 2 || d.Releases[0]["sources"] == nil {
		t.Fatalf("detail %+v", d)
	}
	etag := rec.Header().Get("ETag")
	if rec = do(func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, "1") }, "/api/releases/1", "If-None-Match", etag); rec.Code != 304 {
		t.Fatalf("detail conditional %d", rec.Code)
	}
	if rec = do(func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, "999999") }, "/api/releases/999999"); rec.Code != 404 || errCode(t, rec) != httpx.CodeNotFound {
		t.Fatalf("missing: %d", rec.Code)
	}
	for _, bad := range []string{"0", "-1", "abc", "01", "1.5", "", "99999999999999999999"} {
		if rec = do(func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, bad) }, "/api/releases/x"); rec.Code != 400 {
			t.Errorf("id %q -> %d", bad, rec.Code)
		}
	}
}

func TestSuggestHandler(t *testing.T) {
	setup(t)
	rec := do(SuggestReleases, "/api/releases/suggest?q=code")
	var b struct {
		Items []struct{ Name string } `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); rec.Code != 200 || err != nil || len(b.Items) == 0 || b.Items[0].Name != "Code Saffron" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec = do(SuggestReleases, "/api/releases/suggest?q=code", "If-None-Match", rec.Header().Get("ETag")); rec.Code != 304 {
		t.Fatalf("suggest conditional %d", rec.Code)
	}
	for _, target := range []string{"/api/releases/suggest", "/api/releases/suggest?q=a", "/api/releases/suggest?q=ab&x=1", "/api/releases/suggest?q=%zz"} {
		if rec = do(SuggestReleases, target); rec.Code != 400 {
			t.Errorf("%s -> %d", target, rec.Code)
		}
	}
}

func TestHealth(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	for _, tc := range []struct {
		age  time.Duration
		want string
	}{{35 * time.Hour, "ok"}, {48 * time.Hour, "stale"}} {
		if err := db.SetLastSyncAt(ctx, s.Writer, now().Add(-tc.age)); err != nil {
			t.Fatal(err)
		}
		rec := do(Health, "/api/health")
		want := `{"status":"ok","sync":"` + tc.want + `"}`
		if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("last sync %v ago: %d %q", tc.age, rec.Code, rec.Body.String())
		}
	}
	var rec *httptest.ResponseRecorder
	_ = s.Reader.Close()
	if rec = do(Health, "/api/health"); rec.Code != 503 || strings.TrimSpace(rec.Body.String()) != `{"status":"unavailable"}` {
		t.Fatalf("closed db: %d %q", rec.Code, rec.Body.String())
	}
	storeFn = func() (*db.Store, error) { return nil, errors.New("no db") }
	if rec = do(Health, "/api/health"); rec.Code != 503 {
		t.Fatalf("no store: %d", rec.Code)
	}
}

func TestStoreUnavailableAndInternal(t *testing.T) {
	s := setup(t)
	storeFn = func() (*db.Store, error) { return nil, errors.New("open failed: /secret/path") }
	for _, h := range []func(http.ResponseWriter, *http.Request){
		ListReleases, SuggestReleases, func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, "1") },
	} {
		rec := do(h, "/api/releases?q=code")
		if rec.Code != 503 || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	storeFn = func() (*db.Store, error) { return s, nil }
	_ = s.Reader.Close()
	for _, h := range []func(http.ResponseWriter, *http.Request){
		ListReleases, SuggestReleases, func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, "1") },
	} {
		rec := do(h, "/api/releases?q=code")
		if rec.Code != 500 || errCode(t, rec) != httpx.CodeInternal || strings.Contains(rec.Body.String(), "sql") {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
}

func TestRateLimited(t *testing.T) {
	setup(t)
	readLimiter = httpx.NewLimiter(60, 2)
	for i := 0; i < 2; i++ {
		if rec := do(ListReleases, "/api/releases"); rec.Code != 200 {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	rec := do(ListReleases, "/api/releases")
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || errCode(t, rec) != httpx.CodeRateLimited {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

func TestInternalReadsSkipThePublicRateLimit(t *testing.T) {
	setup(t)
	token := strings.Repeat("s", 64)
	oldToken := internalToken
	internalToken = func() string { return token }
	t.Cleanup(func() { internalToken = oldToken })
	readLimiter = httpx.NewLimiter(60, 2)
	healthLimiter = httpx.NewLimiter(60, 2)

	for i := 0; i < 10; i++ {
		if rec := do(ListReleases, "/api/releases", httpx.InternalHeader, token); rec.Code != 200 {
			t.Fatalf("internal read %d: %d", i, rec.Code)
		}
		if rec := do(Health, "/api/health", httpx.InternalHeader, token); rec.Code != 200 {
			t.Fatalf("internal health %d: %d", i, rec.Code)
		}
	}
	// Public traffic from the same address keeps its own, untouched limit.
	for i := 0; i < 2; i++ {
		if rec := do(ListReleases, "/api/releases"); rec.Code != 200 {
			t.Fatalf("public read %d: %d", i, rec.Code)
		}
	}
	if rec := do(ListReleases, "/api/releases", httpx.InternalHeader, "guess"); rec.Code != 429 {
		t.Fatalf("wrong token: %d, want 429", rec.Code)
	}
}

func TestCalendarCounts(t *testing.T) {
	s := setup(t)
	rec := do(CalendarCounts, "/api/releases/calendar?month=2026-12")
	var b struct {
		Month string `json:"month"`
		Days  []struct {
			Date  string `json:"date"`
			Count int    `json:"count"`
		} `json:"days"`
		MonthOnly *int `json:"month_only_count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); rec.Code != 200 || err != nil || b.Month != "2026-12" || len(b.Days) == 0 || b.MonthOnly == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	if etag == "" || rec.Header().Get("Cache-Control") != httpx.PublicCache {
		t.Fatalf("caching headers %v", rec.Header())
	}
	if rec = do(CalendarCounts, "/api/releases/calendar?month=2026-12", "If-None-Match", etag); rec.Code != 304 {
		t.Fatalf("conditional %d", rec.Code)
	}
	if rec = do(CalendarCounts, "/api/releases/calendar?month=2026-12&platform=netflix", "If-None-Match", etag); rec.Code != 200 {
		t.Fatalf("filtered request matched the unfiltered etag: %d", rec.Code)
	}
	for _, target := range []string{
		"/api/releases/calendar", "/api/releases/calendar?month=2026-13", "/api/releases/calendar?month=26-12",
		"/api/releases/calendar?month=2029-01", "/api/releases/calendar?month=2026-12&page=2", "/api/releases/calendar?month=%zz",
	} {
		if rec = do(CalendarCounts, target); rec.Code != 400 || errCode(t, rec) != httpx.CodeInvalidParam || rec.Header().Get("ETag") != "" {
			t.Errorf("%s -> %d %s", target, rec.Code, errCode(t, rec))
		}
	}
	storeFn = func() (*db.Store, error) { return nil, errors.New("no db") }
	if rec = do(CalendarCounts, "/api/releases/calendar?month=2026-12"); rec.Code != 503 {
		t.Fatalf("no store: %d", rec.Code)
	}
	storeFn = func() (*db.Store, error) { return s, nil }
	_ = s.Reader.Close()
	if rec = do(CalendarCounts, "/api/releases/calendar?month=2026-12"); rec.Code != 500 || errCode(t, rec) != httpx.CodeInternal {
		t.Fatalf("closed db: %d", rec.Code)
	}
}

// If-None-Match: * matches only a title that exists: 404 for an unknown id, 304 for a known one.
func TestWildcardValidatorOnTheDetailRoute(t *testing.T) {
	setup(t)
	get := func(id string) *httptest.ResponseRecorder {
		return do(func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, id) }, "/api/releases/"+id, "If-None-Match", "*")
	}
	if rec := get("99999999"); rec.Code != http.StatusNotFound || errCode(t, rec) != "not_found" {
		t.Fatalf("unknown title: %d %s", rec.Code, rec.Body)
	}
	if rec := get("1"); rec.Code != http.StatusNotModified {
		t.Fatalf("known title: %d", rec.Code)
	}
}

// A failed health check is logged with its cause; the response still carries no detail.
func TestFailedHealthCheckIsLogged(t *testing.T) {
	setup(t)
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	storeFn = func() (*db.Store, error) { return nil, errors.New("open failed: /secret/path") }
	rec := do(Health, "/api/health")
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("response %d %s", rec.Code, rec.Body)
	}
	if out := logs.String(); !strings.Contains(out, "health check failed") || !strings.Contains(out, "open failed") {
		t.Fatalf("log %q", out)
	}
}
