package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/catalogsync"
	"ott-tracker/internal/db"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/sources"
)

const syncToken = "0123456789abcdef0123456789abcdef-token"

type stubOurs struct{}

func (stubOurs) Name() string { return "ours" }
func (stubOurs) Fetch(context.Context, sources.Window) (sources.Batch, error) {
	d, _ := ist.ParseDate("2027-01-09")
	at := d.Start()
	return sources.Batch{Source: "ours", Complete: true,
		Titles:   []sources.TitleRecord{{Key: "ours:kaala-sach", Name: "Kaala Sach", Type: "movie"}},
		Releases: []sources.ReleaseRecord{{TitleKey: "ours:kaala-sach", ExternalID: "ours:kaala-sach", Platform: "zee5", ReleaseAt: &at, Precision: "day"}},
	}, nil
}

func setupSync(t *testing.T, env map[string]string) *db.Store {
	t.Helper()
	s := setup(t)
	oldEnv, oldRunner := getenv, newRunner
	getenv = func(k string) string { return env[k] }
	oldBad := syncBadTokens
	syncBadTokens = httpx.NewLimiter(10, 5)
	t.Cleanup(func() { syncBadTokens = oldBad })
	clock := fixedNow
	setNow(t, func() time.Time { clock = clock.Add(time.Minute); return clock })
	newRunner = func(store *db.Store) *catalogsync.Runner {
		return &catalogsync.Runner{Store: store, Ours: stubOurs{}, Now: now}
	}
	t.Cleanup(func() { getenv, newRunner = oldEnv, oldRunner })
	return s
}

func post(body string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/admin/sync", strings.NewReader(body))
	if body == "" {
		r.Body = http.NoBody
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	AdminSync(rec, r)
	return rec
}

var bearer = []string{"Authorization", "Bearer " + syncToken}

func TestSyncDisabledWithoutToken(t *testing.T) {
	for _, tok := range []string{"", "too-short-token"} {
		setupSync(t, map[string]string{"SYNC_TOKEN": tok})
		rec := post("", "Authorization", "Bearer "+tok)
		if rec.Code != http.StatusServiceUnavailable || errCode(t, rec) != CodeSyncDisabled {
			t.Fatalf("token %q: %d %s", tok, rec.Code, rec.Body)
		}
	}
}

func TestSyncUnauthorized(t *testing.T) {
	s := setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	for _, h := range [][]string{nil, {"Authorization", "Bearer wrong"}, {"Authorization", "Basic " + syncToken}, {"Authorization", "Bearer "}} {
		rec := post("", h...)
		if rec.Code != http.StatusUnauthorized || errCode(t, rec) != CodeUnauthorized || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("headers %v: %d %s", h, rec.Code, rec.Body)
		}
	}
	var runs int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM sync_runs").Scan(&runs)
	if runs != 0 {
		t.Fatal("an unauthorized call started a sync")
	}
}

func TestSyncBadBody(t *testing.T) {
	setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	for _, b := range []string{"{", `{"mode":"sometimes"}`, `{"mode":"full","x":1}`, `{"mode":"full"} {}`, `[1]`} {
		if rec := post(b, bearer...); rec.Code != http.StatusBadRequest || errCode(t, rec) != codeInvalid {
			t.Fatalf("body %q: %d %s", b, rec.Code, rec.Body)
		}
	}
	if rec := post(strings.Repeat("x", 20<<10), bearer...); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body: %d", rec.Code)
	}
}

const codeInvalid = "invalid_param"

