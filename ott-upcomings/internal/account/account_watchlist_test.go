package account

import (
	"context"
	"slices"
	"testing"

	"ott-tracker/internal/auth"
)

// followTitle gives the user a watchlist entry, a reminder and platform preferences.
func followTitle(t *testing.T, id int64) []string {
	t.Helper()
	return []string{
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (42, 't42', 'Pushpa 3', 'pushpa 3', 'movie', 'tmdb')`,
		`INSERT INTO watchlist (user_id, title_id, preferred_platform, added_at) VALUES (?, 42, NULL, '2026-12-09T10:00:00Z')`,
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
	if len(e.Watchlist) != 1 || e.Watchlist[0].Title != "Pushpa 3" || len(e.Reminders) != 1 || e.Reminders[0].Offset != "1d" ||
		!slices.Equal(e.Platforms, []string{"netflix", "zee5"}) || !e.ReminderEmails {
		t.Fatalf("export %+v", e)
	}
	if err := Delete(context.Background(), s.Writer, keys, id); err != nil {
		t.Fatal(err)
	}
	if refs := references(t, s, id, "asha@example.com", auth.EmailHash(keys, "asha@example.com")); len(refs) > 0 {
		t.Fatalf("rows still reference the deleted user: %v", refs)
	}
	for _, table := range []string{"watchlist", "reminders", "reminder_sends", "user_platforms"} {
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
