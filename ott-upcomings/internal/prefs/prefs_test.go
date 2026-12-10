package prefs

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"ott-tracker/internal/db"
)

func open(t *testing.T) *db.Store {
	t.Helper()
	s, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Writer.Exec(`INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (1, 'a@example.com', 'active', 't', 'v', 't')`); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSetReplacesAndGetReturnsExactly(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if got, err := Get(ctx, s.Reader, 1); err != nil || len(got) != 0 {
		t.Fatalf("initial = %v %v", got, err)
	}
	if _, err := Set(ctx, s.Writer, 1, []string{"zee5", "netflix", "zee5"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Set(ctx, s.Writer, 1, []string{"netflix", "jiohotstar"}); err != nil {
		t.Fatal(err)
	}
	got, err := Get(ctx, s.Reader, 1)
	if err != nil || !slices.Equal(got, []string{"jiohotstar", "netflix"}) {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestInvalidListsChangeNothing(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if _, err := Set(ctx, s.Writer, 1, []string{"netflix"}); err != nil {
		t.Fatal(err)
	}
	tooMany := make([]string, MaxPlatforms+1)
	for i := range tooMany {
		tooMany[i] = string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	for _, list := range [][]string{{"netflix", "fakeflix"}, tooMany} {
		if _, err := Set(ctx, s.Writer, 1, list); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%v: %v", list, err)
		}
	}
	if got, _ := Get(ctx, s.Reader, 1); !slices.Equal(got, []string{"netflix"}) {
		t.Fatalf("invalid set changed the list: %v", got)
	}
	if _, err := Set(ctx, s.Writer, 1, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := Get(ctx, s.Reader, 1); len(got) != 0 {
		t.Fatalf("empty set kept %v", got)
	}
}

func TestErrorsSurface(t *testing.T) {
	s := open(t)
	_ = s.Close()
	if _, err := Get(context.Background(), s.Reader, 1); err == nil {
		t.Error("Get on closed db")
	}
	if _, err := Set(context.Background(), s.Writer, 1, []string{"netflix"}); err == nil {
		t.Error("Set on closed db")
	}
}
