package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"ott-tracker/internal/catalogsync"
	"ott-tracker/internal/db"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/outbound"
	"ott-tracker/internal/sources/ours"
	"ott-tracker/internal/sources/tmdb"
	"ott-tracker/internal/sources/watchmode"
)

// Sync endpoint error codes (specs/release-sync).
const (
	CodeUnauthorized = "unauthorized"
	CodeSyncDisabled = "sync_disabled"
	CodeSyncRunning  = "sync_running"
)

const (
	minSyncTokenLen  = 32
	syncCallsPerHour = 5
)

// Seams for tests.
var (
	getenv    = os.Getenv
	newRunner = envRunner
)

// envRunner builds a runner from the environment; keys never leave the server.
func envRunner(store *db.Store) *catalogsync.Runner {
	tmdbToken, wmKey := getenv("TMDB_READ_TOKEN"), getenv("WATCHMODE_API_KEY")
	credits, err := strconv.Atoi(getenv("WATCHMODE_DAILY_CREDITS"))
	if err != nil || credits < 0 {
		credits = 0 // the adapter's default budget
	}
	wmCfg := watchmode.Config{APIKey: wmKey, DailyCredits: credits, Paid: getenv("WATCHMODE_PAID") == "1"}
	tm, wm := tmdb.New(tmdbToken), watchmode.New(wmCfg, store.Writer)
	// Local fake servers for end-to-end tests: honoured only with NODE_ENV=test and a loopback host.
	if base, c, ok := outbound.TestOverride(getenv("TMDB_BASE_URL"), getenv("NODE_ENV")); ok {
		tm = tmdb.NewWithClient(tmdbToken, base, c)
	}
	if base, c, ok := outbound.TestOverride(getenv("WATCHMODE_BASE_URL"), getenv("NODE_ENV")); ok {
		wm = watchmode.NewWithClient(wmCfg, store.Writer, base, c)
	}
	return &catalogsync.Runner{
		Store: store, TMDB: tm, Watchmode: wm,
		Ours:    ours.New(getenv("OVERRIDES_PATH")),
		Secrets: []string{tmdbToken, wmKey, getenv("SYNC_TOKEN")},
	}
}

// authorized compares the bearer token in constant time; hashing first keeps
// the comparison independent of the guess's length.
func authorized(r *http.Request, token string) bool {
	given, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || given == "" {
		return false
	}
	a, b := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

type syncRequest struct {
	Mode string `json:"mode"`
}

// parseMode reads the optional {"mode"} body; an oversized body returns the read error.
func parseMode(r *http.Request) (string, error) {
	if r.Body == nil || r.Body == http.NoBody {
		return catalogsync.ModeFull, nil
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return "", err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return catalogsync.ModeFull, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var req syncRequest
	if err := dec.Decode(&req); err != nil || dec.More() {
		return "", errInvalidMode
	}
	switch req.Mode {
	case "", catalogsync.ModeFull:
		return catalogsync.ModeFull, nil
	case catalogsync.ModeIfStale:
		return catalogsync.ModeIfStale, nil
	}
	return "", errInvalidMode
}

var errInvalidMode = errors.New("api: invalid sync mode")

// takeSyncCall records an authenticated call if fewer than syncCallsPerHour
// were accepted in the last hour, atomically, so it holds across processes.
func takeSyncCall(ctx context.Context, w *sql.DB, at time.Time) (bool, time.Duration, error) {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	since := ist.FormatUTC(at.Add(-time.Hour))
	if _, err := tx.ExecContext(ctx, "DELETE FROM sync_calls WHERE at < ?", ist.FormatUTC(at.Add(-24*time.Hour))); err != nil {
		return false, 0, err
	}
	var n int
	var oldest sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*), MIN(at) FROM sync_calls WHERE at > ?", since).Scan(&n, &oldest); err != nil {
		return false, 0, err
	}
	if n >= syncCallsPerHour {
		retry := time.Minute
		if t, err := time.Parse(time.RFC3339, oldest.String); err == nil {
			retry = t.Add(time.Hour).Sub(at)
		}
		return false, max(retry, time.Second), nil
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO sync_calls (at) VALUES (?)", ist.FormatUTC(at)); err != nil {
		return false, 0, err
	}
	return true, 0, tx.Commit()
}

// syncBadTokens limits calls to the sync route without the sync token, per
// client, so guessing never uses up the valid token's durable allowance.
var syncBadTokens = httpx.NewLimiter(10, 5)

// AdminSync handles POST /api/admin/sync.
func AdminSync(w http.ResponseWriter, r *http.Request) {
	if !httpx.CheckRequest(w, r) {
		return
	}
	token := getenv("SYNC_TOKEN")
	if len(token) < minSyncTokenLen {
		httpx.Error(w, http.StatusServiceUnavailable, CodeSyncDisabled, "Sync is disabled: SYNC_TOKEN is not configured.")
		return
	}
	if !authorized(r, token) {
		if httpx.RateLimitKey(w, syncBadTokens, httpx.ClientIP(r, trusted()), now()) {
			httpx.Error(w, http.StatusUnauthorized, CodeUnauthorized, "A valid bearer token is required.")
		}
		return
	}
	mode, err := parseMode(r)
	if httpx.TooLarge(err) {
		httpx.RejectTooLarge(w)
		return
	} else if err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, `invalid body: expected {"mode":"full"} or {"mode":"if_stale"}`)
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	allowed, retry, err := takeSyncCall(r.Context(), store.Writer, now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpx.Error(w, http.StatusTooManyRequests, httpx.CodeRateLimited, "Too many sync requests. Try again later.")
		return
	}
	sum, err := newRunner(store).Run(r.Context(), mode)
	if errors.Is(err, catalogsync.ErrRunning) {
		httpx.Error(w, http.StatusConflict, CodeSyncRunning, "A sync is already running.")
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sum)
}
