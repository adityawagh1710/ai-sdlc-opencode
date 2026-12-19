package auth

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/mail"
)

type captureSender struct {
	mu   sync.Mutex
	sent []mail.Message
	got  chan struct{}
}

func newCapture() *captureSender { return &captureSender{got: make(chan struct{}, 64)} }

func (c *captureSender) Send(_ context.Context, m mail.Message) error {
	c.mu.Lock()
	c.sent = append(c.sent, m)
	c.mu.Unlock()
	c.got <- struct{}{}
	return nil
}

func (c *captureSender) waitFor(t *testing.T, n int) []mail.Message {
	t.Helper()
	for range n {
		select {
		case <-c.got:
		case <-time.After(5 * time.Second):
			t.Fatalf("expected %d emails", n)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]mail.Message(nil), c.sent...)
}

func newService(t *testing.T) (*Service, *db.Store, *captureSender) {
	t.Helper()
	s := openStore(t)
	c := newCapture()
	now := t0
	return &Service{DB: s.Writer, Keys: testKeys, Sender: c, Now: func() time.Time { return now }}, s, c
}

type tableCounts struct{ users, codes, authEvents, ipEvents, outbox int }

func counts(t *testing.T, s *db.Store) tableCounts {
	t.Helper()
	var c tableCounts
	if err := s.Writer.QueryRow(`SELECT (SELECT COUNT(*) FROM users), (SELECT COUNT(*) FROM login_codes),
		(SELECT COUNT(*) FROM auth_events), (SELECT COUNT(*) FROM ip_events), (SELECT COUNT(*) FROM email_outbox)`).
		Scan(&c.users, &c.codes, &c.authEvents, &c.ipEvents, &c.outbox); err != nil {
		t.Fatal(err)
	}
	return c
}

func addUser(t *testing.T, s *db.Store, email, name, status string) {
	t.Helper()
	if _, err := s.Writer.Exec(`INSERT INTO users (email, display_name, status, consent_at, notice_version, created_at)
		VALUES (?, ?, ?, 't', 'v', 't')`, email, name, status); err != nil {
		t.Fatal(err)
	}
}

func TestRequestCodeKnownAndUnknownLookTheSame(t *testing.T) {
	svc, s, sender := newService(t)
	addUser(t, s, "asha@example.com", "Asha", "active")
	ctx := context.Background()

	before := counts(t, s)
	known, err := svc.RequestCode(ctx, " Asha@Example.com ", "203.0.113.1")
	if err != nil {
		t.Fatal(err)
	}
	afterKnown := counts(t, s)
	unknown, err := svc.RequestCode(ctx, "nobody@example.com", "203.0.113.2")
	if err != nil {
		t.Fatal(err)
	}
	afterUnknown := counts(t, s)

	if known != unknown || known != (Outcome{}) {
		t.Fatalf("outcomes differ: %+v vs %+v", known, unknown)
	}
	// Both record one rate-limit event per address and per IP.
	for name, d := range map[string][2]int{
		"auth_events": {afterKnown.authEvents - before.authEvents, afterUnknown.authEvents - afterKnown.authEvents},
		"ip_events":   {afterKnown.ipEvents - before.ipEvents, afterUnknown.ipEvents - afterKnown.ipEvents},
	} {
		if d[0] != 1 || d[1] != 1 {
			t.Errorf("%s writes: known %d, unknown %d", name, d[0], d[1])
		}
	}
	// Only the known address gets a code and an email.
	if afterKnown.codes-before.codes != 1 || afterKnown.outbox-before.outbox != 1 {
		t.Errorf("known: %+v -> %+v", before, afterKnown)
	}
	if afterUnknown.codes != afterKnown.codes || afterUnknown.outbox != afterKnown.outbox || afterUnknown.users != before.users {
		t.Errorf("unknown wrote account data: %+v -> %+v", afterKnown, afterUnknown)
	}
	if sent := sender.waitFor(t, 1); len(sent) != 1 || sent[0].To != "asha@example.com" {
		t.Fatalf("sent %+v", sent)
	}
}

