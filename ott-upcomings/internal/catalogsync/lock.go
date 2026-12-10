package catalogsync

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// LockTTL is how long a lock holds without a heartbeat; a crashed run frees it after this.
const LockTTL = 10 * time.Minute

// HeartbeatEvery is how often a running sync extends its lock.
const HeartbeatEvery = time.Minute

// FreshFor is how recent a success must be for if_stale to skip (20 h, not 24, tolerates drift).
const FreshFor = 20 * time.Hour

// Claim takes the single sync lock for runID if it is free or expired. When it
// takes over an expired lock it returns the previous holder's run id.
func Claim(ctx context.Context, w *sql.DB, runID int64, now time.Time) (ok bool, prev *int64, err error) {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var holder sql.NullInt64
	var expires string
	if err := tx.QueryRowContext(ctx, "SELECT run_id, expires_at FROM sync_lock WHERE id = 1").Scan(&holder, &expires); err != nil {
		return false, nil, err
	}
	res, err := tx.ExecContext(ctx, "UPDATE sync_lock SET run_id = ?, expires_at = ? WHERE id = 1 AND expires_at <= ?",
		runID, ts(now.Add(LockTTL)), ts(now))
	if err != nil {
		return false, nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil, nil
	}
	if err := tx.Commit(); err != nil {
		return false, nil, err
	}
	if holder.Valid && holder.Int64 != runID {
		p := holder.Int64
		return true, &p, nil
	}
	return true, nil, nil
}

// Heartbeat extends runID's lock; it reports false if the lock was lost.
func Heartbeat(ctx context.Context, w *sql.DB, runID int64, now time.Time) (bool, error) {
	res, err := w.ExecContext(ctx, "UPDATE sync_lock SET expires_at = ? WHERE id = 1 AND run_id = ?", ts(now.Add(LockTTL)), runID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// Release frees runID's lock.
func Release(ctx context.Context, w *sql.DB, runID int64) error {
	_, err := w.ExecContext(ctx, "UPDATE sync_lock SET run_id = NULL, expires_at = '1970-01-01T00:00:00Z' WHERE id = 1 AND run_id = ?", runID)
	return err
}

// Fresh reports whether a fresh run finished within FreshFor of now: a success,
// or a partial run with no source or step error (such as a spent Watchmode budget).
func Fresh(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, now time.Time) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM sync_runs WHERE (status = 'success' OR (status = 'partial' AND error IS NULL))
		AND finished_at > ? LIMIT 1`,
		ts(now.Add(-FreshFor))).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
