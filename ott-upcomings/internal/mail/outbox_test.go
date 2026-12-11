package mail

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"ott-tracker/internal/db"
)

type fakeSender struct {
	mu   sync.Mutex
	fail bool
	sent []Message
}

func (f *fakeSender) Send(_ context.Context, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("smtp: connection refused")
	}
	f.sent = append(f.sent, m)
	return nil
}

func openStore(t *testing.T) *db.Store {
	t.Helper()
	s, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

type row struct {
	status   string
	attempts int
	next     string
}

func readRow(t *testing.T, s *db.Store) row {
	t.Helper()
	var r row
	if err := s.Writer.QueryRow(`SELECT status, attempts, next_attempt_at FROM email_outbox`).Scan(&r.status, &r.attempts, &r.next); err != nil {
		t.Fatal(err)
	}
	return r
}

var t0 = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func enqueueOne(t *testing.T, s *db.Store) {
	t.Helper()
	m, _ := LoginCode("asha@example.com", "", "123456")
	if err := Enqueue(context.Background(), s.Writer, m, KindLoginCode, 0, t0); err != nil {
		t.Fatal(err)
	}
}

func TestDeliverSendsDueRows(t *testing.T) {
	s, f := openStore(t), &fakeSender{}
	enqueueOne(t, s)
	res, err := Deliver(context.Background(), s.Writer, f, t0, 10)
	if err != nil || res != (Result{Sent: 1}) || len(f.sent) != 1 || f.sent[0].To != "asha@example.com" {
		t.Fatalf("res=%+v err=%v sent=%d", res, err, len(f.sent))
	}
	if r := readRow(t, s); r.status != "sent" || r.attempts != 1 {
		t.Errorf("row %+v", r)
	}
	// A sent row is never sent again.
	if res, _ := Deliver(context.Background(), s.Writer, f, t0.Add(time.Hour), 10); res != (Result{}) {
		t.Errorf("second run %+v", res)
	}
}

func TestDeliverBacksOffThenFails(t *testing.T) {
	s, f := openStore(t), &fakeSender{fail: true}
	enqueueOne(t, s)
	now := t0
	for i, wait := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute} {
		if res, err := Deliver(context.Background(), s.Writer, f, now, 10); err != nil || res.Retried != 1 {
			t.Fatalf("attempt %d: %+v %v", i+1, res, err)
		}
		want := now.Add(wait).Format(timeLayout)
		if r := readRow(t, s); r.status != "pending" || r.attempts != i+1 || r.next != want {
			t.Fatalf("attempt %d row %+v, want next %s", i+1, r, want)
		}
		// Not due a second before the backoff ends.
		if res, _ := Deliver(context.Background(), s.Writer, f, now.Add(wait-time.Second), 10); res != (Result{}) {
			t.Fatalf("attempt %d retried early: %+v", i+1, res)
		}
		now = now.Add(wait)
	}
	if res, _ := Deliver(context.Background(), s.Writer, f, now, 10); res.Failed != 1 {
		t.Fatalf("fifth attempt %+v", res)
	}
	if r := readRow(t, s); r.status != "failed" || r.attempts != MaxAttempts {
		t.Errorf("row %+v", r)
	}
	if total := now.Sub(t0); total > time.Hour {
		t.Errorf("retries span %v, more than an hour", total)
	}
}

// A row left in sending by a crashed worker is never sent again: it waits out
// its lease, then is marked failed and counted, since the send may have gone out.
func TestDeliverNeverResendsAnAbandonedSend(t *testing.T) {
	s, f := openStore(t), &fakeSender{}
	enqueueOne(t, s)
	if _, err := claim(context.Background(), s.Writer, t0, 10); err != nil {
		t.Fatal(err)
	}
	if res, _ := Deliver(context.Background(), s.Writer, f, t0.Add(time.Minute), 10); res != (Result{}) {
		t.Fatalf("claimed row touched inside its lease: %+v", res)
	}
	res, err := Deliver(context.Background(), s.Writer, f, t0.Add(sendLease), 10)
	if err != nil || res != (Result{Failed: 1}) {
		t.Fatalf("after the lease: %+v %v", res, err)
	}
	if len(f.sent) != 0 {
		t.Fatalf("abandoned row was sent %d times", len(f.sent))
	}
	if r := readRow(t, s); r.status != "failed" {
		t.Fatalf("row %+v", r)
	}
	if res, _ := Deliver(context.Background(), s.Writer, f, t0.Add(time.Hour), 10); res != (Result{}) || len(f.sent) != 0 {
		t.Fatalf("failed row picked up again: %+v", res)
	}
}

