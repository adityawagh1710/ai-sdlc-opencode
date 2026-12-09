package api

import (
	"net/http"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/config"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/mail"
	"ott-tracker/internal/maintenance"
)

// CodeJobsDisabled is returned while JOBS_TOKEN is unset or shorter than 32 characters.
const CodeJobsDisabled = "jobs_disabled"

// jobsLimiter caps admin job calls per client; the token is the real gate.
var jobsLimiter = httpx.NewLimiter(10, 5)

// AdminMaintenance handles POST /api/admin/maintenance. It authenticates with
// its own bearer JOBS_TOKEN (never SYNC_TOKEN), so it skips the Origin check.
func AdminMaintenance(w http.ResponseWriter, r *http.Request) {
	if !httpx.CheckRequest(w, r) || !httpx.RateLimit(w, r, jobsLimiter, trusted(), now()) {
		return
	}
	token := config.JobsToken(getenv)
	if token == "" {
		httpx.Error(w, http.StatusServiceUnavailable, CodeJobsDisabled, "Maintenance is disabled: JOBS_TOKEN is not configured.")
		return
	}
	if !authorized(r, token) {
		httpx.Error(w, http.StatusUnauthorized, CodeUnauthorized, "A valid bearer token is required.")
		return
	}
	if !auth.CheckJSONBody(w, r) {
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	// Without a usable auth config no email was ever queued, so only purges run.
	var sender mail.Sender
	if c, err := config.LoadAuth(getenv); err == nil {
		sender = newSender(c)
	}
	res, err := maintenance.Run(r.Context(), store.Writer, sender, now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	// The daily snapshot rides on the hourly job; it runs once per IST day.
	b, err := maintenance.Backup(r.Context(), store.Writer, maintenance.BackupDir(store.Path), now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, maintenanceResponse{Result: res, Backup: b})
}

type maintenanceResponse struct {
	maintenance.Result
	Backup maintenance.BackupResult `json:"backup"`
}
