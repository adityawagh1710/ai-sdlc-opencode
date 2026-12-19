package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func decodeErr(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	var b struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return b.Error.Code, b.Error.Message
}

func TestJSONHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	JSON(rec, 200, map[string]int{"a": 1})
	h := rec.Header()
	if h.Get("Content-Type") != "application/json; charset=utf-8" || h.Get("X-Content-Type-Options") != "nosniff" ||
		h.Get("Cache-Control") != "no-store" || strings.TrimSpace(rec.Body.String()) != `{"a":1}` {
		t.Fatalf("headers %v body %q", h, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	rec.Header().Set("Cache-Control", PublicCache)
	JSON(rec, 200, 1)
	if rec.Header().Get("Cache-Control") != PublicCache {
		t.Fatal("explicit caching overwritten")
	}
	rec = httptest.NewRecorder()
	JSON(rec, 200, func() {}) // cannot be encoded
	if rec.Code != 500 {
		t.Fatalf("unencodable value gave %d", rec.Code)
	}
	if c, _ := decodeErr(t, rec); c != CodeInternal {
		t.Fatalf("code %s", c)
	}
}

func TestErrorEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Header().Set("ETag", `W/"x"`)
	rec.Header().Set("Cache-Control", PublicCache)
	Error(rec, 400, CodeInvalidParam, `invalid parameter "platform": unknown value`)
	code, msg := decodeErr(t, rec)
	if rec.Code != 400 || code != CodeInvalidParam || !strings.Contains(msg, "platform") {
		t.Fatalf("%d %s %s", rec.Code, code, msg)
	}
	if rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("errors must not be cacheable: %v", rec.Header())
	}
}

func TestInternalIsGeneric(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/releases", nil)
	rec := httptest.NewRecorder()
	Internal(rec, r, errors.New("SQL logic error near SELECT in /srv/data/releases.db"))
	code, msg := decodeErr(t, rec)
	if rec.Code != 500 || code != CodeInternal || strings.Contains(rec.Body.String(), "SQL") || strings.Contains(rec.Body.String(), "/srv") {
		t.Fatalf("%d %s %q", rec.Code, code, msg)
	}
	rec = httptest.NewRecorder()
	Internal(rec, r, context.DeadlineExceeded)
	if code, _ := decodeErr(t, rec); rec.Code != 503 || code != CodeTimeout {
		t.Fatalf("timeout -> %d %s", rec.Code, code)
	}
}

func TestCheckRequest(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/x", strings.NewReader(strings.Repeat("a", 1<<20)))
	if CheckRequest(rec, r) || rec.Code != 413 {
		t.Fatalf("1 MB body -> %d", rec.Code)
	}
	if c, _ := decodeErr(t, rec); c != CodePayloadTooLarge {
		t.Fatal(c)
	}
	rec = httptest.NewRecorder()
	r = httptest.NewRequest("GET", "/api/x?q="+strings.Repeat("a", 3000), nil)
	if CheckRequest(rec, r) || rec.Code != 414 {
		t.Fatalf("long query -> %d", rec.Code)
	}
	// Chunked body without Content-Length is cut off by MaxBytesReader.
	rec = httptest.NewRecorder()
	r = httptest.NewRequest("POST", "/api/x", io.NopCloser(strings.NewReader(strings.Repeat("a", 20000))))
	r.ContentLength = -1
	if !CheckRequest(rec, r) {
		t.Fatal("unknown length rejected up front")
	}
	if _, err := io.ReadAll(r.Body); err == nil {
		t.Fatal("oversized chunked body fully read")
	}
	rec = httptest.NewRecorder()
	if !CheckRequest(rec, httptest.NewRequest("GET", "/api/x?q=ok", nil)) {
		t.Fatal("normal request rejected")
	}
}

func TestDBContextDeadline(t *testing.T) {
	ctx, cancel := DBContext(httptest.NewRequest("GET", "/", nil))
	defer cancel()
	d, ok := ctx.Deadline()
	if !ok || time.Until(d) > DBTimeout || time.Until(d) < DBTimeout-time.Second {
		t.Fatalf("deadline %v", d)
	}
}

func req(remote string, xff ...string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = remote
	for _, x := range xff {
		r.Header.Add("X-Forwarded-For", x)
	}
	return r
}

