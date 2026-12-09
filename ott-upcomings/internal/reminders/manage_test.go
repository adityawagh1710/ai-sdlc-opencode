package reminders

import (
	"context"
	"errors"
	"testing"
	"time"

	"ott-tracker/internal/watchlist"
)

func TestSetTwoOffsetsAddsToWatchlist(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-19T00:00:00Z", "day"})
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneDay, LeadReleaseDay}, now0); err != nil {
		t.Fatal(err)
	}
	rows := reminderRows(t, s, 1, 42)
	if len(rows) != 2 || rows["1d"].State != StateScheduled || str(rows["1d"].DueAt) != "2026-12-18T03:30:00Z" ||
		str(rows["release_day"].DueAt) != "2026-12-19T03:30:00Z" {
		t.Fatalf("rows %+v", rows)
	}
	if ids, _ := watchlist.IDs(ctx, s.Reader, 1); len(ids) != 1 || ids[0] != 42 {
		t.Fatalf("not on watchlist: %v", ids)
	}
	// Replacing the set drops 1d, keeps release_day untouched and adds 1w.
	mustExec(t, s, `UPDATE reminders SET state = 'sent' WHERE lead = 'release_day'`)
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadReleaseDay, LeadOneWeek}, now0); err != nil {
		t.Fatal(err)
	}
	rows = reminderRows(t, s, 1, 42)
	if len(rows) != 2 || rows["release_day"].State != StateSent || rows["1w"].State != StateScheduled {
		t.Fatalf("after replace %+v", rows)
	}
	list, err := List(ctx, s.Reader, 1, 0)
	if err != nil || len(list) != 1 || len(list[0].Offsets) != 2 || list[0].Offsets[0].Offset != LeadOneWeek ||
		str(list[0].Offsets[0].DueAtIST) != "12 Dec 2026, 09:00 IST" || str(list[0].Offsets[0].Platform) != "netflix" {
		t.Fatalf("list %+v %v", list, err)
	}
	if err := Clear(ctx, s.Writer, 1, 42); err != nil {
		t.Fatal(err)
	}
	if list, _ := List(ctx, s.Reader, 1, 42); len(list) != 0 {
		t.Fatalf("cleared list %+v", list)
	}
}

func TestPastOffsetIsSkipped(t *testing.T) {
	s := openStore(t)
	addUser(t, s, 1, "a@example.com")
	// Three days before release: 1w is already past.
	addTitle(t, s, 42, "Pushpa 3", [3]string{"netflix", "2026-12-13T00:00:00Z", "day"})
	if err := Set(context.Background(), s.Writer, 1, 42, []Lead{LeadOneWeek, LeadOneDay}, now0); err != nil {
		t.Fatal(err)
	}
	rows := reminderRows(t, s, 1, 42)
	if rows["1w"].State != StateSkipped || rows["1d"].State != StateScheduled {
		t.Fatalf("rows %+v", rows)
	}
}

func TestWaitingAndPausedStates(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Month Only", [3]string{"sonyliv", "2026-12-31T18:30:00Z", "month"})
	addTitle(t, s, 43, "Stale One", [3]string{"zee5", "2026-12-20T00:00:00Z", "day"})
	mustExec(t, s, `UPDATE releases SET status = 'stale' WHERE title_id = 43`)
	for _, id := range []int64{42, 43} {
		if err := Set(ctx, s.Writer, 1, id, []Lead{LeadOneDay}, now0); err != nil {
			t.Fatal(err)
		}
	}
	if r := reminderRows(t, s, 1, 42)["1d"]; r.State != StateWaiting || r.DueAt != nil {
		t.Fatalf("month: %+v", r)
	}
	if r := reminderRows(t, s, 1, 43)["1d"]; r.State != StatePaused {
		t.Fatalf("stale: %+v", r)
	}
}

func TestPreferredPlatformDrivesTarget(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	addTitle(t, s, 42, "Two Platforms", [3]string{"netflix", "2026-12-25T00:00:00Z", "day"}, [3]string{"zee5", "2026-12-15T00:00:00Z", "day"})
	p := "netflix"
	if _, err := watchlist.Add(ctx, s.Writer, 1, 42, &p, now0); err != nil {
		t.Fatal(err)
	}
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadReleaseDay}, now0); err != nil {
		t.Fatal(err)
	}
	if r := reminderRows(t, s, 1, 42)["release_day"]; str(r.TargetAt) != "2026-12-25T00:00:00Z" {
		t.Fatalf("target %+v", r)
	}
}

func TestFiftyFirstTitleIsRefused(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	addUser(t, s, 1, "a@example.com")
	for i := range int64(MaxTitles + 1) {
		addTitle(t, s, 100+i, "T"+time.Duration(i).String(), [3]string{"netflix", "2027-01-19T00:00:00Z", "day"})
	}
	for i := range int64(MaxTitles) {
		if err := Set(ctx, s.Writer, 1, 100+i, []Lead{LeadOneDay}, now0); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := Set(ctx, s.Writer, 1, 100+MaxTitles, []Lead{LeadOneDay}, now0); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("51st: %v", err)
	}
	// Nothing changed: the 51st title was not added to the watchlist either.
	if ids, _ := watchlist.IDs(ctx, s.Reader, 1); len(ids) != MaxTitles {
		t.Fatalf("watchlist has %d", len(ids))
	}
	// Changing offsets on a title that already has reminders still works.
	if err := Set(ctx, s.Writer, 1, 100, []Lead{LeadOneWeek}, now0); err != nil {
		t.Fatal(err)
	}
	if err := Set(ctx, s.Writer, 1, 999999, []Lead{LeadOneWeek}, now0); !errors.Is(err, watchlist.ErrTitleNotFound) {
		t.Fatalf("unknown title: %v", err)
	}
}

func TestManageErrorsSurface(t *testing.T) {
	s := openStore(t)
	_ = s.Close()
	ctx := context.Background()
	if err := Set(ctx, s.Writer, 1, 42, []Lead{LeadOneDay}, now0); err == nil {
		t.Error("Set on closed db")
	}
	if err := Clear(ctx, s.Writer, 1, 42); err == nil {
		t.Error("Clear on closed db")
	}
	if _, err := List(ctx, s.Reader, 1, 0); err == nil {
		t.Error("List on closed db")
	}
}
