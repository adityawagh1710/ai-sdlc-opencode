package api

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func clockAt(t *testing.T, env, raw string, allowed clockRange) time.Time {
	t.Helper()
	withEnv(t, map[string]string{"NODE_ENV": env})
	r := httptest.NewRequest("POST", "/api/auth/request-code", nil)
	if raw != "" {
		r.Header.Set(ClockOffsetHeader, raw)
	}
	return testClock(r, allowed)
}

// In test mode the auth range takes whole seconds from 0 to 3600 forward; anything else keeps the real clock.
func TestAuthClockRange(t *testing.T) {
	setup(t)
	for raw, want := range map[string]time.Duration{
		"31": 31 * time.Second, "0": 0, "3600": time.Hour,
		"": 0, "-31": 0, "3601": 0, "86400": 0, "abc": 0, "1.5": 0, "99999999999": 0, "-99999999999": 0,
	} {
		if got := clockAt(t, "test", raw, authClockRange); !got.Equal(fixedNow.Add(want)) {
			t.Errorf("%q: %v, want %v", raw, got, fixedNow.Add(want))
		}
	}
}

// The reminders job keeps its range of 400 days either way.
func TestJobClockRange(t *testing.T) {
	setup(t)
	for raw, want := range map[string]time.Duration{
		"-34560000": -400 * 24 * time.Hour, "34560000": 400 * 24 * time.Hour, "-3600": -time.Hour,
		"34560001": 0, "-34560001": 0, "99999999999": 0,
	} {
		if got := clockAt(t, "test", raw, jobClockRange); !got.Equal(fixedNow.Add(want)) {
			t.Errorf("%q: %v, want %v", raw, got, fixedNow.Add(want))
		}
	}
}

// Outside test mode the header never moves the clock, and the ignored header is logged with its path.
func TestClockIgnoredOutsideTestMode(t *testing.T) {
	setup(t)
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	for _, env := range []string{"production", "development", ""} {
		if got := clockAt(t, env, "31", authClockRange); !got.Equal(fixedNow) {
			t.Errorf("NODE_ENV=%q: %v", env, got)
		}
	}
	if out := logs.String(); strings.Count(out, "clock offset header ignored outside test mode") != 3 || !strings.Contains(out, "/api/auth/request-code") {
		t.Fatalf("log %q", out)
	}
}
