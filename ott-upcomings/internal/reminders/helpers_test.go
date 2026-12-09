package reminders

import (
	"context"
	"path/filepath"
	"testing"

	"ott-tracker/internal/db"
)

func openStore(t *testing.T) *db.Store {
	t.Helper()
	s, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "r.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func mustExec(t testing.TB, s *db.Store, q string, args ...any) {
	t.Helper()
	if _, err := s.Writer.ExecContext(context.Background(), q, args...); err != nil {
		t.Fatal(q, err)
	}
}

// addUser creates an active user with the given id and email.
func addUser(t testing.TB, s *db.Store, id int64, email string) {
	t.Helper()
	mustExec(t, s, `INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (?, ?, 'active', 't', 'v', 't')`, id, email)
}

// addTitle creates title id with one release per (platform, at, precision).
func addTitle(t testing.TB, s *db.Store, id int64, name string, rels ...[3]string) {
	t.Helper()
	mustExec(t, s, `INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (?, ?, ?, ?, 'movie', 'tmdb')`,
		id, "t"+name, name, name)
	for _, r := range rels {
		var at any
		if r[1] != "" {
			at = r[1]
		}
		mustExec(t, s, `INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (?, ?, ?, ?, 'tmdb')`, id, r[0], at, r[2])
	}
}

type reminderRow struct {
	Lead, State                  string
	TargetAt, DueAt, Note, OldAt *string
	SentFor                      *string
}

func reminderRows(t testing.TB, s *db.Store, userID, titleID int64) map[string]reminderRow {
	t.Helper()
	rows, err := s.Writer.Query(`SELECT lead, state, target_at, due_at, note, note_old_at, sent_for_target_at FROM reminders
		WHERE user_id = ? AND title_id = ?`, userID, titleID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]reminderRow{}
	for rows.Next() {
		var r reminderRow
		if err := rows.Scan(&r.Lead, &r.State, &r.TargetAt, &r.DueAt, &r.Note, &r.OldAt, &r.SentFor); err != nil {
			t.Fatal(err)
		}
		out[r.Lead] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}
