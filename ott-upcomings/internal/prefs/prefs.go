// Package prefs stores the streaming platforms a user has
// (specs/platform-preferences).
package prefs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"ott-tracker/internal/releases"
)

// MaxPlatforms caps one user's list.
const MaxPlatforms = 20

// ErrInvalid means a slug is off the catalog allow-list or the list is too long.
var ErrInvalid = errors.New("prefs: invalid platform list")

// Get returns the user's platforms in sorted order.
func Get(ctx context.Context, r *sql.DB, userID int64) ([]string, error) {
	rows, err := r.QueryContext(ctx, `SELECT platform FROM user_platforms WHERE user_id = ? ORDER BY platform`, userID)
	if err != nil {
		return nil, fmt.Errorf("prefs: get: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("prefs: get: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Set replaces the user's platforms. Duplicates collapse; any unknown slug or
// more than MaxPlatforms distinct slugs is ErrInvalid and changes nothing.
func Set(ctx context.Context, w *sql.DB, userID int64, platforms []string) ([]string, error) {
	clean := append([]string{}, platforms...)
	slices.Sort(clean)
	clean = slices.Compact(clean)
	if len(clean) > MaxPlatforms {
		return nil, ErrInvalid
	}
	for _, p := range clean {
		if !releases.ValidPlatform(p) {
			return nil, ErrInvalid
		}
	}
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("prefs: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_platforms WHERE user_id = ?`, userID); err != nil {
		return nil, fmt.Errorf("prefs: clear: %w", err)
	}
	for _, p := range clean {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_platforms (user_id, platform) VALUES (?, ?)`, userID, p); err != nil {
			return nil, fmt.Errorf("prefs: insert: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("prefs: commit: %w", err)
	}
	return clean, nil
}
