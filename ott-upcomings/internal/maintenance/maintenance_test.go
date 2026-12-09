package maintenance

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/mail"
)

var now = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func at(d time.Duration) string { return now.Add(-d).Format(timeLayout) }

func openStore(t *testing.T) *db.Store {
	t.Helper()
	s, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func mustExec(t *testing.T, s *db.Store, q string, args ...any) {
	t.Helper()
	if _, err := s.Writer.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, s *db.Store, q string) int {
	t.Helper()
	var n int
	if err := s.Writer.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func run(t *testing.T, s *db.Store, sender mail.Sender) Result {
	t.Helper()
	res, err := Run(context.Background(), s.Writer, sender, now)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func user(t *testing.T, s *db.Store, email, status string, created time.Duration) {
	t.Helper()
	mustExec(t, s, `INSERT INTO users (email, status, consent_at, notice_version, created_at) VALUES (?, ?, ?, 'v', ?)`,
		email, status, at(created), at(created))
	mustExec(t, s, `INSERT INTO login_codes (email, code_hmac, key_id, expires_at, created_at) VALUES (?, x'00', 1, ?, ?)`,
		email, at(created-10*time.Minute), at(created))
}

func TestUnverifiedAccountPurge(t *testing.T) {
	s := openStore(t)
	user(t, s, "old@example.com", "pending", 8*24*time.Hour)
	user(t, s, "young@example.com", "pending", 6*24*time.Hour)
	user(t, s, "active@example.com", "active", 30*24*time.Hour)
	res := run(t, s, nil)
	if res.PendingAccounts != 1 {
		t.Fatalf("purged %d pending accounts", res.PendingAccounts)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM users WHERE email = 'old@example.com'`) +
		count(t, s, `SELECT COUNT(*) FROM login_codes WHERE email = 'old@example.com'`); n != 0 {
		t.Error("the 8-day-old pending account or its code survived")
	}
	if count(t, s, `SELECT COUNT(*) FROM users`) != 2 {
		t.Error("a young pending or an active account was purged")
	}
}

func TestExpiredCodePurge(t *testing.T) {
	s := openStore(t)
	for email, expired := range map[string]time.Duration{"a@x.com": 25 * time.Hour, "b@x.com": 23 * time.Hour, "c@x.com": -5 * time.Minute} {
		mustExec(t, s, `INSERT INTO login_codes (email, code_hmac, key_id, expires_at, created_at) VALUES (?, x'00', 1, ?, ?)`, email, at(expired), at(expired))
	}
	if res := run(t, s, nil); res.Codes != 1 || count(t, s, `SELECT COUNT(*) FROM login_codes WHERE email = 'a@x.com'`) != 0 {
		t.Fatalf("codes purged %d", res.Codes)
	}
}

func TestSessionPurge(t *testing.T) {
	s := openStore(t)
	user(t, s, "a@example.com", "active", time.Hour)
	add := func(hash string, lastSeen, expiresIn time.Duration) {
		mustExec(t, s, `INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at, device_label) VALUES (1, ?, ?, ?, ?, 'd')`,
			hash, at(lastSeen), at(lastSeen), at(-expiresIn))
	}
	add("absolute", time.Hour, -time.Minute) // past its 30-day limit
	add("idle", 8*24*time.Hour, 10*24*time.Hour)
	add("live", time.Hour, 10*24*time.Hour)
	if res := run(t, s, nil); res.Sessions != 2 || count(t, s, `SELECT COUNT(*) FROM sessions WHERE token_hash = 'live'`) != 1 {
		t.Fatalf("sessions purged %d", res.Sessions)
	}
}

func TestOutboxPurgeAndRetry(t *testing.T) {
	s := openStore(t)
	add := func(status string, age time.Duration) {
		mustExec(t, s, `INSERT INTO email_outbox (to_email, kind, subject, body_text, body_html, status, next_attempt_at, created_at)
			VALUES ('a@example.com', 'login_code', 's', 't', 'h', ?, ?, ?)`, status, at(age), at(age))
	}
	add("sent", 8*24*time.Hour)
	add("failed", 8*24*time.Hour)
	add("sent", 6*24*time.Hour)
	add("pending", 8*24*time.Hour) // still due: retried, never purged
	sender := &countSender{}
	res := run(t, s, sender)
	if res.Outbox != 2 || res.Emails.Sent != 1 || sender.n != 1 {
		t.Fatalf("outbox purged %d, emails %+v", res.Outbox, res.Emails)
	}
	if count(t, s, `SELECT COUNT(*) FROM email_outbox`) != 2 {
		t.Error("wrong outbox rows remain")
	}
}

func TestRateLimitEventPurge(t *testing.T) {
	s := openStore(t)
	mustExec(t, s, `INSERT INTO auth_events (email_hash, kind, at) VALUES (x'01', 'code_sent', ?), (x'01', 'verify_failed', ?)`, at(25*time.Hour), at(time.Hour))
	mustExec(t, s, `INSERT INTO ip_events (ip_hash, kind, at) VALUES (x'01', 'code_request', ?), (x'01', 'code_request', ?)`, at(25*time.Hour), at(time.Hour))
	if res := run(t, s, nil); res.Events != 2 {
		t.Fatalf("events purged %d", res.Events)
	}
}

func TestPurgesAreBatched(t *testing.T) {
	s := openStore(t)
	for i := range Batch + 10 {
		mustExec(t, s, `INSERT INTO auth_events (email_hash, kind, at) VALUES (?, 'code_sent', ?)`, []byte{byte(i), byte(i >> 8)}, at(48*time.Hour))
	}
	if res := run(t, s, nil); res.Events != Batch {
		t.Fatalf("first run purged %d, want %d", res.Events, Batch)
	}
	if res := run(t, s, nil); res.Events != 10 {
		t.Fatalf("second run purged %d, want 10", res.Events)
	}
}

type countSender struct{ n int }

func (c *countSender) Send(context.Context, mail.Message) error { c.n++; return nil }
