// Package db owns SQLite access: a single-connection writer, a read-only
// reader pool, embedded migrations, the catalog data version and the dev seed.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"modernc.org/sqlite" // registers the "sqlite" driver (pure Go, CGO disabled)
	sqlite3 "modernc.org/sqlite/lib"
)

// DefaultPath is used when DATABASE_PATH is not set.
const DefaultPath = "data/releases.db"

// Store holds the writer and reader handles for one database file.
type Store struct {
	Path   string
	Writer *sql.DB
	Reader *sql.DB
}

// perfPragmas apply to every connection (see design decision 4).
var perfPragmas = []string{
	"busy_timeout(5000)",
	"foreign_keys(1)",
	"cache_size(-65536)",
	"mmap_size(268435456)",
	"temp_store(MEMORY)",
}

func dsn(path string, readOnly bool) string {
	q := url.Values{}
	for _, p := range perfPragmas {
		q.Add("_pragma", p)
	}
	if readOnly {
		q.Set("mode", "ro")
		q.Add("_pragma", "query_only(1)")
	} else {
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "synchronous(NORMAL)")
		q.Set("_txlock", "immediate")
	}
	return "file:" + path + "?" + q.Encode()
}

// Open opens (creating if needed) the database at path, runs migrations on the
// writer and then opens the read-only reader pool.
func Open(ctx context.Context, path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("db: empty path")
	}
	w, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		return nil, fmt.Errorf("db: open writer: %w", err)
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	if err := pingWriter(ctx, w); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("db: cannot open %s (its directory must exist and be writable): %w", filepath.Base(path), err)
	}
	if err := Migrate(ctx, w); err != nil {
		_ = w.Close()
		return nil, err
	}
	r, err := sql.Open("sqlite", dsn(path, true))
	if err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("db: open reader: %w", err)
	}
	n := max(4, runtime.GOMAXPROCS(0))
	r.SetMaxOpenConns(n)
	r.SetMaxIdleConns(n)
	if err := r.PingContext(ctx); err != nil {
		_ = w.Close()
		_ = r.Close()
		return nil, fmt.Errorf("db: ping reader: %w", err)
	}
	return &Store{Path: path, Writer: w, Reader: r}, nil
}

// openBusyRetries bounds pingWriter's retries; each waits openBusyWait.
const (
	openBusyRetries = 50
	openBusyWait    = 20 * time.Millisecond
)

// pingWriter opens the first writer connection, retrying SQLITE_BUSY: switching
// a new file to WAL fails at once, without the busy timeout, when another
// process is switching it too.
func pingWriter(ctx context.Context, w *sql.DB) error {
	var err error
	for range openBusyRetries {
		if err = w.PingContext(ctx); err == nil || !isBusy(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(openBusyWait):
		}
	}
	return err
}

func isBusy(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_BUSY
}

// Close closes both handles.
func (s *Store) Close() error {
	return errors.Join(s.Reader.Close(), s.Writer.Close())
}

var (
	defaultOnce  sync.Once
	defaultStore *Store
	defaultErr   error
)

// Default returns the process-wide store for DATABASE_PATH, opening it on
// first use. Go routes share one process in production, so this is opened once.
// When SEED_DEV_DATA=1 the fictional dev seed is loaded into an empty catalog.
func Default() (*Store, error) {
	defaultOnce.Do(func() {
		path := os.Getenv("DATABASE_PATH")
		if path == "" {
			path = DefaultPath
		}
		ctx := context.Background()
		defaultStore, defaultErr = Open(ctx, path)
		if defaultErr == nil && os.Getenv("SEED_DEV_DATA") == "1" {
			if _, err := SeedIfEmpty(ctx, defaultStore.Writer, NowFunc()); err != nil {
				defaultErr = err
			}
		}
	})
	return defaultStore, defaultErr
}
