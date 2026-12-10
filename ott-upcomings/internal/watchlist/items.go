package watchlist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"ott-tracker/internal/releases"
)

// checkTitle returns ErrTitleNotFound unless the title exists.
func checkTitle(ctx context.Context, q querier, titleID int64) error {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM titles WHERE id = ?`, titleID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTitleNotFound
	}
	if err != nil {
		return fmt.Errorf("watchlist: title: %w", err)
	}
	return nil
}

// addItemTx puts the title on the list, idempotently, enforcing MaxEntries for
// new entries. It returns the entry's added_at.
func addItemTx(ctx context.Context, tx *sql.Tx, listID, titleID int64, now time.Time) (string, error) {
	var addedAt string
	err := tx.QueryRowContext(ctx, `SELECT added_at FROM watchlist_items WHERE list_id = ? AND title_id = ?`,
		listID, titleID).Scan(&addedAt)
	if err == nil {
		return addedAt, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("watchlist: read item: %w", err)
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watchlist_items WHERE list_id = ?`, listID).Scan(&n); err != nil {
		return "", fmt.Errorf("watchlist: count: %w", err)
	}
	if n >= MaxEntries {
		return "", ErrLimitReached
	}
	addedAt = now.UTC().Format(timeLayout)
	if _, err := tx.ExecContext(ctx, `INSERT INTO watchlist_items (list_id, title_id, added_at) VALUES (?, ?, ?)`,
		listID, titleID, addedAt); err != nil {
		return "", fmt.Errorf("watchlist: insert: %w", err)
	}
	return addedAt, nil
}

// AddItem puts the title on one of the user's lists, idempotently.
func AddItem(ctx context.Context, w *sql.DB, userID, listID, titleID int64, now time.Time) (Entry, error) {
	var e Entry
	err := withTx(ctx, w, func(tx *sql.Tx) error {
		if _, err := GetList(ctx, tx, userID, listID); err != nil {
			return err
		}
		if err := checkTitle(ctx, tx, titleID); err != nil {
			return err
		}
		addedAt, err := addItemTx(ctx, tx, listID, titleID, now)
		if err != nil {
			return err
		}
		e = Entry{TitleID: titleID, AddedAt: addedAt}
		e.PreferredPlatform, err = PreferredPlatform(ctx, tx, userID, titleID)
		return err
	})
	return e, err
}

// RemoveItem takes the title off one of the user's lists and reports whether it was there; an unknown title is ErrTitleNotFound.
func RemoveItem(ctx context.Context, w *sql.DB, userID, listID, titleID int64) (bool, error) {
	var removed bool
	err := withTx(ctx, w, func(tx *sql.Tx) error {
		if _, err := GetList(ctx, tx, userID, listID); err != nil {
			return err
		}
		if err := checkTitle(ctx, tx, titleID); err != nil {
			return err
		}
		var err error
		removed, err = removeItemTx(ctx, tx, userID, listID, titleID)
		return err
	})
	return removed, err
}

// removeItemTx deletes the entry, then releases the title if it is on no other list.
func removeItemTx(ctx context.Context, tx *sql.Tx, userID, listID, titleID int64) (bool, error) {
	res, err := tx.ExecContext(ctx, `DELETE FROM watchlist_items WHERE list_id = ? AND title_id = ?`, listID, titleID)
	if err != nil {
		return false, fmt.Errorf("watchlist: remove: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, releaseOrphans(ctx, tx, userID, []int64{titleID})
}

// OnAnyList reports whether the title is on any of the user's lists.
func OnAnyList(ctx context.Context, q querier, userID, titleID int64) (bool, error) {
	var on bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id
		WHERE l.user_id = ? AND i.title_id = ?)`, userID, titleID).Scan(&on)
	if err != nil {
		return false, fmt.Errorf("watchlist: on any list: %w", err)
	}
	return on, nil
}

// releaseOrphans deletes reminders and the preferred platform of each title
// that is now on none of the user's lists.
func releaseOrphans(ctx context.Context, tx *sql.Tx, userID int64, titleIDs []int64) error {
	for _, id := range titleIDs {
		on, err := OnAnyList(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if on {
			continue
		}
		for _, q := range []string{
			`DELETE FROM reminders WHERE user_id = ? AND title_id = ?`,
			`DELETE FROM title_preferences WHERE user_id = ? AND title_id = ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, userID, id); err != nil {
				return fmt.Errorf("watchlist: release title: %w", err)
			}
		}
	}
	return nil
}

