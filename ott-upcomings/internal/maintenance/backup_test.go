package maintenance

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/db"
)

func backup(t *testing.T, s *db.Store, dir string, at time.Time) BackupResult {
	t.Helper()
	res, err := Backup(context.Background(), s.Writer, dir, at)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func backups(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// emailsIn opens a snapshot read-only and lists its users' emails.
func emailsIn(t *testing.T, path string) []string {
	t.Helper()
	snap, err := db.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = snap.Close() }()
	rows, err := snap.Reader.Query("SELECT email FROM users ORDER BY email")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func addUser(t *testing.T, s *db.Store, email string) {
	mustExec(t, s, `INSERT INTO users (email, status, consent_at, notice_version, created_at)
		VALUES (?, 'active', ?, 'v1', ?)`, email, at(0), at(0))
}

func TestBackupOncePerISTDayWith0600Snapshot(t *testing.T) {
	s := openStore(t)
	dir := filepath.Join(t.TempDir(), "backups")
	addUser(t, s, "asha@example.com")

	first := backup(t, s, dir, now)
	if first.File != "releases-2026-12-09.db" {
		t.Fatalf("file = %q", first.File)
	}
	// Later the same IST day (23:59 IST is 18:29 UTC): no second snapshot.
	if again := backup(t, s, dir, time.Date(2026, 12, 9, 18, 29, 0, 0, time.UTC)); again.File != "" {
		t.Fatalf("second backup the same IST day: %+v", again)
	}
	// 00:01 IST on the 10th is still the 9th in UTC, but a new IST day.
	if next := backup(t, s, dir, time.Date(2026, 12, 9, 18, 31, 0, 0, time.UTC)); next.File != "releases-2026-12-10.db" {
		t.Fatalf("next IST day: %+v", next)
	}

	path := filepath.Join(dir, first.File)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
	if got := strings.Join(emailsIn(t, path), ","); got != "asha@example.com" {
		t.Fatalf("snapshot rows = %q", got)
	}
	for _, n := range backups(t, dir) {
		if strings.HasSuffix(n, ".tmp") {
			t.Fatalf("temp file left behind: %s", n)
		}
	}
}

// Eight daily backups keep seven, and an account deleted after the first
// backup is gone from every snapshot once that day ages out.
func TestBackupRetentionAgesOutDeletedAccounts(t *testing.T) {
	s := openStore(t)
	dir := filepath.Join(t.TempDir(), "backups")
	addUser(t, s, "leaving@example.com")
	backup(t, s, dir, now)
	mustExec(t, s, "DELETE FROM users WHERE email = 'leaving@example.com'")

	var last BackupResult
	for day := 1; day <= KeepBackups; day++ {
		last = backup(t, s, dir, now.Add(time.Duration(day)*24*time.Hour))
	}
	names := backups(t, dir)
	if len(names) != KeepBackups || last.Removed != 1 || names[0] != "releases-2026-12-10.db" {
		t.Fatalf("after 8 days: removed=%d files=%v", last.Removed, names)
	}
	for _, n := range names {
		if e := emailsIn(t, filepath.Join(dir, n)); len(e) != 0 {
			t.Fatalf("%s still holds %v", n, e)
		}
	}
}

func TestBackupIgnoresOtherFilesAndReplacesStaleTemp(t *testing.T) {
	s := openStore(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "releases-2026-12-09.db.tmp"), []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	backup(t, s, dir, now)
	if got := strings.Join(backups(t, dir), ","); got != "notes.txt,releases-2026-12-09.db" {
		t.Fatalf("files = %s", got)
	}
}

func TestBackupErrors(t *testing.T) {
	s := openStore(t)
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(context.Background(), s.Writer, filepath.Join(file, "backups"), now); err == nil {
		t.Fatal("backup into a path under a file should fail")
	}
	if got := BackupDir("/app/data/releases.db"); got != "/app/data/backups" {
		t.Fatalf("BackupDir = %s", got)
	}
}
