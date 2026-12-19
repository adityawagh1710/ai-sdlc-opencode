package auth

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"
)

// Profile is the signed-in user as returned by verify-code and GET /api/me.
type Profile struct {
	Email       string    `json:"email"`
	DisplayName *string   `json:"display_name"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

// SignIn is the result of a successful verification.
type SignIn struct {
	Token   string
	Profile Profile
}

// VerifyAndSignIn checks code for email and, on success, consumes it,
// activates a pending account and starts a session that replaces oldToken's.
// ok=false covers every failure reason alike (wrong, expired, used, unknown
// email, locked); a failure is recorded against the address's daily cap,
// except while locked, so guessing can't extend the lock.
func (s *Service) VerifyAndSignIn(ctx context.Context, rawEmail, code, oldToken, userAgent string) (SignIn, bool, error) {
	email, err := NormalizeEmail(rawEmail)
	if err != nil {
		return SignIn{}, false, err
	}
	now := s.Now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return SignIn{}, false, fmt.Errorf("auth: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	locked, err := VerifyLocked(ctx, tx, s.Keys, email, now)
	if err != nil {
		return SignIn{}, false, err
	}
	if locked {
		dummyMAC(s.Keys, email, code)
		slog.Info("auth: verification failed", "email", MaskEmail(email), "locked", true)
		return SignIn{}, false, nil
	}
	ok, err := VerifyCode(ctx, tx, s.Keys, email, code, now)
	if err != nil {
		return SignIn{}, false, err
	}
	if !ok {
		if err := RecordVerifyFailure(ctx, tx, s.Keys, email, now); err != nil {
			return SignIn{}, false, err
		}
		slog.Info("auth: verification failed", "email", MaskEmail(email), "locked", false)
		return SignIn{}, false, commit(tx)
	}
	userID, err := activate(ctx, tx, email)
	if err != nil {
		return SignIn{}, false, err
	}
	token, err := CreateSession(ctx, tx, userID, oldToken, userAgent, now)
	if err != nil {
		return SignIn{}, false, err
	}
	p, err := loadProfile(ctx, tx, userID)
	if err != nil {
		return SignIn{}, false, err
	}
	if err := commit(tx); err != nil {
		return SignIn{}, false, err
	}
	slog.Info("auth: signed in", "email", MaskEmail(email), "user_id", userID)
	return SignIn{Token: token, Profile: p}, true, nil
}

func commit(tx *sql.Tx) error {
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auth: commit: %w", err)
	}
	return nil
}

func activate(ctx context.Context, tx *sql.Tx, email string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `UPDATE users SET status = 'active' WHERE email = ? RETURNING id`, email).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("auth: activate account: %w", err)
	}
	return id, nil
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// LoadProfile returns userID's profile.
func LoadProfile(ctx context.Context, q rowQuerier, userID int64) (Profile, error) {
	return loadProfile(ctx, q, userID)
}

func loadProfile(ctx context.Context, q rowQuerier, userID int64) (Profile, error) {
	var (
		p       Profile
		name    sql.NullString
		created string
	)
	err := q.QueryRowContext(ctx, `SELECT email, display_name, status, created_at FROM users WHERE id = ?`, userID).
		Scan(&p.Email, &name, &p.Status, &created)
	if err != nil {
		return Profile{}, fmt.Errorf("auth: load profile: %w", err)
	}
	if name.Valid {
		p.DisplayName = &name.String
	}
	p.CreatedAt, err = time.Parse(timeLayout, created)
	if err != nil {
		return Profile{}, fmt.Errorf("auth: load profile: %w", err)
	}
	return p, nil
}

// EndSession deletes the session for token, if any.
func EndSession(ctx context.Context, w *sql.DB, token string) error {
	if token == "" {
		return nil
	}
	if _, err := w.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash(token)); err != nil {
		return fmt.Errorf("auth: end session: %w", err)
	}
	return nil
}
