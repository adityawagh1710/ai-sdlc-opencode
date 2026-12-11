package reminders

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/mail"
)

type fakeSender struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (f *fakeSender) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

func jobOpts(f *fakeSender) Options {
	return Options{Origin: "http://localhost:3500", Keys: testKeys, Sender: f}
}

// istAt returns 09:00 IST (03:30 UTC) on the given December 2026 day, plus d.
func istAt(day int, d time.Duration) time.Time {
	return time.Date(2026, 12, day, 3, 30, 0, 0, time.UTC).Add(d)
}

func setReminders(t *testing.T, s *db.Store, userID, titleID int64, leads ...Lead) {
	t.Helper()
	if err := Set(context.Background(), s.Writer, userID, titleID, leads, now0); err != nil {
		t.Fatal(err)
	}
}

func TestThreeDueTogetherMakeOneDigest(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "asha@example.com")
	mustExec(t, s, `UPDATE users SET display_name = 'Asha' WHERE id = 1`)
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	addTitle(t, s, 43, "<b>Sacred</b> Games", [3]string{"prime-video", "2026-12-15T00:00:00Z", "day"})
	addTitle(t, s, 44, "Maharani", [3]string{"sonyliv", "2026-12-14T00:00:00Z", "day"})
	mustExec(t, s, `UPDATE titles SET season = 2 WHERE id = 43`)
	setReminders(t, s, 1, 42, LeadOneDay)
	setReminders(t, s, 1, 43, LeadOneDay)
	setReminders(t, s, 1, 44, LeadReleaseDay)
	f := &fakeSender{}

	res, err := Run(ctx, s.Writer, jobOpts(f), istAt(14, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if res.Digests != 1 || res.Reminders != 3 || len(f.sent) != 1 {
		t.Fatalf("res %+v, %d emails", res, len(f.sent))
	}
	m := f.sent[0]
	if m.To != "asha@example.com" || m.Subject != "Reminder: 3 titles you follow are coming up" {
		t.Fatalf("to %q subject %q", m.To, m.Subject)
	}
	for _, want := range []string{"Hi Asha,", "Maharani on SonyLIV, 14 Dec 2026 (out today)", "Sacred</b> Games (Season 2) on Prime Video, 15 Dec 2026 (tomorrow)",
		"http://localhost:3500/title/42", "http://localhost:3500/unsubscribe?t="} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text misses %q:\n%s", want, m.Text)
		}
	}
	if !strings.Contains(m.HTML, "&lt;b&gt;Sacred&lt;/b&gt; Games") || strings.Contains(m.HTML, "<b>Sacred") {
		t.Errorf("HTML not escaped:\n%s", m.HTML)
	}
	if strings.Index(m.Text, "Maharani") > strings.Index(m.Text, "Pushpa") {
		t.Error("titles not sorted by date")
	}
	if !strings.HasPrefix(m.Headers["List-Unsubscribe"], "<http://localhost:3500/api/reminders/unsubscribe?t=") ||
		m.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Errorf("headers %v", m.Headers)
	}
	// Nothing more is due: a second run sends nothing.
	if res, err := Run(ctx, s.Writer, jobOpts(f), istAt(14, 2*time.Hour)); err != nil || res.Digests != 0 || len(f.sent) != 1 {
		t.Fatalf("second run %+v %v, %d emails", res, err, len(f.sent))
	}
}

func TestSingleDigestNotesAndSubject(t *testing.T) {
	s := openStore(t)
	addUser(t, s, 1, "asha@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-26T00:00:00Z", "day"})
	setReminders(t, s, 1, 42, LeadOneWeek)
	mustExec(t, s, `UPDATE reminders SET note = 'date_changed', note_old_at = '2026-12-12T00:00:00Z'`)
	f := &fakeSender{}
	if _, err := Run(context.Background(), s.Writer, jobOpts(f), istAt(19, 0)); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 || f.sent[0].Subject != "Reminder: Pushpa 3 on Netflix, in 7 days" ||
		!strings.Contains(f.sent[0].Text, "Date changed: 12 Dec -> 26 Dec") || !strings.Contains(f.sent[0].HTML, "Date changed: 12 Dec -&gt; 26 Dec") {
		t.Fatalf("%+v", f.sent)
	}
	r := reminderRows(t, s, 1, 42)["1w"]
	if r.State != StateSent || r.Note != nil || str(r.SentFor) != "2026-12-26T00:00:00Z" {
		t.Fatalf("row %+v", r)
	}
}

