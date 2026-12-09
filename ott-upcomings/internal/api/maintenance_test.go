package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ott-tracker/internal/httpx"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/maintenance"
)

func maint(token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/admin/maintenance", nil)
	r.RemoteAddr = "10.3.3.3:1"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	AdminMaintenance(w, r)
	return w
}

func TestAdminMaintenanceTokens(t *testing.T) {
	s, _ := setupAccounts(t)
	jobs, sync := strings.Repeat("j", 32), strings.Repeat("y", 32)
	old := jobsLimiter
	jobsLimiter = httpx.NewLimiter(6000, 1000)
	t.Cleanup(func() { jobsLimiter = old })

	withEnv(t, map[string]string{"JOBS_TOKEN": "short"})
	if w := maint("short"); w.Code != http.StatusServiceUnavailable || errCode(t, w) != CodeJobsDisabled {
		t.Errorf("short token: %d %s", w.Code, w.Body)
	}
	withEnv(t, map[string]string{"JOBS_TOKEN": jobs, "SYNC_TOKEN": sync, "AUTH_SECRET": strings.Repeat("s", 32)})
	if _, err := s.Writer.Exec(`INSERT INTO users (email, status, consent_at, notice_version, created_at) VALUES ('old@example.com', 'pending', 't', 'v', '2020-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	for name, tok := range map[string]string{"sync token": sync, "no token": ""} {
		if w := maint(tok); w.Code != http.StatusUnauthorized || errCode(t, w) != CodeUnauthorized {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	var pending int
	_ = s.Writer.QueryRow(`SELECT COUNT(*) FROM users WHERE status = 'pending'`).Scan(&pending)
	if pending != 1 {
		t.Fatal("a rejected call deleted data")
	}
	w := maint(jobs)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"pending_accounts":1`) {
		t.Fatalf("jobs token: %d %s", w.Code, w.Body)
	}
	// The first run of the IST day writes the snapshot next to the database; later runs don't.
	file := "releases-" + ist.Today(now()).String() + ".db"
	if !strings.Contains(w.Body.String(), `"backup":{"file":"`+file+`"`) {
		t.Fatalf("no backup reported: %s", w.Body)
	}
	if _, err := os.Stat(filepath.Join(maintenance.BackupDir(s.Path), file)); err != nil {
		t.Fatal(err)
	}
	if w := maint(jobs); w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"file"`) {
		t.Fatalf("second run: %d %s", w.Code, w.Body)
	}
}
