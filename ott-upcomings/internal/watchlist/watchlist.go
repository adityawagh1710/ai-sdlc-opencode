// Package watchlist stores the titles a signed-in user follows, grouped into
// named lists with one default list per user (specs/watchlist). Writes run in
// one transaction so the caps and reminder clean-up hold under concurrency.
package watchlist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/releases"
)

// MaxEntries is the per-list title cap.
const MaxEntries = 500

var (
	// ErrTitleNotFound means the title id does not exist.
	ErrTitleNotFound = errors.New("watchlist: title not found")
	// ErrPlatformNotOffered means the preferred platform has no release of the title.
	ErrPlatformNotOffered = errors.New("watchlist: platform not offered for title")
	// ErrLimitReached means a list cap (MaxEntries) or the list count cap (MaxLists) is hit.
	ErrLimitReached = errors.New("watchlist: limit reached")
)

const timeLayout = "2006-01-02T15:04:05Z"

// Entry is one title on a list.
type Entry struct {
	TitleID           int64                  `json:"title_id"`
	PreferredPlatform *string                `json:"preferred_platform"`
	AddedAt           string                 `json:"added_at"`
	Title             *releases.TitleSummary `json:"title"`
}

// withTx runs fn in a write transaction and commits it.
func withTx(ctx context.Context, w *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("watchlist: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("watchlist: commit: %w", err)
	}
	return nil
}

// Add puts titleID on userID's default list, or updates its preferred platform
// when it is already there. preferred nil or "" keeps the current preference.
func Add(ctx context.Context, w *sql.DB, userID, titleID int64, preferred *string, now time.Time) (Entry, error) {
	var e Entry
	err := withTx(ctx, w, func(tx *sql.Tx) error {
		var err error
		e, err = AddTx(ctx, tx, userID, titleID, preferred, now)
		return err
	})
	return e, err
}

// AddTx is Add inside the caller's transaction.
func AddTx(ctx context.Context, tx *sql.Tx, userID, titleID int64, preferred *string, now time.Time) (Entry, error) {
	if preferred != nil && *preferred == "" {
		preferred = nil
	}
	if err := checkTitle(ctx, tx, titleID); err != nil {
		return Entry{}, err
	}
	if preferred != nil {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM releases WHERE title_id = ? AND platform = ?`, titleID, *preferred).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return Entry{}, ErrPlatformNotOffered
		}
		if err != nil {
			return Entry{}, fmt.Errorf("watchlist: platform: %w", err)
		}
	}
	listID, err := EnsureDefaultTx(ctx, tx, userID, now)
	if err != nil {
		return Entry{}, err
	}
	e := Entry{TitleID: titleID}
	if e.AddedAt, err = addItemTx(ctx, tx, listID, titleID, now); err != nil {
		return Entry{}, err
	}
	if preferred != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO title_preferences (user_id, title_id, preferred_platform) VALUES (?, ?, ?)
			ON CONFLICT (user_id, title_id) DO UPDATE SET preferred_platform = excluded.preferred_platform`,
			userID, titleID, *preferred); err != nil {
			return Entry{}, fmt.Errorf("watchlist: preference: %w", err)
		}
	}
	if e.PreferredPlatform, err = PreferredPlatform(ctx, tx, userID, titleID); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// PreferredPlatform is the user's preferred platform for the title, or nil.
func PreferredPlatform(ctx context.Context, q querier, userID, titleID int64) (*string, error) {
	var p *string
	err := q.QueryRowContext(ctx, `SELECT preferred_platform FROM title_preferences WHERE user_id = ? AND title_id = ?`,
		userID, titleID).Scan(&p)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("watchlist: preference: %w", err)
	}
	return p, nil
}

