package watchlist

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"ott-tracker/internal/db"

	"pgregory.net/rapid"
)

// Previews: soonest first, undated last, posterless titles skipped, at most
// MaxPreview posters, unsafe poster URLs skipped, released and stale dates ignored, empty lists have none.
func TestOverviewPreviewAndNextRelease(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `UPDATE titles SET poster_url = 'https://image.tmdb.org/t/p/w342/p42.jpg' WHERE id = 42`)
	mustExec(t, s, `INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source, poster_url, backdrop_url) VALUES
		(43, 't43', 'Soon', 'soon', 'movie', 'tmdb', 'https://image.tmdb.org/t/p/w342/p43.jpg', NULL),
		(44, 't44', 'Undated', 'undated', 'movie', 'tmdb', NULL, 'https://image.tmdb.org/t/p/w780/b44.jpg'),
		(45, 't45', 'Posterless', 'posterless', 'movie', 'tmdb', NULL, NULL),
		(46, 't46', 'Old', 'old', 'movie', 'tmdb', 'https://image.tmdb.org/t/p/w342/p46.jpg', NULL),
		(47, 't47', 'Unsafe', 'unsafe', 'movie', 'tmdb', 'http://evil.example/x.jpg', NULL)`)
	mustExec(t, s, `INSERT INTO releases (title_id, platform, release_at, date_precision, source, status) VALUES
		(43, 'netflix', '2026-12-12T00:00:00Z', 'day', 'tmdb', 'upcoming'),
		(43, 'zee5', '2026-12-11T00:00:00Z', 'day', 'tmdb', 'stale'),
		(45, 'netflix', '2026-12-11T00:00:00Z', 'day', 'tmdb', 'upcoming'),
		(46, 'netflix', '2026-12-01T00:00:00Z', 'day', 'tmdb', 'upcoming'),
		(47, 'netflix', '2026-12-11T12:00:00Z', 'day', 'tmdb', 'upcoming')`)
	kids, _ := CreateList(ctx, s.Writer, 1, "Kids", now)
	empty, _ := CreateList(ctx, s.Writer, 1, "Empty", now)
	for _, id := range []int64{46, 44, 42, 45, 47, 43} {
		if _, err := AddItem(ctx, s.Writer, 1, kids.ID, id, now); err != nil {
			t.Fatal(err)
		}
	}
	lists, err := Lists(ctx, s.Reader, 1, 0, now)
	if err != nil || len(lists) != 3 {
		t.Fatalf("lists: %+v %v", lists, err)
	}
	k := lists[1]
	if k.ID != kids.ID || fmt.Sprint(k.Preview) != "[https://image.tmdb.org/t/p/w342/p43.jpg https://image.tmdb.org/t/p/w342/p42.jpg https://image.tmdb.org/t/p/w780/b44.jpg]" {
		t.Errorf("preview = %v, want 43 (12 Dec), 42 (19 Dec), 44 (undated, backdrop); 47 unsafe", k.Preview)
	}
	if k.NextRelease == nil || k.NextRelease.TitleID != 45 || k.NextRelease.Date != "2026-12-11T00:00:00Z" || k.NextRelease.DatePrecision != "day" {
		t.Errorf("next = %+v, want 45 on 11 Dec", k.NextRelease)
	}
	e := lists[2]
	if e.ID != empty.ID || len(e.Preview) != 0 || e.Preview == nil || e.NextRelease != nil {
		t.Errorf("empty list overview = %+v", e)
	}
	if lists[0].NextRelease != nil || len(lists[0].Preview) != 0 {
		t.Errorf("default list overview = %+v", lists[0])
	}
}

