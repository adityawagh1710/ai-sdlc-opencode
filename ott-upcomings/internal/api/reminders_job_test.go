package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/config"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/mail"
	"ott-tracker/internal/reminders"
)

var (
	jobsTok = strings.Repeat("j", 32)
	syncTok = strings.Repeat("y", 32)
)

func runJob(token string, offset time.Duration) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/admin/reminders", nil)
	r.RemoteAddr = "10.3.3.3:1"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if offset != 0 {
		r.Header.Set(ClockOffsetHeader, strconv.FormatInt(int64(offset/time.Second), 10))
	}
	w := httptest.NewRecorder()
	AdminReminders(w, r)
	return w
}

func jobEnv(t *testing.T, nodeEnv string) {
	t.Helper()
	withEnv(t, map[string]string{
		"JOBS_TOKEN": jobsTok, "SYNC_TOKEN": syncTok, "AUTH_SECRET": strings.Repeat("s", 32),
		"APP_URL": testOrigin, "NODE_ENV": nodeEnv,
	})
	old := jobsLimiter
	jobsLimiter = httpx.NewLimiter(6000, 1000)
	t.Cleanup(func() { jobsLimiter = old })
}

// The 1d reminder on title 42 (19 Jan 2027) is due at 03:30 UTC on 18 Jan.
var untilDue = time.Date(2027, 1, 18, 3, 31, 0, 0, time.UTC).Sub(fixedNow)

func TestAdminRemindersJob(t *testing.T) {
	s, tok := setupUser(t)
	if w := call(PutReminders, "PUT", `{"title_id":42,"offsets":["1d"]}`, tok); w.Code != http.StatusOK {
		t.Fatal(w.Body)
	}
	jobEnv(t, "test")
	box := lastInbox(t)
	for name, tk := range map[string]string{"sync token": syncTok, "no token": ""} {
		if w := runJob(tk, untilDue); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if _, err := s.Writer.Exec(`INSERT INTO job_lock (name, holder, expires_at) VALUES ('reminders', 'x', '2999-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if w := runJob(jobsTok, untilDue); w.Code != http.StatusConflict || errCode(t, w) != CodeJobRunning {
		t.Fatalf("locked: %d %s", w.Code, w.Body)
	}
	if _, err := s.Writer.Exec(`DELETE FROM job_lock`); err != nil {
		t.Fatal(err)
	}
	if w := runJob(jobsTok, 0); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"digests":0`) {
		t.Fatalf("not due yet: %d %s", w.Code, w.Body)
	}
	w := runJob(jobsTok, untilDue)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"digests":1`) {
		t.Fatalf("due: %d %s", w.Code, w.Body)
	}
	m := box.last(t, "asha@example.com")
	if !strings.Contains(m.Text, testOrigin+"/title/42") || m.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Fatalf("email %+v", m)
	}

	// One-click unsubscribe from the header URL.
	link := strings.Trim(m.Headers["List-Unsubscribe"], "<>")
	u, err := url.Parse(link)
	if err != nil || u.Path != "/api/reminders/unsubscribe" {
		t.Fatalf("link %q", link)
	}
	for range 2 {
		if w := unsubscribe(u.RawQuery, "List-Unsubscribe=One-Click", "application/x-www-form-urlencoded"); w.Code != http.StatusOK {
			t.Fatalf("unsubscribe: %d %s", w.Code, w.Body)
		}
	}
	if w := callURL(GetReminderEmails, "GET", "/api/me/reminder-emails", "", tok); strings.TrimSpace(w.Body.String()) != `{"enabled":false}` {
		t.Fatalf("after unsubscribe: %s", w.Body)
	}
	if w := call(PutReminderEmails, "PUT", `{"enabled":true}`, tok); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"enabled":true}` {
		t.Fatalf("re-enable: %d %s", w.Code, w.Body)
	}
	if w := call(PutReminderEmails, "PUT", `{}`, tok); w.Code != http.StatusBadRequest {
		t.Fatalf("missing enabled: %d", w.Code)
	}
}

func unsubscribe(query, body, contentType string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/reminders/unsubscribe?"+query, strings.NewReader(body))
	r.RemoteAddr = "10.4.4.4:1"
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	PostUnsubscribe(w, r)
	return w
}

func TestUnsubscribeTokens(t *testing.T) {
	s, _ := setupUser(t)
	keys := reminders.Keys{Current: []byte(strings.Repeat("s", 32))}
	var created string
	if err := s.Reader.QueryRow(`SELECT created_at FROM users WHERE id = 1`).Scan(&created); err != nil {
		t.Fatal(err)
	}
	tok := reminders.UnsubscribeToken(keys, 1, created, fixedNow)
	stale := reminders.UnsubscribeToken(keys, 1, "2000-01-01T00:00:00Z", fixedNow)
	bad := tok[:len(tok)-2] + "AA"
	if tok == bad {
		bad = tok[:len(tok)-2] + "BB"
	}
	for name, w := range map[string]*httptest.ResponseRecorder{
		"tampered": unsubscribe("t="+bad, "", "application/x-www-form-urlencoded"),
		// Same id, earlier account: a link sent before the id was reused.
		"other account": unsubscribe("t="+stale, "", "application/x-www-form-urlencoded"),
		"missing":       unsubscribe("", "", "application/x-www-form-urlencoded"),
		"bad json":      unsubscribe("", `{`, "application/json"),
	} {
		if w.Code != http.StatusBadRequest || errCode(t, w) != CodeInvalidToken {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	var on bool
	_ = s.Reader.QueryRow(`SELECT reminder_emails_enabled FROM users WHERE id = 1`).Scan(&on)
	if !on {
		t.Fatal("a rejected token changed the setting")
	}
	if w := unsubscribe("", `{"token":"`+tok+`"}`, "application/json"); w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("json: %d %s", w.Code, w.Body)
	}
	_ = s.Reader.QueryRow(`SELECT reminder_emails_enabled FROM users WHERE id = 1`).Scan(&on)
	if on {
		t.Fatal("not unsubscribed")
	}
}

// lastInbox returns the fake inbox that setupAccounts installed.
func lastInbox(t *testing.T) *inbox {
	t.Helper()
	box, ok := newSender(config.Auth{}).(*inbox)
	if !ok {
		t.Fatal("no fake inbox installed")
	}
	return box
}

// last returns the newest email to `to`.
func (b *inbox) last(t *testing.T, to string) mail.Message {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := len(b.msgs) - 1; i >= 0; i-- {
		if b.msgs[i].To == to {
			return b.msgs[i]
		}
	}
	t.Fatalf("no email to %s", to)
	return mail.Message{}
}

func TestClockOffsetOnlyInTestMode(t *testing.T) {
	setup(t)
	r := httptest.NewRequest("POST", "/api/admin/reminders", nil)
	r.Header.Set(ClockOffsetHeader, "3600")
	for env, want := range map[string]time.Time{"test": fixedNow.Add(time.Hour), "production": fixedNow, "": fixedNow} {
		withEnv(t, map[string]string{"NODE_ENV": env})
		if got := jobClock(r); !got.Equal(want) {
			t.Errorf("NODE_ENV=%q: %v, want %v", env, got, want)
		}
	}
	withEnv(t, map[string]string{"NODE_ENV": "test"})
	for _, raw := range []string{"x", "99999999999"} {
		r.Header.Set(ClockOffsetHeader, raw)
		if got := jobClock(r); !got.Equal(fixedNow) {
			t.Errorf("%q: %v", raw, got)
		}
	}
}
