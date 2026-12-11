// Package api implements the catalog HTTP handlers. The route.go files under
// app/api only forward to these functions, so all behaviour is unit-testable.
package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/releases"
)

// Rate limits from design decision 10.
var (
	readLimiter    = httpx.NewLimiter(60, 30)
	suggestLimiter = httpx.NewLimiter(120, 20)
	healthLimiter  = httpx.NewLimiter(120, 20)
)

// clockFn is the package time source; tests replace it with setNow, atomically, because email workers read it.
var clockFn atomic.Pointer[func() time.Time]

// now is the current time from clockFn, or time.Now when no test has set one.
func now() time.Time {
	if f := clockFn.Load(); f != nil {
		return (*f)()
	}
	return time.Now()
}

// Seams for tests.
var (
	storeFn       = db.Default
	trusted       = httpx.EnvTrustedProxies
	internalToken = httpx.EnvInternalToken
)

// guard validates the request and applies the per-client rate limit. The
// server's own page renders are exempt: they arrive over loopback for every
// visitor at once, and the visitor-facing pages are what they serve.
func guard(w http.ResponseWriter, r *http.Request, l *httpx.Limiter) bool {
	if !httpx.CheckRequest(w, r) {
		return false
	}
	return httpx.IsInternal(r, internalToken()) || httpx.RateLimit(w, r, l, trusted(), now())
}

func paramError(w http.ResponseWriter, err error) {
	var pe *releases.ParamError
	msg := "Invalid request parameters."
	if errors.As(err, &pe) {
		msg = pe.Error()
	}
	httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, msg)
}

func unavailable(w http.ResponseWriter) {
	httpx.Error(w, http.StatusServiceUnavailable, httpx.CodeUnavailable, "The catalog is temporarily unavailable.")
}

// conditional writes 304 and returns true when the client's ETag is current.
// It runs before the main query, so a 304 costs one read of the data version.
func conditional(w http.ResponseWriter, r *http.Request, store *db.Store, key string) (etag string, done bool, err error) {
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	dv, err := db.DataVersion(ctx, store.Reader)
	if err != nil {
		return "", false, err
	}
	etag = httpx.ETag(dv, ist.Today(now()).String(), key)
	if httpx.NotModified(r, etag) {
		httpx.WriteNotModified(w, etag)
		return etag, true, nil
	}
	return etag, false, nil
}

func cacheable(w http.ResponseWriter, etag string) {
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", httpx.PublicCache)
}

// ListReleases handles GET /api/releases.
func ListReleases(w http.ResponseWriter, r *http.Request) {
	if !guard(w, r, readLimiter) {
		return
	}
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "The query string is malformed.")
		return
	}
	q, err := releases.ParseList(v)
	if err != nil {
		paramError(w, err)
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	etag, done, err := conditional(w, r, store, "list?"+q.CanonicalKey())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if done {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	res, err := releases.List(ctx, store.Reader, q, now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	cacheable(w, etag)
	httpx.JSON(w, http.StatusOK, res)
}

// CalendarCounts handles GET /api/releases/calendar.
func CalendarCounts(w http.ResponseWriter, r *http.Request) {
	if !guard(w, r, readLimiter) {
		return
	}
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "The query string is malformed.")
		return
	}
	q, err := releases.ParseCalendar(v, now())
	if err != nil {
		paramError(w, err)
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	etag, done, err := conditional(w, r, store, "calendar?"+q.CanonicalKey())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if done {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	res, err := releases.MonthCounts(ctx, store.Reader, q)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	cacheable(w, etag)
	httpx.JSON(w, http.StatusOK, res)
}

// SuggestReleases handles GET /api/releases/suggest.
func SuggestReleases(w http.ResponseWriter, r *http.Request) {
	if !guard(w, r, suggestLimiter) {
		return
	}
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "The query string is malformed.")
		return
	}
	term, err := releases.ParseSuggest(v)
	if err != nil {
		paramError(w, err)
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	etag, done, err := conditional(w, r, store, "suggest?q="+url.QueryEscape(term))
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if done {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	items, err := releases.Suggest(ctx, store.Reader, term)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	cacheable(w, etag)
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// parseID accepts a positive decimal integer without signs or leading zeros.
func parseID(s string) (int64, bool) {
	if s == "" || len(s) > 18 || s[0] == '0' {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n > 0
}

// GetRelease handles GET /api/releases/{id}. A "*" validator is checked after
// the title is found, so an unknown title is 404 rather than 304.
func GetRelease(w http.ResponseWriter, r *http.Request, rawID string) {
	if !guard(w, r, readLimiter) {
		return
	}
	id, ok := parseID(rawID)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, `invalid parameter "id": must be a positive integer`)
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	var d releases.TitleDetail
	wildcard := httpx.WildcardMatch(r)
	if wildcard && !getDetail(w, r, store, id, &d) {
		return
	}
	etag, done, err := conditional(w, r, store, "detail/"+strconv.FormatInt(id, 10))
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if done || (!wildcard && !getDetail(w, r, store, id, &d)) {
		return
	}
	cacheable(w, etag)
	httpx.JSON(w, http.StatusOK, d)
}

// getDetail loads title id into d, writing 404 or 500 and returning false when it can't.
func getDetail(w http.ResponseWriter, r *http.Request, store *db.Store, id int64, d *releases.TitleDetail) bool {
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	got, err := releases.Get(ctx, store.Reader, id, now())
	if errors.Is(err, releases.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "Title not found.")
		return false
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return false
	}
	*d = got
	return true
}

// Health handles GET /api/health; a failure is logged with its cause and
// answered with no detail.
func Health(w http.ResponseWriter, r *http.Request) {
	if !guard(w, r, healthLimiter) {
		return
	}
	store, err := storeFn()
	var last *time.Time
	if err == nil {
		ctx, cancel := httpx.DBContext(r)
		defer cancel()
		var version int64
		version, err = db.DataVersion(ctx, store.Reader)
		if err == nil {
			w.Header().Set("X-Catalog-Revision", strconv.FormatInt(version, 10)+":"+ist.Today(now()).String())
			last, err = db.LastSyncAt(ctx, store.Reader)
		}
	}
	if err != nil {
		slog.Warn("api: health check failed", "err", err)
		httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	// Stale data is not an outage: 200 either way, so the container stays healthy.
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "sync": db.SyncStatus(last, now())})
}
