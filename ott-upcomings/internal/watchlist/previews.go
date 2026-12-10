package watchlist

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/releases"
)

// MaxPreview is how many posters a list overview carries.
const MaxPreview = 3

// NextRelease is the soonest upcoming dated release on a list.
type NextRelease struct {
	TitleID       int64  `json:"title_id"`
	Name          string `json:"name"`
	Date          string `json:"date"`
	DatePrecision string `json:"date_precision"`
}

// Overview is a list with the posters of its soonest titles and its next release.
type Overview struct {
	Info
	Preview     []string     `json:"preview"`
	NextRelease *NextRelease `json:"next_release"`
}

// previewSQL ranks every title on the user's lists by its next upcoming dated
// release (the rule ListEntries sorts by), undated last, newest added first on
// ties. It keeps each list's first title and every title with a poster, since
// a poster only counts once it passes the same URL check as title cards.
const previewSQL = `WITH upcoming AS (
	SELECT r.title_id, r.release_at, r.date_precision FROM releases r
	WHERE r.status <> 'stale' AND r.release_at IS NOT NULL AND (r.date_precision <> 'day' OR r.release_at >= ?)
), entries AS (
	SELECT i.list_id, i.title_id, i.added_at, t.name, COALESCE(t.poster_url, t.backdrop_url) AS poster,
		(SELECT MIN(u.release_at) FROM upcoming u WHERE u.title_id = i.title_id) AS next_at
	FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id JOIN titles t ON t.id = i.title_id
	WHERE l.user_id = ?
), ranked AS (
	SELECT e.*,
		ROW_NUMBER() OVER (PARTITION BY e.list_id ORDER BY e.next_at IS NULL, e.next_at, e.added_at DESC, e.title_id) AS rn
	FROM entries e
)
SELECT r.list_id, r.title_id, r.name, r.poster, r.next_at, r.rn,
	(SELECT MIN(u.date_precision) FROM upcoming u WHERE u.title_id = r.title_id AND u.release_at = r.next_at)
FROM ranked r WHERE (r.rn = 1 AND r.next_at IS NOT NULL) OR r.poster IS NOT NULL
ORDER BY r.list_id, r.rn`

// overviews adds previews and next releases to the user's lists in one query.
func overviews(ctx context.Context, r *sql.DB, userID int64, lists []Info, now time.Time) ([]Overview, error) {
	out := make([]Overview, len(lists))
	at := make(map[int64]int, len(lists))
	for i, in := range lists {
		out[i] = Overview{Info: in, Preview: []string{}}
		at[in.ID] = i
	}
	rows, err := r.QueryContext(ctx, previewSQL, ist.FormatUTC(ist.Today(now).Start()), userID)
	if err != nil {
		return nil, fmt.Errorf("watchlist: previews: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var listID, titleID, rank int64
		var name string
		var poster, nextAt, precision sql.NullString
		if err := rows.Scan(&listID, &titleID, &name, &poster, &nextAt, &rank, &precision); err != nil {
			return nil, fmt.Errorf("watchlist: previews: %w", err)
		}
		i, ok := at[listID]
		if !ok {
			continue
		}
		if rank == 1 && nextAt.Valid {
			out[i].NextRelease = &NextRelease{TitleID: titleID, Name: name, Date: nextAt.String, DatePrecision: precision.String}
		}
		if !poster.Valid || len(out[i].Preview) == MaxPreview {
			continue
		}
		if safe := releases.SafeURL(releases.URLImage, &poster.String); safe != nil {
			out[i].Preview = append(out[i].Preview, *safe)
		}
	}
	return out, rows.Err()
}
