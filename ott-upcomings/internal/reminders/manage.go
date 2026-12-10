package reminders

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/watchlist"
)

// MaxTitles caps how many titles one user has reminders on.
const MaxTitles = 50

// ErrLimitReached means the user already has reminders on MaxTitles titles.
var ErrLimitReached = errors.New("reminders: limit reached")

const timeLayout = "2006-01-02T15:04:05Z"

func fmtTime(t time.Time) string { return t.UTC().Format(timeLayout) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(timeLayout, s)
	return t
}

// querier is satisfied by *sql.DB and *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// scanAll runs a query and scans every row with scan, closing the rows.
func scanAll[T any](ctx context.Context, q querier, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// loadReleases reads the scheduler's view of a title's releases.
func loadReleases(ctx context.Context, q querier, titleID int64) ([]Release, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, platform, release_at, date_precision, status FROM releases WHERE title_id = ?`, titleID)
	if err != nil {
		return nil, fmt.Errorf("reminders: releases: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Release
	for rows.Next() {
		var r Release
		var atStr *string
		var status string
		if err := rows.Scan(&r.ID, &r.Platform, &atStr, &r.Precision, &status); err != nil {
			return nil, fmt.Errorf("reminders: releases: %w", err)
		}
		if atStr != nil {
			t := parseTime(*atStr)
			r.At = &t
		}
		r.Stale = status == "stale"
		out = append(out, r)
	}
	return out, rows.Err()
}

// preferredPlatform is the user's preferred platform for the title, or "".
func preferredPlatform(ctx context.Context, q querier, userID, titleID int64) (string, error) {
	var p sql.NullString
	err := q.QueryRowContext(ctx, `SELECT preferred_platform FROM title_preferences WHERE user_id = ? AND title_id = ?`, userID, titleID).Scan(&p)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("reminders: preferred: %w", err)
	}
	return p.String, nil
}

// plan is a reminder's computed schedule.
type plan struct {
	target Target
	hasTgt bool
	state  string
	dueAt  time.Time
}

// planFor computes a fresh reminder's state: scheduled, skipped (due already
// past), waiting or paused.
func planFor(rels []Release, preferred string, l Lead, now time.Time) plan {
	tg, state, ok := PickTarget(rels, preferred, now)
	if !ok {
		return plan{state: state}
	}
	p := plan{target: tg, hasTgt: true, state: StateScheduled, dueAt: DueAt(tg.At, l)}
	if !p.dueAt.After(now) {
		p.state = StateSkipped
	}
	return p
}

func nullTime(p plan) (any, any, any) {
	if !p.hasTgt {
		return nil, nil, nil
	}
	return p.target.ReleaseID, fmtTime(p.target.At), fmtTime(p.dueAt)
}

// Set replaces the title's reminder set with leads, first adding the title to
// the default list when it is on none of the user's lists. Leads already set
// keep their state; new ones are planned.
func Set(ctx context.Context, w *sql.DB, userID, titleID int64, leads []Lead, now time.Time) error {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("reminders: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := ensureListed(ctx, tx, userID, titleID, now); err != nil {
		return err
	}
	var others int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT title_id) FROM reminders WHERE user_id = ? AND title_id <> ?`,
		userID, titleID).Scan(&others); err != nil {
		return fmt.Errorf("reminders: count: %w", err)
	}
	if others >= MaxTitles {
		return ErrLimitReached
	}
	have, err := scanAll(ctx, tx, func(rows *sql.Rows) (Lead, error) {
		var l Lead
		return l, rows.Scan(&l)
	}, `SELECT lead FROM reminders WHERE user_id = ? AND title_id = ?`, userID, titleID)
	if err != nil {
		return fmt.Errorf("reminders: existing: %w", err)
	}
	existing := map[Lead]bool{}
	for _, l := range have {
		existing[l] = true
	}
	for l := range existing {
		if !slices.Contains(leads, l) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM reminders WHERE user_id = ? AND title_id = ? AND lead = ?`, userID, titleID, l); err != nil {
				return fmt.Errorf("reminders: delete: %w", err)
			}
		}
	}
	rels, err := loadReleases(ctx, tx, titleID)
	if err != nil {
		return err
	}
	preferred, err := preferredPlatform(ctx, tx, userID, titleID)
	if err != nil {
		return err
	}
	for _, l := range leads {
		if existing[l] {
			continue
		}
		p := planFor(rels, preferred, l, now)
		rid, tat, due := nullTime(p)
		if _, err := tx.ExecContext(ctx, `INSERT INTO reminders (user_id, title_id, lead, target_release_id, target_at, due_at, state, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, userID, titleID, l, rid, tat, due, p.state, fmtTime(now)); err != nil {
			return fmt.Errorf("reminders: insert: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("reminders: commit: %w", err)
	}
	return nil
}

// Clear removes the title's reminders; the watchlist entry stays.
func Clear(ctx context.Context, w *sql.DB, userID, titleID int64) error {
	if _, err := w.ExecContext(ctx, `DELETE FROM reminders WHERE user_id = ? AND title_id = ?`, userID, titleID); err != nil {
		return fmt.Errorf("reminders: clear: %w", err)
	}
	return nil
}

// Offset is one reminder as the API shows it.
type Offset struct {
	Offset   Lead    `json:"offset"`
	State    string  `json:"state"`
	DueAt    *string `json:"due_at"`
	DueAtIST *string `json:"due_at_ist"`
	Platform *string `json:"platform"`
}

// TitleReminders groups a title's reminders.
type TitleReminders struct {
	TitleID int64    `json:"title_id"`
	Name    string   `json:"name"`
	Season  *int64   `json:"season"`
	Offsets []Offset `json:"offsets"`
}

// istLabel formats a UTC instant as "18 Dec 2026, 09:00 IST".
func istLabel(t time.Time) string { return t.In(ist.Location).Format("2 Jan 2006, 15:04") + " IST" }

// List returns the user's reminders grouped per title, optionally for one title only.
func List(ctx context.Context, r *sql.DB, userID, onlyTitle int64) ([]TitleReminders, error) {
	rows, err := r.QueryContext(ctx, `SELECT m.title_id, t.name, t.season, m.lead, m.state, m.due_at, rel.platform
		FROM reminders m JOIN titles t ON t.id = m.title_id LEFT JOIN releases rel ON rel.id = m.target_release_id
		WHERE m.user_id = ? AND (? = 0 OR m.title_id = ?)
		ORDER BY t.name, m.title_id, CASE m.lead WHEN '1w' THEN 0 WHEN '1d' THEN 1 ELSE 2 END`, userID, onlyTitle, onlyTitle)
	if err != nil {
		return nil, fmt.Errorf("reminders: list: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []TitleReminders{}
	for rows.Next() {
		var tr TitleReminders
		var o Offset
		if err := rows.Scan(&tr.TitleID, &tr.Name, &tr.Season, &o.Offset, &o.State, &o.DueAt, &o.Platform); err != nil {
			return nil, fmt.Errorf("reminders: list: %w", err)
		}
		if o.DueAt != nil && (o.State == StateScheduled) {
			label := istLabel(parseTime(*o.DueAt))
			o.DueAtIST = &label
		}
		if n := len(out); n > 0 && out[n-1].TitleID == tr.TitleID {
			out[n-1].Offsets = append(out[n-1].Offsets, o)
			continue
		}
		tr.Offsets = []Offset{o}
		out = append(out, tr)
	}
	return out, rows.Err()
}

// ensureListed adds the title to the default list unless it is already on one of the user's lists.
func ensureListed(ctx context.Context, tx *sql.Tx, userID, titleID int64, now time.Time) error {
	on, err := watchlist.OnAnyList(ctx, tx, userID, titleID)
	if err != nil || on {
		return err
	}
	_, err = watchlist.AddTx(ctx, tx, userID, titleID, nil, now)
	return err
}
