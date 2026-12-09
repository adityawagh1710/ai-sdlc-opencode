package db

import (
	"context"
	"testing"
)

func TestMigration004AuthTables(t *testing.T) {
	s := openTemp(t)
	for _, table := range []string{"users", "login_codes", "auth_events", "ip_events", "sessions", "email_outbox"} {
		if n := countRows(t, s, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table); n != 1 {
			t.Errorf("table %s missing", table)
		}
	}
	for _, index := range []string{"auth_events_lookup", "ip_events_lookup", "sessions_user", "email_outbox_due", "email_outbox_user", "email_outbox_to"} {
		if n := countRows(t, s, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?", index); n != 1 {
			t.Errorf("index %s missing", index)
		}
	}
}

func TestMigration004Constraints(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	exec := func(q string, args ...any) error {
		_, err := s.Writer.ExecContext(ctx, q, args...)
		return err
	}
	const user = `INSERT INTO users (email, status, consent_at, notice_version, created_at) VALUES (?, ?, 't', 'v', 't')`
	if err := exec(user, "a@example.com", "pending"); err != nil {
		t.Fatal(err)
	}
	if exec(user, "a@example.com", "pending") == nil {
		t.Error("duplicate email accepted")
	}
	if exec(user, "b@example.com", "banned") == nil {
		t.Error("unknown status accepted")
	}
	if exec(`INSERT INTO auth_events (email_hash, kind, at) VALUES (x'00', 'other', 't')`) == nil {
		t.Error("unknown auth event kind accepted")
	}
	if exec(`INSERT INTO login_codes (email, code_hmac, key_id, expires_at, created_at) VALUES ('a@example.com', x'00', 1, 't', 't')`) != nil ||
		exec(`INSERT INTO login_codes (email, code_hmac, key_id, expires_at, created_at) VALUES ('a@example.com', x'01', 1, 't', 't')`) == nil {
		t.Error("login_codes must hold exactly one row per email")
	}
	if exec(`INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at, device_label) VALUES (999, x'01', 't', 't', 't', 'd')`) == nil {
		t.Error("session for a missing user accepted")
	}
	if err := exec(`INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at, device_label) VALUES (1, x'01', 't', 't', 't', 'd')`); err != nil {
		t.Fatal(err)
	}
	if exec(`INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at, device_label) VALUES (1, x'01', 't', 't', 't', 'd')`) == nil {
		t.Error("duplicate token hash accepted")
	}
	if err := exec(`INSERT INTO email_outbox (to_email, kind, subject, body_text, body_html, next_attempt_at, created_at, user_id)
		VALUES ('a@example.com', 'login_code', 's', 't', 'h', 't', 't', 1)`); err != nil {
		t.Fatal(err)
	}
	if exec(`UPDATE email_outbox SET status = 'lost'`) == nil {
		t.Error("unknown outbox status accepted")
	}

	// Deleting the user cascades to sessions and linked outbox rows.
	if err := exec(`DELETE FROM users WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "SELECT (SELECT COUNT(*) FROM sessions) + (SELECT COUNT(*) FROM email_outbox)"); n != 0 {
		t.Errorf("%d rows survived the user's deletion", n)
	}
}
