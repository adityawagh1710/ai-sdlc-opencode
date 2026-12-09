package watchmode

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// DefaultDailyCredits keeps a month (30 x 80 = 2,400) under the free plan's 2,500 credits.
const DefaultDailyCredits = 80

// sourceMapTTL is how long the cached Watchmode source list is reused.
const sourceMapTTL = 7 * 24 * time.Hour

const sourceMapKey = "watchmode_sources"

// ReserveCredit atomically takes one credit for day (an IST date) if fewer
// than budget have been used, so concurrent runs can't overspend.
func ReserveCredit(ctx context.Context, w *sql.DB, day string, budget int) (bool, error) {
	if budget <= 0 {
		return false, nil
	}
	var used int
	err := w.QueryRowContext(ctx, `INSERT INTO watchmode_credits (day, used) VALUES (?, 1)
		ON CONFLICT (day) DO UPDATE SET used = used + 1 WHERE used < ?
		RETURNING used`, day, budget).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// CreditsUsed returns the credits used on day.
func CreditsUsed(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, day string) (int, error) {
	var used int
	err := q.QueryRowContext(ctx, "SELECT used FROM watchmode_credits WHERE day = ?", day).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return used, err
}

type cachedSources struct {
	FetchedAt time.Time      `json:"fetched_at"`
	Platforms map[int]string `json:"platforms"` // Watchmode source id -> platform slug
}

func loadSourceMap(ctx context.Context, w *sql.DB, now time.Time) (map[int]string, bool) {
	var raw string
	if err := w.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", sourceMapKey).Scan(&raw); err != nil {
		return nil, false
	}
	var c cachedSources
	if json.Unmarshal([]byte(raw), &c) != nil || now.Sub(c.FetchedAt) > sourceMapTTL || len(c.Platforms) == 0 {
		return nil, false
	}
	return c.Platforms, true
}

func saveSourceMap(ctx context.Context, w *sql.DB, m map[int]string, now time.Time) error {
	b, err := json.Marshal(cachedSources{FetchedAt: now.UTC(), Platforms: m})
	if err != nil {
		return err
	}
	_, err = w.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, sourceMapKey, string(b))
	return err
}
