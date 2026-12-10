package db

import (
	"context"
	"testing"
)

func TestMigrations005And006WatchlistTables(t *testing.T) {
	s := openTemp(t)
	for _, table := range []string{"watchlists", "watchlist_items", "title_preferences", "reminders", "reminder_sends", "user_platforms", "job_lock"} {
		if n := countRows(t, s, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table); n != 1 {
			t.Errorf("table %s missing", table)
		}
	}
	for _, index := range []string{"watchlist_items_title", "watchlists_one_default", "reminders_due", "reminders_title", "email_outbox_user_kind", "releases_updated"} {
		if n := countRows(t, s, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?", index); n != 1 {
			t.Errorf("index %s missing", index)
		}
	}
}

// Deleting a user removes their rows from all four per-user tables.
func TestMigration005UserDeletionCascades(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (1, 'a@example.com', 'active', 't', 'v', 't')`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (1, 't1', 'T', 't', 'movie', 'tmdb')`,
		`INSERT INTO watchlists (id, user_id, name, name_key, is_default, created_at) VALUES (1, 1, 'Watchlist', 'watchlist', 1, 't')`,
		`INSERT INTO watchlist_items (list_id, title_id, added_at) VALUES (1, 1, 't')`,
		`INSERT INTO title_preferences (user_id, title_id, preferred_platform) VALUES (1, 1, 'netflix')`,
		`INSERT INTO reminders (id, user_id, title_id, lead, state, created_at) VALUES (1, 1, 1, '1d', 'waiting', 't')`,
		`INSERT INTO reminder_sends (reminder_id, target_at, sent_at) VALUES (1, 't', 't')`,
		`INSERT INTO user_platforms (user_id, platform) VALUES (1, 'netflix')`,
	} {
		if _, err := s.Writer.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	var enabled int
	if err := s.Writer.QueryRowContext(ctx, `SELECT reminder_emails_enabled FROM users WHERE id = 1`).Scan(&enabled); err != nil || enabled != 1 {
		t.Fatalf("reminder_emails_enabled default = %d %v", enabled, err)
	}
	if _, err := s.Writer.ExecContext(ctx, `INSERT INTO reminders (user_id, title_id, lead, state, created_at) VALUES (1, 1, '2h', 'waiting', 't')`); err == nil {
		t.Error("unknown lead accepted")
	}
	if _, err := s.Writer.ExecContext(ctx, `DELETE FROM users WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"watchlists", "watchlist_items", "title_preferences", "reminders", "reminder_sends", "user_platforms"} {
		if n := countRows(t, s, "SELECT COUNT(*) FROM "+table); n != 0 {
			t.Errorf("%s keeps %d rows after the user is deleted", table, n)
		}
	}
}
