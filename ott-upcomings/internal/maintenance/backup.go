package maintenance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ott-tracker/internal/ist"
)

// KeepBackups is how many daily snapshots survive, so a deleted account's data
// leaves every backup within a week (specs/scheduled-operations "Nightly backups").
const KeepBackups = 7

const (
	backupPrefix  = "releases-"
	backupSuffix  = ".db"
	backupMode    = 0o600
	lastBackupKey = "last_backup_day"
)

// BackupResult reports one backup step; File is empty when today's backup already exists.
type BackupResult struct {
	File    string `json:"file,omitempty"`
	Removed int    `json:"removed"`
}

// BackupDir is where snapshots of the database at dbPath go: <dir of db>/backups.
func BackupDir(dbPath string) string { return filepath.Join(filepath.Dir(dbPath), "backups") }

// Backup writes today's snapshot once per IST day, then prunes to KeepBackups.
// VACUUM INTO gives a consistent copy without blocking WAL readers. The snapshot
// is written to an empty 0600 temp file and renamed into place, so a crash never
// leaves a partial releases-<date>.db behind.
func Backup(ctx context.Context, w *sql.DB, dir string, now time.Time) (BackupResult, error) {
	var res BackupResult
	today := ist.Today(now).String()
	var last string
	err := w.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", lastBackupKey).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return res, fmt.Errorf("backup: read last day: %w", err)
	}
	final := filepath.Join(dir, backupPrefix+today+backupSuffix)
	if last != today {
		if err := snapshot(ctx, w, dir, final); err != nil {
			return res, err
		}
		if _, err := w.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, lastBackupKey, today); err != nil {
			return res, fmt.Errorf("backup: record day: %w", err)
		}
		res.File = filepath.Base(final)
	}
	removed, err := prune(dir)
	res.Removed = removed
	return res, err
}

func snapshot(ctx context.Context, w *sql.DB, dir, final string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("backup: create dir: %w", err)
	}
	tmp := final + ".tmp"
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("backup: open dir: %w", err)
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(tmp)
	_ = root.Remove(name) // left over from an interrupted run
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, backupMode)
	if err != nil {
		return fmt.Errorf("backup: create temp: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("backup: create temp: %w", err)
	}
	if _, err := w.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("backup: vacuum into: %w", err)
	}
	if err := os.Chmod(tmp, backupMode); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("backup: chmod: %w", err)
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("backup: rename: %w", err)
	}
	return nil
}

// prune deletes the oldest snapshots beyond KeepBackups; names sort by date.
func prune(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("backup: list: %w", err)
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasPrefix(n, backupPrefix) && strings.HasSuffix(n, backupSuffix) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	removed := 0
	for len(names)-removed > KeepBackups {
		if err := os.Remove(filepath.Join(dir, names[removed])); err != nil {
			return removed, fmt.Errorf("backup: remove old: %w", err)
		}
		removed++
	}
	return removed, nil
}
