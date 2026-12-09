package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"time"
)

// Limit is at most Max events in any rolling Window.
type Limit struct {
	Max    int
	Window time.Duration
}

// Abuse limits (specs/passwordless-auth "Abuse limits on code requests" and "Failed verification cap").
var (
	EmailCodeLimits = []Limit{{1, 30 * time.Second}, {5, time.Hour}, {10, 24 * time.Hour}}
	IPCodeLimit     = Limit{5, time.Hour}
	VerifyFailCap   = Limit{20, 24 * time.Hour}
)

const (
	eventCodeSent     = "code_sent"
	eventVerifyFailed = "verify_failed"
	eventCodeRequest  = "code_request"
)

// EmailHash is the key of an address's rate-limit rows, so they never contain the address.
func EmailHash(k Keys, email string) []byte { return emailHash(k, email) }

func emailHash(k Keys, email string) []byte {
	m := hmac.New(sha256.New, k.Current)
	m.Write([]byte("email|" + email))
	return m.Sum(nil)
}

// ipHash uses a key derived from AUTH_SECRET and the UTC date, so stored
// hashes can't be linked across days and raw IPs are never stored.
func ipHash(k Keys, ip string, now time.Time) []byte {
	day := hmac.New(sha256.New, k.Current)
	day.Write([]byte("ip-day|" + now.UTC().Format(time.DateOnly)))
	m := hmac.New(sha256.New, day.Sum(nil))
	m.Write([]byte(ip))
	return m.Sum(nil)
}

// Window counts per event table; fixed strings, so no SQL is built at run time.
const (
	countAuthEvents = `SELECT COUNT(*), MIN(at) FROM auth_events WHERE email_hash = ? AND kind = ? AND at > ?`
	countIPEvents   = `SELECT COUNT(*), MIN(at) FROM ip_events WHERE ip_hash = ? AND kind = ? AND at > ?`
)

// retryAfter returns how long until another event fits under l, or 0 if one fits now.
func retryAfter(ctx context.Context, tx *sql.Tx, countQuery string, key []byte, kind string, l Limit, now time.Time) (time.Duration, error) {
	since := now.Add(-l.Window).UTC().Format(timeLayout)
	var (
		n      int
		oldest sql.NullString
	)
	if err := tx.QueryRowContext(ctx, countQuery, key, kind, since).Scan(&n, &oldest); err != nil {
		return 0, fmt.Errorf("auth: count %s events: %w", kind, err)
	}
	if n < l.Max {
		return 0, nil
	}
	t, err := time.Parse(timeLayout, oldest.String)
	if err != nil {
		return 0, fmt.Errorf("auth: parse event time: %w", err)
	}
	return max(t.Add(l.Window).Sub(now), time.Second), nil
}

// AllowCodeRequest applies the per-address and per-IP limits and, when the
// request fits, records it. It runs before the caller looks up the account,
// so known and unknown addresses are limited and recorded the same way.
// A positive duration means "rate limited, retry after".
func AllowCodeRequest(ctx context.Context, tx *sql.Tx, k Keys, email, ip string, now time.Time) (time.Duration, error) {
	eh, ih := emailHash(k, email), ipHash(k, ip, now)
	var wait time.Duration
	for _, l := range EmailCodeLimits {
		d, err := retryAfter(ctx, tx, countAuthEvents, eh, eventCodeSent, l, now)
		if err != nil {
			return 0, err
		}
		wait = max(wait, d)
	}
	d, err := retryAfter(ctx, tx, countIPEvents, ih, eventCodeRequest, IPCodeLimit, now)
	if err != nil {
		return 0, err
	}
	if wait = max(wait, d); wait > 0 {
		return wait, nil
	}
	ts := now.UTC().Format(timeLayout)
	if _, err := tx.ExecContext(ctx, `INSERT INTO auth_events (email_hash, kind, at) VALUES (?, ?, ?)`, eh, eventCodeSent, ts); err != nil {
		return 0, fmt.Errorf("auth: record code request: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ip_events (ip_hash, kind, at) VALUES (?, ?, ?)`, ih, eventCodeRequest, ts); err != nil {
		return 0, fmt.Errorf("auth: record code request: %w", err)
	}
	return 0, nil
}

// VerifyLocked reports whether email has used up its failed-verification cap.
func VerifyLocked(ctx context.Context, tx *sql.Tx, k Keys, email string, now time.Time) (bool, error) {
	d, err := retryAfter(ctx, tx, countAuthEvents, emailHash(k, email), eventVerifyFailed, VerifyFailCap, now)
	return d > 0, err
}

// RecordVerifyFailure counts one failed verification for email.
func RecordVerifyFailure(ctx context.Context, tx *sql.Tx, k Keys, email string, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO auth_events (email_hash, kind, at) VALUES (?, ?, ?)`,
		emailHash(k, email), eventVerifyFailed, now.UTC().Format(timeLayout))
	if err != nil {
		return fmt.Errorf("auth: record verify failure: %w", err)
	}
	return nil
}
