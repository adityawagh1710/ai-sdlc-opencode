package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		name := e.Name()
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("db: bad migration name %q", name)
		}
		v, err := strconv.Atoi(prefix)
		if err != nil {
			return nil, fmt.Errorf("db: bad migration version %q", name)
		}
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: name, sql: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// Migrate applies pending embedded migrations in order, each in its own
// transaction, recording progress in PRAGMA user_version. Safe to run again.
func Migrate(ctx context.Context, w *sql.DB) error {
	return MigrateTo(ctx, w, math.MaxInt)
}

// MigrateTo is Migrate stopping after version maxVersion, so tests can seed an older schema.
func MigrateTo(ctx context.Context, w *sql.DB, maxVersion int) error {
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	var current int
	if err := w.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("db: read user_version: %w", err)
	}
	for _, m := range ms {
		if m.version <= current || m.version > maxVersion {
			continue
		}
		tx, err := w.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("db: migration %s: %w", m.name, err)
		}
		// PRAGMA cannot take bound parameters; the version is an int from our own file names.
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		current = m.version
	}
	_, err = w.ExecContext(ctx, "PRAGMA optimize")
	return err
}
