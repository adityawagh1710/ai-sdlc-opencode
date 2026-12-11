package reminders

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/mail"
)

const (
	// KindReminder is the email_outbox.kind of reminder digests.
	KindReminder = "reminder"
	// DailyCap is the most reminder emails a user gets per IST day.
	DailyCap = 5
	// OverdueLimit is how late a reminder may still be sent; later ones are skipped.
	OverdueLimit = 24 * time.Hour
	jobName      = "reminders"
	lockTTL      = 10 * time.Minute
	deliverLimit = 500
	// carryOver is when capped reminders become due again on the next IST day.
	carryOver = 5 * time.Minute
)

// ErrJobRunning means another run holds the job lock.
var ErrJobRunning = errors.New("reminders: job already running")

// Options configure a run. Origin is APP_URL's origin, for links.
type Options struct {
	Origin string
	Keys   Keys
	Sender mail.Sender
	// beforeCommit simulates a crash in tests: an error aborts that user's transaction.
	beforeCommit func(userID int64) error
}

// Result counts what a run did.
type Result struct {
	Rescheduled int         `json:"rescheduled"`
	Suppressed  int         `json:"suppressed"`
	Skipped     int         `json:"skipped"`
	Digests     int         `json:"digests"`
	Reminders   int         `json:"reminders"`
	Deferred    int         `json:"deferred"`
	Mail        mail.Result `json:"mail"`
}

// Run is the hourly job: lock, recompute, suppress and skip, queue one digest
// per user in its own transaction, then deliver the outbox. A failing user is
// logged by id and skipped; the joined per-user errors are returned at the end.
// A cancelled context stops the loop before the next user.
func Run(ctx context.Context, w *sql.DB, o Options, now time.Time) (Result, error) {
	var res Result
	release, err := lock(ctx, w, now)
	if err != nil {
		return res, err
	}
	defer release()
	if res.Rescheduled, err = Recompute(ctx, w, now); err != nil {
		return res, err
	}
	if res.Suppressed, err = execCount(ctx, w, `UPDATE reminders SET state = 'suppressed' WHERE state = 'scheduled' AND due_at <= ?
		AND user_id IN (SELECT id FROM users WHERE reminder_emails_enabled = 0)`, fmtTime(now)); err != nil {
		return res, err
	}
	if res.Skipped, err = execCount(ctx, w, `UPDATE reminders SET state = 'skipped' WHERE state = 'scheduled' AND due_at < ?`,
		fmtTime(now.Add(-OverdueLimit))); err != nil {
		return res, err
	}
	users, err := dueUsers(ctx, w, now)
	if err != nil {
		return res, err
	}
	var userErrs []error
	for _, uid := range users {
		if ctx.Err() != nil {
			break
		}
		if err := sendUser(ctx, w, o, uid, now, &res); err != nil {
			slog.Error("reminders: digest for user failed", "user_id", uid, "err", err)
			userErrs = append(userErrs, fmt.Errorf("reminders: user %d: %w", uid, err))
		}
	}
	if o.Sender != nil {
		if res.Mail, err = mail.Deliver(ctx, w, o.Sender, now, deliverLimit); err != nil {
			return res, errors.Join(append(userErrs, err)...)
		}
	}
	return res, errors.Join(userErrs...)
}

// lock takes job_lock('reminders') unless a live holder has it, and returns its release.
func lock(ctx context.Context, w *sql.DB, now time.Time) (func(), error) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	holder := hex.EncodeToString(b)
	r, err := w.ExecContext(ctx, `INSERT INTO job_lock (name, holder, expires_at) VALUES (?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET holder = excluded.holder, expires_at = excluded.expires_at
		WHERE job_lock.expires_at <= ?`, jobName, holder, fmtTime(now.Add(lockTTL)), fmtTime(now))
	if err != nil {
		return nil, fmt.Errorf("reminders: lock: %w", err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil, ErrJobRunning
	}
	return func() {
		_, _ = w.ExecContext(context.WithoutCancel(ctx), `DELETE FROM job_lock WHERE name = ? AND holder = ?`, jobName, holder)
	}, nil
}

func execCount(ctx context.Context, w *sql.DB, q string, args ...any) (int, error) {
	r, err := w.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, fmt.Errorf("reminders: job: %w", err)
	}
	n, err := r.RowsAffected()
	return int(n), err
}

