package account

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/db"
	"ott-tracker/internal/mail"
)

var (
	keys = auth.Keys{Current: []byte(strings.Repeat("k", 32))}
	t0   = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
)

type nopSender struct{}

func (nopSender) Send(context.Context, mail.Message) error { return nil }

func openStore(t *testing.T) *db.Store {
	t.Helper()
	s, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "acct.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// signedIn creates an active account through the real flows and returns its id and session token.
func signedIn(t *testing.T, s *db.Store, email string, ip string) (int64, string) {
	t.Helper()
	ctx := context.Background()
	svc := &auth.Service{DB: s.Writer, Keys: keys, Sender: nopSender{}, Now: func() time.Time { return t0 }}
	if _, err := svc.Signup(ctx, auth.SignupInput{Email: email, DisplayName: "Asha", Consent: true, IP: ip}); err != nil {
		t.Fatal(err)
	}
	// The code is only in the outbox body; read it back as the email would deliver it.
	var body string
	if err := s.Writer.QueryRow(`SELECT body_text FROM email_outbox WHERE to_email = ? ORDER BY id DESC`, email).Scan(&body); err != nil {
		t.Fatal(err)
	}
	var code string
	for _, f := range strings.Fields(body) {
		if len(f) == 6 && strings.Trim(f, "0123456789") == "" {
			code = f
		}
	}
	// One failed attempt too, so auth_events holds both kinds of rows for this address.
	if code != "000000" {
		if _, ok, _ := svc.VerifyAndSignIn(ctx, email, "000000", "", ""); ok {
			t.Fatal("wrong code accepted")
		}
	}
	in, ok, err := svc.VerifyAndSignIn(ctx, email, code, "", "Firefox/140.0 Linux")
	if err != nil || !ok {
		t.Fatalf("sign in: %v %v", ok, err)
	}
	return userID(t, s, email), in.Token
}

func userID(t *testing.T, s *db.Store, email string) int64 {
	t.Helper()
	var id int64
	if err := s.Writer.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestUpdateDisplayName(t *testing.T) {
	s := openStore(t)
	id, _ := signedIn(t, s, "asha@example.com", "203.0.113.1")
	p, err := UpdateDisplayName(context.Background(), s.Writer, id, "  Asha K ")
	if err != nil || p.DisplayName == nil || *p.DisplayName != "Asha K" {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err = UpdateDisplayName(context.Background(), s.Writer, id, ""); err != nil || p.DisplayName != nil {
		t.Fatalf("clearing: %+v %v", p, err)
	}
	if _, err := UpdateDisplayName(context.Background(), s.Writer, id, "<b>x</b>"); !errors.Is(err, auth.ErrInvalidDisplayName) {
		t.Fatalf("invalid name: %v", err)
	}
}

func TestExportHasTheUsersDataAndNoSecrets(t *testing.T) {
	s := openStore(t)
	id, token := signedIn(t, s, "asha@example.com", "203.0.113.1")
	e, err := BuildExport(context.Background(), s.Reader, id, t0)
	if err != nil {
		t.Fatal(err)
	}
	if e.Profile.Email != "asha@example.com" || e.Consent.NoticeVersion != auth.NoticeVersion || !e.Consent.At.Equal(t0) ||
		len(e.Sessions) != 1 || e.Sessions[0].DeviceLabel != "Firefox on Linux" || len(e.Emails) != 1 || e.Watchlist == nil {
		t.Fatalf("export %+v", e)
	}
	raw, _ := json.Marshal(e)
	var hash, mac []byte
	_ = s.Writer.QueryRow(`SELECT token_hash FROM sessions`).Scan(&hash)
	_ = s.Writer.QueryRow(`SELECT code_hmac FROM login_codes`).Scan(&mac)
	for name, secret := range map[string]string{"token": token, "token hash": fmt.Sprintf("%x", hash), "code mac": fmt.Sprintf("%x", mac)} {
		if strings.Contains(strings.ToLower(string(raw)), secret) {
			t.Errorf("export contains the %s", name)
		}
	}
	if strings.Contains(string(raw), "body") || strings.Contains(string(raw), "sign-in code is") {
		t.Error("export contains an email body")
	}
}

func TestDeleteLeavesNoTrace(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	id, token := signedIn(t, s, "asha@example.com", "203.0.113.1")
	otherID, otherToken := signedIn(t, s, "ravi@example.com", "203.0.113.2")
	if err := Delete(ctx, s.Writer, keys, id); err != nil {
		t.Fatal(err)
	}
	if refs := references(t, s, id, "asha@example.com", auth.EmailHash(keys, "asha@example.com")); len(refs) > 0 {
		t.Fatalf("rows still reference the deleted user: %v", refs)
	}
	if _, ok, _ := auth.LookupSession(ctx, s.Reader, s.Writer, token, t0); ok {
		t.Error("the deleted user's session still works")
	}
	if _, ok, _ := auth.LookupSession(ctx, s.Reader, s.Writer, otherToken, t0); !ok || userID(t, s, "ravi@example.com") != otherID {
		t.Error("deleting one user affected another")
	}
	if err := Delete(ctx, s.Writer, keys, id); err == nil {
		t.Error("deleting a missing user succeeded")
	}
}

func TestResignupAfterDeletionStartsFresh(t *testing.T) {
	s := openStore(t)
	id, _ := signedIn(t, s, "asha@example.com", "203.0.113.1")
	if err := Delete(context.Background(), s.Writer, keys, id); err != nil {
		t.Fatal(err)
	}
	svc := &auth.Service{DB: s.Writer, Keys: keys, Sender: nopSender{}, Now: func() time.Time { return t0.Add(24 * time.Hour) }}
	if _, err := svc.Signup(context.Background(), auth.SignupInput{Email: "asha@example.com", Consent: true, IP: "203.0.113.9"}); err != nil {
		t.Fatal(err)
	}
	var status string
	var name sql.NullString
	var sessions int
	_ = s.Writer.QueryRow(`SELECT status, display_name FROM users WHERE email = 'asha@example.com'`).Scan(&status, &name)
	_ = s.Writer.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions)
	if status != "pending" || name.Valid || sessions != 0 {
		t.Fatalf("re-sign-up kept old data: %s %v sessions=%d", status, name, sessions)
	}
}

// references scans every column of every table for the user's id (in user_id
// columns), email or email hash, so tables added by later changes are covered too.
func references(t *testing.T, s *db.Store, id int64, email string, hash []byte) []string {
	t.Helper()
	var found []string
	for _, table := range tableNames(t, s) {
		found = append(found, scanTable(t, s, table, id, email, hash)...)
	}
	return found
}

func tableNames(t *testing.T, s *db.Store) []string {
	t.Helper()
	rows, err := s.Writer.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND sql NOT LIKE '%VIRTUAL%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func scanTable(t *testing.T, s *db.Store, table string, id int64, email string, hash []byte) []string {
	t.Helper()
	rows, err := s.Writer.Query(`SELECT * FROM "` + table + `"`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	cols, _ := rows.Columns()
	var found []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		for i, v := range vals {
			if matches(v, cols[i], id, email, hash) {
				found = append(found, table+"."+cols[i])
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return found
}

func matches(v any, col string, id int64, email string, hash []byte) bool {
	switch x := v.(type) {
	case string:
		return strings.Contains(x, email)
	case []byte:
		return string(x) == string(hash) || strings.Contains(string(x), email)
	case int64:
		return col == "user_id" && x == id
	}
	return false
}