func TestRateLimitedOutcomeIsTheSameForKnownAndUnknown(t *testing.T) {
	svc, s, _ := newService(t)
	addUser(t, s, "asha@example.com", "", "active")
	ctx := context.Background()
	for _, email := range []string{"asha@example.com", "nobody@example.com"} {
		if _, err := svc.RequestCode(ctx, email, "203.0.113.9"); err != nil {
			t.Fatal(err)
		}
	}
	known, _ := svc.RequestCode(ctx, "asha@example.com", "203.0.113.10")
	unknown, _ := svc.RequestCode(ctx, "nobody@example.com", "203.0.113.11")
	if known != unknown || known.RetryAfter != 30*time.Second {
		t.Fatalf("known %+v unknown %+v", known, unknown)
	}
}

func TestSignupCreatesAPendingAccountAndSendsACode(t *testing.T) {
	svc, s, sender := newService(t)
	out, err := svc.Signup(context.Background(), SignupInput{Email: "New@Example.com", DisplayName: " Ravi ", Consent: true, NoticeVersion: NoticeVersion, IP: "203.0.113.1"})
	if err != nil || out != (Outcome{}) {
		t.Fatalf("%+v %v", out, err)
	}
	var status, name, consent, version string
	if err := s.Writer.QueryRow(`SELECT status, display_name, consent_at, notice_version FROM users WHERE email = 'new@example.com'`).
		Scan(&status, &name, &consent, &version); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || name != "Ravi" || consent != t0.Format(timeLayout) || version != NoticeVersion {
		t.Errorf("account %s %q %s %s", status, name, consent, version)
	}
	if sent := sender.waitFor(t, 1); sent[0].To != "new@example.com" {
		t.Fatalf("sent %+v", sent)
	}
}

func TestSignupWithAnExistingEmailOnlySendsACode(t *testing.T) {
	svc, s, sender := newService(t)
	addUser(t, s, "asha@example.com", "Asha", "active")
	before := counts(t, s)
	out, err := svc.Signup(context.Background(), SignupInput{Email: "asha@example.com", DisplayName: "Changed", Consent: true, IP: "203.0.113.1"})
	if err != nil || out != (Outcome{}) {
		t.Fatalf("%+v %v", out, err)
	}
	var name, status string
	if err := s.Writer.QueryRow(`SELECT display_name, status FROM users WHERE email = 'asha@example.com'`).Scan(&name, &status); err != nil {
		t.Fatal(err)
	}
	if after := counts(t, s); name != "Asha" || status != "active" || after.users != before.users {
		t.Errorf("account changed: %q %s, users %d -> %d", name, status, before.users, after.users)
	}
	sender.waitFor(t, 1)
}

func TestSignupRejections(t *testing.T) {
	svc, s, _ := newService(t)
	cases := map[string]struct {
		in   SignupInput
		want error
	}{
		"no consent":     {SignupInput{Email: "a@example.com"}, ErrConsentRequired},
		"stale notice":   {SignupInput{Email: "a@example.com", Consent: true, NoticeVersion: "2020-01-01"}, ErrConsentRequired},
		"bad name":       {SignupInput{Email: "a@example.com", Consent: true, DisplayName: "<b>x</b>"}, ErrInvalidDisplayName},
		"bad email":      {SignupInput{Email: "a@@example", Consent: true}, ErrInvalidEmail},
		"bad email only": {SignupInput{Email: "nope"}, ErrInvalidEmail},
	}
	for name, c := range cases {
		if _, err := svc.Signup(context.Background(), c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", name, err, c.want)
		}
	}
	if _, err := svc.RequestCode(context.Background(), "nope", "203.0.113.1"); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("request-code bad email: %v", err)
	}
	if c := counts(t, s); c != (tableCounts{}) {
		t.Errorf("rejected requests wrote rows: %+v", c)
	}
}

func TestServiceKickAndCloseAreRaceSafe(t *testing.T) {
	s := openStore(t)
	for range 200 {
		svc := &Service{DB: s.Writer, Keys: testKeys, Sender: newCapture(), Now: func() time.Time { return t0 }}
		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			svc.kick()
		}()
		go func() {
			defer wg.Done()
			svc.Close()
		}()
		go func() {
			defer wg.Done()
			svc.Close()
		}()
		wg.Wait()
		// Subsequent kicks after Close must be no-ops.
		svc.kick()
	}
}