// Remove takes the title off the default list; its reminders go only when it
// is on no other list. It reports whether an entry existed; an unknown title is ErrTitleNotFound.
func Remove(ctx context.Context, w *sql.DB, userID, titleID int64) (bool, error) {
	var removed bool
	err := withTx(ctx, w, func(tx *sql.Tx) error {
		if err := checkTitle(ctx, tx, titleID); err != nil {
			return err
		}
		listID, ok, err := defaultID(ctx, tx, userID)
		if err != nil || !ok {
			return err
		}
		removed, err = removeItemTx(ctx, tx, userID, listID, titleID)
		return err
	})
	return removed, err
}

// RemoveEverywhere takes the title off every one of the user's lists, with its
// reminders and preferred platform, and reports whether any entry existed.
func RemoveEverywhere(ctx context.Context, w *sql.DB, userID, titleID int64) (bool, error) {
	var removed bool
	err := withTx(ctx, w, func(tx *sql.Tx) error {
		if err := checkTitle(ctx, tx, titleID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM watchlist_items WHERE title_id = ?
			AND list_id IN (SELECT id FROM watchlists WHERE user_id = ?)`, titleID, userID)
		if err != nil {
			return fmt.Errorf("watchlist: remove everywhere: %w", err)
		}
		n, _ := res.RowsAffected()
		removed = n > 0
		return releaseOrphans(ctx, tx, userID, []int64{titleID})
	})
	return removed, err
}

// IDs returns the ids of titles on any of the user's lists, most recently added first.
func IDs(ctx context.Context, r *sql.DB, userID int64) ([]int64, error) {
	rows, err := r.QueryContext(ctx, `SELECT i.title_id FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id
		WHERE l.user_id = ? GROUP BY i.title_id ORDER BY MAX(i.added_at) DESC, i.title_id`, userID)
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

// Membership splits the user's listed title ids into those on the default
// list and those on at least one named list; a title can be in both.
func Membership(ctx context.Context, r *sql.DB, userID int64) (onDefault, onNamed []int64, err error) {
	rows, err := r.QueryContext(ctx, `SELECT i.title_id, MAX(l.is_default), MIN(l.is_default) FROM watchlist_items i
		JOIN watchlists l ON l.id = i.list_id WHERE l.user_id = ? GROUP BY i.title_id ORDER BY i.title_id`, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("watchlist: membership: %w", err)
	}
	defer func() { _ = rows.Close() }()
	onDefault, onNamed = []int64{}, []int64{}
	for rows.Next() {
		var id int64
		var anyDefault, allDefault bool
		if err := rows.Scan(&id, &anyDefault, &allDefault); err != nil {
			return nil, nil, fmt.Errorf("watchlist: membership: %w", err)
		}
		if anyDefault {
			onDefault = append(onDefault, id)
		}
		if !allDefault {
			onNamed = append(onNamed, id)
		}
	}
	return onDefault, onNamed, rows.Err()
}

// List returns the default list's entries, newest first, each with its title summary.
func List(ctx context.Context, r *sql.DB, userID int64, now time.Time) ([]Entry, error) {
	listID, ok, err := defaultID(ctx, r, userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []Entry{}, nil
	}
	return entriesWithTitles(ctx, r, userID, listID, now)
}

// MaxRangeDays caps a ?from&to window (two months, as the calendar needs).
const MaxRangeDays = 62

// Dated is a watchlisted title and the IST days of its non-stale,
// day-precision releases inside a window.
type Dated struct {
	TitleID int64    `json:"title_id"`
	Days    []string `json:"days"`
}

// InRange lists titles on any of the user's lists with exact-date releases in
// the IST window [from, to], for calendar highlights.
func InRange(ctx context.Context, r *sql.DB, userID int64, from, to ist.Date) ([]Dated, error) {
	start, end := ist.Window(from, to)
	rows, err := r.QueryContext(ctx, `SELECT w.title_id, rel.release_at
		FROM (SELECT DISTINCT i.title_id FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id WHERE l.user_id = ?) w
		JOIN releases rel ON rel.title_id = w.title_id
		WHERE rel.status = 'upcoming' AND rel.date_precision = 'day'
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
