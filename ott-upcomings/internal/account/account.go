// Package account implements the signed-in user's profile, data export and
// account deletion (specs/account-privacy).
package account

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"ott-tracker/internal/auth"
)

const timeLayout = "2006-01-02T15:04:05Z"

// UpdateDisplayName validates name like sign-up does ("" clears it) and returns the new profile.
func UpdateDisplayName(ctx context.Context, w *sql.DB, userID int64, raw string) (auth.Profile, error) {
	name, err := auth.NormalizeDisplayName(raw)
	if err != nil {
		return auth.Profile{}, err
	}
	var dn any
	if name != "" {
		dn = name
	}
	if _, err := w.ExecContext(ctx, `UPDATE users SET display_name = ? WHERE id = ?`, dn, userID); err != nil {
		return auth.Profile{}, fmt.Errorf("account: update display name: %w", err)
	}
	return auth.LoadProfile(ctx, w, userID)
}

// Export is everything held about one user. It never includes token or code
// hashes, or email bodies (which contain codes).
type Export struct {
	ExportedAt time.Time        `json:"exported_at"`
	Profile    auth.Profile     `json:"profile"`
	Consent    Consent          `json:"consent"`
	Sessions   []ExportSession  `json:"sessions"`
	Emails     []ExportEmail    `json:"queued_emails"`
	Lists      []ExportList     `json:"lists"`
	Reminders  []ExportReminder `json:"reminders"`
	Platforms  []string         `json:"platforms"`
	// ReminderEmails is whether reminder emails are on.
	ReminderEmails bool `json:"reminder_emails_enabled"`
}

// ExportList is one of the user's watchlists with its entries.
type ExportList struct {
	Name      string        `json:"name"`
	IsDefault bool          `json:"is_default"`
	CreatedAt string        `json:"created_at"`
	Items     []ExportWatch `json:"items"`
}

// ExportWatch is one watchlist entry.
type ExportWatch struct {
	TitleID           int64   `json:"title_id"`
	Title             string  `json:"title"`
	PreferredPlatform *string `json:"preferred_platform"`
	AddedAt           string  `json:"added_at"`
}

// ExportReminder is one reminder (offset is release_day, 1d or 1w).
type ExportReminder struct {
	TitleID int64   `json:"title_id"`
	Offset  string  `json:"offset"`
	State   string  `json:"state"`
	DueAt   *string `json:"due_at"`
}

// Consent is when and to which privacy notice version the user agreed.
type Consent struct {
	At            time.Time `json:"at"`
	NoticeVersion string    `json:"notice_version"`
}

// ExportSession is a session without its token hash.
type ExportSession struct {
	CreatedAt   string `json:"created_at"`
	LastSeenAt  string `json:"last_seen_at"`
	ExpiresAt   string `json:"expires_at"`
	DeviceLabel string `json:"device_label"`
}

