package reminders

import (
	"context"
	"testing"
	"time"
)

func recompute(t *testing.T, fn func() (int, error)) int {
	t.Helper()
	n, err := fn()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// The spec's scenario: the 1-week reminder was sent for 12 Dec, then the release moves to 26 Dec.
func TestPostponedAfterOneWeekReminder(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	setAt := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-12T00:00:00Z", "day"})
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneWeek, LeadOneDay, LeadReleaseDay}, setAt); err != nil {
		t.Fatal(err)
	}
	if _, err := Recompute(ctx, s.Writer, setAt); err != nil { // sets the watermark
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE reminders SET state = 'sent', sent_for_target_at = target_at WHERE lead = '1w'`)
	mustExec(t, s, `UPDATE releases SET release_at = '2026-12-26T00:00:00Z' WHERE title_id = 42`)

	later := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	if n := recompute(t, func() (int, error) { return Recompute(ctx, s.Writer, later) }); n != 3 {
		t.Fatalf("changed %d reminders, want 3", n)
	}
	rows := reminderRows(t, s, 1, 42)
	for _, l := range []string{"1w", "1d", "release_day"} {
		r := rows[l]
		if r.State != StateScheduled || str(r.TargetAt) != "2026-12-26T00:00:00Z" || str(r.Note) != NoteDateChanged || str(r.OldAt) != "2026-12-12T00:00:00Z" {
			t.Errorf("%s: %+v (note %s, old %s)", l, r, str(r.Note), str(r.OldAt))
		}
	}
	if str(rows["1w"].DueAt) != "2026-12-19T03:30:00Z" {
		t.Errorf("1w due %s", str(rows["1w"].DueAt))
	}
	// A second run with no new changes does nothing.
	if n := recompute(t, func() (int, error) { return Recompute(ctx, s.Writer, later) }); n != 0 {
		t.Fatalf("idle run changed %d", n)
	}
}

func TestMovedEarlierDoesNotReArmSent(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-26T00:00:00Z", "day"})
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneWeek, LeadReleaseDay}, now0); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE reminders SET state = 'sent', sent_for_target_at = target_at WHERE lead = '1w'`)
	mustExec(t, s, `UPDATE releases SET release_at = '2026-12-24T00:00:00Z' WHERE title_id = 42`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	rows := reminderRows(t, s, 1, 42)
	if rows["1w"].State != StateSent || rows["release_day"].State != StateScheduled || str(rows["release_day"].TargetAt) != "2026-12-24T00:00:00Z" {
		t.Fatalf("rows %+v", rows)
	}
}

// The spec's scenario: "January 2027" becomes 14 Jan 2027.
func TestMonthBecomesExactIsAnnounced(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Maharani", [3]string{"sonyliv", "2026-12-31T18:30:00Z", "month"})
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneDay}, now0); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE releases SET release_at = '2027-01-13T18:30:00Z', date_precision = 'day' WHERE title_id = 42`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	r := reminderRows(t, s, 1, 42)["1d"]
	if r.State != StateScheduled || str(r.Note) != NoteDateAnnounced || str(r.DueAt) != "2027-01-13T03:30:00Z" {
		t.Fatalf("%+v note %s due %s", r, str(r.Note), str(r.DueAt))
	}
}

func TestStalePausesAndResumes(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-20T00:00:00Z", "day"})
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneDay}, now0); err != nil {
		t.Fatal(err)
	}
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	// The sync stamps updated_at with wall-clock time; use a later value than the watermark.
	mustExec(t, s, `UPDATE releases SET status = 'stale', updated_at = '9999-01-01T00:00:00Z' WHERE title_id = 42`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	if r := reminderRows(t, s, 1, 42)["1d"]; r.State != StatePaused {
		t.Fatalf("stale: %+v", r)
	}
	mustExec(t, s, `UPDATE releases SET status = 'upcoming', updated_at = '9999-01-02T00:00:00Z' WHERE title_id = 42`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	if r := reminderRows(t, s, 1, 42)["1d"]; r.State != StateScheduled || r.Note != nil {
		t.Fatalf("resumed: %+v note %s", r, str(r.Note))
	}
	// Moving to a month-only date makes it wait again.
	mustExec(t, s, `UPDATE releases SET date_precision = 'month', release_at = '2026-12-31T18:30:00Z' WHERE title_id = 42`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	if r := reminderRows(t, s, 1, 42)["1d"]; r.State != StateWaiting {
		t.Fatalf("month again: %+v", r)
	}
}

func TestRecomputeErrorsSurface(t *testing.T) {
	s := openStore(t)
	_ = s.Close()
	if _, err := Recompute(context.Background(), s.Writer, now0); err == nil {
		t.Error("Recompute on closed db")
	}
}

// A status flip stamped in the same second as the saved watermark is still picked up.
func TestStatusFlipInTheWatermarkSecondIsSeen(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-20T00:00:00Z", "day"})
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneDay}, now0); err != nil {
		t.Fatal(err)
	}
	const second = "2026-12-10T10:00:00Z"
	mustExec(t, s, `UPDATE releases SET updated_at = '`+second+`'`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE releases SET status = 'stale', updated_at = '`+second+`' WHERE title_id = 42`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	if r := reminderRows(t, s, 1, 42)["1d"]; r.State != StatePaused {
		t.Fatalf("flip in the watermark second missed: %+v", r)
	}
}

// When the picked release switches to another platform on the same date, the reminder points at the new release.
func TestSameDatePlatformSwitchRetargets(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3",
		[3]string{"netflix", "2026-12-20T00:00:00Z", "day"},
		[3]string{"zee5", "2026-12-20T00:00:00Z", "day"})
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneDay}, now0); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE releases SET status = 'stale', updated_at = '9999-01-01T00:00:00Z' WHERE platform = 'netflix'`)
	if _, err := Recompute(ctx, s.Writer, now0); err != nil {
		t.Fatal(err)
	}
	var platform string
	if err := s.Writer.QueryRow(`SELECT rel.platform FROM reminders m JOIN releases rel ON rel.id = m.target_release_id
		WHERE m.user_id = 1 AND m.title_id = 42`).Scan(&platform); err != nil {
		t.Fatal(err)
	}
	if platform != "zee5" {
		t.Fatalf("reminder still targets %s", platform)
	}
}