func TestCapDefersToNextISTDay(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "asha@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	setReminders(t, s, 1, 42, LeadOneDay)
	day := istAt(14, 0)
	for range DailyCap {
		if err := mail.Enqueue(ctx, s.Writer, mail.Message{To: "asha@example.com", Subject: "s", Text: "t", HTML: "h"}, KindReminder, 1, day); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeSender{}
	res, err := Run(ctx, s.Writer, jobOpts(f), day.Add(time.Minute))
	if err != nil || res.Deferred != 1 || res.Digests != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if r := reminderRows(t, s, 1, 42)["1d"]; r.State != StateScheduled || str(r.DueAt) != "2026-12-14T18:35:00Z" {
		t.Fatalf("deferred row %+v due %s", r, str(r.DueAt))
	}
	f.sent = nil
	res, err = Run(ctx, s.Writer, jobOpts(f), time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC))
	if err != nil || res.Digests != 1 || len(f.sent) != 1 {
		t.Fatalf("next day %+v %v %d", res, err, len(f.sent))
	}
}

func TestSuppressedAndOverdue(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addUser(t, s, 2, "b@example.com")
	mustExec(t, s, `UPDATE users SET reminder_emails_enabled = 0 WHERE id = 1`)
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	setReminders(t, s, 1, 42, LeadOneDay)
	setReminders(t, s, 2, 42, LeadOneDay)
	f := &fakeSender{}
	// 25 hours after the 1d reminder was due.
	res, err := Run(ctx, s.Writer, jobOpts(f), istAt(15, time.Hour))
	if err != nil || res.Suppressed != 1 || res.Skipped != 1 || len(f.sent) != 0 {
		t.Fatalf("%+v %v %d", res, err, len(f.sent))
	}
	if reminderRows(t, s, 1, 42)["1d"].State != StateSuppressed || reminderRows(t, s, 2, 42)["1d"].State != StateSkipped {
		t.Fatal("states")
	}
}

