package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Session rules (specs/user-sessions).
const (
	CookieName      = "__Host-ott_session"
	SessionLifetime = 30 * 24 * time.Hour
	SessionIdle     = 7 * 24 * time.Hour
	// touchInterval keeps last_seen_at writes off the hot path.
	touchInterval = 5 * time.Minute
	tokenBytes    = 32
)

// Session is an authenticated session as seen by a request.
type Session struct {
	ID     int64
	UserID int64
}

// SessionInfo is one row of the sessions list.
type SessionInfo struct {
	ID          int64     `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
	DeviceLabel string    `json:"device_label"`
	Current     bool      `json:"current"`
}

func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// newToken returns 256 random bits, base64url-encoded.
func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: session token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateSession starts a session for userID inside tx and returns its token.
// Any session matching oldToken (the cookie the browser sent) is deleted
// first, so a fixed or stolen pre-sign-in token never survives sign-in.
func CreateSession(ctx context.Context, tx *sql.Tx, userID int64, oldToken, userAgent string, now time.Time) (string, error) {
	if oldToken != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash(oldToken)); err != nil {
			return "", fmt.Errorf("auth: replace session: %w", err)
		}
	}
	token, err := newToken()
	if err != nil {
		return "", err
	}
	ts := now.UTC().Format(timeLayout)
	_, err = tx.ExecContext(ctx, `INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at, device_label)
		VALUES (?, ?, ?, ?, ?, ?)`, userID, tokenHash(token), ts, ts, now.Add(SessionLifetime).UTC().Format(timeLayout), DeviceLabel(userAgent))
	if err != nil {
		return "", fmt.Errorf("auth: create session: %w", err)
	}
	return token, nil
}

// LookupSession resolves a token with one indexed read on r, applying the
// absolute and idle limits, and refreshes last_seen_at on w at most every 5 minutes.
func LookupSession(ctx context.Context, r, w *sql.DB, token string, now time.Time) (Session, bool, error) {
	if token == "" {
		return Session{}, false, nil
	}
	var (
		s        Session
		lastSeen string
	)
	ts := now.UTC().Format(timeLayout)
	err := r.QueryRowContext(ctx, `SELECT id, user_id, last_seen_at FROM sessions
		WHERE token_hash = ? AND expires_at > ? AND last_seen_at > ?`,
		tokenHash(token), ts, now.Add(-SessionIdle).UTC().Format(timeLayout)).Scan(&s.ID, &s.UserID, &lastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("auth: look up session: %w", err)
	}
	if lastSeen <= now.Add(-touchInterval).UTC().Format(timeLayout) {
		if _, err := w.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, ts, s.ID); err != nil {
			return Session{}, false, fmt.Errorf("auth: touch session: %w", err)
		}
	}
	return s, true, nil
}

// ListSessions returns userID's active sessions, newest use first.
func ListSessions(ctx context.Context, r *sql.DB, userID, currentID int64, now time.Time) ([]SessionInfo, error) {
	rows, err := r.QueryContext(ctx, `SELECT id, created_at, last_seen_at, device_label FROM sessions
		WHERE user_id = ? AND expires_at > ? AND last_seen_at > ? ORDER BY last_seen_at DESC, id DESC`,
		userID, now.UTC().Format(timeLayout), now.Add(-SessionIdle).UTC().Format(timeLayout))
	if err != nil {
		return nil, fmt.Errorf("auth: list sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []SessionInfo{}
	for rows.Next() {
		var (
			si             SessionInfo
			created, lastS string
		)
		if err := rows.Scan(&si.ID, &created, &lastS, &si.DeviceLabel); err != nil {
			return nil, fmt.Errorf("auth: list sessions: %w", err)
		}
		si.CreatedAt, _ = time.Parse(timeLayout, created)
		si.LastSeenAt, _ = time.Parse(timeLayout, lastS)
		si.Current = si.ID == currentID
		out = append(out, si)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: list sessions: %w", err)
	}
	return out, nil
}

// RevokeSession deletes one of userID's sessions; false means no such session for this user.
func RevokeSession(ctx context.Context, w *sql.DB, userID, sessionID int64) (bool, error) {
	res, err := w.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND user_id = ?`, sessionID, userID)
	if err != nil {
		return false, fmt.Errorf("auth: revoke session: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// RevokeAllSessions ends every session of userID.
func RevokeAllSessions(ctx context.Context, w *sql.DB, userID int64) error {
	if _, err := w.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("auth: revoke all sessions: %w", err)
	}
	return nil
}

// SetSessionCookie sends the token as a __Host- cookie: HttpOnly, Secure, SameSite=Lax, Path=/, no Domain.
func SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/", MaxAge: int(SessionLifetime.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie expires the session cookie.
func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

// SessionToken returns the session cookie's value, or "".
func SessionToken(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
