package db

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestReaderIsReadOnly(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	for _, q := range []string{
		"INSERT INTO meta (key, value) VALUES ('x', 'y')",
		"UPDATE meta SET value = '9' WHERE key = 'data_version'",
		"DELETE FROM meta",
	} {
		if _, err := s.Reader.ExecContext(ctx, q); err == nil {
			t.Errorf("reader accepted write: %s", q)
		}
	}
	v, err := DataVersion(ctx, s.Reader)
	if err != nil || v != 0 {
		t.Fatalf("data version changed: %d %v", v, err)
	}
}

func TestPragmas(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	want := map[string]string{
		"journal_mode": "wal",
		"synchronous":  "1",
		"busy_timeout": "5000",
		"foreign_keys": "1",
		"cache_size":   "-65536",
		"temp_store":   "2",
	}
	for p, v := range want {
		var got string
		if err := s.Writer.QueryRowContext(ctx, "PRAGMA "+p).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != v {
			t.Errorf("writer PRAGMA %s = %s, want %s", p, got, v)
		}
	}
	var mmap int64
	if err := s.Writer.QueryRowContext(ctx, "PRAGMA mmap_size").Scan(&mmap); err != nil || mmap <= 0 {
		t.Errorf("mmap_size = %d %v", mmap, err)
	}
	var qo int
	if err := s.Reader.QueryRowContext(ctx, "PRAGMA query_only").Scan(&qo); err != nil || qo != 1 {
		t.Errorf("reader query_only = %d %v", qo, err)
	}
}

