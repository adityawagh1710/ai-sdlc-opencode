package db

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

// Querier is satisfied by *sql.DB, *sql.Conn and *sql.Tx.
type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Execer is satisfied by *sql.DB and *sql.Tx.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// NowFunc returns the current time; tests may replace it.
var NowFunc = time.Now

// DataVersion returns the catalog data version used for ETags.
func DataVersion(ctx context.Context, q Querier) (int64, error) {
	var v string
	if err := q.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'data_version'").Scan(&v); err != nil {
		return 0, err
	}
	return strconv.ParseInt(v, 10, 64)
}

// BumpDataVersion increments the data version. Call it inside the same write
// transaction as the catalog change so a rollback also undoes the bump.
func BumpDataVersion(ctx context.Context, tx Execer) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE meta SET value = CAST(CAST(value AS INTEGER) + 1 AS TEXT) WHERE key = 'data_version'")
	return err
}

// LastSyncAt returns the time of the latest successful sync, or nil.
func LastSyncAt(ctx context.Context, q Querier) (*time.Time, error) {
	var v string
	err := q.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'last_sync_at'").Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// SetLastSyncAt records the latest successful sync time.
func SetLastSyncAt(ctx context.Context, tx Execer, t time.Time) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO meta (key, value) VALUES ('last_sync_at', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value",
		t.UTC().Format(time.RFC3339))
	return err
}

// StaleAfter is how long the catalog counts as fresh after the last successful
// or partial sync (specs/local-deployment "Catalog freshness signal").
const StaleAfter = 36 * time.Hour

// SyncStatus is "ok" when a sync succeeded within StaleAfter of now, else "stale"
// (including a catalog that has never synced).
func SyncStatus(last *time.Time, now time.Time) string {
	if last == nil || now.Sub(*last) > StaleAfter {
		return "stale"
	}
	return "ok"
}
