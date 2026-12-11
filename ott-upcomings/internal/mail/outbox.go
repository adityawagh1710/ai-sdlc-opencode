package mail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// Retry policy (design 9): 5 attempts, waiting 1, 5, 15 and 30 minutes between them.
const MaxAttempts = 5

var backoff = [MaxAttempts - 1]time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute}

const (
	// sendLease is how long a send may run; a row still sending after it is marked failed.
	sendLease   = 2 * time.Minute
	sendTimeout = 30 * time.Second
	timeLayout  = "2006-01-02T15:04:05Z"
)

// Sender delivers one message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Execer is satisfied by *sql.DB and *sql.Tx, so callers can enqueue inside their own transaction.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Enqueue adds m to the outbox, due now. userID links the row for account deletion (0 = none).
func Enqueue(ctx context.Context, ex Execer, m Message, kind string, userID int64, now time.Time) error {
	var uid any
	if userID > 0 {
		uid = userID
	}
	ts := now.UTC().Format(timeLayout)
	headers := []byte("{}")
	if len(m.Headers) > 0 {
		if err := checkHeaders(m.Headers); err != nil {
			return err
		}
		headers, _ = json.Marshal(m.Headers)
	}
	_, err := ex.ExecContext(ctx, `INSERT INTO email_outbox
		(to_email, kind, subject, body_text, body_html, next_attempt_at, created_at, user_id, headers_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, m.To, kind, m.Subject, m.Text, m.HTML, ts, ts, uid, string(headers))
	if err != nil {
		return fmt.Errorf("mail: enqueue: %w", err)
	}
	return nil
}

// Result counts what one Deliver call did.
type Result struct {
	Sent, Retried, Failed int
}

type claimed struct {
	id       int64
	m        Message
	attempts int
}

// Deliver sends up to limit due rows, at most once each, claiming one row at a
// time so a run that stops early leaves the rest pending. Failed sends are
// retried with backoff and marked failed after MaxAttempts; a send abandoned
// past its lease has an unknown outcome, so it is marked failed, never resent.
// Send errors are counted, not returned, since they may name the recipient.
func Deliver(ctx context.Context, w *sql.DB, s Sender, now time.Time, limit int) (Result, error) {
	abandoned, err := expireAbandoned(ctx, w, now)
	if err != nil {
		return Result{}, err
	}
	res := Result{Failed: abandoned}
	start := time.Now()
	for range limit {
		if err := ctx.Err(); err != nil {
			return res, fmt.Errorf("mail: deliver stopped: %w", err)
		}
		at := now.Add(time.Since(start))
		rows, err := claim(ctx, w, at, 1)
		if err != nil {
			return res, err
		}
		if len(rows) == 0 {
			break
		}
		if err := sendOne(ctx, w, s, rows[0], at, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

// sendOne sends a claimed row and records the outcome, even if ctx has ended,
// on the row only while it is still sending. A send that fails because ctx
// ended has an unknown outcome, so the row is left to its lease.
func sendOne(ctx context.Context, w *sql.DB, s Sender, c claimed, at time.Time, res *Result) error {
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	sendErr := s.Send(sendCtx, c.m)
	cancel()
	if sendErr != nil && ctx.Err() != nil {
		return nil
	}
	record := context.WithoutCancel(ctx)
	attempts := c.attempts + 1
	var err error
	switch {
	case sendErr == nil:
		_, err = w.ExecContext(record, `UPDATE email_outbox SET status = 'sent', attempts = ? WHERE id = ? AND status = 'sending'`, attempts, c.id)
		res.Sent++
	case attempts >= MaxAttempts:
		_, err = w.ExecContext(record, `UPDATE email_outbox SET status = 'failed', attempts = ? WHERE id = ? AND status = 'sending'`, attempts, c.id)
		res.Failed++
	default:
		next := at.Add(backoff[attempts-1]).UTC().Format(timeLayout)
		_, err = w.ExecContext(record, `UPDATE email_outbox SET status = 'pending', attempts = ?, next_attempt_at = ?
			WHERE id = ? AND status = 'sending'`, attempts, next, c.id)
		res.Retried++
	}
	if err != nil {
		return fmt.Errorf("mail: record send result: %w", err)
	}
	return nil
}

// expireAbandoned marks sending rows past their lease as failed and logs each
// by id and kind only; it returns how many it marked.
func expireAbandoned(ctx context.Context, w *sql.DB, now time.Time) (int, error) {
	rows, err := w.QueryContext(ctx, `UPDATE email_outbox SET status = 'failed'
		WHERE status = 'sending' AND next_attempt_at <= ? RETURNING id, kind`, now.UTC().Format(timeLayout))
	if err != nil {
		return 0, fmt.Errorf("mail: expire abandoned: %w", err)
	}
	defer func() { _ = rows.Close() }()
	n := 0
	for rows.Next() {
		var id int64
		var kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return n, fmt.Errorf("mail: expire abandoned: %w", err)
		}
		slog.Warn("mail: abandoned send marked failed, not resent", "id", id, "kind", kind)
		n++
	}
	if err := rows.Err(); err != nil {
		return n, fmt.Errorf("mail: expire abandoned: %w", err)
	}
	return n, nil
}

// claim marks due pending rows as sending, in one statement so two workers never take the same row.
func claim(ctx context.Context, w *sql.DB, now time.Time, limit int) ([]claimed, error) {
	ts := now.UTC().Format(timeLayout)
	rows, err := w.QueryContext(ctx, `UPDATE email_outbox SET status = 'sending', next_attempt_at = ?
		WHERE id IN (SELECT id FROM email_outbox
			WHERE status = 'pending' AND next_attempt_at <= ? ORDER BY next_attempt_at, id LIMIT ?)
		RETURNING id, to_email, subject, body_text, body_html, attempts, headers_json`,
		now.Add(sendLease).UTC().Format(timeLayout), ts, limit)
	if err != nil {
		return nil, fmt.Errorf("mail: claim: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []claimed
	for rows.Next() {
		var c claimed
		var headers string
		if err := rows.Scan(&c.id, &c.m.To, &c.m.Subject, &c.m.Text, &c.m.HTML, &c.attempts, &headers); err != nil {
			return nil, fmt.Errorf("mail: claim: %w", err)
		}
		if headers != "{}" && headers != "" {
			if err := json.Unmarshal([]byte(headers), &c.m.Headers); err != nil {
				return nil, fmt.Errorf("mail: claim headers: %w", err)
			}
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mail: claim: %w", err)
	}
	return out, nil
}

// ErrBadHeader is returned for an extra header that could inject other headers.
var ErrBadHeader = errors.New("mail: bad header")

// checkHeaders rejects header names or values that could break the message.
func checkHeaders(h map[string]string) error {
	for k, v := range h {
		if k == "" || strings.ContainsAny(k, "\r\n: ") || strings.ContainsAny(v, "\r\n") {
			return ErrBadHeader
		}
	}
	return nil
}