func TestConcurrentDeliverSendsEachRowOnce(t *testing.T) {
	s, f := openStore(t), &fakeSender{}
	for range 20 {
		enqueueOne(t, s)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := Deliver(context.Background(), s.Writer, f, t0, 20); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(f.sent) != 20 {
		t.Fatalf("sent %d messages for 20 rows", len(f.sent))
	}
}

func TestEnqueueLinksTheUser(t *testing.T) {
	s := openStore(t)
	if _, err := s.Writer.Exec(`INSERT INTO users (email, status, consent_at, notice_version, created_at) VALUES ('a@example.com', 'active', 't', 'v', 't')`); err != nil {
		t.Fatal(err)
	}
	m, _ := LoginCode("a@example.com", "", "123456")
	if err := Enqueue(context.Background(), s.Writer, m, KindLoginCode, 1, t0); err != nil {
		t.Fatal(err)
	}
	if err := Enqueue(context.Background(), s.Writer, m, KindLoginCode, 99, t0); err == nil {
		t.Error("row linked to a missing user accepted")
	}
}

// cancelAfterFirst sends normally but cancels the run's context once the first send is done.
type cancelAfterFirst struct {
	fakeSender
	cancel context.CancelFunc
}

func (c *cancelAfterFirst) Send(ctx context.Context, m Message) error {
	err := c.fakeSender.Send(ctx, m)
	c.cancel()
	return err
}

// cancelMidSend abandons the send: it cancels the run's context and fails with its error.
type cancelMidSend struct {
	cancel context.CancelFunc
}

func (c *cancelMidSend) Send(ctx context.Context, _ Message) error {
	c.cancel()
	return ctx.Err()
}

// A send cut off by the run's own cancellation has an unknown outcome: it is left
// to its lease and then marked failed, never retried.
func TestSendCutOffByCancellationIsNotRetried(t *testing.T) {
	s := openStore(t)
	enqueueOne(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	res, err := Deliver(ctx, s.Writer, &cancelMidSend{cancel: cancel}, t0, 10)
	if !errors.Is(err, context.Canceled) || res != (Result{}) {
		t.Fatalf("cut-off run: %+v %v", res, err)
	}
	next := &fakeSender{}
	if res, err := Deliver(context.Background(), s.Writer, next, t0.Add(sendLease), 10); err != nil || res != (Result{Failed: 1}) || len(next.sent) != 0 {
		t.Fatalf("next run: %+v %v, %d resent", res, err, len(next.sent))
	}
}

// A run that stops after one send records it, and leaves the rows it never reached pending for the next run.
func TestDeliverStoppedEarlyKeepsUnattemptedRowsQueued(t *testing.T) {
	s := openStore(t)
	for range 3 {
		enqueueOne(t, s)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &cancelAfterFirst{cancel: cancel}
	res, err := Deliver(ctx, s.Writer, f, t0, 10)
	if !errors.Is(err, context.Canceled) || res.Sent != 1 {
		t.Fatalf("stopped run: %+v %v", res, err)
	}
	states := map[string]int{}
	for _, st := range []string{"sent", "pending"} {
		var n int
		if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM email_outbox WHERE status = ?`, st).Scan(&n); err != nil {
			t.Fatal(err)
		}
		states[st] = n
	}
	if states["sent"] != 1 || states["pending"] != 2 {
		t.Fatalf("after the stopped run: %v", states)
	}
	next := &fakeSender{}
	if res, err := Deliver(context.Background(), s.Writer, next, t0.Add(sendLease), 10); err != nil || res != (Result{Sent: 2}) {
		t.Fatalf("next run: %+v %v", res, err)
	}
}
