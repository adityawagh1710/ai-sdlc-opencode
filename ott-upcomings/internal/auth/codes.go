package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"time"
)

// Code rules (specs/passwordless-auth "Code generation and storage").
const (
	CodeTTL         = 10 * time.Minute
	MaxCodeAttempts = 5
	codeDigits      = 6
	// codeKeyID versions the MAC scheme; rotation is handled by trying Keys.Previous.
	codeKeyID  = 1
	timeLayout = "2006-01-02T15:04:05Z"
)

var codeSpace = big.NewInt(1_000_000)

// Keys are AUTH_SECRET and, during a rotation, AUTH_SECRET_PREVIOUS.
type Keys struct {
	Current  []byte
	Previous []byte
}

// onCompare is a test hook counting guesses that reach the MAC comparison.
var onCompare func()

// onDummyMAC is a test hook counting decoy MAC computations on non-matching states.
var onDummyMAC func()

func dummyMAC(k Keys, email, code string) {
	if onDummyMAC != nil {
		onDummyMAC()
	}
	_ = codeMAC(k.Current, email, code)
	if len(k.Previous) > 0 {
		_ = codeMAC(k.Previous, email, code)
	}
}

// GenerateCode returns 6 uniformly random decimal digits from crypto/rand.
func GenerateCode() (string, error) {
	n, err := rand.Int(rand.Reader, codeSpace)
	if err != nil {
		return "", fmt.Errorf("auth: generate code: %w", err)
	}
	return fmt.Sprintf("%0*d", codeDigits, n.Int64()), nil
}

func codeMAC(key []byte, email, code string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("login|" + email + "|" + code))
	return m.Sum(nil)
}

// IssueCode creates a code for email, replacing any earlier one, and returns it.
// Only its MAC is stored. Call it inside the caller's transaction.
func IssueCode(ctx context.Context, tx *sql.Tx, k Keys, email string, now time.Time) (string, error) {
	code, err := GenerateCode()
	if err != nil {
		return "", err
	}
	ts := now.UTC().Format(timeLayout)
	_, err = tx.ExecContext(ctx, `INSERT INTO login_codes (email, code_hmac, key_id, expires_at, attempts, used_at, created_at)
		VALUES (?, ?, ?, ?, 0, NULL, ?)
		ON CONFLICT (email) DO UPDATE SET code_hmac = excluded.code_hmac, key_id = excluded.key_id,
			expires_at = excluded.expires_at, attempts = 0, used_at = NULL, created_at = excluded.created_at`,
		email, codeMAC(k.Current, email, code), codeKeyID, now.Add(CodeTTL).UTC().Format(timeLayout), ts)
	if err != nil {
		return "", fmt.Errorf("auth: issue code: %w", err)
	}
	return code, nil
}

// VerifyCode checks code for email inside tx (opened with BEGIN IMMEDIATE, so
// concurrent guesses are serialised). A match consumes the code; a miss counts
// an attempt, and the fifth miss invalidates it. Every failure reason returns
// false, and unknown, used, expired, attempt-locked, and mismatched-key states
// still compute dummy MACs so timing does not distinguish them.
func VerifyCode(ctx context.Context, tx *sql.Tx, k Keys, email, code string, now time.Time) (bool, error) {
	var (
		stored   []byte
		keyID    int
		expires  string
		attempts int
		used     sql.NullString
	)
	err := tx.QueryRowContext(ctx, `SELECT code_hmac, key_id, expires_at, attempts, used_at FROM login_codes WHERE email = ?`, email).
		Scan(&stored, &keyID, &expires, &attempts, &used)
	if errors.Is(err, sql.ErrNoRows) {
		dummyMAC(k, email, code)
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("auth: verify code: %w", err)
	}
	if used.Valid || attempts >= MaxCodeAttempts || expires <= now.UTC().Format(timeLayout) || keyID != codeKeyID {
		dummyMAC(k, email, code)
		return false, nil
	}
	if onCompare != nil {
		onCompare()
	}
	if wellFormed(code) && macMatches(k, email, code, stored) {
		_, err = tx.ExecContext(ctx, `UPDATE login_codes SET used_at = ? WHERE email = ?`, now.UTC().Format(timeLayout), email)
		if err != nil {
			return false, fmt.Errorf("auth: consume code: %w", err)
		}
		return true, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE login_codes SET attempts = attempts + 1 WHERE email = ?`, email); err != nil {
		return false, fmt.Errorf("auth: count attempt: %w", err)
	}
	return false, nil
}

func macMatches(k Keys, email, code string, stored []byte) bool {
	ok := hmac.Equal(codeMAC(k.Current, email, code), stored)
	if !ok && len(k.Previous) > 0 {
		ok = hmac.Equal(codeMAC(k.Previous, email, code), stored)
	}
	return ok
}

func wellFormed(code string) bool {
	if len(code) != codeDigits {
		return false
	}
	for i := range len(code) {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}
