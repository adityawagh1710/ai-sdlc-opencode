package auth

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"ott-tracker/internal/db"
)

func allow(t testing.TB, s *db.Store, email, ip string, now time.Time) time.Duration {
	t.Helper()
	return inTx(t, s, func(tx *sql.Tx) (time.Duration, error) {
		return AllowCodeRequest(context.Background(), tx, testKeys, email, ip, now)
	})
}

func TestResendTooSoon(t *testing.T) {
	s := openStore(t)
	if d := allow(t, s, "asha@example.com", "203.0.113.1", t0); d != 0 {
		t.Fatalf("first request limited: %v", d)
	}
	if d := allow(t, s, "asha@example.com", "203.0.113.1", t0.Add(10*time.Second)); d != 20*time.Second {
		t.Fatalf("retry after %v, want 20s", d)
	}
	if d := allow(t, s, "asha@example.com", "203.0.113.1", t0.Add(30*time.Second)); d != 0 {
		t.Fatalf("request after the cooldown limited: %v", d)
	}
}

func TestHourlyAndDailyLimitsPerAddress(t *testing.T) {
	s := openStore(t)
	now := t0
	for i := range 5 {
		if d := allow(t, s, "asha@example.com", fmt.Sprintf("203.0.113.%d", i), now); d != 0 {
			t.Fatalf("request %d limited", i+1)
		}
		now = now.Add(time.Minute)
	}
	// Sixth within the hour: wait until the first one leaves the window.
	if d := allow(t, s, "asha@example.com", "203.0.113.99", now); d != t0.Add(time.Hour).Sub(now) {
		t.Fatalf("sixth request retry after %v", d)
	}
}

func TestEmailBombingFromManyIPs(t *testing.T) {
	s := openStore(t)
	sent := 0
	for i := range 50 {
		// 50 attempts spread over a day, each from a different IP.
		if allow(t, s, "victim@example.com", fmt.Sprintf("198.51.100.%d", i), t0.Add(time.Duration(i)*28*time.Minute)) == 0 {
			sent++
		}
	}
	if sent > 10 {
		t.Fatalf("%d codes sent to one address in a day, want at most 10", sent)
	}
}

func TestPerIPLimitAcrossAddresses(t *testing.T) {
	s := openStore(t)
	for i := range 5 {
		if d := allow(t, s, fmt.Sprintf("u%d@example.com", i), "203.0.113.7", t0); d != 0 {
			t.Fatalf("request %d limited", i+1)
		}
	}
	if d := allow(t, s, "u9@example.com", "203.0.113.7", t0.Add(time.Minute)); d != 59*time.Minute {
		t.Fatalf("sixth address from one IP: retry after %v", d)
	}
	if d := allow(t, s, "u9@example.com", "203.0.113.8", t0.Add(time.Minute)); d != 0 {
		t.Fatalf("another IP limited: %v", d)
	}
}

func TestPerIPLimitAcrossUTCMidnight(t *testing.T) {
	s := openStore(t)
	night := time.Date(2026, 12, 9, 23, 40, 0, 0, time.UTC)
	for i := range 5 {
		at := night.Add(time.Duration(i) * 4 * time.Minute)
		if d := allow(t, s, fmt.Sprintf("m%d@example.com", i), "203.0.113.9", at); d != 0 {
			t.Fatalf("request %d limited", i+1)
		}
	}
	after := time.Date(2026, 12, 10, 0, 5, 0, 0, time.UTC)
	if d := allow(t, s, "m9@example.com", "203.0.113.9", after); d != 35*time.Minute {
		t.Fatalf("sixth request at 00:05 UTC: retry after %v, want 35m0s", d)
	}
	if d := allow(t, s, "m9@example.com", "203.0.113.9", after.Add(time.Hour)); d != 0 {
		t.Fatalf("request once the window passed: retry after %v", d)
	}
	var hashes int
	if err := s.Writer.QueryRow(`SELECT COUNT(DISTINCT ip_hash) FROM ip_events`).Scan(&hashes); err != nil || hashes != 2 {
		t.Fatalf("one IP stored under %d hashes across two UTC days, want 2 (%v)", hashes, err)
	}
}

