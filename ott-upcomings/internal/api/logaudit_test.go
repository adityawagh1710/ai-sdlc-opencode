package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"ott-tracker/internal/config"
	"ott-tracker/internal/mail"
)

// syncBuffer is a goroutine-safe log sink (the email worker logs from its own goroutine).
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// failingInbox records messages but fails the first send, so delivery errors are logged too.
type failingInbox struct {
	inbox
	failed bool
}

func (f *failingInbox) Send(ctx context.Context, m mail.Message) error {
	f.mu.Lock()
	first := !f.failed
	f.failed = true
	f.mu.Unlock()
	if first {
		return errors.New("smtp: 550 mailbox " + m.To + " unavailable")
	}
	return f.inbox.Send(ctx, m)
}

// Logs captured through sign-up, a failed and a successful sign-in, sign-out
// and a failed delivery contain no code, no token and no unmasked email.
func TestLogsHoldNoCodesTokensOrEmails(t *testing.T) {
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	setupAccounts(t)
	box := &failingInbox{}
	newSender = func(config.Auth) mail.Sender { return box }
	email := "asha.k@example.com"

	if w := call(Signup, "POST", `{"email":"`+email+`","consent":true}`, ""); w.Code != http.StatusAccepted {
		t.Fatal(w.Code)
	}
	// The first send fails and is retried after a minute; run the retry like the maintenance job would.
	time.Sleep(200 * time.Millisecond)
	if _, err := mail.Deliver(context.Background(), svcCache.DB, box, fixedNow.Add(2*time.Minute), 10); err != nil {
		t.Fatal(err)
	}
	code := box.codeFor(t, email, 1)
	if w := call(VerifyCode, "POST", `{"email":"`+email+`","code":"000000"}`, ""); w.Code != http.StatusBadRequest && code != "000000" {
		t.Fatal(w.Code)
	}
	w := call(VerifyCode, "POST", `{"email":"`+email+`","code":"`+code+`"}`, "")
	token := sessionCookie(w)
	if token == "" {
		t.Fatalf("sign in failed: %d %s", w.Code, w.Body)
	}
	call(Logout, "POST", "", token)
	time.Sleep(100 * time.Millisecond)

	out := logs.String()
	if !strings.Contains(out, "a***@example.com") {
		t.Fatalf("expected masked email in logs:\n%s", out)
	}
	for name, secret := range map[string]string{"code": code, "token": token, "email": email, "local part": "asha.k"} {
		if strings.Contains(out, secret) {
			t.Errorf("logs contain the %s:\n%s", name, out)
		}
	}
	if m := regexp.MustCompile(`\b\d{6}\b`).FindString(out); m != "" {
		t.Errorf("logs contain a 6-digit number %q:\n%s", m, out)
	}
}
