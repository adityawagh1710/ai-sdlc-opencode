package auth

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"ott-tracker/internal/mail"
)

// privacy-notice.json is shared with the UI (lib/privacy.ts), so the version
// a user sees on /privacy is the version recorded at sign-up.
//
//go:embed privacy-notice.json
var noticeJSON []byte

// NoticeVersion is the current privacy notice version.
var NoticeVersion = func() string {
	var n struct{ Version string }
	if err := json.Unmarshal(noticeJSON, &n); err != nil || n.Version == "" {
		panic("auth: privacy-notice.json is invalid")
	}
	return n.Version
}()

// ErrConsentRequired is returned when sign-up lacks consent to the current notice.
var ErrConsentRequired = errors.New("auth: consent required")

const deliverBatch = 20

// Service runs the sign-up and sign-in flows against the writer database.
type Service struct {
	DB     *sql.DB
	Keys   Keys
	Sender mail.Sender
	Now    func() time.Time

	workerMu sync.Mutex
	closed   bool
	wake     chan struct{}
}

// SignupInput is the validated-on-entry body of POST /api/auth/signup.
type SignupInput struct {
	Email         string
	DisplayName   string
	Consent       bool
	NoticeVersion string
	IP            string
}

// Outcome is identical for known and unknown addresses; RetryAfter > 0 means rate limited.
type Outcome struct {
	RetryAfter time.Duration
}

// RequestCode sends a sign-in code if email has an account. Limits are checked
// and recorded before the account lookup, and the unknown-address branch does
// matching work, so the outcome and timing do not reveal whether it exists.
func (s *Service) RequestCode(ctx context.Context, rawEmail, ip string) (Outcome, error) {
	email, err := NormalizeEmail(rawEmail)
	if err != nil {
		return Outcome{}, err
	}
	return s.codeFlow(ctx, email, ip, nil)
}

// Signup creates a pending account for a new address and sends a code; for an
// existing address it only sends a sign-in code and changes no account data.
func (s *Service) Signup(ctx context.Context, in SignupInput) (Outcome, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return Outcome{}, err
	}
	name, err := NormalizeDisplayName(in.DisplayName)
	if err != nil {
		return Outcome{}, err
	}
	if !in.Consent || (in.NoticeVersion != "" && in.NoticeVersion != NoticeVersion) {
		return Outcome{}, ErrConsentRequired
	}
	return s.codeFlow(ctx, email, in.IP, &name)
}

type account struct {
	id   int64
	name string
}

type limitClockKey struct{}

// WithLimitClock makes sign-up and request-code check and record their rate limits at t;
// the code, its expiry and its email keep the service clock.
func WithLimitClock(ctx context.Context, t time.Time) context.Context {
	return context.WithValue(ctx, limitClockKey{}, t)
}

// limitClock is the time set by WithLimitClock, or now when none is set.
func limitClock(ctx context.Context, now time.Time) time.Time {
	if t, ok := ctx.Value(limitClockKey{}).(time.Time); ok {
		return t
	}
	return now
}

