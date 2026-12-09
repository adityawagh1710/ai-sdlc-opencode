// Package maintenance runs the hourly retention clean-up and outbox retries
// (specs/account-privacy "Retention clean-up").
package maintenance

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/mail"
)

// Batch bounds each purge per table per run, so one run never holds the writer for long.
const Batch = 500

// Retention periods.
const (
	PendingAccountAge = 7 * 24 * time.Hour
	ExpiredCodeGrace  = 24 * time.Hour
	OutboxAge         = 7 * 24 * time.Hour
	// Rate-limit events outlive their longest window (24 h) by nothing.
	EventAge = 24 * time.Hour
)

const timeLayout = "2006-01-02T15:04:05Z"

// Result counts rows removed and emails handled by one run.
type Result struct {
	PendingAccounts int         `json:"pending_accounts"`
	Codes           int         `json:"codes"`
	Sessions        int         `json:"sessions"`
	Outbox          int         `json:"outbox"`
	Events          int         `json:"rate_limit_events"`
	Emails          mail.Result `json:"emails"`
}

// Run performs every purge, then retries due outbox rows when sender is non-nil.
func Run(ctx context.Context, w *sql.DB, sender mail.Sender, now time.Time) (Result, error) {
	ts := func(d time.Duration) string { return now.Add(-d).UTC().Format(timeLayout) }
	var res Result
	var err error
	if res.PendingAccounts, err = purgePending(ctx, w, ts(PendingAccountAge)); err != nil {
		return res, err
	}
	steps := []struct {
		n *int
		q string
		a []any
	}{
		{&res.Codes, `DELETE FROM login_codes WHERE rowid IN (SELECT rowid FROM login_codes WHERE expires_at < ? LIMIT ?)`, []any{ts(ExpiredCodeGrace)}},
		{&res.Sessions, `DELETE FROM sessions WHERE id IN (SELECT id FROM sessions WHERE expires_at <= ? OR last_seen_at <= ? LIMIT ?)`,
			[]any{ts(0), ts(auth.SessionIdle)}},
		{&res.Outbox, `DELETE FROM email_outbox WHERE id IN (SELECT id FROM email_outbox WHERE status IN ('sent', 'failed') AND created_at < ? LIMIT ?)`,
			[]any{ts(OutboxAge)}},
		{&res.Events, `DELETE FROM auth_events WHERE id IN (SELECT id FROM auth_events WHERE at <= ? LIMIT ?)`, []any{ts(EventAge)}},
	}
	for _, st := range steps {
		n, err := exec(ctx, w, st.q, append(st.a, Batch)...)
		if err != nil {
			return res, err
		}
		*st.n += n
	}
	n, err := exec(ctx, w, `DELETE FROM ip_events WHERE id IN (SELECT id FROM ip_events WHERE at <= ? LIMIT ?)`, ts(EventAge), Batch)
	if err != nil {
		return res, err
	}
	res.Events += n
	if sender != nil {
		if res.Emails, err = mail.Deliver(ctx, w, sender, now, Batch); err != nil {
			return res, err
		}
	}
	return res, nil
}

// purgePending deletes unverified accounts older than cutoff and their codes,
// in one transaction (users cascade to sessions and linked outbox rows).
func purgePending(ctx context.Context, w *sql.DB, cutoff string) (int, error) {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("maintenance: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	const old = `SELECT id FROM users WHERE status = 'pending' AND created_at < ? ORDER BY id LIMIT ?`
	if _, err := tx.ExecContext(ctx, `DELETE FROM login_codes WHERE email IN (SELECT email FROM users WHERE id IN (`+old+`))`, cutoff, Batch); err != nil {
		return 0, fmt.Errorf("maintenance: purge pending codes: %w", err)
	}
	r, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id IN (`+old+`)`, cutoff, Batch)
	if err != nil {
		return 0, fmt.Errorf("maintenance: purge pending accounts: %w", err)
	}
	n, _ := r.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("maintenance: commit: %w", err)
	}
	return int(n), nil
}

func exec(ctx context.Context, w *sql.DB, q string, args ...any) (int, error) {
	r, err := w.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, fmt.Errorf("maintenance: purge: %w", err)
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}