// ExportEmail describes a queued or recently sent email, without its body.
type ExportEmail struct {
	Kind      string `json:"kind"`
	Subject   string `json:"subject"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// BuildExport assembles userID's data from the reader.
func BuildExport(ctx context.Context, r *sql.DB, userID int64, now time.Time) (Export, error) {
	p, err := auth.LoadProfile(ctx, r, userID)
	if err != nil {
		return Export{}, err
	}
	e := Export{ExportedAt: now.UTC().Truncate(time.Second), Profile: p, Sessions: []ExportSession{}, Emails: []ExportEmail{},
		Lists: []ExportList{}, Reminders: []ExportReminder{}, Platforms: []string{}}
	var consentAt string
	if err := r.QueryRowContext(ctx, `SELECT consent_at, notice_version, reminder_emails_enabled FROM users WHERE id = ?`, userID).
		Scan(&consentAt, &e.Consent.NoticeVersion, &e.ReminderEmails); err != nil {
		return Export{}, fmt.Errorf("account: export consent: %w", err)
	}
	e.Consent.At, _ = time.Parse(timeLayout, consentAt)
	if e.Sessions, err = collect(ctx, r, `SELECT created_at, last_seen_at, expires_at, device_label FROM sessions WHERE user_id = ? ORDER BY id`,
		func(rows *sql.Rows, s *ExportSession) error {
			return rows.Scan(&s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.DeviceLabel)
		}, userID); err != nil {
		return Export{}, err
	}
	if e.Emails, err = collect(ctx, r, `SELECT kind, subject, status, created_at FROM email_outbox
		WHERE user_id = ? OR to_email = ? ORDER BY id`, func(rows *sql.Rows, m *ExportEmail) error {
		return rows.Scan(&m.Kind, &m.Subject, &m.Status, &m.CreatedAt)
	}, userID, p.Email); err != nil {
		return Export{}, err
	}
	if e.Lists, err = exportLists(ctx, r, userID); err != nil {
		return Export{}, err
	}
	if e.Reminders, err = collect(ctx, r, `SELECT title_id, lead, state, due_at FROM reminders WHERE user_id = ? ORDER BY title_id, lead`,
		func(rows *sql.Rows, x *ExportReminder) error {
			return rows.Scan(&x.TitleID, &x.Offset, &x.State, &x.DueAt)
		}, userID); err != nil {
		return Export{}, err
	}
	if e.Platforms, err = collect(ctx, r, `SELECT platform FROM user_platforms WHERE user_id = ? ORDER BY platform`,
		func(rows *sql.Rows, x *string) error { return rows.Scan(x) }, userID); err != nil {
		return Export{}, err
	}
	return e, nil
}

func collect[T any](ctx context.Context, r *sql.DB, q string, scan func(*sql.Rows, *T) error, args ...any) ([]T, error) {
	rows, err := r.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("account: export: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []T{}
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, fmt.Errorf("account: export: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("account: export: %w", err)
	}
	return out, nil
}

// Delete removes the user and everything linked to them in one transaction:
// the users row (cascading to sessions, watchlist, reminders and linked
// outbox rows), plus login codes, rate-limit events and outbox rows found by
// email or email hash.
func Delete(ctx context.Context, w *sql.DB, k auth.Keys, userID int64) error {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("account: begin delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var email string
	if err := tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, userID).Scan(&email); err != nil {
		return fmt.Errorf("account: delete: %w", err)
	}
	for _, st := range []struct {
		q   string
		arg any
	}{
		{`DELETE FROM users WHERE id = ?`, userID},
		{`DELETE FROM login_codes WHERE email = ?`, email},
		{`DELETE FROM email_outbox WHERE to_email = ?`, email},
		{`DELETE FROM auth_events WHERE email_hash = ?`, auth.EmailHash(k, email)},
	} {
		if _, err := tx.ExecContext(ctx, st.q, st.arg); err != nil {
			return fmt.Errorf("account: delete: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("account: commit delete: %w", err)
	}
	return nil
}

// exportLists returns the user's lists, default first, each with its entries
// and the user's preferred platform for each title.
func exportLists(ctx context.Context, r *sql.DB, userID int64) ([]ExportList, error) {
	type row struct {
		listID int64
		list   ExportList
		item   *ExportWatch
	}
	rows, err := collect(ctx, r, `SELECT l.id, l.name, l.is_default, l.created_at, i.title_id, t.name, p.preferred_platform, i.added_at
		FROM watchlists l
		LEFT JOIN watchlist_items i ON i.list_id = l.id
		LEFT JOIN titles t ON t.id = i.title_id
		LEFT JOIN title_preferences p ON p.user_id = l.user_id AND p.title_id = i.title_id
		WHERE l.user_id = ? ORDER BY l.is_default DESC, l.created_at, l.id, i.added_at, i.title_id`,
		func(rows *sql.Rows, x *row) error {
			var titleID sql.NullInt64
			var title, added sql.NullString
			var preferred *string
			if err := rows.Scan(&x.listID, &x.list.Name, &x.list.IsDefault, &x.list.CreatedAt, &titleID, &title, &preferred, &added); err != nil {
				return err
			}
			if titleID.Valid {
				x.item = &ExportWatch{TitleID: titleID.Int64, Title: title.String, PreferredPlatform: preferred, AddedAt: added.String}
			}
			return nil
		}, userID)
	if err != nil {
		return nil, err
	}
	out := []ExportList{}
	var last int64
	for _, x := range rows {
		if len(out) == 0 || x.listID != last {
			x.list.Items = []ExportWatch{}
			out = append(out, x.list)
			last = x.listID
		}
		if x.item != nil {
			out[len(out)-1].Items = append(out[len(out)-1].Items, *x.item)
		}
	}
	return out, nil
}
