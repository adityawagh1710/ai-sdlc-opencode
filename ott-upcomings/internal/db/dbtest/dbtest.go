// Package dbtest gives Go tests their own SQLite database at the latest schema,
// copied from one template migrated once per test binary.
package dbtest

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"ott-tracker/internal/db"
)

var (
	once     sync.Once
	template []byte
	buildErr error
	builds   atomic.Int32
)

// Open returns a new store at the latest schema in tb's temp dir, closed when tb ends.
func Open(tb testing.TB) *db.Store {
	tb.Helper()
	once.Do(func() { template, buildErr = build(context.Background()) })
	if buildErr != nil {
		tb.Fatalf("dbtest: build template: %v", buildErr)
	}
	path := filepath.Join(tb.TempDir(), "test.db")
	if err := os.WriteFile(path, template, 0o600); err != nil {
		tb.Fatalf("dbtest: write copy: %v", err)
	}
	s, err := db.Open(context.Background(), path)
	if err != nil {
		tb.Fatalf("dbtest: open copy: %v", err)
	}
	tb.Cleanup(func() { _ = s.Close() })
	return s
}

// build migrates a database in a scratch directory and returns its bytes, with the WAL checkpointed in.
func build(ctx context.Context) ([]byte, error) {
	builds.Add(1)
	dir, err := os.MkdirTemp("", "dbtest-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "template.db")
	s, err := db.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	if _, err := s.Writer.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		_ = s.Close()
		return nil, err
	}
	if err := s.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Clean(path))
}