func dueUsers(ctx context.Context, w *sql.DB, now time.Time) ([]int64, error) {
	rows, err := w.QueryContext(ctx, `SELECT DISTINCT user_id FROM reminders WHERE state = 'scheduled' AND due_at <= ? ORDER BY user_id`, fmtTime(now))
	if err != nil {
		return nil, fmt.Errorf("reminders: due users: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reminders: due users: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type dueRow struct {
	id       int64
	targetAt string
	item     DueItem
}

// sendUser claims one user's due reminders and queues their digest in one
// transaction, or defers them to the next IST day when the cap is reached.
func sendUser(ctx context.Context, w *sql.DB, o Options, userID int64, now time.Time, res *Result) error {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("reminders: send begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var email string
	var name sql.NullString
	var createdAt string
	if err := tx.QueryRowContext(ctx, `SELECT email, display_name, created_at FROM users WHERE id = ?`, userID).Scan(&email, &name, &createdAt); err != nil {
		return fmt.Errorf("reminders: user: %w", err)
	}
	var sentToday int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM email_outbox WHERE user_id = ? AND kind = ? AND created_at >= ?`,
		userID, KindReminder, fmtTime(ist.Today(now).Start())).Scan(&sentToday); err != nil {
		return fmt.Errorf("reminders: cap: %w", err)
	}
	if sentToday >= DailyCap {
		next := ist.Today(now).AddDays(1).Start().Add(carryOver)
		r, err := tx.ExecContext(ctx, `UPDATE reminders SET due_at = ? WHERE user_id = ? AND state = 'scheduled' AND due_at <= ?`,
			fmtTime(next), userID, fmtTime(now))
		if err != nil {
			return fmt.Errorf("reminders: defer: %w", err)
		}
		n, _ := r.RowsAffected()
		res.Deferred += int(n)
		return commit(tx, o, userID)
	}
	due, err := loadDue(ctx, tx, userID, now)
	if err != nil {
		return err
	}
	items, err := claimDue(ctx, tx, due, now)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		m, err := Digest(email, name.String, items, o.Origin, UnsubscribeToken(o.Keys, userID, createdAt, now), now)
		if err != nil {
			return fmt.Errorf("reminders: digest: %w", err)
		}
		if err := mail.Enqueue(ctx, tx, m, KindReminder, userID, now); err != nil {
			return fmt.Errorf("reminders: enqueue: %w", err)
		}
	}
	if err := commit(tx, o, userID); err != nil {
		return err
	}
	if len(items) > 0 {
		res.Digests++
	}
	res.Reminders += len(due)
	return nil
}

func commit(tx *sql.Tx, o Options, userID int64) error {
	if o.beforeCommit != nil {
		if err := o.beforeCommit(userID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("reminders: send commit: %w", err)
	}
	return nil
}

func loadDue(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) ([]dueRow, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.title_id, m.target_at, m.note, m.note_old_at, t.name, t.season, COALESCE(rel.platform, '')
		FROM reminders m JOIN titles t ON t.id = m.title_id LEFT JOIN releases rel ON rel.id = m.target_release_id
		WHERE m.user_id = ? AND m.state = 'scheduled' AND m.due_at <= ? AND m.target_at IS NOT NULL ORDER BY m.target_at, m.title_id`,
		userID, fmtTime(now))
	if err != nil {
		return nil, fmt.Errorf("reminders: due: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []dueRow
	for rows.Next() {
		var d dueRow
		var note, old sql.NullString
		var season sql.NullInt64
		if err := rows.Scan(&d.id, &d.item.TitleID, &d.targetAt, &note, &old, &d.item.Name, &season, &d.item.Platform); err != nil {
			return nil, fmt.Errorf("reminders: due: %w", err)
		}
		d.item.TargetAt = parseTime(d.targetAt)
		d.item.Note = note.String
		if old.Valid {
			t := parseTime(old.String)
			d.item.OldAt = &t
		}
		if season.Valid {
			d.item.Season = &season.Int64
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// claimDue records each (reminder, target) in reminder_sends and marks it sent.
// A row already in the ledger was emailed before, so it's marked sent but left out.
// Several due offsets of one title appear once.
func claimDue(ctx context.Context, tx *sql.Tx, due []dueRow, now time.Time) ([]DueItem, error) {
	var items []DueItem
	seen := map[int64]int{}
	for _, d := range due {
		r, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO reminder_sends (reminder_id, target_at, sent_at) VALUES (?, ?, ?)`,
			d.id, d.targetAt, fmtTime(now))
		if err != nil {
			return nil, fmt.Errorf("reminders: ledger: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE reminders SET state = 'sent', sent_for_target_at = target_at, note = NULL, note_old_at = NULL
			WHERE id = ?`, d.id); err != nil {
			return nil, fmt.Errorf("reminders: mark sent: %w", err)
		}
		if n, _ := r.RowsAffected(); n == 0 {
			continue
		}
		if i, ok := seen[d.item.TitleID]; ok {
			if items[i].Note == "" {
				items[i].Note, items[i].OldAt = d.item.Note, d.item.OldAt
			}
			continue
		}
		seen[d.item.TitleID] = len(items)
		items = append(items, d.item)
	}
	return items, nil
}
