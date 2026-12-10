package api

import (
	"net/http"

	"ott-tracker/internal/config"
	"ott-tracker/internal/httpx"
)

// jobLimits are one admin job route's per-client buckets: ok for calls with
// the jobs token, bad for calls without it, so guessing can't use up the
// scheduler's allowance.
type jobLimits struct{ ok, bad *httpx.Limiter }

func newJobLimits() jobLimits {
	return jobLimits{ok: httpx.NewLimiter(10, 5), bad: httpx.NewLimiter(10, 5)}
}

var (
	maintenanceLimits = newJobLimits()
	reminderLimits    = newJobLimits()
)

// jobGate admits a bearer JOBS_TOKEN call to an admin job route and writes
// the error response otherwise. The token is checked before any rate limit
// is charged; a missing or wrong token is charged to the bad bucket and gets
// 401, or 429 once that bucket is empty.
func jobGate(w http.ResponseWriter, r *http.Request, l jobLimits, disabled string) bool {
	if !httpx.CheckRequest(w, r) {
		return false
	}
	token := config.JobsToken(getenv)
	if token == "" {
		httpx.Error(w, http.StatusServiceUnavailable, CodeJobsDisabled, disabled)
		return false
	}
	client := httpx.ClientIP(r, trusted())
	if !authorized(r, token) {
		if httpx.RateLimitKey(w, l.bad, client, now()) {
			httpx.Error(w, http.StatusUnauthorized, CodeUnauthorized, "A valid bearer token is required.")
		}
		return false
	}
	return httpx.RateLimitKey(w, l.ok, client, now())
}
