package reminders

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"

	"pgregory.net/rapid"
)

const (
	modelTitles = 3
	// raceModelChecks keeps the race-detector run (about 2 s per check) affordable.
	raceModelChecks = 15
	maxCrashStreak  = 3
	modelTail       = 12 * 24 * time.Hour
	// modelTailStep stays under OverdueLimit, so the tail never makes anything overdue.
	modelTailStep = 6 * time.Hour
)

var modelUsers = []int64{1, 2}

// An hourly job over random reminder edits, date changes and crashed runs:
// each (user, title, date) is emailed at most once per offset, no IST day goes
// over the cap, nothing is skipped as overdue, and nothing due is left unsent.
func TestJobModel(t *testing.T) {
	if raceEnabled {
		limitChecks(t, raceModelChecks)
	}
	rapid.Check(t, func(rt *rapid.T) {
		s := openStore(t)
		ctx := context.Background()
		for _, u := range modelUsers {
			addUser(t, s, u, fmt.Sprintf("u%d@example.com", u))
		}
		for i := range int64(modelTitles) {
			addTitle(t, s, 100+i, fmt.Sprintf("Title %d", i), [3]string{"netflix", fmtTime(now0.Add(time.Duration(i+2) * 24 * time.Hour)), "day"})
		}
		f := &fakeSender{}
		now, crashes, overdue := now0, 0, 0
		run := func() {
			res, err := Run(ctx, s.Writer, jobOpts(f), now)
			if err != nil {
				rt.Fatal(err)
			}
			overdue += res.Skipped
		}
		for range rapid.IntRange(1, 48).Draw(rt, "hours") {
			now = now.Add(time.Hour)
			switch rapid.IntRange(0, 3).Draw(rt, "action") {
			case 0:
				u := rapid.SampledFrom(modelUsers).Draw(rt, "user")
				title := 100 + rapid.Int64Range(0, modelTitles-1).Draw(rt, "title")
				leads := rapid.SliceOfNDistinct(rapid.SampledFrom([]Lead{LeadReleaseDay, LeadOneDay, LeadOneWeek}), 1, 3, rapid.ID).Draw(rt, "leads")
				if err := Set(ctx, s.Writer, u, title, leads, now); err != nil {
					rt.Fatal(err)
				}
			case 1:
				title := 100 + rapid.Int64Range(0, modelTitles-1).Draw(rt, "title")
				days := rapid.IntRange(-2, 8).Draw(rt, "shift")
				mustExec(t, s, `UPDATE releases SET release_at = ? WHERE title_id = ?`, fmtTime(ist.Today(now).AddDays(days).Start()), title)
			case 2:
				if crashes < maxCrashStreak {
					crashes++
					o := jobOpts(f)
					o.beforeCommit = func(int64) error { return errors.New("crash") }
					_, _ = Run(ctx, s.Writer, o, now)
					continue
				}
			}
			crashes = 0
			run()
		}
		for end := now.Add(modelTail); now.Before(end); now = now.Add(modelTailStep) {
			run()
		}
		if overdue != 0 {
			rt.Fatalf("%d reminders skipped as overdue under an hourly job", overdue)
		}
		checkModel(rt, s, f, now)
	})
}

// limitChecks lowers rapid's check count for one test, unless -rapid.checks asked for fewer.
func limitChecks(t *testing.T, n int) {
	f := flag.Lookup("rapid.checks")
	if f == nil {
		return
	}
	old := f.Value.String()
	if cur, err := strconv.Atoi(old); err != nil || cur <= n {
		return
	}
	if err := f.Value.Set(strconv.Itoa(n)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Value.Set(old) })
}

func checkModel(rt *rapid.T, s *db.Store, f *fakeSender, now time.Time) {
	seen := map[string]int{}
	for _, m := range f.sent {
		for _, line := range strings.Split(m.Text, "\n") {
			if i := strings.Index(line, " ("); strings.HasPrefix(line, "- ") && i > 0 {
				seen[m.To+"|"+line[:i]]++
			}
		}
	}
	for k, n := range seen {
		if n > 3 {
			rt.Fatalf("%s emailed %d times", k, n)
		}
	}
	var most int
	if err := s.Reader.QueryRow(`SELECT COALESCE(MAX(n), 0) FROM (SELECT COUNT(*) AS n FROM email_outbox WHERE kind = 'reminder'
		GROUP BY user_id, date(created_at, '+330 minutes'))`).Scan(&most); err != nil {
		rt.Fatal(err)
	}
	if most > DailyCap {
		rt.Fatalf("%d reminder emails on one IST day", most)
	}
	var left int
	if err := s.Reader.QueryRow(`SELECT COUNT(*) FROM reminders WHERE state = 'scheduled' AND due_at <= ?`, fmtTime(now)).Scan(&left); err != nil {
		rt.Fatal(err)
	}
	if left != 0 {
		rt.Fatalf("%d due reminders never sent", left)
	}
	var unsent int
	if err := s.Reader.QueryRow(`SELECT COUNT(*) FROM email_outbox WHERE status <> 'sent'`).Scan(&unsent); err != nil || unsent != 0 {
		rt.Fatalf("%d queued emails not delivered (%v)", unsent, err)
	}
}
