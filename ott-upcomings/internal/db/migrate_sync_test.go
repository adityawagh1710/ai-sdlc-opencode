package db

import (
	"context"
	"testing"
)

func countRows(t *testing.T, s *Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := s.Writer.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigration002Tables(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	for _, table := range []string{"sync_runs", "sync_calls", "sync_lock", "release_changes", "watchmode_credits"} {
		if n := countRows(t, s, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table); n != 1 {
			t.Errorf("table %s missing", table)
		}
	}
	if n := countRows(t, s, "SELECT COUNT(*) FROM pragma_table_info('titles') WHERE name = 'metadata_refreshed_at'"); n != 1 {
		t.Error("titles.metadata_refreshed_at missing")
	}
	// The lock row exists and is free.
	var exp string
	if err := s.Writer.QueryRowContext(ctx, "SELECT expires_at FROM sync_lock WHERE id = 1").Scan(&exp); err != nil || exp != "1970-01-01T00:00:00Z" {
		t.Fatalf("lock row: %q %v", exp, err)
	}
	if _, err := s.Writer.ExecContext(ctx, "INSERT INTO sync_lock (id, expires_at) VALUES (2, 'x')"); err == nil {
		t.Error("a second lock row was accepted")
	}
	if _, err := s.Writer.ExecContext(ctx, "INSERT INTO sync_runs (mode, status, started_at) VALUES ('full', 'bogus', 'x')"); err == nil {
		t.Error("an unknown run status was accepted")
	}
	if _, err := s.Writer.ExecContext(ctx, "INSERT INTO watchmode_credits (day, used) VALUES ('2026-12-09', -1)"); err == nil {
		t.Error("negative credits were accepted")
	}
}

func TestReleaseDateChangeLog(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	if _, err := s.Writer.ExecContext(ctx, `INSERT INTO titles (title_key, name, name_norm, type, metadata_source)
		VALUES ('t1', 'Panchayat', 'panchayat', 'series', 'ours')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Writer.ExecContext(ctx, `INSERT INTO releases (title_id, platform, release_at, date_precision, source)
		VALUES (1, 'prime-video', '2026-12-12T06:30:00Z', 'day', 'ours')`); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "SELECT COUNT(*) FROM release_changes"); n != 0 {
		t.Fatalf("insert wrote %d change rows", n)
	}

	// Postponed from 12 Dec to 26 Dec: exactly one change row with both dates.
	if _, err := s.Writer.ExecContext(ctx, "UPDATE releases SET release_at = '2026-12-26T06:30:00Z' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	var oldAt, newAt, oldP, newP string
	if err := s.Writer.QueryRowContext(ctx,
		"SELECT old_release_at, new_release_at, old_precision, new_precision FROM release_changes WHERE release_id = 1 AND processed_at IS NULL",
	).Scan(&oldAt, &newAt, &oldP, &newP); err != nil {
		t.Fatal(err)
	}
	if oldAt != "2026-12-12T06:30:00Z" || newAt != "2026-12-26T06:30:00Z" || oldP != "day" || newP != "day" {
		t.Fatalf("change row = %s %s %s %s", oldAt, newAt, oldP, newP)
	}

	// Same value, status-only and source-only updates write nothing.
	for _, q := range []string{
		"UPDATE releases SET release_at = '2026-12-26T06:30:00Z' WHERE id = 1",
		"UPDATE releases SET status = 'stale' WHERE id = 1",
		"UPDATE releases SET source = 'tmdb' WHERE id = 1",
	} {
		if _, err := s.Writer.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if n := countRows(t, s, "SELECT COUNT(*) FROM release_changes"); n != 1 {
		t.Fatalf("change rows = %d, want 1", n)
	}

	// A precision change to TBA (date cleared) is recorded with a NULL new date.
	if _, err := s.Writer.ExecContext(ctx, "UPDATE releases SET release_at = NULL, date_precision = 'tba' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "SELECT COUNT(*) FROM release_changes WHERE new_release_at IS NULL AND new_precision = 'tba'"); n != 1 {
		t.Fatal("tba change not recorded")
	}

	// Deleting the release cascades its change rows.
	if _, err := s.Writer.ExecContext(ctx, "DELETE FROM releases WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "SELECT COUNT(*) FROM release_changes"); n != 0 {
		t.Fatalf("change rows after delete = %d", n)
	}
}
