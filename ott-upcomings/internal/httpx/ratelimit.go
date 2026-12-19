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
	key    string
	tokens float64
	last   time.Time
	prev   *bucket
	next   *bucket
}

// Limiter is an in-memory token bucket per key (client IP). It is safe for
// concurrent use; production runs one Go process, so state is shared.
// Buckets are kept in an intrusive LRU list (oldest at head, newest at tail)
// so idle sweeps and capacity eviction stay O(1) without extra allocations.
type Limiter struct {
	mu         sync.Mutex
	rate       float64 // tokens per second
	burst      float64
	maxBuckets int
	buckets    map[string]*bucket
	head       *bucket // least recently used
	tail       *bucket // most recently used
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

func (l *Limiter) removeNode(b *bucket) {
	if b.prev != nil {
		b.prev.next = b.next
	} else {
		l.head = b.next
	}
	if b.next != nil {
		b.next.prev = b.prev
	} else {
		l.tail = b.prev
	}
	b.prev = nil
	b.next = nil
}

func (l *Limiter) pushTail(b *bucket) {
	b.prev = l.tail
	b.next = nil
	if l.tail != nil {
		l.tail.next = b
	} else {
		l.head = b
	}
	l.tail = b
}

func (l *Limiter) moveToTail(b *bucket) {
	if l.tail == b {
		return
	}
	l.removeNode(b)
	l.pushTail(b)
}

func (l *Limiter) sweepExpired(now time.Time) {
	for l.head != nil && now.Sub(l.head.last) > IdleExpiry {
		old := l.head
		l.removeNode(old)
		delete(l.buckets, old.key)
	}
}

// Allow takes one token for key at now. When denied it returns how long until
// a token is available.
func (l *Limiter) Allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.calls%1024 == 0 {
		l.sweepExpired(now)
	}
	b, ok := l.buckets[key]
	if !ok {
		if l.maxBuckets > 0 && len(l.buckets) >= l.maxBuckets {
			l.sweepExpired(now)
			if len(l.buckets) >= l.maxBuckets && l.head != nil {
				// Reuse the oldest evicted bucket node to avoid allocating under floods.
				b = l.head
				l.removeNode(b)
				delete(l.buckets, b.key)
				b.key = key
				b.tokens = l.burst
				b.last = now
				l.buckets[key] = b
				l.pushTail(b)
			}
		}
		if b == nil {
			b = &bucket{key: key, tokens: l.burst, last: now}
			l.buckets[key] = b
			l.pushTail(b)
		}
	} else if now.Sub(b.last) > IdleExpiry {
		b.tokens = l.burst
		b.last = now
		l.moveToTail(b)
	} else {
		if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
			b.tokens = math.Min(l.burst, b.tokens+elapsed*l.rate)
			b.last = now
		}
		l.moveToTail(b)
	}
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	return false, wait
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