// A list whose titles are all released has posters but no next release.
func TestOverviewAllReleased(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `UPDATE releases SET release_at = '2026-12-01T00:00:00Z' WHERE title_id = 42`)
	mustExec(t, s, `UPDATE titles SET poster_url = 'https://image.tmdb.org/t/p/w342/p42.jpg' WHERE id = 42`)
	def, _ := EnsureDefault(ctx, s.Writer, 1, now)
	if _, err := AddItem(ctx, s.Writer, 1, def, 42, now); err != nil {
		t.Fatal(err)
	}
	lists, err := Lists(ctx, s.Reader, 1, 0, now)
	if err != nil || lists[0].NextRelease != nil || fmt.Sprint(lists[0].Preview) != "[https://image.tmdb.org/t/p/w342/p42.jpg]" {
		t.Fatalf("overview = %+v %v", lists, err)
	}
}

// For any lists of two users, each overview matches the list page's order:
// the first entry is next when dated, the first posters are the preview, and
// nothing names a title that is only on the other user's lists.
func TestPropertyOverviewMatchesListOrder(t *testing.T) {
	ctx := context.Background()
	s, err := db.Open(ctx, filepath.Join(t.TempDir(), "o.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	exec := func(q string, args ...any) {
		if _, err := s.Writer.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	for _, u := range []int64{1, 2} {
		exec(`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (?, ?, 'active', 't', 'v', 't')`, u, fmt.Sprint("u", u, "@example.com"))
	}
	titles := []int64{1, 2, 3, 4, 5, 6}
	dates := []string{"", "2026-12-01T00:00:00Z", "2026-12-10T00:00:00Z", "2026-12-11T00:00:00Z", "2026-12-20T00:00:00Z"}
	rapid.Check(t, func(rt *rapid.T) {
		exec(`DELETE FROM watchlists`)
		exec(`DELETE FROM releases`)
		exec(`DELETE FROM titles`)
		for _, id := range titles {
			poster := rapid.SampledFrom([]any{nil, fmt.Sprint("https://image.tmdb.org/t/p/w342/", id, ".jpg"), "http://evil.example/x.jpg"}).Draw(rt, "poster")
			exec(`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source, poster_url) VALUES (?, ?, 'n', 'n', 'movie', 'tmdb', ?)`, id, fmt.Sprint("k", id), poster)
			if d := rapid.SampledFrom(dates).Draw(rt, "date"); d != "" {
				exec(`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (?, 'netflix', ?, 'day', 'tmdb')`, id, d)
			}
		}
		owned := map[int64]map[int64]bool{1: {}, 2: {}}
		for _, u := range []int64{1, 2} {
			def, err := EnsureDefault(ctx, s.Writer, u, now)
			if err != nil {
				rt.Fatal(err)
			}
			for _, id := range rapid.SliceOfDistinct(rapid.SampledFrom(titles), func(v int64) int64 { return v }).Draw(rt, "items") {
				if _, err := AddItem(ctx, s.Writer, u, def, id, now); err != nil {
					rt.Fatal(err)
				}
				owned[u][id] = true
			}
		}
		for _, u := range []int64{1, 2} {
			lists, err := Lists(ctx, s.Reader, u, 0, now)
			if err != nil {
				rt.Fatal(err)
			}
			_, entries, err := ListEntries(ctx, s.Reader, u, lists[0].ID, now)
			if err != nil {
				rt.Fatal(err)
			}
			var want []string
			for _, e := range entries {
				if e.Title != nil && e.Title.PosterURL != nil && len(want) < MaxPreview {
					want = append(want, *e.Title.PosterURL)
				}
			}
			if fmt.Sprint(lists[0].Preview) != fmt.Sprint(want) {
				rt.Fatalf("user %d preview %v, want %v", u, lists[0].Preview, want)
			}
			next := lists[0].NextRelease
			if len(entries) > 0 && nextDate(entries[0]) != "" {
				if next == nil || next.TitleID != entries[0].TitleID {
					rt.Fatalf("user %d next %+v, want %d", u, next, entries[0].TitleID)
				}
			} else if next != nil {
				rt.Fatalf("user %d next %+v, want none", u, next)
			}
			if next != nil && !owned[u][next.TitleID] {
				rt.Fatalf("user %d sees title %d of another user", u, next.TitleID)
			}
		}
	})
}
