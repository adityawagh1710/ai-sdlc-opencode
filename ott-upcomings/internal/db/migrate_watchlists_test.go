package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// openAt opens a writer migrated only up to version v, for seeding an older schema.
func openAt(t *testing.T, v int) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "m.db")
	w, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	if err := MigrateTo(context.Background(), w, v); err != nil {
		t.Fatal(err)
	}
	return w, path
}

func execAll(t *testing.T, w *sql.DB, qs ...string) {
	t.Helper()
	for _, q := range qs {
		if _, err := w.ExecContext(context.Background(), q); err != nil {
			t.Fatal(q, err)
		}
	}
}

// Migration 006 moves every entry, its added_at and preferred platform into one
// default list per user, keeps reminders, and drops the old table.
func TestMigration006MovesEntriesToDefaultList(t *testing.T) {
	ctx := context.Background()
	w, _ := openAt(t, 5)
	execAll(t, w,
		`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES
			(1, 'a@example.com', 'active', 't', 'v', 't'), (2, 'b@example.com', 'active', 't', 'v', 't'),
			(3, 'c@example.com', 'active', 't', 'v', 't')`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES
			(10, 'a', 'A', 'a', 'movie', 'tmdb'), (11, 'b', 'B', 'b', 'movie', 'tmdb'), (12, 'c', 'C', 'c', 'movie', 'tmdb')`,
		`INSERT INTO watchlist (user_id, title_id, preferred_platform, added_at) VALUES
			(1, 10, 'netflix', '2026-01-02T00:00:00Z'), (1, 11, NULL, '2026-01-01T00:00:00Z'),
			(1, 12, NULL, '2026-01-03T00:00:00Z'), (2, 10, NULL, '2026-02-01T00:00:00Z')`,
		`INSERT INTO reminders (user_id, title_id, lead, state, created_at) VALUES (1, 10, '1d', 'waiting', 't')`,
	)
	if err := Migrate(ctx, w); err != nil {
		t.Fatal(err)
	}
	type item struct {
		user, title int64
		name, added string
		def         int
		preferred   sql.NullString
	}
	rows, err := w.QueryContext(ctx, `SELECT l.user_id, i.title_id, l.name, i.added_at, l.is_default, p.preferred_platform
		FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id
		LEFT JOIN title_preferences p ON p.user_id = l.user_id AND p.title_id = i.title_id
		ORDER BY l.user_id, i.title_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.user, &it.title, &it.name, &it.added, &it.def, &it.preferred); err != nil {
			t.Fatal(err)
		}
		got = append(got, it)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []item{
		{1, 10, "Watchlist", "2026-01-02T00:00:00Z", 1, sql.NullString{String: "netflix", Valid: true}},
		{1, 11, "Watchlist", "2026-01-01T00:00:00Z", 1, sql.NullString{}},
		{1, 12, "Watchlist", "2026-01-03T00:00:00Z", 1, sql.NullString{}},
		{2, 10, "Watchlist", "2026-02-01T00:00:00Z", 1, sql.NullString{}},
	}
	if len(got) != len(want) {
		t.Fatalf("items = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	var lists, reminders, old int
	_ = w.QueryRowContext(ctx, `SELECT COUNT(*) FROM watchlists`).Scan(&lists)
	_ = w.QueryRowContext(ctx, `SELECT COUNT(*) FROM reminders WHERE user_id = 1 AND title_id = 10`).Scan(&reminders)
	_ = w.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'watchlist'`).Scan(&old)
	if lists != 2 || reminders != 1 || old != 0 {
		t.Errorf("lists = %d (want 2, none for user 3), reminders = %d, old table = %d", lists, reminders, old)
	}
}

// The schema allows one default list per user and unique name keys per user.
func TestMigration006Constraints(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	execAll(t, s.Writer,
		`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES
			(1, 'a@example.com', 'active', 't', 'v', 't'), (2, 'b@example.com', 'active', 't', 'v', 't')`,
		`INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) VALUES
			(1, 'Watchlist', 'watchlist', 1, 't'), (1, 'Kids', 'kids', 0, 't'), (2, 'Kids', 'kids', 1, 't')`,
	)
	for _, q := range []string{
		`INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) VALUES (1, 'Other', 'other', 1, 't')`,
		`INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) VALUES (1, 'KIDS', 'kids', 0, 't')`,
		`INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) VALUES (1, 'X', 'x', 2, 't')`,
	} {
		if _, err := s.Writer.ExecContext(ctx, q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	execAll(t, s.Writer, `DELETE FROM users WHERE id = 1`)
	if n := countRows(t, s, `SELECT COUNT(*) FROM watchlists WHERE user_id = 1`); n != 0 {
		t.Errorf("lists kept after user deletion: %d", n)
	}
}