func TestCrashBeforeCommitThenRetrySendsOnce(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	setReminders(t, s, 1, 42, LeadOneDay, LeadReleaseDay)
	f := &fakeSender{}
	o := jobOpts(f)
	o.beforeCommit = func(int64) error { return errors.New("crash") }
	if _, err := Run(ctx, s.Writer, o, istAt(14, 0)); err == nil {
		t.Fatal("crash not reported")
	}
	if len(f.sent) != 0 || reminderRows(t, s, 1, 42)["1d"].State != StateScheduled {
		t.Fatal("crashed run had effects")
	}
	for range 3 {
		if _, err := Run(ctx, s.Writer, jobOpts(f), istAt(14, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.sent) != 1 {
		t.Fatalf("%d emails", len(f.sent))
	}
	// A reminder re-armed onto a target it was already sent for is not emailed again.
	mustExec(t, s, `UPDATE reminders SET state = 'scheduled' WHERE lead = '1d'`)
	if res, err := Run(ctx, s.Writer, jobOpts(f), istAt(14, time.Minute)); err != nil || res.Digests != 0 || len(f.sent) != 1 {
		t.Fatalf("ledger: %+v %v %d", res, err, len(f.sent))
	}
}

func TestJobLock(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO job_lock (name, holder, expires_at) VALUES ('reminders', 'other', ?)`, fmtTime(istAt(14, 5*time.Minute)))
	if _, err := Run(ctx, s.Writer, jobOpts(&fakeSender{}), istAt(14, 0)); !errors.Is(err, ErrJobRunning) {
		t.Fatalf("held lock: %v", err)
	}
	// An expired lock is taken over, and released afterwards.
	if _, err := Run(ctx, s.Writer, jobOpts(&fakeSender{}), istAt(14, 10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.Reader.QueryRow(`SELECT COUNT(*) FROM job_lock`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("lock left behind: %d %v", n, err)
	}
}

func TestDigestRejectsBadAddress(t *testing.T) {
	if _, err := Digest("a@example.com\r\nBcc: x", "", nil, "http://x", "t", now0); !errors.Is(err, mail.ErrBadAddress) {
		t.Fatal(err)
	}
	if PlatformLabel("unknown") != "unknown" || whenLabel(istAt(20, 0), istAt(14, 0)) != "in 6 days" {
		t.Fatal("labels")
	}
	if got := noteLabel(DueItem{Note: NoteDateAnnounced, TargetAt: istAt(20, 0)}); got != "Date announced: 20 Dec 2026" {
		t.Fatal(got)
	}
}

// crashAfterSend hands the email to f, then panics before Deliver can record
// it, as a process dying right after the mail server accepted it would.
type crashAfterSend struct{ f *fakeSender }

func (c crashAfterSend) Send(ctx context.Context, m mail.Message) error {
	_ = c.f.Send(ctx, m)
	panic("crash after send")
}

// A reminder email accepted by the mail server just before a crash is not sent
// again when the job runs after the send lease; its outbox row ends failed.
func TestCrashAfterSendIsNotResent(t *testing.T) {
	s := openStore(t)
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	setReminders(t, s, 1, 42, LeadOneDay)
	f := &fakeSender{}
	o := jobOpts(f)
	o.Sender = crashAfterSend{f: f}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("crash did not happen")
			}
		}()
		_, _ = Run(context.Background(), s.Writer, o, istAt(14, 0))
	}()
	if len(f.sent) != 1 {
		t.Fatalf("%d emails before the crash", len(f.sent))
	}
	res, err := Run(context.Background(), s.Writer, jobOpts(f), istAt(14, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 || res.Mail.Failed != 1 {
		t.Fatalf("after the lease: %d emails, %+v", len(f.sent), res.Mail)
	}
	var status string
	if err := s.Writer.QueryRow(`SELECT status FROM email_outbox`).Scan(&status); err != nil || status != "failed" {
		t.Fatalf("outbox row %q %v", status, err)
	}
}

// A reminder suppressed while emails were off stays unsent after the user turns
// emails back on; the user's next due reminder is still sent.
func TestSuppressedReminderStaysUnsentAfterReEnabling(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	setReminders(t, s, 1, 42, LeadOneDay, LeadReleaseDay)
	mustExec(t, s, `UPDATE users SET reminder_emails_enabled = 0 WHERE id = 1`)
	f := &fakeSender{}
	if res, err := Run(ctx, s.Writer, jobOpts(f), istAt(14, 0)); err != nil || res.Suppressed != 1 {
		t.Fatalf("emails off: %+v %v", res, err)
	}
	mustExec(t, s, `UPDATE users SET reminder_emails_enabled = 1 WHERE id = 1`)
	if _, err := Run(ctx, s.Writer, jobOpts(f), istAt(14, time.Hour)); err != nil || len(f.sent) != 0 {
		t.Fatalf("after re-enabling: %v, %d emails", err, len(f.sent))
	}
	if _, err := Run(ctx, s.Writer, jobOpts(f), istAt(15, 0)); err != nil || len(f.sent) != 1 {
		t.Fatalf("release day: %v, %d emails", err, len(f.sent))
	}
	rows := reminderRows(t, s, 1, 42)
	if rows["1d"].State != StateSuppressed || rows["release_day"].State != StateSent {
		t.Fatalf("states: 1d=%s release_day=%s", rows["1d"].State, rows["release_day"].State)
	}
}

// One user's failure is reported, but the run still queues and delivers every other user's digest.
func TestOneUsersFailureDoesNotStopTheRun(t *testing.T) {
	s := openStore(t)
	addUser(t, s, 1, "bad@example.com\r\nBcc: x@example.com")
	addUser(t, s, 2, "asha@example.com")
	addUser(t, s, 3, "ravi@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	for _, uid := range []int64{1, 2, 3} {
		setReminders(t, s, uid, 42, LeadOneDay)
	}
	f := &fakeSender{}
	res, err := Run(context.Background(), s.Writer, jobOpts(f), istAt(14, time.Minute))
	if !errors.Is(err, mail.ErrBadAddress) {
		t.Fatalf("run error %v", err)
	}
	if res.Digests != 2 || len(f.sent) != 2 || res.Mail.Sent != 2 {
		t.Fatalf("res %+v, %d emails", res, len(f.sent))
	}
}

// A run whose context is cancelled stops at the next user instead of failing every remaining one.
func TestCancelledRunStopsAtTheNextUser(t *testing.T) {
	s := openStore(t)
	for _, uid := range []int64{1, 2, 3} {
		addUser(t, s, uid, fmt.Sprintf("user%d@example.com", uid))
	}
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	for _, uid := range []int64{1, 2, 3} {
		setReminders(t, s, uid, 42, LeadOneDay)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	o := jobOpts(&fakeSender{})
	o.beforeCommit = func(int64) error { cancel(); return nil }
	_, err := Run(ctx, s.Writer, o, istAt(14, time.Minute))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run error %v", err)
	}
	if n := strings.Count(err.Error(), "reminders: user "); n != 1 {
		t.Fatalf("%d user errors, want 1: %v", n, err)
	}
}

// A reminder deferred by the daily cap keeps its later due time when its title is recomputed, and is sent the next IST day.
func TestCapDeferralSurvivesARecompute(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "asha@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-15T00:00:00Z", "day"})
	setReminders(t, s, 1, 42, LeadOneDay)
	day := istAt(14, 0)
	for range DailyCap {
		if err := mail.Enqueue(ctx, s.Writer, mail.Message{To: "asha@example.com", Subject: "s", Text: "t", HTML: "h"}, KindReminder, 1, day); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeSender{}
	if res, err := Run(ctx, s.Writer, jobOpts(f), day.Add(time.Minute)); err != nil || res.Deferred != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	mustExec(t, s, `UPDATE releases SET updated_at = '9999-01-01T00:00:00Z' WHERE title_id = 42`)
	f.sent = nil
	res, err := Run(ctx, s.Writer, jobOpts(f), time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC))
	if err != nil || res.Digests != 1 || len(f.sent) != 1 {
		t.Fatalf("after a recompute: %+v %v %d", res, err, len(f.sent))
	}
}
