package watchlist

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"pgregory.net/rapid"
)

// RemoveEverywhere takes a title off every one of the user's lists with its
// reminders and preferred platform, and leaves other users' rows alone.
func TestRemoveEverywhere(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (2, 'b@example.com', 'active', 't', 'v', 't')`)
	mustExec(t, s, `INSERT INTO reminders (user_id, title_id, lead, state, created_at) VALUES (2, 42, '1d', 'waiting', 't')`)
	kids, err := CreateList(ctx, s.Writer, 1, "Kids", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Add(ctx, s.Writer, 1, 42, ptr("netflix"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := AddItem(ctx, s.Writer, 1, kids.ID, 42, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(ctx, s.Writer, 2, 42, ptr("netflix"), now); err != nil {
		t.Fatal(err)
	}

	removed, err := RemoveEverywhere(ctx, s.Writer, 1, 42)
	if err != nil || !removed {
		t.Fatalf("remove everywhere: %v %v", removed, err)
	}
	if on, _ := OnAnyList(ctx, s.Reader, 1, 42); on {
		t.Fatal("title still on one of user 1's lists")
	}
	if n := count(t, s, `SELECT COUNT(*) FROM reminders WHERE user_id = 1`) +
		count(t, s, `SELECT COUNT(*) FROM title_preferences WHERE user_id = 1`); n != 0 {
		t.Fatalf("user 1 rows left: %d", n)
	}
	if on, _ := OnAnyList(ctx, s.Reader, 2, 42); !on {
		t.Fatal("user 2's entry was removed")
	}
	if n := count(t, s, `SELECT COUNT(*) FROM reminders WHERE user_id = 2`) +
		count(t, s, `SELECT COUNT(*) FROM title_preferences WHERE user_id = 2`); n != 2 {
		t.Fatalf("user 2 rows = %d, want 2", n)
	}

	if removed, err := RemoveEverywhere(ctx, s.Writer, 1, 42); removed || err != nil {
		t.Fatalf("title on no list: %v %v", removed, err)
	}
	if _, err := RemoveEverywhere(ctx, s.Writer, 1, 999999); !errors.Is(err, ErrTitleNotFound) {
		t.Fatalf("unknown title: %v", err)
	}
}

// After any adds by two users to random lists, RemoveEverywhere leaves the
// title on none of user 1's lists with no reminders, and user 2's rows unchanged.
func TestPropertyRemoveEverywhere(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (2, 'b@example.com', 'active', 't', 'v', 't')`)
	for _, id := range []int64{1, 2, 3} {
		mustExec(t, s, `INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (?, ?, 'n', 'n', 'movie', 'tmdb')`, id, fmt.Sprint("k", id))
	}
	titles := []int64{1, 2, 3, 42}
	snapshot := func() string {
		var out string
		for _, q := range []string{
			`SELECT COALESCE(GROUP_CONCAT(l.id || ':' || i.title_id), '') FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id WHERE l.user_id = 2 ORDER BY 1`,
			`SELECT COALESCE(GROUP_CONCAT(title_id || lead), '') FROM reminders WHERE user_id = 2`,
		} {
			var v string
			if err := s.Writer.QueryRowContext(ctx, q).Scan(&v); err != nil {
				t.Fatal(err)
			}
			out += v + "|"
		}
		return out
	}
	rapid.Check(t, func(rt *rapid.T) {
		mustExec(t, s, `DELETE FROM watchlists`)
		mustExec(t, s, `DELETE FROM reminders`)
		lists := map[int64][]int64{}
		for _, user := range []int64{1, 2} {
			def, err := EnsureDefault(ctx, s.Writer, user, now)
			if err != nil {
				rt.Fatal(err)
			}
			named, err := CreateList(ctx, s.Writer, user, "Kids", now)
			if err != nil {
				rt.Fatal(err)
			}
			lists[user] = []int64{def, named.ID}
		}
		for range rapid.IntRange(0, 20).Draw(rt, "adds") {
			user := rapid.SampledFrom([]int64{1, 2}).Draw(rt, "user")
			list := rapid.SampledFrom(lists[user]).Draw(rt, "list")
			title := rapid.SampledFrom(titles).Draw(rt, "title")
			if _, err := AddItem(ctx, s.Writer, user, list, title, now); err != nil {
				rt.Fatal(err)
			}
			mustExec(t, s, `INSERT OR IGNORE INTO reminders (user_id, title_id, lead, state, created_at) VALUES (?, ?, '1d', 'waiting', 't')`, user, title)
		}
		target := rapid.SampledFrom(titles).Draw(rt, "target")
		before := snapshot()
		if _, err := RemoveEverywhere(ctx, s.Writer, 1, target); err != nil {
			rt.Fatal(err)
		}
		if on, _ := OnAnyList(ctx, s.Reader, 1, target); on {
			rt.Fatalf("title %d still on a list of user 1", target)
		}
		var n int
		if err := s.Writer.QueryRowContext(ctx, `SELECT COUNT(*) FROM reminders WHERE user_id = 1 AND title_id = ?`, target).Scan(&n); err != nil || n != 0 {
			rt.Fatalf("user 1 reminders for %d = %d (%v)", target, n, err)
		}
		if after := snapshot(); after != before {
			rt.Fatalf("user 2 changed: %q -> %q", before, after)
		}
	})
}
