package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/config"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/reminders"
)

const (
	// CodeJobRunning is returned while another reminder job holds the lock.
	CodeJobRunning = "job_running"
	// CodeInvalidToken is returned for a malformed or tampered unsubscribe token.
	CodeInvalidToken = "invalid_token"
	// ClockOffsetHeader shifts the job's clock by whole seconds, only with NODE_ENV=test.
	ClockOffsetHeader = "X-Test-Clock-Offset"
	maxClockOffset    = 400 * 24 * time.Hour
)

// unsubscribeLimiter caps unsubscribe posts per client IP; the token is the credential.
var unsubscribeLimiter = httpx.NewLimiter(20, 10)

// jobClock is now(), shifted by the test clock offset header when NODE_ENV=test.
// Outside test mode the header is ignored and logged.
func jobClock(r *http.Request) time.Time {
	t := now()
	raw := r.Header.Get(ClockOffsetHeader)
	if raw == "" {
		return t
	}
	if getenv("NODE_ENV") != "test" {
		slog.Warn("api: clock offset header ignored outside test mode", "path", r.URL.Path)
		return t
	}
	secs, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || time.Duration(secs)*time.Second > maxClockOffset || time.Duration(-secs)*time.Second > maxClockOffset {
		return t
	}
	return t.Add(time.Duration(secs) * time.Second)
}

// AdminReminders handles POST /api/admin/reminders, the hourly reminder job.
// Like maintenance it authenticates with the bearer JOBS_TOKEN only.
func AdminReminders(w http.ResponseWriter, r *http.Request) {
	if !httpx.CheckRequest(w, r) || !httpx.RateLimit(w, r, jobsLimiter, trusted(), now()) {
		return
	}
	token := config.JobsToken(getenv)
	if token == "" {
		httpx.Error(w, http.StatusServiceUnavailable, CodeJobsDisabled, "Reminders are disabled: JOBS_TOKEN is not configured.")
		return
	}
	if !authorized(r, token) {
		httpx.Error(w, http.StatusUnauthorized, CodeUnauthorized, "A valid bearer token is required.")
		return
	}
	if !auth.CheckJSONBody(w, r) {
		return
	}
	c, err := config.LoadAuth(getenv)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, CodeAuthDisabled, "Reminders are unavailable.")
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	opts := reminders.Options{
		Origin: c.AppOrigin, Keys: reminders.Keys{Current: c.Secret, Previous: c.PreviousSecret}, Sender: newSender(c),
	}
	res, err := reminders.Run(r.Context(), store.Writer, opts, jobClock(r))
	if errors.Is(err, reminders.ErrJobRunning) {
		httpx.Error(w, http.StatusConflict, CodeJobRunning, "The reminder job is already running.")
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

// unsubscribeToken reads ?t= (one-click from mail clients, form body
// List-Unsubscribe=One-Click) or a JSON {"token"} from the confirmation page.
func unsubscribeToken(r *http.Request) (string, bool) {
	if t := r.URL.Query().Get("t"); t != "" {
		return t, true
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		return "", false
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Token == "" {
		return "", false
	}
	return body.Token, true
}

// PostUnsubscribe handles POST /api/reminders/unsubscribe. The signed token is
// the credential, so there's no session or Origin check. It's idempotent.
func PostUnsubscribe(w http.ResponseWriter, r *http.Request) {
	if !httpx.CheckRequest(w, r) || !httpx.RateLimit(w, r, unsubscribeLimiter, trusted(), now()) {
		return
	}
	auth.Private(w)
	c, ok := authConfig(w)
	if !ok {
		return
	}
	token, ok := unsubscribeToken(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, CodeInvalidToken, "This unsubscribe link is not valid.")
		return
	}
	store, err := storeFn()
	if err != nil {
		unavailable(w)
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	userID, err := reminders.VerifyUnsubscribe(reminders.Keys{Current: c.Secret, Previous: c.PreviousSecret}, token,
		func(id int64) (string, error) {
			var created string
			err := store.Reader.QueryRowContext(ctx, `SELECT created_at FROM users WHERE id = ?`, id).Scan(&created)
			return created, err
		})
	if errors.Is(err, reminders.ErrInvalidToken) {
		httpx.Error(w, http.StatusBadRequest, CodeInvalidToken, "This unsubscribe link is not valid.")
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if _, err := store.Writer.ExecContext(ctx, `UPDATE users SET reminder_emails_enabled = 0 WHERE id = ?`, userID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "unsubscribed"})
}
