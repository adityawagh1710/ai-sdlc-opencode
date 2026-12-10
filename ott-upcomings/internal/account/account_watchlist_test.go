package account

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/db"
)

// followTitle gives the user a watchlist entry, a reminder and platform preferences.
func followTitle(t *testing.T, id int64) []string {
	t.Helper()
	return []string{
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (42, 't42', 'Pushpa 3', 'pushpa 3', 'movie', 'tmdb')`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (43, 't43', 'Kalki 2', 'kalki 2', 'movie', 'tmdb')`,
		`INSERT INTO watchlists (id, user_id, name, name_key, is_default, created_at) VALUES (5, ?, 'Watchlist', 'watchlist', 1, '2026-12-01T00:00:00Z')`,
		`INSERT INTO watchlists (id, user_id, name, name_key, is_default, created_at) VALUES (6, ?, 'Kids', 'kids', 0, '2026-12-02T00:00:00Z')`,
		`INSERT INTO watchlists (id, user_id, name, name_key, is_default, created_at) VALUES (8, ?, 'Empty', 'empty', 0, '2026-12-03T00:00:00Z')`,
		`INSERT INTO watchlist_items (list_id, title_id, added_at) VALUES (5, 42, '2026-12-09T10:00:00Z'), (6, 42, '2026-12-09T11:00:00Z'), (6, 43, '2026-12-09T12:00:00Z')`,
		`INSERT INTO title_preferences (user_id, title_id, preferred_platform) VALUES (?, 42, 'netflix')`,
		`INSERT INTO reminders (id, user_id, title_id, lead, state, created_at) VALUES (7, ?, 42, '1d', 'waiting', 't')`,
		`INSERT INTO reminder_sends (reminder_id, target_at, sent_at) VALUES (7, 't', 't')`,
		`INSERT INTO user_platforms (user_id, platform) VALUES (?, 'netflix'), (?, 'zee5')`,
	}
}

func TestExportIncludesWatchlistRemindersAndPlatforms(t *testing.T) {
	s := openStore(t)
	id, _ := signedIn(t, s, "asha@example.com", "203.0.113.1")
	for _, q := range followTitle(t, id) {
		args := []any{}
		for range countParams(q) {
			args = append(args, id)
		}
		if _, err := s.Writer.Exec(q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	e, err := BuildExport(context.Background(), s.Reader, id, t0)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Lists) != 3 || e.Lists[0].Name != "Watchlist" || !e.Lists[0].IsDefault || len(e.Lists[0].Items) != 1 ||
		e.Lists[1].Name != "Kids" || e.Lists[1].IsDefault || len(e.Lists[1].Items) != 2 || e.Lists[1].Items[1].Title != "Kalki 2" ||
		e.Lists[1].Items[0].PreferredPlatform == nil || *e.Lists[1].Items[0].PreferredPlatform != "netflix" ||
		e.Lists[2].Name != "Empty" || e.Lists[2].Items == nil || len(e.Lists[2].Items) != 0 || len(e.Reminders) != 1 || e.Reminders[0].Offset != "1d" ||
		!slices.Equal(e.Platforms, []string{"netflix", "zee5"}) || !e.ReminderEmails {
		t.Fatalf("export %+v", e)
	}
	if err := Delete(context.Background(), s.Writer, keys, id); err != nil {
		t.Fatal(err)
	}
	if refs := references(t, s, id, "asha@example.com", auth.EmailHash(keys, "asha@example.com")); len(refs) > 0 {
		t.Fatalf("rows still reference the deleted user: %v", refs)
	}
	for _, table := range []string{"watchlists", "watchlist_items", "title_preferences", "reminders", "reminder_sends", "user_platforms"} {
		var n int
		if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s keeps %d rows %v", table, n, err)
		}
	}
}

func countParams(q string) int {
	n := 0
	for _, c := range q {
		if c == '?' {
			n++
		}
	}
	return n
}

// An export taken after upgrading a pre-lists database shows the old entries
// in the default list, with their preferred platform and reminders.
func TestExportAfterListsMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	w, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateTo(ctx, w, 5); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (1, 'a@example.com', 'active', '2026-12-01T00:00:00Z', 'v', '2026-12-01T00:00:00Z')`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (42, 't42', 'Pushpa 3', 'pushpa 3', 'movie', 'tmdb'), (43, 't43', 'Kalki 2', 'kalki 2', 'movie', 'tmdb')`,
		`INSERT INTO watchlist (user_id, title_id, preferred_platform, added_at) VALUES (1, 42, 'netflix', '2026-12-02T00:00:00Z'), (1, 43, NULL, '2026-12-03T00:00:00Z')`,
		`INSERT INTO reminders (user_id, title_id, lead, state, created_at) VALUES (1, 42, '1d', 'waiting', 't')`,
	} {
		if _, err := w.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	_ = w.Close()
	s, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	e, err := BuildExport(ctx, s.Reader, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Lists) != 1 || !e.Lists[0].IsDefault || e.Lists[0].Name != "Watchlist" || len(e.Lists[0].Items) != 2 {
		t.Fatalf("lists %+v", e.Lists)
	}
	first := e.Lists[0].Items[0]
	if first.TitleID != 42 || first.PreferredPlatform == nil || *first.PreferredPlatform != "netflix" || first.AddedAt != "2026-12-02T00:00:00Z" ||
		e.Lists[0].Items[1].PreferredPlatform != nil || len(e.Reminders) != 1 {
		t.Fatalf("export %+v", e)
	}
}
