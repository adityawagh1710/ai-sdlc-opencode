package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"ott-tracker/internal/db"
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

func TestGuessingWhileLockedDoesNotExtendTheLock(t *testing.T) {
	svc, _, sender := newService(t)
	ctx := context.Background()
	now := t0
	svc.Now = func() time.Time { return now }
	if _, err := svc.Signup(ctx, SignupInput{Email: "asha@example.com", Consent: true, IP: "203.0.113.1"}); err != nil {
		t.Fatal(err)
	}
	code := codeFrom(t, sender.waitFor(t, 1)[0].Text)
	for range VerifyFailCap.Max {
		if _, ok, err := svc.VerifyAndSignIn(ctx, "asha@example.com", wrong(code), "", ""); ok || err != nil {
			t.Fatalf("wrong code: ok=%v err=%v", ok, err)
		}
	}
	// An attacker keeps guessing every 10 minutes for the whole lock.
	for now = t0.Add(10 * time.Minute); now.Before(t0.Add(VerifyFailCap.Window)); now = now.Add(10 * time.Minute) {
		if _, ok, err := svc.VerifyAndSignIn(ctx, "asha@example.com", "000000", "", ""); ok || err != nil {
			t.Fatalf("guess while locked: ok=%v err=%v", ok, err)
		}
	}
	now = t0.Add(VerifyFailCap.Window + time.Minute)
	if _, err := svc.RequestCode(ctx, "asha@example.com", "203.0.113.2"); err != nil {
		t.Fatal(err)
	}
	fresh := codeFrom(t, sender.waitFor(t, 1)[1].Text)
	if _, ok, err := svc.VerifyAndSignIn(ctx, "asha@example.com", fresh, "", ""); !ok || err != nil {
		t.Fatalf("correct code refused 24h after the first failure: ok=%v err=%v", ok, err)
	}
}

// Whatever the guess times, at most VerifyFailCap.Max failures are ever
// recorded in one window, so guessing while locked can't keep the lock alive.
func TestRecordedFailuresNeverExceedTheCap(t *testing.T) {
	svc, s, _ := newService(t)
	ctx := context.Background()
	var run atomic.Int32
	rapid.Check(t, func(rt *rapid.T) {
		n := run.Add(1)
		email := fmt.Sprintf("g%d@example.com", n)
		gaps := rapid.SliceOfN(rapid.Int64Range(0, 3600), 1, 120).Draw(rt, "gaps")
		now := t0.Add(time.Duration(n) * 30 * 24 * time.Hour) // runs don't share windows
		svc.Now = func() time.Time { return now }
		for _, g := range gaps {
			now = now.Add(time.Duration(g) * time.Second)
			if _, ok, err := svc.VerifyAndSignIn(ctx, email, "000000", "", ""); ok || err != nil {
				rt.Fatalf("guess: ok=%v err=%v", ok, err)
			}
		}
		if got := maxInWindow(failureTimes(rt, s, email), VerifyFailCap.Window); got > VerifyFailCap.Max {
			rt.Fatalf("%d failures recorded within %v, cap %d", got, VerifyFailCap.Window, VerifyFailCap.Max)
		}
	})
}

func failureTimes(rt *rapid.T, s *db.Store, email string) []time.Time {
	rows, err := s.Writer.Query(`SELECT at FROM auth_events WHERE email_hash = ? AND kind = ?`, emailHash(testKeys, email), eventVerifyFailed)
	if err != nil {
		rt.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []time.Time
	for rows.Next() {
		var at string
		if err := rows.Scan(&at); err != nil {
			rt.Fatal(err)
		}
		ts, err := time.Parse(timeLayout, at)
		if err != nil {
			rt.Fatal(err)
		}
		out = append(out, ts)
	}
	if err := rows.Err(); err != nil {
		rt.Fatal(err)
	}
	return out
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