// codeFlow is shared by sign-up (newName != nil) and request-code.
func (s *Service) codeFlow(ctx context.Context, email, ip string, newName *string) (Outcome, error) {
	now := s.Now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Outcome{}, fmt.Errorf("auth: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	wait, err := AllowCodeRequest(ctx, tx, s.Keys, email, ip, limitClock(ctx, now))
	if err != nil || wait > 0 {
		return Outcome{RetryAfter: wait}, err
	}
	acct, found, err := lookupAccount(ctx, tx, email)
	if err != nil {
		return Outcome{}, err
	}
	if !found && newName != nil {
		if acct, err = createPending(ctx, tx, email, *newName, now); err != nil {
			return Outcome{}, err
		}
		found = true
	}
	if found {
		err = queueCode(ctx, tx, s.Keys, email, acct, now)
	} else {
		err = decoyWork(ctx, tx, s.Keys, email)
	}
	if err != nil {
		return Outcome{}, err
	}
	if err := tx.Commit(); err != nil {
		return Outcome{}, fmt.Errorf("auth: commit: %w", err)
	}
	if found {
		slog.Info("auth: code queued", "email", MaskEmail(email))
		s.kick()
	}
	return Outcome{}, nil
}

func lookupAccount(ctx context.Context, tx *sql.Tx, email string) (account, bool, error) {
	var a account
	var name sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, display_name FROM users WHERE email = ?`, email).Scan(&a.id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return account{}, false, nil
	}
	if err != nil {
		return account{}, false, fmt.Errorf("auth: look up account: %w", err)
	}
	a.name = name.String
	return a, true, nil
}

func createPending(ctx context.Context, tx *sql.Tx, email, name string, now time.Time) (account, error) {
	var dn any
	if name != "" {
		dn = name
	}
	ts := now.UTC().Format(timeLayout)
	res, err := tx.ExecContext(ctx, `INSERT INTO users (email, display_name, status, consent_at, notice_version, created_at)
		VALUES (?, ?, 'pending', ?, ?, ?)`, email, dn, ts, NoticeVersion, ts)
	if err != nil {
		return account{}, fmt.Errorf("auth: create account: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return account{}, fmt.Errorf("auth: create account: %w", err)
	}
	return account{id: id, name: name}, nil
}

func queueCode(ctx context.Context, tx *sql.Tx, k Keys, email string, a account, now time.Time) error {
	code, err := IssueCode(ctx, tx, k, email, now)
	if err != nil {
		return err
	}
	m, err := mail.LoginCode(email, a.name, code)
	if err != nil {
		return fmt.Errorf("auth: render code email: %w", err)
	}
	return mail.Enqueue(ctx, tx, m, mail.KindLoginCode, a.id, now)
}

// decoyWork mirrors queueCode's cost for an unknown address: a code, its MAC,
// a rendered email and a write that matches no row.
func decoyWork(ctx context.Context, tx *sql.Tx, k Keys, email string) error {
	code, err := GenerateCode()
	if err != nil {
		return err
	}
	_ = codeMAC(k.Current, email, code)
	if _, err := mail.LoginCode(email, "", code); err != nil {
		return fmt.Errorf("auth: render code email: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE login_codes SET attempts = attempts WHERE email = ?`, email); err != nil {
		return fmt.Errorf("auth: decoy write: %w", err)
	}
	return nil
}

// kick wakes the delivery worker, starting it on first use. Wakes coalesce, so
// a burst of sign-ups runs one delivery pass rather than one goroutine each.
func (s *Service) kick() {
	s.workerMu.Lock()
	if s.closed {
		s.workerMu.Unlock()
		return
	}
	if s.wake == nil {
		s.wake = make(chan struct{}, 1)
		go s.deliverLoop(s.wake)
	}
	ch := s.wake
	s.workerMu.Unlock()
	select {
	case ch <- struct{}{}:
	default:
	}
}

// Close stops the background delivery worker if it has been started. It is safe
// to call multiple times or concurrently with kick.
func (s *Service) Close() {
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.wake != nil {
		close(s.wake)
		s.wake = nil
	}
}

func (s *Service) deliverLoop(wake <-chan struct{}) {
	for range wake {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			res, err := mail.Deliver(ctx, s.DB, s.Sender, s.Now(), deliverBatch)
			cancel()
			// Failed sends stay queued with backoff; the hourly maintenance job retries them.
			if err != nil {
				slog.Error("auth: email delivery", "err", err)
			}
			if res.Retried+res.Failed > 0 {
				slog.Warn("auth: email delivery failed", "retrying", res.Retried, "gave_up", res.Failed)
			}
			if err != nil || res.Sent+res.Retried+res.Failed < deliverBatch {
				break
			}
		}
	}
}