func TestMigrateTwiceAndSchema(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	if err := Migrate(ctx, s.Writer); err != nil {
		t.Fatal("second migrate:", err)
	}
	var v int
	if err := s.Writer.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil || v != 1 {
		t.Fatalf("user_version = %d %v", v, err)
	}
	if _, err := s.Writer.ExecContext(ctx, `INSERT INTO titles (title_key, name, name_norm, type, metadata_source)
		VALUES ('t1', 'Pushpa 3', 'pushpa 3', 'movie', 'tmdb')`); err != nil {
		t.Fatal(err)
	}
	ins := `INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (1, 'netflix', ?, 'day', 'tmdb')`
	if _, err := s.Writer.ExecContext(ctx, ins, "2026-12-19T06:30:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Writer.ExecContext(ctx, ins, "2026-12-20T06:30:00Z"); err == nil {
		t.Fatal("second release for same title and platform accepted")
	}
	// FTS5 trigram substring match works with the pure-Go driver.
	var id int
	if err := s.Reader.QueryRowContext(ctx,
		`SELECT rowid FROM titles_fts WHERE titles_fts MATCH '"ushpa"'`).Scan(&id); err != nil || id != 1 {
		t.Fatalf("fts trigram: id=%d err=%v", id, err)
	}
	// FTS stays in sync on rename and delete.
	if _, err := s.Writer.ExecContext(ctx, "UPDATE titles SET name_norm = 'kantara 2' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Reader.QueryRowContext(ctx, `SELECT rowid FROM titles_fts WHERE titles_fts MATCH '"ushpa"'`).Scan(&id); err != sql.ErrNoRows {
		t.Fatalf("stale fts entry after update: %v", err)
	}
	if _, err := s.Writer.ExecContext(ctx, "DELETE FROM titles WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = s.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM releases`).Scan(&n)
	if n != 0 {
		t.Fatal("release not cascaded")
	}
}

func TestSortKey(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	if _, err := s.Writer.ExecContext(ctx, `INSERT INTO titles (title_key, name, name_norm, type, metadata_source)
		VALUES ('a','A','a','movie','tmdb'),('b','B','b','movie','tmdb'),('c','C','c','movie','tmdb')`); err != nil {
		t.Fatal(err)
	}
	// 31 Dec 2026 23:00 IST (day), December 2026 (month, stored as 1 Dec 00:00 IST), tba.
	if _, err := s.Writer.ExecContext(ctx, `INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES
		(1, 'netflix', '2026-12-31T17:30:00Z', 'day', 'tmdb'),
		(2, 'netflix', '2026-11-30T18:30:00Z', 'month', 'tmdb'),
		(3, 'netflix', NULL, 'tba', 'tmdb')`); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Reader.QueryContext(ctx, "SELECT title_id, sort_key FROM releases ORDER BY sort_key")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var order []int
	var keys []string
	for rows.Next() {
		var id int
		var k string
		_ = rows.Scan(&id, &k)
		order = append(order, id)
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(order) != 3 || order[0] != 1 || order[1] != 2 || order[2] != 3 {
		t.Fatalf("order = %v keys = %v", order, keys)
	}
	if keys[1] != "2026-12-31T18:29:59Z" {
		t.Fatalf("month sort key = %s", keys[1])
	}
	if _, err := s.Writer.ExecContext(ctx,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (3, 'zee5', '2026-12-01T00:00:00Z', 'tba', 'tmdb')`); err == nil {
		t.Fatal("tba with a date accepted")
	}
}

func TestDataVersion(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	tx, _ := s.Writer.BeginTx(ctx, nil)
	if err := BumpDataVersion(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if v, _ := DataVersion(ctx, s.Reader); v != 1 {
		t.Fatalf("after commit v=%d", v)
	}
	tx, _ = s.Writer.BeginTx(ctx, nil)
	_ = BumpDataVersion(ctx, tx)
	_ = tx.Rollback()
	if v, _ := DataVersion(ctx, s.Reader); v != 1 {
		t.Fatalf("rolled-back bump visible: v=%d", v)
	}
}

func TestLastSyncAt(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	if v, err := LastSyncAt(ctx, s.Reader); err != nil || v != nil {
		t.Fatalf("expected nil, got %v %v", v, err)
	}
	at := time.Date(2026, 12, 8, 20, 33, 0, 0, time.UTC)
	if err := SetLastSyncAt(ctx, s.Writer, at); err != nil {
		t.Fatal(err)
	}
	if v, err := LastSyncAt(ctx, s.Reader); err != nil || v == nil || !v.Equal(at) {
		t.Fatalf("got %v %v", v, err)
	}
	if _, err := s.Writer.ExecContext(ctx, "UPDATE meta SET value='garbage' WHERE key='last_sync_at'"); err != nil {
		t.Fatal(err)
	}
	if _, err := LastSyncAt(ctx, s.Reader); err == nil {
		t.Fatal("garbage timestamp accepted")
	}
}

func TestSeed(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
	n, err := SeedIfEmpty(ctx, s.Writer, now)
	if err != nil || n != 25 {
		t.Fatalf("first seed n=%d err=%v", n, err)
	}
	n, err = SeedIfEmpty(ctx, s.Writer, now)
	if err != nil || n != 0 {
		t.Fatalf("second seed n=%d err=%v", n, err)
	}
	var titles, releases, sources int
	_ = s.Reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM titles").Scan(&titles)
	_ = s.Reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM releases").Scan(&releases)
	_ = s.Reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM release_sources WHERE source='seed'").Scan(&sources)
	if titles != 25 || releases != 35 || sources != 35 {
		t.Fatalf("titles=%d releases=%d sources=%d", titles, releases, sources)
	}
	var precisions int
	_ = s.Reader.QueryRowContext(ctx, "SELECT COUNT(DISTINCT date_precision) FROM releases").Scan(&precisions)
	if precisions != 3 {
		t.Fatalf("precisions=%d", precisions)
	}
	if v, _ := DataVersion(ctx, s.Reader); v != 1 {
		t.Fatalf("seed did not bump data version once: %d", v)
	}
	var key string
	_ = s.Reader.QueryRowContext(ctx, "SELECT title_key FROM titles WHERE title_key NOT LIKE 'seed:%' LIMIT 1").Scan(&key)
	if key != "" {
		t.Fatalf("non-seed key %q", key)
	}
}

func TestReleaseInstant(t *testing.T) {
	now := time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC) // 10 Dec 01:30 IST
	at, err := releaseInstant(seedRelease{Precision: "day", DayOffset: 1, HourIST: 12}, now)
	if err != nil || *at != "2026-12-11T06:30:00Z" {
		t.Fatalf("day: %v %v", at, err)
	}
	at, err = releaseInstant(seedRelease{Precision: "month", MonthOffset: 1}, now)
	if err != nil || *at != "2026-12-31T18:30:00Z" {
		t.Fatalf("month: %v %v", at, err)
	}
	if at, err = releaseInstant(seedRelease{Precision: "tba"}, now); err != nil || at != nil {
		t.Fatalf("tba: %v %v", at, err)
	}
	if _, err = releaseInstant(seedRelease{Precision: "week"}, now); err == nil {
		t.Fatal("bad precision accepted")
	}
}

func TestDefaultUsesEnvAndSeed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATABASE_PATH", filepath.Join(dir, "default.db"))
	t.Setenv("SEED_DEV_DATA", "1")
	defaultOnce = sync.Once{}
	s, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close(); defaultOnce = sync.Once{} }()
	if s2, _ := Default(); s2 != s {
		t.Fatal("Default not memoised")
	}
	var n int
	_ = s.Reader.QueryRow("SELECT COUNT(*) FROM titles").Scan(&n)
	if n != 25 {
		t.Fatalf("seed not loaded: %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "default.db")); err != nil {
		t.Fatal(err)
	}
}

func TestOpenErrors(t *testing.T) {
	if _, err := Open(context.Background(), ""); err == nil {
		t.Fatal("empty path accepted")
	}
	// A directory where the db file should be makes the open fail.
	dir := t.TempDir()
	if _, err := Open(context.Background(), dir); err == nil {
		t.Fatal("directory as db path accepted")
	}
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), filepath.Join(f, "db.sqlite")); err == nil || !strings.Contains(err.Error(), "directory must exist") {
		t.Fatalf("expected missing-directory error, got %v", err)
	}
	if _, err := Open(context.Background(), filepath.Join(t.TempDir(), "missing", "db.sqlite")); err == nil {
		t.Fatal("missing directory accepted")
	}
}
