package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ott-tracker/internal/httpx"
)

var jobRoutes = []struct {
	name    string
	path    string
	handler http.HandlerFunc
}{
	{"maintenance", "/api/admin/maintenance", AdminMaintenance},
	{"reminders", "/api/admin/reminders", AdminReminders},
}

func jobCall(h http.HandlerFunc, path, token, addr string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, nil)
	r.RemoteAddr = addr + ":1"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

// unlimitJobs lifts the admin job rate limits for tests that aren't about them.
func unlimitJobs(t *testing.T) {
	t.Helper()
	oldMaint, oldRem := maintenanceLimits, reminderLimits
	maintenanceLimits = jobLimits{ok: httpx.NewLimiter(6000, 1000), bad: httpx.NewLimiter(6000, 1000)}
	reminderLimits = jobLimits{ok: httpx.NewLimiter(6000, 1000), bad: httpx.NewLimiter(6000, 1000)}
	t.Cleanup(func() { maintenanceLimits, reminderLimits = oldMaint, oldRem })
}

func jobGateEnv(t *testing.T) {
	t.Helper()
	setupAccounts(t)
	withEnv(t, map[string]string{
		"JOBS_TOKEN": jobsTok, "SYNC_TOKEN": syncTok, "AUTH_SECRET": strings.Repeat("s", 32), "APP_URL": testOrigin,
	})
}

func TestBadTokenFloodDoesNotBlockTheScheduler(t *testing.T) {
	for i, rt := range jobRoutes {
		t.Run(rt.name, func(t *testing.T) {
			jobGateEnv(t)
			addr := "10.9.0." + string(rune('1'+i))
			limited := 0
			for range 20 {
				w := jobCall(rt.handler, rt.path, "", addr)
				switch {
				case w.Code == http.StatusUnauthorized && errCode(t, w) == CodeUnauthorized:
				case w.Code == http.StatusTooManyRequests && errCode(t, w) == "rate_limited" && w.Header().Get("Retry-After") != "":
					limited++
				default:
					t.Fatalf("no-token call: %d %s", w.Code, w.Body)
				}
			}
			if limited == 0 {
				t.Error("a flood of no-token calls was never rate limited")
			}
			if w := jobCall(rt.handler, rt.path, jobsTok, addr); w.Code == http.StatusTooManyRequests {
				t.Fatalf("scheduler call rate limited after a bad-token flood: %s", w.Body)
			}
		})
	}
}

func TestValidTokenCallsAreLimitedPerRoute(t *testing.T) {
	jobGateEnv(t)
	const addr = "10.9.1.1"
	limited := false
	for range 10 {
		w := jobCall(AdminReminders, "/api/admin/reminders", jobsTok, addr)
		if w.Code == http.StatusTooManyRequests {
			if errCode(t, w) != "rate_limited" || w.Header().Get("Retry-After") == "" {
				t.Fatalf("429 without the envelope or Retry-After: %s %v", w.Body, w.Header())
			}
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("valid-token calls beyond the allowance were not rate limited")
	}
	if w := jobCall(AdminMaintenance, "/api/admin/maintenance", jobsTok, addr); w.Code != http.StatusOK {
		t.Fatalf("maintenance limited by the reminders route's budget: %d %s", w.Code, w.Body)
	}
}