func TestClientIP(t *testing.T) {
	none := ParseTrustedProxies("")
	if got := ClientIP(req("127.0.0.1:5000", "1.2.3.4"), none); got != "127.0.0.1" {
		t.Fatalf("spoofed XFF from untrusted peer honoured: %s", got)
	}
	tr := ParseTrustedProxies("127.0.0.1, 10.0.0.0/8, bogus, ")
	if len(tr) != 2 {
		t.Fatalf("parsed %v", tr)
	}
	if got := ClientIP(req("127.0.0.1:5000", "9.9.9.9, 1.2.3.4"), tr); got != "1.2.3.4" {
		t.Fatalf("rightmost untrusted: %s", got)
	}
	if got := ClientIP(req("127.0.0.1:5000", "1.2.3.4, 10.1.2.3"), tr); got != "1.2.3.4" {
		t.Fatalf("skip trusted hops: %s", got)
	}
	if got := ClientIP(req("127.0.0.1:5000", "1.2.3.4", "5.6.7.8"), tr); got != "5.6.7.8" {
		t.Fatalf("multiple header lines: %s", got)
	}
	if got := ClientIP(req("127.0.0.1:5000"), tr); got != "127.0.0.1" {
		t.Fatalf("no XFF: %s", got)
	}
	if got := ClientIP(req("127.0.0.1:5000", "garbage"), tr); got != "127.0.0.1" {
		t.Fatalf("garbage XFF: %s", got)
	}
	if got := ClientIP(req("[::ffff:127.0.0.1]:5000", "1.2.3.4"), tr); got != "1.2.3.4" {
		t.Fatalf("mapped v4 peer: %s", got)
	}
	if got := ClientIP(req("not-an-ip"), tr); got != "not-an-ip" {
		t.Fatalf("odd remote: %s", got)
	}
	if got := ClientIP(req("weird:host:1"), none); got != "weird:host:1" {
		t.Fatalf("unparsable remote: %s", got)
	}
	t.Setenv("TRUSTED_PROXIES", "192.168.0.0/16")
	if p := EnvTrustedProxies(); len(p) != 1 {
		t.Fatalf("env proxies %v", p)
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(60, 3)
	t0 := time.Unix(1000, 0)
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("a", t0); !ok {
			t.Fatalf("burst request %d denied", i)
		}
	}
	ok, wait := l.Allow("a", t0)
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("4th: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.Allow("b", t0); !ok {
		t.Fatal("other IP affected")
	}
	if ok, _ := l.Allow("a", t0.Add(time.Second)); !ok {
		t.Fatal("no refill after 1s at 60/min")
	}
	// Idle buckets are swept.
	l2 := NewLimiter(60, 1)
	l2.Allow("old", t0)
	for i := 0; i < 1100; i++ {
		l2.Allow("new", t0.Add(IdleExpiry+time.Minute))
	}
	if l2.Len() != 1 {
		t.Fatalf("idle bucket not swept: %d", l2.Len())
	}
}

func TestRateLimitResponse(t *testing.T) {
	l := NewLimiter(60, 1)
	now := time.Unix(1000, 0)
	r := req("10.0.0.1:1")
	if !RateLimit(httptest.NewRecorder(), r, l, nil, now) {
		t.Fatal("first denied")
	}
	rec := httptest.NewRecorder()
	if RateLimit(rec, r, l, nil, now) {
		t.Fatal("second allowed")
	}
	if c, _ := decodeErr(t, rec); rec.Code != 429 || c != CodeRateLimited || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("%d %s %q", rec.Code, c, rec.Header().Get("Retry-After"))
	}
	if !RateLimit(httptest.NewRecorder(), req("10.0.0.2:1"), l, nil, now) {
		t.Fatal("other IP denied")
	}
}

// No sequence of requests is ever allowed more than burst + rate*elapsed.
func TestLimiterProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		perMin := rapid.IntRange(1, 600).Draw(t, "perMin")
		burst := rapid.IntRange(1, 50).Draw(t, "burst")
		l := NewLimiter(perMin, burst)
		now := time.Unix(0, 0)
		start := now
		allowed := 0
		for i := 0; i < rapid.IntRange(1, 300).Draw(t, "n"); i++ {
			now = now.Add(time.Duration(rapid.Int64Range(0, int64(2*time.Second)).Draw(t, "gap")))
			if ok, wait := l.Allow("k", now); ok {
				allowed++
			} else if wait <= 0 {
				t.Fatal("denied with non-positive wait")
			}
			limit := float64(burst) + now.Sub(start).Seconds()*float64(perMin)/60
			if float64(allowed) > math.Floor(limit+1e-9) {
				t.Fatalf("allowed %d > %v", allowed, limit)
			}
		}
	})
}

func TestLimiterBoundedBuckets(t *testing.T) {
	l := NewLimiter(60, 1)
	l.maxBuckets = 3
	t0 := time.Unix(1000, 0)

	// Idle entry is evicted first, leaving active rate-limited key intact.
	if ok, _ := l.Allow("idle", t0); !ok {
		t.Fatal("idle denied")
	}
	t1 := t0.Add(IdleExpiry + time.Second)
	if ok, _ := l.Allow("active", t1); !ok {
		t.Fatal("active denied")
	}
	if ok, _ := l.Allow("other", t1.Add(100*time.Millisecond)); !ok {
		t.Fatal("other denied")
	}
	// Adding a 4th key must evict "idle", not "active".
	if ok, _ := l.Allow("new", t1.Add(200*time.Millisecond)); !ok {
		t.Fatal("new denied")
	}
	if l.Len() != 3 {
		t.Fatalf("expected 3 buckets, got %d", l.Len())
	}
	if ok, _ := l.Allow("active", t1.Add(200*time.Millisecond)); ok {
		t.Fatal("active lost its rate-limit state when idle entry existed")
	}

	// When all buckets are fresh, adding another evicts the oldest key ("other" at t1+100ms),
	// leaving "active" (refreshed at t1+200ms) rate-limited.
	t2 := t1.Add(300 * time.Millisecond)
	l.Allow("newest", t2)
	if l.Len() != 3 {
		t.Fatalf("expected 3 buckets after LRU eviction, got %d", l.Len())
	}
	if ok, _ := l.Allow("active", t2); ok {
		t.Fatal("active bucket was evicted instead of oldest")
	}
	if ok, _ := l.Allow("other", t2); !ok {
		t.Fatal("oldest bucket 'other' was not evicted")
	}
}

func TestLimiterBoundedProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		maxCap := rapid.IntRange(1, 20).Draw(t, "cap")
		l := NewLimiter(60, 2)
		l.maxBuckets = maxCap
		now := time.Unix(0, 0)
		for i := 0; i < rapid.IntRange(1, 100).Draw(t, "n"); i++ {
			now = now.Add(time.Duration(rapid.Int64Range(0, int64(30*time.Second)).Draw(t, "gap")))
			key := fmt.Sprintf("k-%d", rapid.IntRange(0, maxCap*5).Draw(t, "key"))
			l.Allow(key, now)
			if l.Len() > maxCap {
				t.Fatalf("bucket count %d exceeded cap %d", l.Len(), maxCap)
			}
		}
	})
}

func TestETag(t *testing.T) {
	a := ETag(3, "2026-12-09", "platform=netflix&")
	if !strings.HasPrefix(a, `W/"v3-20261209-`) {
		t.Fatal(a)
	}
	if ETag(4, "2026-12-09", "platform=netflix&") == a || ETag(3, "2026-12-10", "platform=netflix&") == a ||
		ETag(3, "2026-12-09", "platform=zee5&") == a {
		t.Fatal("etag does not change with inputs")
	}
	r := httptest.NewRequest("GET", "/", nil)
	if NotModified(r, a) {
		t.Fatal("no header matched")
	}
	for _, h := range []string{a, strings.TrimPrefix(a, "W/"), `"other", ` + a, "*"} {
		r.Header.Set("If-None-Match", h)
		if !NotModified(r, a) {
			t.Fatalf("%q did not match", h)
		}
	}
	r.Header.Set("If-None-Match", `W/"v2-20261209-0000"`)
	if NotModified(r, a) {
		t.Fatal("stale tag matched")
	}
	rec := httptest.NewRecorder()
	WriteNotModified(rec, a)
	if rec.Code != 304 || rec.Body.Len() != 0 || rec.Header().Get("ETag") != a || rec.Header().Get("Cache-Control") != PublicCache {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

// With no trusted proxies, forged X-Forwarded-For values can't buy separate
// buckets: every request through the local Next.js server shares the peer's.
func TestForgedForwardedForSharesThePeerBucket(t *testing.T) {
	l := NewLimiter(60, 1)
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if !RateLimit(httptest.NewRecorder(), req("127.0.0.1:5000", "1.2.3.4"), l, nil, now) {
		t.Fatal("first request limited")
	}
	if RateLimit(httptest.NewRecorder(), req("127.0.0.1:5001", "5.6.7.8"), l, nil, now) {
		t.Fatal("a forged X-Forwarded-For got its own bucket")
	}
}

// TooLarge spots only the MaxBytesReader limit error, even when wrapped, and
// RejectTooLarge writes the 413 envelope.
func TestTooLarge(t *testing.T) {
	rec := httptest.NewRecorder()
	body := http.MaxBytesReader(rec, io.NopCloser(strings.NewReader(strings.Repeat("a", 32))), 8)
	_, err := io.ReadAll(body)
	if !TooLarge(err) || !TooLarge(fmt.Errorf("decode: %w", err)) {
		t.Fatalf("limit error not recognised: %v", err)
	}
	if TooLarge(nil) || TooLarge(io.ErrUnexpectedEOF) {
		t.Fatal("other errors must not count as too large")
	}
	RejectTooLarge(rec)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), `"code":"payload_too_large"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func BenchmarkLimiterSteadyState(b *testing.B) {
	l := NewLimiter(60, 10)
	now := time.Unix(1_000_000, 0)
	keys := make([]string, 256)
	for i := range keys {
		keys[i] = fmt.Sprintf("10.0.0.%d", i)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.Allow(keys[i%len(keys)], now.Add(time.Duration(i)*time.Millisecond))
	}
}

func BenchmarkLimiterFlood(b *testing.B) {
	l := NewLimiter(60, 10)
	now := time.Unix(1_000_000, 0)
	// Pre-fill to DefaultMaxBuckets so every benchmark iteration exercises eviction.
	for i := 0; i < DefaultMaxBuckets; i++ {
		l.Allow(fmt.Sprintf("seed-%d", i), now.Add(time.Duration(i)*time.Microsecond))
	}
	keys := make([]string, 4096)
	for i := range keys {
		keys[i] = fmt.Sprintf("flood-%d", i)
	}
	base := now.Add(time.Second)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.Allow(keys[i%len(keys)], base.Add(time.Duration(i)*time.Microsecond))
	}
}
