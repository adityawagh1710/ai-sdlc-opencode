package watchlist

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"ott-tracker/internal/db"

	"pgregory.net/rapid"
)

// After any sequence of adds, removals, reminder sets and list deletions, a
// title has reminders exactly when the model says so: set while listed, and
// cleared once the title is on none of the user's lists.
func TestPropertyRemindersOnlyWhileListed(t *testing.T) {
	ctx := context.Background()
	s, err := db.Open(ctx, filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	exec := func(q string, args ...any) {
		if _, err := s.Writer.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	exec(`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (1, 'a@example.com', 'active', 't', 'v', 't')`)
	titles := []int64{1, 2, 3, 4}
	for _, id := range titles {
		exec(`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (?, ?, 'n', 'n', 'movie', 'tmdb')`, id, fmt.Sprint("k", id))
	}
	rapid.Check(t, func(rt *rapid.T) {
		exec(`DELETE FROM watchlists`)
		exec(`DELETE FROM reminders`)
		def, err := EnsureDefault(ctx, s.Writer, 1, now)
		if err != nil {
			rt.Fatal(err)
		}
		lists := []int64{def}
		member := map[int64]map[int64]bool{def: {}}
		reminded := map[int64]bool{}
		onAny := func(title int64) bool {
			for _, m := range member {
				if m[title] {
					return true
				}
			}
			return false
		}
		release := func(title int64) {
			if !onAny(title) {
				delete(reminded, title)
			}
		}
		for step := range rapid.IntRange(1, 40).Draw(rt, "steps") {
			title := rapid.SampledFrom(titles).Draw(rt, "title")
			list := rapid.SampledFrom(lists).Draw(rt, "list")
			switch rapid.IntRange(0, 4).Draw(rt, "op") {
			case 0:
				if _, err := AddItem(ctx, s.Writer, 1, list, title, now); err != nil {
					rt.Fatal(err)
				}
				member[list][title] = true
			case 1:
				if _, err := RemoveItem(ctx, s.Writer, 1, list, title); err != nil {
					rt.Fatal(err)
				}
				delete(member[list], title)
				release(title)
			case 2:
				if onAny(title) && !reminded[title] {
					exec(`INSERT INTO reminders (user_id, title_id, lead, state, created_at) VALUES (1, ?, '1d', 'waiting', 't')`, title)
					reminded[title] = true
				}
			case 3:
				if len(lists) < 4 {
					in, err := CreateList(ctx, s.Writer, 1, fmt.Sprint("list ", step), now)
					if err != nil {
						rt.Fatal(err)
					}
					lists = append(lists, in.ID)
					member[in.ID] = map[int64]bool{}
				}
			case 4:
				if list == def {
					continue
				}
				if err := DeleteList(ctx, s.Writer, 1, list); err != nil {
					rt.Fatal(err)
				}
				gone := member[list]
				delete(member, list)
				lists = without(lists, list)
				for title := range gone {
					release(title)
				}
			}
			for _, id := range titles {
				var n int
				if err := s.Writer.QueryRowContext(ctx, `SELECT COUNT(*) FROM reminders WHERE title_id = ?`, id).Scan(&n); err != nil {
					rt.Fatal(err)
				}
				on, err := OnAnyList(ctx, s.Writer, 1, id)
				if err != nil {
					rt.Fatal(err)
				}
				if (n > 0) != reminded[id] || on != onAny(id) || (n > 0 && !on) {
					rt.Fatalf("title %d: reminders %d, model %v, on list %v, model on list %v", id, n, reminded[id], on, onAny(id))
				}
			}
		}
	})
}

func without(ids []int64, drop int64) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id != drop {
			out = append(out, id)
		}
	}
	return out
}
