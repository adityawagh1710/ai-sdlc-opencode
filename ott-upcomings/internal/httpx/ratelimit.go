package httpx

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// IdleExpiry drops buckets unused for this long.
const IdleExpiry = 10 * time.Minute

// DefaultMaxBuckets caps the number of tracked keys in an in-memory Limiter.
const DefaultMaxBuckets = 10_000

type bucket struct {
	tokens float64
	last   time.Time
}

// Limiter is an in-memory token bucket per key (client IP). It is safe for
// concurrent use; production runs one Go process, so state is shared.
type Limiter struct {
	mu         sync.Mutex
	rate       float64 // tokens per second
	burst      float64
	maxBuckets int
	buckets    map[string]*bucket
	calls      int
}

// NewLimiter allows perMinute requests per minute with the given burst.
func NewLimiter(perMinute, burst int) *Limiter {
	return &Limiter{
		rate:       float64(perMinute) / 60,
		burst:      float64(burst),
		maxBuckets: DefaultMaxBuckets,
		buckets:    map[string]*bucket{},
	}
}

// Allow takes one token for key at now. When denied it returns how long until
// a token is available.
func (l *Limiter) Allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.calls%1024 == 0 {
		for k, b := range l.buckets {
			if now.Sub(b.last) > IdleExpiry {
				delete(l.buckets, k)
			}
		}
	}
	b, ok := l.buckets[key]
	if !ok || now.Sub(b.last) > IdleExpiry {
		if !ok && l.maxBuckets > 0 && len(l.buckets) >= l.maxBuckets {
			l.evictForNew(now)
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(l.burst, b.tokens+elapsed*l.rate)
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	return false, wait
}

// evictForNew frees at least one slot before inserting a new key. Caller holds l.mu.
func (l *Limiter) evictForNew(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) > IdleExpiry {
			delete(l.buckets, k)
		}
	}
	if len(l.buckets) < l.maxBuckets {
		return
	}
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, b := range l.buckets {
		if first || b.last.Before(oldestTime) {
			oldestKey, oldestTime, first = k, b.last, false
		}
	}
	if !first {
		delete(l.buckets, oldestKey)
	}
}

// Len reports how many buckets are held (for tests).
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

// RateLimit applies l to the request's client IP and writes a 429 with
// Retry-After when the limit is exceeded. It returns false when denied.
func RateLimit(w http.ResponseWriter, r *http.Request, l *Limiter, trusted TrustedProxies, now time.Time) bool {
	return RateLimitKey(w, l, ClientIP(r, trusted), now)
}

// RateLimitKey applies l to an arbitrary key (a user id, say) and writes a 429
// with Retry-After when the limit is exceeded. It returns false when denied.
func RateLimitKey(w http.ResponseWriter, l *Limiter, key string, now time.Time) bool {
	ok, wait := l.Allow(key, now)
	if ok {
		return true
	}
	secs := int(math.Ceil(wait.Seconds()))
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	Error(w, http.StatusTooManyRequests, CodeRateLimited, "Too many requests. Please slow down.")
	return false
}