// listTitleIDs returns the ids of the titles on a list.
func listTitleIDs(ctx context.Context, q querier, listID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT title_id FROM watchlist_items WHERE list_id = ?`, listID)
	if err != nil {
		return nil, fmt.Errorf("watchlist: list items: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("watchlist: list items: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// AllEntries returns every title on any of the user's lists once, most
// recently added first, each with its title summary.
func AllEntries(ctx context.Context, r *sql.DB, userID int64, now time.Time) ([]Entry, error) {
	rows, err := r.QueryContext(ctx, `SELECT i.title_id, p.preferred_platform, MAX(i.added_at) AS added
		FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id
		LEFT JOIN title_preferences p ON p.user_id = l.user_id AND p.title_id = i.title_id
		WHERE l.user_id = ? GROUP BY i.title_id ORDER BY added DESC, i.title_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("watchlist: all entries: %w", err)
	}
	entries, err := scanEntries(rows)
	if err != nil {
		return nil, err
	}
	return attachTitles(ctx, r, entries, now)
}

// scanEntries reads (title_id, preferred_platform, added_at) rows and closes them.
func scanEntries(rows *sql.Rows) ([]Entry, error) {
	defer func() { _ = rows.Close() }()
	entries := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.TitleID, &e.PreferredPlatform, &e.AddedAt); err != nil {
			return nil, fmt.Errorf("watchlist: entries: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// loadEntries reads a list's entries, newest first, with the user's preferred platforms.
func loadEntries(ctx context.Context, r *sql.DB, userID, listID int64) ([]Entry, error) {
	rows, err := r.QueryContext(ctx, `SELECT i.title_id, p.preferred_platform, i.added_at FROM watchlist_items i
		LEFT JOIN title_preferences p ON p.user_id = ? AND p.title_id = i.title_id
		WHERE i.list_id = ? ORDER BY i.added_at DESC, i.title_id`, userID, listID)
	if err != nil {
		return nil, fmt.Errorf("watchlist: entries: %w", err)
	}
	return scanEntries(rows)
}

// entriesWithTitles is loadEntries with each entry's title summary attached.
func entriesWithTitles(ctx context.Context, r *sql.DB, userID, listID int64, now time.Time) ([]Entry, error) {
	entries, err := loadEntries(ctx, r, userID, listID)
	if err != nil {
		return nil, err
	}
	return attachTitles(ctx, r, entries, now)
}

// attachTitles sets each entry's title summary.
func attachTitles(ctx context.Context, r *sql.DB, entries []Entry, now time.Time) ([]Entry, error) {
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

// ListEntries returns one of the user's lists with its entries, soonest
// upcoming release first; titles with no dated upcoming release come last.
func ListEntries(ctx context.Context, r *sql.DB, userID, listID int64, now time.Time) (Info, []Entry, error) {
	in, err := GetList(ctx, r, userID, listID)
	if err != nil {
		return Info{}, nil, err
	}
	entries, err := entriesWithTitles(ctx, r, userID, listID, now)
	if err != nil {
		return Info{}, nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := nextDate(entries[i]), nextDate(entries[j])
		if (a == "") != (b == "") {
			return b == ""
		}
		return a < b
	})
	return in, entries, nil
}

// nextDate is the earliest upcoming release date of the entry's title, or "".
func nextDate(e Entry) string {
	next := ""
	if e.Title == nil {
		return next
	}
	for _, rel := range e.Title.Releases {
		if rel.Status == "upcoming" && rel.ReleaseDate != nil && (next == "" || *rel.ReleaseDate < next) {
			next = *rel.ReleaseDate
		}
	}
	return next
}
