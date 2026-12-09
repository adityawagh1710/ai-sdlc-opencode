package catalogsync

import (
	"context"
	"database/sql"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/sources"
)

// WatchmodeRetention is how long a Watchmode record may go unrefreshed before
// it must be deleted, as the free-plan terms require.
const WatchmodeRetention = 30 * 24 * time.Hour

// MarkStale marks a completely fetched source's records that this run didn't
// see (last_seen_at before runStart) as stale, for releases inside the window,
// then recomputes the affected releases. Releases go stale only when all their
// records are stale; nothing is deleted. Call it only for complete batches.
func MarkStale(ctx context.Context, w *sql.DB, source string, runStart time.Time, win sources.Window) (Counts, error) {
	start, end := ist.Window(win.From, win.To)
	monthFrom := ist.MonthStart(start)
	return inTx(ctx, w, func(tx *sql.Tx) (Counts, error) {
		ids, err := releaseIDs(ctx, tx, `UPDATE release_sources SET stale = 1
			WHERE source = ? AND stale = 0 AND last_seen_at < ?
			  AND (release_at IS NULL
			       OR (date_precision = 'day' AND release_at >= ? AND release_at < ?)
			       OR (date_precision = 'month' AND release_at >= ? AND release_at < ?))
			RETURNING release_id`,
			source, ts(runStart), ts(start), ts(end), ts(monthFrom), ts(end))
		if err != nil {
			return Counts{}, err
		}
		return recomputeAll(ctx, tx, ids)
	})
}

// PurgeWatchmode deletes Watchmode records not refreshed within
// WatchmodeRetention and recomputes their releases, which another source may
// keep alive.
func PurgeWatchmode(ctx context.Context, w *sql.DB, now time.Time) (Counts, error) {
	return inTx(ctx, w, func(tx *sql.Tx) (Counts, error) {
		ids, err := releaseIDs(ctx, tx, `DELETE FROM release_sources WHERE source = 'watchmode' AND last_seen_at < ? RETURNING release_id`,
			ts(now.Add(-WatchmodeRetention)))
		if err != nil {
			return Counts{}, err
		}
		c, err := recomputeAll(ctx, tx, ids)
		c.SourceChanges += len(ids)
		return c, err
	})
}

// releaseIDs runs a RETURNING release_id statement and returns the distinct ids.
func releaseIDs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	seen := map[int64]bool{}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

func recomputeAll(ctx context.Context, tx *sql.Tx, ids []int64) (Counts, error) {
	var c Counts
	for _, id := range ids {
		changed, staled, err := recompute(ctx, tx, id)
		if err != nil {
			return c, err
		}
		if staled {
			c.Staled++
		} else if changed {
			c.Updated++
		}
	}
	return c, nil
}
