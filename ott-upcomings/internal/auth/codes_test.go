package auth

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"ott-tracker/internal/db"
	"ott-tracker/internal/db/dbtest"
)

var (
	testKeys = Keys{Current: []byte(strings.Repeat("c", 32))}
	t0       = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
)

func openStore(t testing.TB) *db.Store {
	t.Helper()
	s := dbtest.Open(t)
	return s
}

func inTx[T any](t testing.TB, s *db.Store, fn func(*sql.Tx) (T, error)) T {
	t.Helper()
	tx, err := s.Writer.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := fn(tx)
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return v
}

func issue(t testing.TB, s *db.Store, k Keys, email string, now time.Time) string {
	t.Helper()
	return inTx(t, s, func(tx *sql.Tx) (string, error) { return IssueCode(context.Background(), tx, k, email, now) })
}

func verify(t testing.TB, s *db.Store, k Keys, email, code string, now time.Time) bool {
	t.Helper()
	return inTx(t, s, func(tx *sql.Tx) (bool, error) { return VerifyCode(context.Background(), tx, k, email, code, now) })
}

func wrong(code string) string { return fmt.Sprintf("%06d", (atoi(code)+1)%1_000_000) }

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

func TestCodeIsSixDigitsAndStoredOnlyAsAnHMAC(t *testing.T) {
	s := openStore(t)
	code := issue(t, s, testKeys, "asha@example.com", t0)
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		t.Fatalf("code %q", code)
	}
	var mac []byte
	var keyID int
	var expires string
	if err := s.Writer.QueryRow(`SELECT code_hmac, key_id, expires_at FROM login_codes`).Scan(&mac, &keyID, &expires); err != nil {
		t.Fatal(err)
	}
	if len(mac) != 32 || keyID != codeKeyID || expires != t0.Add(CodeTTL).Format(timeLayout) {
		t.Errorf("row: %d-byte mac, key %d, expires %s", len(mac), keyID, expires)
	}
	// No column of any table holds the code in plain text.
	rows, _ := s.Writer.Query(`SELECT * FROM login_codes`)
	defer func() { _ = rows.Close() }()
	cols, _ := rows.Columns()
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		_ = rows.Scan(ptrs...)
		for i, v := range vals {
			if strings.Contains(fmt.Sprint(v), code) || strings.Contains(string(asBytes(v)), code) {
				t.Errorf("column %s holds the code", cols[i])
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func asBytes(v any) []byte {
	b, _ := v.([]byte)
	return b
}

func TestCorrectCodeVerifiesOnce(t *testing.T) {
	s := openStore(t)
	code := issue(t, s, testKeys, "asha@example.com", t0)
	if !verify(t, s, testKeys, "asha@example.com", code, t0.Add(time.Minute)) {
		t.Fatal("correct code rejected")
	}
	if verify(t, s, testKeys, "asha@example.com", code, t0.Add(2*time.Minute)) {
		t.Fatal("code reused")
	}
}

func TestNewCodeReplacesOld(t *testing.T) {
	s := openStore(t)
	first := issue(t, s, testKeys, "asha@example.com", t0)
	second := issue(t, s, testKeys, "asha@example.com", t0.Add(time.Minute))
	if first != second && verify(t, s, testKeys, "asha@example.com", first, t0.Add(2*time.Minute)) {
		t.Fatal("the replaced code still works")
	}
	if !verify(t, s, testKeys, "asha@example.com", second, t0.Add(2*time.Minute)) {
		t.Fatal("the new code was rejected")
	}
}

func TestExpiredCodeFails(t *testing.T) {
	s := openStore(t)
	code := issue(t, s, testKeys, "asha@example.com", t0)
	if verify(t, s, testKeys, "asha@example.com", code, t0.Add(11*time.Minute)) {
		t.Fatal("expired code accepted")
	}
	code = issue(t, s, testKeys, "asha@example.com", t0)
	if !verify(t, s, testKeys, "asha@example.com", code, t0.Add(CodeTTL-time.Second)) {
		t.Fatal("code rejected a second before expiry")
	}
}

func TestFifthWrongAttemptInvalidatesTheCode(t *testing.T) {
	s := openStore(t)
	code := issue(t, s, testKeys, "asha@example.com", t0)
	for i := range MaxCodeAttempts {
		if verify(t, s, testKeys, "asha@example.com", wrong(code), t0) {
			t.Fatalf("wrong code accepted on attempt %d", i+1)
		}
	}
	if verify(t, s, testKeys, "asha@example.com", code, t0) {
		t.Fatal("correct code accepted after five wrong attempts")
	}
	// Four wrong attempts leave the code usable.
	code = issue(t, s, testKeys, "asha@example.com", t0)
	for range MaxCodeAttempts - 1 {
		verify(t, s, testKeys, "asha@example.com", wrong(code), t0)
	}
	if !verify(t, s, testKeys, "asha@example.com", code, t0) {
		t.Fatal("correct code rejected after four wrong attempts")
	}
}

func TestUnknownEmailAndMalformedCodesFail(t *testing.T) {
	s := openStore(t)
	if verify(t, s, testKeys, "nobody@example.com", "123456", t0) {
		t.Fatal("unknown email verified")
	}
	code := issue(t, s, testKeys, "asha@example.com", t0)
	for _, c := range []string{"", "12345", "1234567", "12345a", " " + code} {
		if verify(t, s, testKeys, "asha@example.com", c, t0) {
			t.Fatalf("malformed code %q accepted", c)
		}
	}
}

func TestPreviousKeyIsAcceptedForVerificationOnly(t *testing.T) {
	s := openStore(t)
	old := Keys{Current: []byte(strings.Repeat("o", 32))}
	code := issue(t, s, old, "asha@example.com", t0)
	rotated := Keys{Current: []byte(strings.Repeat("n", 32)), Previous: old.Current}
	if verify(t, s, Keys{Current: rotated.Current}, "asha@example.com", code, t0) {
		t.Fatal("code verified without the previous key")
	}
	code = issue(t, s, old, "asha@example.com", t0)
	if !verify(t, s, rotated, "asha@example.com", code, t0) {
		t.Fatal("code issued under the previous key rejected during rotation")
	}
	// New codes are always issued under the current key.
	code = issue(t, s, rotated, "asha@example.com", t0)
	if !verify(t, s, Keys{Current: rotated.Current}, "asha@example.com", code, t0) {
		t.Fatal("new code not issued under the current key")
	}
}

func TestCodeNeverVerifiesForAnotherEmail(t *testing.T) {
	s := openStore(t)
	rapid.Check(t, func(rt *rapid.T) {
		a := rapid.StringMatching(`[a-z]{1,8}@example\.com`).Draw(rt, "a")
		b := rapid.StringMatching(`[a-z]{1,8}@example\.org`).Draw(rt, "b")
		codeA := issue(t, s, testKeys, a, t0)
		codeB := issue(t, s, testKeys, b, t0)
		// A's code works for B only when the two random codes coincide (1 in 10^6).
		if got := verify(t, s, testKeys, b, codeA, t0); got != (codeA == codeB) {
			rt.Fatalf("A's code verified=%v for B (codes %s, %s)", got, codeA, codeB)
		}
		if string(codeMAC(testKeys.Current, a, codeA)) == string(codeMAC(testKeys.Current, b, codeA)) {
			rt.Fatal("the same code has the same MAC for two emails")
		}
	})
}

func TestConcurrentAttemptsNeverExceedFive(t *testing.T) {
	s := openStore(t)
	var run atomic.Int32
	rapid.Check(t, func(rt *rapid.T) {
		email := fmt.Sprintf("u%d@example.com", run.Add(1))
		code := issue(t, s, testKeys, email, t0)
		workers := rapid.IntRange(6, 24).Draw(rt, "workers")
		var compared atomic.Int32
		onCompare = func() { compared.Add(1) }
		defer func() { onCompare = nil }()
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() { verify(t, s, testKeys, email, wrong(code), t0) })
		}
		wg.Wait()
		if n := compared.Load(); n > MaxCodeAttempts {
			rt.Fatalf("%d guesses compared, want at most %d", n, MaxCodeAttempts)
		}
		if verify(t, s, testKeys, email, code, t0) {
			rt.Fatal("correct code accepted after the attempt budget was spent")
		}
	})
}

