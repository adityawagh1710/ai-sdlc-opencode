package watchlist

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
)

var now = time.Date(2026, 12, 10, 6, 0, 0, 0, time.UTC)

func open(t *testing.T) *db.Store {
	t.Helper()
	s, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, q := range []string{
		`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (1, 'a@example.com', 'active', 't', 'v', 't')`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (42, 't42', 'Pushpa 3', 'pushpa 3', 'movie', 'tmdb')`,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (42, 'netflix', '2026-12-19T00:00:00Z', 'day', 'tmdb')`,
		`INSERT INTO reminders (user_id, title_id, lead, state, created_at) VALUES (1, 42, '1d', 'waiting', 't')`,
	} {
		mustExec(t, s, q)
	}
	return s
}

func mustExec(t *testing.T, s *db.Store, q string, args ...any) {
	t.Helper()
	if _, err := s.Writer.ExecContext(context.Background(), q, args...); err != nil {
		t.Fatal(q, err)
	}
}

func count(t *testing.T, s *db.Store, q string) int {
	t.Helper()
	var n int
	if err := s.Writer.QueryRowContext(context.Background(), q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func ptr(s string) *string { return &s }

func TestAddTwiceKeepsOneEntry(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	for range 2 {
		if _, err := Add(ctx, s.Writer, 1, 42, nil, now); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, s, `SELECT COUNT(*) FROM watchlist_items`); n != 1 {
		t.Fatalf("entries = %d, want 1", n)
	}
	e, err := Add(ctx, s.Writer, 1, 42, ptr("netflix"), now.Add(time.Hour))
	if err != nil || e.PreferredPlatform == nil || *e.PreferredPlatform != "netflix" || e.AddedAt != "2026-12-10T06:00:00Z" {
		t.Fatalf("update preferred: %+v %v", e, err)
	}
	// Re-adding without a platform keeps the preference.
	e, _ = Add(ctx, s.Writer, 1, 42, ptr(""), now)
	if e.PreferredPlatform == nil || *e.PreferredPlatform != "netflix" {
		t.Fatalf("preference lost: %+v", e)
	}
}

func TestAddValidation(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if _, err := Add(ctx, s.Writer, 1, 999999, nil, now); !errors.Is(err, ErrTitleNotFound) {
		t.Fatalf("unknown title: %v", err)
	}
	if _, err := Add(ctx, s.Writer, 1, 42, ptr("zee5"), now); !errors.Is(err, ErrPlatformNotOffered) {
		t.Fatalf("platform not offered: %v", err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM watchlist_items`); n != 0 {
		t.Fatalf("failed adds left %d entries", n)
	}
}

func TestLimitReached(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `WITH RECURSIVE n(i) AS (SELECT 1000 UNION ALL SELECT i + 1 FROM n WHERE i < 1000 + ? - 1)
		INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) SELECT i, 'k' || i, 'n', 'n', 'movie', 'tmdb' FROM n`, MaxEntries)
	listID, err := EnsureDefault(ctx, s.Writer, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `INSERT INTO watchlist_items (list_id, title_id, added_at) SELECT ?, id, 't' FROM titles WHERE id >= 1000`, listID)
	if _, err := Add(ctx, s.Writer, 1, 42, nil, now); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("501st title: %v", err)
	}
	// Updating an entry already on a full list still works.
	if _, err := Add(ctx, s.Writer, 1, 1000, nil, now); err != nil {
		t.Fatalf("re-add on full list: %v", err)
	}
}

func TestRemoveClearsReminders(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if ok, err := Remove(ctx, s.Writer, 1, 42); ok || err != nil {
		t.Fatalf("remove with no default list: %v %v", ok, err)
	}
	if _, err := Add(ctx, s.Writer, 1, 42, ptr("netflix"), now); err != nil {
		t.Fatal(err)
	}
	ok, err := Remove(ctx, s.Writer, 1, 42)
	if err != nil || !ok {
		t.Fatalf("remove: %v %v", ok, err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM watchlist_items`) + count(t, s, `SELECT COUNT(*) FROM reminders`) +
		count(t, s, `SELECT COUNT(*) FROM title_preferences`); n != 0 {
		t.Fatalf("%d rows left", n)
	}
	if ok, _ := Remove(ctx, s.Writer, 1, 42); ok {
		t.Fatal("second remove reported an entry")
	}
}

func TestListAndIDs(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if ids, _ := IDs(ctx, s.Reader, 1); len(ids) != 0 {
		t.Fatalf("empty ids = %v", ids)
	}
	if _, err := Add(ctx, s.Writer, 1, 42, ptr("netflix"), now); err != nil {
		t.Fatal(err)
	}
	ids, err := IDs(ctx, s.Reader, 1)
	if err != nil || len(ids) != 1 || ids[0] != 42 {
		t.Fatalf("ids = %v %v", ids, err)
	}
	list, err := List(ctx, s.Reader, 1, now)
	if err != nil || len(list) != 1 || list[0].Title == nil || list[0].Title.Name != "Pushpa 3" || len(list[0].Title.Releases) != 1 {
		t.Fatalf("list = %+v %v", list, err)
	}
}

func TestErrorsSurface(t *testing.T) {
	s := open(t)
	_ = s.Close()
	ctx := context.Background()
	if _, err := Add(ctx, s.Writer, 1, 42, nil, now); err == nil {
		t.Error("Add on closed db")
	}
	if _, err := Remove(ctx, s.Writer, 1, 42); err == nil {
		t.Error("Remove on closed db")
	}
	if _, err := IDs(ctx, s.Reader, 1); err == nil {
		t.Error("IDs on closed db")
	}
	if _, err := List(ctx, s.Reader, 1, now); err == nil {
		t.Error("List on closed db")
	}
}

func TestInRange(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	for _, q := range []string{
		// 42 already releases on 2026-12-19 05:30 IST (netflix); add a second platform the same IST day,
		// one just outside the window, a stale one and a month-precision one.
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (42, 'prime-video', '2026-12-19T10:00:00Z', 'day', 'tmdb')`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (43, 't43', 'B', 'b', 'movie', 'tmdb')`,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (43, 'netflix', '2026-12-31T18:30:00Z', 'day', 'tmdb')`,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source, status) VALUES (43, 'zee5', '2026-12-20T00:00:00Z', 'day', 'tmdb', 'stale')`,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (43, 'sonyliv', '2026-12-01T00:00:00Z', 'month', 'tmdb')`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (44, 't44', 'C', 'c', 'movie', 'tmdb')`,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (44, 'netflix', '2026-12-21T00:00:00Z', 'day', 'tmdb')`,
	} {
		mustExec(t, s, q)
	}
	for _, id := range []int64{42, 43} {
		if _, err := Add(ctx, s.Writer, 1, id, nil, now); err != nil {
			t.Fatal(err)
		}
	}
	from, _ := ist.ParseDate("2026-12-01")
	to, _ := ist.ParseDate("2026-12-31")
	got, err := InRange(ctx, s.Reader, 1, from, to)
	if err != nil {
		t.Fatal(err)
	}
	// 42 once for 19 Dec; 43's 1 Jan IST release, stale and month rows are out; 44 is not watchlisted.
	if len(got) != 1 || got[0].TitleID != 42 || len(got[0].Days) != 1 || got[0].Days[0] != "2026-12-19" {
		t.Fatalf("got %+v", got)
	}
	jan, _ := ist.ParseDate("2027-01-01")
	got, _ = InRange(ctx, s.Reader, 1, jan, jan)
	if len(got) != 1 || got[0].TitleID != 43 || got[0].Days[0] != "2027-01-01" {
		t.Fatalf("IST day boundary: %+v", got)
	}
	if got, _ := InRange(ctx, s.Reader, 2, from, to); len(got) != 0 {
		t.Fatalf("another user's watchlist leaked: %+v", got)
	}
}
