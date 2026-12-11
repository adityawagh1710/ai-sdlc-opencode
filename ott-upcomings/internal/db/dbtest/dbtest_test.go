package dbtest

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"ott-tracker/internal/db"
)

func schema(t *testing.T, s *db.Store) (int, []string) {
	t.Helper()
	ctx := context.Background()
	var version int
	if err := s.Reader.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Reader.QueryContext(ctx, "SELECT type || ' ' || name || ' ' || COALESCE(sql, '') FROM sqlite_schema ORDER BY type, name")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return version, out
}

// A copy has the same schema and user_version as a database migrated from scratch.
func TestOpenMatchesFreshMigration(t *testing.T) {
	fresh, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fresh.Close() })
	wantVersion, wantSchema := schema(t, fresh)
	gotVersion, gotSchema := schema(t, Open(t))
	if wantVersion == 0 || gotVersion != wantVersion {
		t.Fatalf("user_version = %d, want %d", gotVersion, wantVersion)
	}
	if !reflect.DeepEqual(gotSchema, wantSchema) {
		t.Fatalf("schema differs from a fresh migration:\n got %q\nwant %q", gotSchema, wantSchema)
	}
}

// Writes to one copy are invisible to every other copy, and each copy has its own file.
func TestOpenGivesIndependentCopies(t *testing.T) {
	ctx := context.Background()
	a, b := Open(t), Open(t)
	if a.Path == b.Path {
		t.Fatalf("both copies use %s", a.Path)
	}
	if _, err := a.Writer.ExecContext(ctx, "CREATE TABLE probe (x INTEGER); INSERT INTO probe VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := b.Reader.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name = 'probe'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("a table created in one copy is visible in another")
	}
	if c := Open(t); c.Path == a.Path {
		t.Fatal("a later copy reused an earlier file")
	}
}

// The template is migrated once per process, however many copies are opened.
func TestTemplateIsBuiltOnce(t *testing.T) {
	for range 3 {
		Open(t)
	}
	if got := builds.Load(); got != 1 {
		t.Fatalf("template built %d times, want 1", got)
	}
}