// chi-square bounds at p ~ 1e-6, so the test is effectively never flaky.
func TestCodesAreUniform(t *testing.T) {
	const samples = 100_000
	var digits [6][10]int
	var buckets [1000]int
	for range samples {
		c, err := GenerateCode()
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range c {
			digits[i][r-'0']++
		}
		buckets[atoi(c)/1000]++
	}
	chi := func(counts []int) float64 {
		exp := float64(samples) / float64(len(counts))
		var x float64
		for _, n := range counts {
			d := float64(n) - exp
			x += d * d / exp
		}
		return x
	}
	for i := range digits {
		if x := chi(digits[i][:]); x > 42 {
			t.Errorf("digit %d chi-square %.1f > 42 (df 9)", i, x)
		}
	}
	if x := chi(buckets[:]); x > 1250 {
		t.Errorf("leading-3-digit chi-square %.1f > 1250 (df 999)", x)
	}
}

func TestVerifyCodeRejectsNonMatchingStates(t *testing.T) {
	s := openStore(t)
	email := "asha@example.com"
	var dummyCalls int
	oldHook := onDummyMAC
	onDummyMAC = func() { dummyCalls++ }
	t.Cleanup(func() { onDummyMAC = oldHook })

	keysWithPrev := Keys{Current: testKeys.Current, Previous: []byte(strings.Repeat("p", 32))}

	// Unknown email.
	if verify(t, s, keysWithPrev, "unknown@example.com", "123456", t0) {
		t.Fatal("unknown email accepted")
	}
	// Expired code.
	code := issue(t, s, keysWithPrev, email, t0)
	if verify(t, s, keysWithPrev, email, code, t0.Add(CodeTTL+time.Second)) {
		t.Fatal("expired code accepted")
	}
	// Attempt-locked code.
	if _, err := s.Writer.Exec(`UPDATE login_codes SET attempts = ? WHERE email = ?`, MaxCodeAttempts, email); err != nil {
		t.Fatal(err)
	}
	if verify(t, s, keysWithPrev, email, code, t0.Add(time.Minute)) {
		t.Fatal("attempt-locked code accepted")
	}
	// Mismatched key_id.
	if _, err := s.Writer.Exec(`UPDATE login_codes SET attempts = 0, key_id = ? WHERE email = ?`, codeKeyID+1, email); err != nil {
		t.Fatal(err)
	}
	if verify(t, s, keysWithPrev, email, code, t0.Add(time.Minute)) {
		t.Fatal("key-mismatched code accepted")
	}
	// Used code.
	code2 := issue(t, s, keysWithPrev, email, t0)
	if !verify(t, s, keysWithPrev, email, code2, t0.Add(time.Minute)) {
		t.Fatal("valid code rejected")
	}
	if verify(t, s, keysWithPrev, email, code2, t0.Add(2*time.Minute)) {
		t.Fatal("used code accepted")
	}
	if dummyCalls != 5 {
		t.Fatalf("expected 5 dummy MAC calls across non-matching states, got %d", dummyCalls)
	}

	// Address-locked VerifyAndSignIn also runs dummy MAC.
	svc := &Service{DB: s.Writer, Keys: keysWithPrev, Now: func() time.Time { return t0 }}
	for range VerifyFailCap.Max {
		if err := inTx(t, s, func(tx *sql.Tx) (error, error) {
			return nil, RecordVerifyFailure(context.Background(), tx, keysWithPrev, email, t0)
		}); err != nil {
			t.Fatal(err)
		}
	}
	before := dummyCalls
	if _, ok, err := svc.VerifyAndSignIn(context.Background(), email, code2, "", ""); err != nil || ok {
		t.Fatalf("locked address accepted or errored: ok=%v err=%v", ok, err)
	}
	if dummyCalls != before+1 {
		t.Fatalf("expected locked VerifyAndSignIn to run dummy MAC, got delta %d", dummyCalls-before)
	}
}