func TestSyncSuccessSkippedAndRateLimit(t *testing.T) {
	s := setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	rec := post("", bearer...)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("first: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	var sum catalogsync.Summary
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil || sum.Status != "success" || sum.RunID == 0 || sum.Inserted != 2 ||
		sum.Sources["ours"].Releases != 1 {
		t.Fatalf("summary = %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), syncToken) {
		t.Fatal("token echoed")
	}
	// Explicit full mode and whitespace body are accepted.
	if rec := post("  ", bearer...); rec.Code != http.StatusOK {
		t.Fatalf("blank body: %d", rec.Code)
	}
	if rec := post(`{"mode":"full"}`, bearer...); rec.Code != http.StatusOK {
		t.Fatalf("full mode: %d", rec.Code)
	}
	// if_stale right after a success is skipped.
	rec = post(`{"mode":"if_stale"}`, bearer...)
	_ = json.Unmarshal(rec.Body.Bytes(), &sum)
	if rec.Code != http.StatusOK || sum.Status != "skipped" {
		t.Fatalf("if_stale: %d %s", rec.Code, rec.Body)
	}
	// Fifth call is allowed (skipped calls count), the sixth within the hour is not.
	if rec := post(`{"mode":"if_stale"}`, bearer...); rec.Code != http.StatusOK {
		t.Fatalf("fifth call: %d", rec.Code)
	}
	var before int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM sync_runs").Scan(&before)
	rec = post("", bearer...)
	if rec.Code != http.StatusTooManyRequests || errCode(t, rec) != "rate_limited" || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("sixth call: %d %v", rec.Code, rec.Header())
	}
	var after int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM sync_runs").Scan(&after)
	if after != before {
		t.Fatal("a rate-limited call started a sync")
	}
	// An hour later calls are accepted again.
	setNow(t, func() time.Time { return fixedNow.Add(2 * time.Hour) })
	if rec := post(`{"mode":"if_stale"}`, bearer...); rec.Code != http.StatusOK {
		t.Fatalf("after an hour: %d", rec.Code)
	}
}

func TestSyncConflictWhileRunning(t *testing.T) {
	s := setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	if ok, _, err := catalogsync.Claim(context.Background(), s.Writer, 12345, fixedNow.Add(time.Hour)); !ok || err != nil {
		t.Fatal("claim")
	}
	rec := post("", bearer...)
	if rec.Code != http.StatusConflict || errCode(t, rec) != CodeSyncRunning {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestSyncStoreUnavailable(t *testing.T) {
	setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	storeFn = func() (*db.Store, error) { return nil, errors.New("no db") }
	if rec := post("", bearer...); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestSyncInternalError(t *testing.T) {
	s := setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	_ = s.Close()
	if rec := post("", bearer...); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "sql") {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestEnvRunner(t *testing.T) {
	s := setup(t)
	old := getenv
	t.Cleanup(func() { getenv = old })
	getenv = func(k string) string {
		return map[string]string{"TMDB_READ_TOKEN": "tmdb-tok", "WATCHMODE_API_KEY": "wm-key", "SYNC_TOKEN": syncToken,
			"WATCHMODE_DAILY_CREDITS": "bogus", "OVERRIDES_PATH": "/nonexistent/overrides.json"}[k]
	}
	r := envRunner(s)
	if !r.TMDB.Configured() || !r.Watchmode.Configured() || r.Ours == nil || len(r.Secrets) != 3 || r.Secrets[2] != syncToken {
		t.Fatalf("runner = %+v", r)
	}
}

// Wrong-token calls to the sync route are limited in their own bucket, and never block the valid token.
func TestSyncBadTokensAreLimitedSeparately(t *testing.T) {
	setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	setNow(t, func() time.Time { return fixedNow })
	codes := map[int]int{}
	for range 20 {
		rec := post("", "Authorization", "Bearer wrong")
		codes[rec.Code]++
		if rec.Code == http.StatusTooManyRequests && (errCode(t, rec) != "rate_limited" || rec.Header().Get("Retry-After") == "") {
			t.Fatalf("429 without the rate_limited envelope or Retry-After: %v %s", rec.Header(), rec.Body)
		}
	}
	if codes[http.StatusTooManyRequests] == 0 || codes[http.StatusUnauthorized] == 0 {
		t.Fatalf("bad-token responses %v", codes)
	}
	if rec := post("", bearer...); rec.Code != http.StatusOK {
		t.Fatalf("valid call after the flood: %d %s", rec.Code, rec.Body)
	}
}
