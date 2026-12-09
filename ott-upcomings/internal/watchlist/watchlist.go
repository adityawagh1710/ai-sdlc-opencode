// Package watchlist stores the titles a signed-in user follows
// (specs/watchlist). Writes run in one transaction so the size cap holds under
// concurrent requests.
package watchlist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"ott-tracker/internal/ist"
	"time"

	"ott-tracker/internal/releases"
)

// MaxEntries is the per-user watchlist cap.
const MaxEntries = 500

var (
	// ErrTitleNotFound means the title id does not exist.
	ErrTitleNotFound = errors.New("watchlist: title not found")
	// ErrPlatformNotOffered means the preferred platform has no release of the title.
	ErrPlatformNotOffered = errors.New("watchlist: platform not offered for title")
	// ErrLimitReached means the watchlist already holds MaxEntries titles.
	ErrLimitReached = errors.New("watchlist: limit reached")
)

const timeLayout = "2006-01-02T15:04:05Z"

// Entry is one watchlisted title.
type Entry struct {
	TitleID           int64                  `json:"title_id"`
	PreferredPlatform *string                `json:"preferred_platform"`
	AddedAt           string                 `json:"added_at"`
	Title             *releases.TitleSummary `json:"title"`
}

// Add puts titleID on userID's watchlist, or updates its preferred platform
// when it is already there. preferred nil or "" means any platform.
func Add(ctx context.Context, w *sql.DB, userID, titleID int64, preferred *string, now time.Time) (Entry, error) {
	if preferred != nil && *preferred == "" {
		preferred = nil
	}
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, fmt.Errorf("watchlist: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	e, err := AddTx(ctx, tx, userID, titleID, preferred, now)
	if err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, fmt.Errorf("watchlist: commit: %w", err)
	}
	return e, nil
}

// AddTx is Add inside the caller's transaction (reminders add titles too).
// An existing entry keeps its preferred platform unless preferred is set.
func AddTx(ctx context.Context, tx *sql.Tx, userID, titleID int64, preferred *string, now time.Time) (Entry, error) {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM titles WHERE id = ?`, titleID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrTitleNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("watchlist: title: %w", err)
	}
	if preferred != nil {
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM releases WHERE title_id = ? AND platform = ?`, titleID, *preferred).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return Entry{}, ErrPlatformNotOffered
		}
		if err != nil {
			return Entry{}, fmt.Errorf("watchlist: platform: %w", err)
		}
	}
	e := Entry{TitleID: titleID}
	err = tx.QueryRowContext(ctx, `SELECT preferred_platform, added_at FROM watchlist WHERE user_id = ? AND title_id = ?`,
		userID, titleID).Scan(&e.PreferredPlatform, &e.AddedAt)
	switch {
	case err == nil:
		if preferred != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE watchlist SET preferred_platform = ? WHERE user_id = ? AND title_id = ?`,
				*preferred, userID, titleID); err != nil {
				return Entry{}, fmt.Errorf("watchlist: update: %w", err)
			}
			e.PreferredPlatform = preferred
		}
		return e, nil
	case !errors.Is(err, sql.ErrNoRows):
		return Entry{}, fmt.Errorf("watchlist: read: %w", err)
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watchlist WHERE user_id = ?`, userID).Scan(&n); err != nil {
		return Entry{}, fmt.Errorf("watchlist: count: %w", err)
	}
	if n >= MaxEntries {
		return Entry{}, ErrLimitReached
	}
	e.AddedAt, e.PreferredPlatform = now.UTC().Format(timeLayout), preferred
	if _, err := tx.ExecContext(ctx, `INSERT INTO watchlist (user_id, title_id, preferred_platform, added_at) VALUES (?, ?, ?, ?)`,
		userID, titleID, preferred, e.AddedAt); err != nil {
		return Entry{}, fmt.Errorf("watchlist: insert: %w", err)
	}
	return e, nil
}

// Remove deletes the entry and the title's reminders. It reports whether an entry existed.
func Remove(ctx context.Context, w *sql.DB, userID, titleID int64) (bool, error) {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("watchlist: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM reminders WHERE user_id = ? AND title_id = ?`, userID, titleID); err != nil {
		return false, fmt.Errorf("watchlist: remove reminders: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM watchlist WHERE user_id = ? AND title_id = ?`, userID, titleID)
	if err != nil {
		return false, fmt.Errorf("watchlist: remove: %w", err)
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("watchlist: commit: %w", err)
	}
	return n > 0, nil
}

// IDs returns the watchlisted title ids, newest first.
func IDs(ctx context.Context, r *sql.DB, userID int64) ([]int64, error) {
	rows, err := r.QueryContext(ctx, `SELECT title_id FROM watchlist WHERE user_id = ? ORDER BY added_at DESC, title_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("watchlist: ids: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("watchlist: ids: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func loadEntries(ctx context.Context, r *sql.DB, userID int64) ([]Entry, error) {
	rows, err := r.QueryContext(ctx, `SELECT title_id, preferred_platform, added_at FROM watchlist
		WHERE user_id = ? ORDER BY added_at DESC, title_id`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	entries := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.TitleID, &e.PreferredPlatform, &e.AddedAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// List returns the entries, newest first, each with its title summary.
func List(ctx context.Context, r *sql.DB, userID int64, now time.Time) ([]Entry, error) {
	entries, err := loadEntries(ctx, r, userID)
	if err != nil {
		return nil, fmt.Errorf("watchlist: list: %w", err)
	}
	ids := make([]int64, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.TitleID)
	}
	sums, err := releases.Summaries(ctx, r, ids, now)
	if err != nil {
		return nil, fmt.Errorf("watchlist: summaries: %w", err)
	}
	for i := range entries {
		if s, ok := sums[entries[i].TitleID]; ok {
			entries[i].Title = &s
		}
	}
	return entries, nil
}

// MaxRangeDays caps a ?from&to window (two months, as the calendar needs).
const MaxRangeDays = 62

// Dated is a watchlisted title and the IST days of its non-stale,
// day-precision releases inside a window.
type Dated struct {
	TitleID int64    `json:"title_id"`
	Days    []string `json:"days"`
}

// InRange lists the user's watchlisted titles with exact-date releases in the
// IST window [from, to], for calendar highlights. One indexed join over the
// user's own watchlist (at most 500 rows).
func InRange(ctx context.Context, r *sql.DB, userID int64, from, to ist.Date) ([]Dated, error) {
	start, end := ist.Window(from, to)
	rows, err := r.QueryContext(ctx, `SELECT w.title_id, rel.release_at FROM watchlist w
		JOIN releases rel ON rel.title_id = w.title_id
		WHERE w.user_id = ? AND rel.status = 'upcoming' AND rel.date_precision = 'day'
		AND rel.release_at >= ? AND rel.release_at < ?
		ORDER BY w.title_id, rel.release_at`, userID, ist.FormatUTC(start), ist.FormatUTC(end))
	if err != nil {
		return nil, fmt.Errorf("watchlist: range: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Dated{}
	for rows.Next() {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, fmt.Errorf("watchlist: range: %w", err)
		}
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, fmt.Errorf("watchlist: range: %w", err)
		}
		day := ist.DateOf(t).String()
		if n := len(out); n > 0 && out[n-1].TitleID == id {
			if last := out[n-1].Days; last[len(last)-1] != day {
				out[n-1].Days = append(last, day)
			}
			continue
		}
		out = append(out, Dated{TitleID: id, Days: []string{day}})
	}
	return out, rows.Err()
}