// Whatever the request times around 00:00 UTC, one IP never gets more than
// IPCodeLimit.Max requests accepted in any rolling window.
func TestPerIPLimitHoldsAcrossUTCMidnight(t *testing.T) {
	s := openStore(t)
	var run atomic.Int32
	rapid.Check(t, func(rt *rapid.T) {
		n := run.Add(1)
		ip := fmt.Sprintf("2001:db8::%x", n)
		midnight := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC).Add(time.Duration(n) * 72 * time.Hour)
		now := midnight.Add(-time.Duration(rapid.Int64Range(0, 2*3600).Draw(rt, "lead")) * time.Second)
		gaps := rapid.SliceOfN(rapid.Int64Range(0, 900), 1, 30).Draw(rt, "gaps")
		var accepted []time.Time
		for i, g := range gaps {
			now = now.Add(time.Duration(g) * time.Second)
			if allow(t, s, fmt.Sprintf("r%d-%d@example.com", n, i), ip, now) == 0 {
				accepted = append(accepted, now)
			}
		}
		if got := maxInWindow(accepted, IPCodeLimit.Window); got > IPCodeLimit.Max {
			rt.Fatalf("%d requests from one IP within %v, limit %d", got, IPCodeLimit.Window, IPCodeLimit.Max)
		}
	})
}

func TestIPsAreNeverStoredRaw(t *testing.T) {
	s := openStore(t)
	allow(t, s, "asha@example.com", "203.0.113.42", t0)
	var raw int
	if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM ip_events WHERE CAST(ip_hash AS TEXT) LIKE '%203.0.113%'`).Scan(&raw); err != nil || raw != 0 {
		t.Fatalf("raw ip stored: %d %v", raw, err)
	}
	if string(ipHash(testKeys, "203.0.113.42", t0)) == string(ipHash(testKeys, "203.0.113.42", t0.Add(24*time.Hour))) {
		t.Error("ip hash key does not rotate daily")
	}
	var emails int
	if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM auth_events WHERE CAST(email_hash AS TEXT) LIKE '%example%'`).Scan(&emails); err != nil || emails != 0 {
		t.Fatalf("raw email stored: %d %v", emails, err)
	}
}

func TestFailedVerificationCap(t *testing.T) {
	s := openStore(t)
	locked := func(now time.Time) bool {
		return inTx(t, s, func(tx *sql.Tx) (bool, error) {
			return VerifyLocked(context.Background(), tx, testKeys, "asha@example.com", now)
		})
	}
	for i := range 20 {
		if locked(t0.Add(time.Duration(i) * time.Minute)) {
			t.Fatalf("locked after %d failures", i)
		}
		inTx(t, s, func(tx *sql.Tx) (bool, error) {
			return true, RecordVerifyFailure(context.Background(), tx, testKeys, "asha@example.com", t0.Add(time.Duration(i)*time.Minute))
		})
	}
	if !locked(t0.Add(time.Hour)) {
		t.Fatal("not locked after 20 failures")
	}
	if !locked(t0.Add(24*time.Hour - time.Second)) {
		t.Fatal("unlocked before 24 hours after the first failure")
	}
	if locked(t0.Add(24 * time.Hour)) {
		t.Fatal("still locked 24 hours after the first failure")
	}
}

// Whatever the request times, the recorded events never exceed a limit in any window.
func TestLimitsHoldForAnyRequestTimes(t *testing.T) {
	s := openStore(t)
	var run atomic.Int32
	rapid.Check(t, func(rt *rapid.T) {
		email := fmt.Sprintf("p%d@example.com", run.Add(1))
		ip := fmt.Sprintf("192.0.2.%d", run.Load()%250)
		gaps := rapid.SliceOfN(rapid.Int64Range(0, 2*3600), 1, 40).Draw(rt, "gaps")
		now := t0.Add(time.Duration(run.Load()) * 48 * time.Hour) // runs don't share windows
		var accepted []time.Time
		for _, g := range gaps {
			now = now.Add(time.Duration(g) * time.Second)
			if allow(t, s, email, ip, now) == 0 {
				accepted = append(accepted, now)
			}
		}
		for _, l := range append(EmailCodeLimits, IPCodeLimit) {
			if n := maxInWindow(accepted, l.Window); n > l.Max {
				rt.Fatalf("%d events within %v, limit %d", n, l.Window, l.Max)
			}
		}
	})
}

func maxInWindow(ts []time.Time, w time.Duration) int {
	sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
	best := 0
	for i := range ts {
		n := 0
		for j := i; j < len(ts) && ts[j].Sub(ts[i]) < w; j++ {
			n++
		}
		best = max(best, n)
	}
	return best
}

func TestConcurrentRequestsCannotBeatTheCooldown(t *testing.T) {
	s := openStore(t)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			if allow(t, s, "race@example.com", fmt.Sprintf("192.0.2.%d", i), t0) == 0 {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("%d concurrent requests passed the 30 s cooldown, want 1", ok.Load())
	}
}
