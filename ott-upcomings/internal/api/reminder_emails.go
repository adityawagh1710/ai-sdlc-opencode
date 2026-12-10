package api

import (
	"net/http"

	"ott-tracker/internal/httpx"
)

type reminderEmails struct {
	Enabled *bool `json:"enabled"`
}

// GetReminderEmails handles GET /api/me/reminder-emails.
func GetReminderEmails(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	var on bool
	if err := store.Reader.QueryRowContext(ctx, `SELECT reminder_emails_enabled FROM users WHERE id = ?`, s.UserID).Scan(&on); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, reminderEmails{Enabled: &on})
}

// PutReminderEmails handles PUT /api/me/reminder-emails {enabled}; it is how
// a user turns reminder emails back on after unsubscribing.
func PutReminderEmails(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	var body reminderEmails
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Enabled == nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "Send enabled as true or false.")
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if _, err := store.Writer.ExecContext(ctx, `UPDATE users SET reminder_emails_enabled = ? WHERE id = ?`, *body.Enabled, s.UserID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, body)
}
