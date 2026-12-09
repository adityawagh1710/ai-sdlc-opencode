package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestVerifyAndSignInActivatesAndStartsASession(t *testing.T) {
	svc, s, sender := newService(t)
	ctx := context.Background()
	if _, err := svc.Signup(ctx, SignupInput{Email: "new@example.com", DisplayName: "Ravi", Consent: true, IP: "203.0.113.1"}); err != nil {
		t.Fatal(err)
	}
	code := codeFrom(t, sender.waitFor(t, 1)[0].Text)
	in, ok, err := svc.VerifyAndSignIn(ctx, "NEW@example.com", code, "", "Firefox/140.0 (X11; Linux)")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if in.Profile.Status != "active" || in.Profile.Email != "new@example.com" || *in.Profile.DisplayName != "Ravi" {
		t.Errorf("profile %+v", in.Profile)
	}
	if _, ok := lookup(t, s, in.Token, t0); !ok {
		t.Error("the new session does not authenticate")
	}
	if _, ok, _ := svc.VerifyAndSignIn(ctx, "new@example.com", code, "", ""); ok {
		t.Error("code reused")
	}
}

func TestVerifyFailuresAreGenericAndCounted(t *testing.T) {
	svc, s, sender := newService(t)
	ctx := context.Background()
	addUser(t, s, "asha@example.com", "", "active")
	if _, err := svc.RequestCode(ctx, "asha@example.com", "203.0.113.1"); err != nil {
		t.Fatal(err)
	}
	code := codeFrom(t, sender.waitFor(t, 1)[0].Text)
	for _, tc := range []struct{ email, code string }{
		{"asha@example.com", wrong(code)}, {"nobody@example.com", code}, {"asha@example.com", "abc"},
	} {
		if in, ok, err := svc.VerifyAndSignIn(ctx, tc.email, tc.code, "", ""); ok || err != nil || in != (SignIn{}) {
			t.Errorf("%+v: ok=%v err=%v", tc, ok, err)
		}
	}
	var failures int
	if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM auth_events WHERE kind = 'verify_failed'`).Scan(&failures); err != nil || failures != 3 {
		t.Fatalf("failures recorded %d %v", failures, err)
	}
	if _, _, err := svc.VerifyAndSignIn(ctx, "bad", code, "", ""); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("malformed email: %v", err)
	}
}

func TestLockedAddressFailsEvenWithTheCorrectCode(t *testing.T) {
	svc, s, sender := newService(t)
	ctx := context.Background()
	addUser(t, s, "asha@example.com", "", "active")
	now := t0
	svc.Now = func() time.Time { return now }
	// 20 wrong guesses across several codes.
	for round := range 4 {
		now = t0.Add(time.Duration(round) * 31 * time.Second)
		if _, err := svc.RequestCode(ctx, "asha@example.com", "203.0.113.1"); err != nil {
			t.Fatal(err)
		}
		code := codeFrom(t, sender.waitFor(t, 1)[round].Text)
		for range 5 {
			if _, ok, err := svc.VerifyAndSignIn(ctx, "asha@example.com", wrong(code), "", ""); ok || err != nil {
				t.Fatalf("wrong code: ok=%v err=%v", ok, err)
			}
		}
	}
	now = t0.Add(10 * time.Minute)
	if _, err := svc.RequestCode(ctx, "asha@example.com", "203.0.113.2"); err != nil {
		t.Fatal(err)
	}
	code := codeFrom(t, sender.waitFor(t, 1)[4].Text)
	if _, ok, _ := svc.VerifyAndSignIn(ctx, "asha@example.com", code, "", ""); ok {
		t.Fatal("correct code accepted after 20 failures")
	}
}

func TestEndSession(t *testing.T) {
	s := openStore(t)
	_, token := userWithSession(t, s, "asha@example.com", t0)
	if err := EndSession(context.Background(), s.Writer, ""); err != nil {
		t.Fatal(err)
	}
	if err := EndSession(context.Background(), s.Writer, token); err != nil {
		t.Fatal(err)
	}
	if _, ok := lookup(t, s, token, t0); ok {
		t.Fatal("ended session still works")
	}
}

func codeFrom(t *testing.T, text string) string {
	t.Helper()
	for _, f := range strings.Fields(text) {
		if len(f) == 6 && wellFormed(f) {
			return f
		}
	}
	t.Fatalf("no code in %q", text)
	return ""
}
