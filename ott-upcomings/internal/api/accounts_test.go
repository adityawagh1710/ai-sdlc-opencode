package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/config"
	"ott-tracker/internal/db"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/mail"
)

const testOrigin = "http://localhost:3000"

type inbox struct {
	mu   sync.Mutex
	msgs []mail.Message
}

func (b *inbox) Send(_ context.Context, m mail.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.msgs = append(b.msgs, m)
	return nil
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// codeFor waits for the newest email to `to` and returns its code.
func (b *inbox) codeFor(t *testing.T, to string, n int) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b.mu.Lock()
		var mine []mail.Message
		for _, m := range b.msgs {
			if m.To == to {
				mine = append(mine, m)
			}
		}
		b.mu.Unlock()
		if len(mine) >= n {
			return sixDigits.FindString(mine[n-1].Text)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no email %d to %s", n, to)
	return ""
}

func setupAccounts(t *testing.T) (*db.Store, *inbox) {
	t.Helper()
	s := setup(t)
	box := &inbox{}
	withEnv(t, map[string]string{"AUTH_SECRET": strings.Repeat("s", 32), "APP_URL": testOrigin})
	oldSender, oldLimiter := newSender, authLimiter
	newSender = func(config.Auth) mail.Sender { return box }
	authLimiter = httpx.NewLimiter(6000, 1000)
	t.Cleanup(func() { newSender, authLimiter = oldSender, oldLimiter })
	return s, box
}

func call(h func(http.ResponseWriter, *http.Request), method, body string, cookie string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/x", strings.NewReader(body))
	r.RemoteAddr = "10.2.2.2:1234"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Origin", testOrigin)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func sessionCookie(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c.Value
		}
	}
	return ""
}

// signUpAndIn creates an account for email and returns a session token.
func signUpAndIn(t *testing.T, box *inbox, email string, n int) string {
	t.Helper()
	if w := call(Signup, "POST", `{"email":"`+email+`","consent":true}`, ""); w.Code != http.StatusAccepted {
		t.Fatalf("signup %d %s", w.Code, w.Body)
	}
	w := call(VerifyCode, "POST", `{"email":"`+email+`","code":"`+box.codeFor(t, email, n)+`"}`, "")
	if w.Code != http.StatusOK || sessionCookie(w) == "" {
		t.Fatalf("verify %d %s", w.Code, w.Body)
	}
	return sessionCookie(w)
}

func TestSignupAndRequestCodeResponsesMatch(t *testing.T) {
	_, box := setupAccounts(t)
	signUpAndIn(t, box, "asha@example.com", 1)
	setNow(t, func() time.Time { return fixedNow.Add(time.Minute) })
	known := call(RequestCode, "POST", `{"email":"asha@example.com"}`, "")
	unknown := call(RequestCode, "POST", `{"email":"nobody@example.com"}`, "")
	existing := call(Signup, "POST", `{"email":"asha@example.com","consent":true}`, "", "X-Forwarded-For", "x")
	for name, w := range map[string]*httptest.ResponseRecorder{"known": known, "unknown": unknown} {
		if w.Code != http.StatusAccepted || w.Body.String() != "{\"status\":\"code_sent\"}\n" || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q %v", name, w.Code, w.Body, w.Header())
		}
	}
	// The signup for an existing address hits the 30 s resend cooldown, like any address would.
	if existing.Code != http.StatusTooManyRequests || existing.Header().Get("Retry-After") != "30" || errCode(t, existing) != httpx.CodeRateLimited {
		t.Errorf("existing signup %d %v %s", existing.Code, existing.Header(), existing.Body)
	}
}

func TestAccountInputErrors(t *testing.T) {
	setupAccounts(t)
	for name, tc := range map[string]struct {
		h    func(http.ResponseWriter, *http.Request)
		body string
		code string
	}{
		"bad email":        {Signup, `{"email":"asha@@example","consent":true}`, CodeInvalidEmail},
		"no consent":       {Signup, `{"email":"a@example.com"}`, CodeConsentRequired},
		"bad display name": {Signup, `{"email":"a@example.com","consent":true,"display_name":"<b>x</b>"}`, CodeInvalidDisplayName},
		"bad json":         {RequestCode, `{"email":`, CodeInvalidBody},
		"request bad mail": {RequestCode, `{"email":"nope"}`, CodeInvalidEmail},
		"verify bad mail":  {VerifyCode, `{"email":"nope","code":"123456"}`, CodeInvalidEmail},
		"verify unknown":   {VerifyCode, `{"email":"nobody@example.com","code":"123456"}`, CodeInvalidCode},
	} {
		if w := call(tc.h, "POST", tc.body, ""); w.Code != http.StatusBadRequest || errCode(t, w) != tc.code {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

func TestCSRFAndConfigGuards(t *testing.T) {
	setupAccounts(t)
	if w := call(LogoutAll, "POST", "", "", "Origin", "https://evil.example"); w.Code != http.StatusForbidden || errCode(t, w) != auth.CodeForbiddenOrigin {
		t.Errorf("cross-site: %d %s", w.Code, w.Body)
	}
	if w := call(Signup, "POST", `{}`, "", "Content-Type", "text/plain"); w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: %d", w.Code)
	}
	withEnv(t, map[string]string{})
	if w := call(Signup, "POST", `{}`, ""); w.Code != http.StatusServiceUnavailable || errCode(t, w) != CodeAuthDisabled {
		t.Errorf("no secret: %d %s", w.Code, w.Body)
	}
}

func TestVerifySetsTheCookieAndReturnsTheProfile(t *testing.T) {
	_, box := setupAccounts(t)
	if w := call(Signup, "POST", `{"email":"Ravi@Example.com","display_name":"Ravi","consent":true}`, ""); w.Code != http.StatusAccepted {
		t.Fatal(w.Code)
	}
	w := call(VerifyCode, "POST", `{"email":"ravi@example.com","code":"`+box.codeFor(t, "ravi@example.com", 1)+`"}`, "", "User-Agent", "Firefox/140.0 Linux")
	var body struct{ User auth.Profile }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.User.Status != "active" || *body.User.DisplayName != "Ravi" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if h := w.Header().Get("Set-Cookie"); !strings.Contains(h, "__Host-ott_session=") || !strings.Contains(h, "HttpOnly") {
		t.Errorf("cookie %q", h)
	}
}

func TestSessionEndpoints(t *testing.T) {
	_, box := setupAccounts(t)
	laptop := signUpAndIn(t, box, "asha@example.com", 1)
	setNow(t, func() time.Time { return fixedNow.Add(time.Minute) })
	if w := call(RequestCode, "POST", `{"email":"asha@example.com"}`, ""); w.Code != http.StatusAccepted {
		t.Fatal(w.Code)
	}
	phoneW := call(VerifyCode, "POST", `{"email":"asha@example.com","code":"`+box.codeFor(t, "asha@example.com", 2)+`"}`, "")
	phone := sessionCookie(phoneW)
	setNow(t, func() time.Time { return fixedNow.Add(2 * time.Minute) })
	other := signUpAndIn(t, box, "ravi@example.com", 1)

	w := call(ListSessions, "GET", "", phone)
	var list struct{ Sessions []auth.SessionInfo }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Sessions) != 2 || w.Header().Get("Vary") != "Cookie" {
		t.Fatalf("list %d %s", w.Code, w.Body)
	}
	var laptopID, phoneID int64
	for _, s := range list.Sessions {
		if s.Current {
			phoneID = s.ID
		} else {
			laptopID = s.ID
		}
	}
	var otherList struct{ Sessions []auth.SessionInfo }
	_ = json.Unmarshal(call(ListSessions, "GET", "", other).Body.Bytes(), &otherList)

	revoke := func(id int64, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("DELETE", "/api/sessions/x", nil)
		r.RemoteAddr = "10.2.2.2:1"
		r.Header.Set("Origin", testOrigin)
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		rec := httptest.NewRecorder()
		RevokeSession(rec, r, strconvItoa(id))
		return rec
	}
	if w := revoke(otherList.Sessions[0].ID, phone); w.Code != http.StatusNotFound || errCode(t, w) != httpx.CodeNotFound {
		t.Errorf("another user's session: %d %s", w.Code, w.Body)
	}
	if w := revoke(laptopID, phone); w.Code != http.StatusNoContent {
		t.Errorf("revoke laptop: %d %s", w.Code, w.Body)
	}
	if w := call(ListSessions, "GET", "", laptop); w.Code != http.StatusUnauthorized || errCode(t, w) != CodeUnauthenticated {
		t.Errorf("revoked laptop still works: %d", w.Code)
	}
	if w := call(ListSessions, "GET", "", phone); w.Code != http.StatusOK {
		t.Errorf("phone signed out: %d", w.Code)
	}
	// Revoking the current session also clears its cookie.
	if w := revoke(phoneID, phone); w.Code != http.StatusNoContent || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("revoke current: %d %v", w.Code, w.Header())
	}
	r := httptest.NewRequest("DELETE", "/api/sessions/x", nil)
	r.Header.Set("Origin", testOrigin)
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: other})
	rec := httptest.NewRecorder()
	RevokeSession(rec, r, "abc")
	if rec.Code != http.StatusNotFound {
		t.Errorf("non-numeric id: %d", rec.Code)
	}
}

func TestLogoutAndLogoutAll(t *testing.T) {
	_, box := setupAccounts(t)
	a := signUpAndIn(t, box, "asha@example.com", 1)
	if w := call(LogoutAll, "POST", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("logout-all signed out: %d", w.Code)
	}
	if w := call(Logout, "POST", "", a); w.Code != http.StatusNoContent || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("logout %d %v", w.Code, w.Header())
	}
	if w := call(ListSessions, "GET", "", a); w.Code != http.StatusUnauthorized {
		t.Errorf("logged-out session works: %d", w.Code)
	}
	if w := call(Logout, "POST", "", ""); w.Code != http.StatusNoContent {
		t.Errorf("logout without a session: %d", w.Code)
	}
	setNow(t, func() time.Time { return fixedNow.Add(time.Minute) })
	b := signUpAndIn(t, box, "ravi@example.com", 1)
	if w := call(LogoutAll, "POST", "", b); w.Code != http.StatusNoContent {
		t.Errorf("logout-all %d", w.Code)
	}
	if w := call(ListSessions, "GET", "", b); w.Code != http.StatusUnauthorized {
		t.Errorf("session survived logout-all: %d", w.Code)
	}
}

func strconvItoa(n int64) string { return strconv.FormatInt(n, 10) }

// Logging out everywhere gives up after the request database timeout with 503 while the writer is locked.
func TestLogoutAllTimesOutOnALockedWriter(t *testing.T) {
	s, box := setupAccounts(t)
	a := signUpAndIn(t, box, "asha@example.com", 1)
	old := httpx.DBTimeout
	httpx.DBTimeout = 200 * time.Millisecond
	t.Cleanup(func() { httpx.DBTimeout = old })
	other, err := sql.Open("sqlite", "file:"+s.Path+"?_pragma=busy_timeout(10000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	conn, err := other.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = conn.ExecContext(context.Background(), "ROLLBACK"); _ = conn.Close() })
	start := time.Now()
	w := call(LogoutAll, "POST", "", a)
	if w.Code != http.StatusServiceUnavailable || errCode(t, w) != httpx.CodeTimeout || time.Since(start) > 3*time.Second {
		t.Fatalf("locked writer: %d %s after %v", w.Code, w.Body, time.Since(start))
	}
}

func TestAuthServiceCacheKeyRebuildsOnConfigChange(t *testing.T) {
	s, _ := setupAccounts(t)
	t.Cleanup(func() {
		svcMu.Lock()
		old := svcCache
		svcCache = nil
		svcCacheID = svcKey{}
		svcMu.Unlock()
		if old != nil {
			old.Close()
		}
	})
	base := config.Auth{
		Secret:         []byte(strings.Repeat("a", 32)),
		PreviousSecret: []byte(strings.Repeat("b", 32)),
		SMTPURL:        "smtp://127.0.0.1:1025",
		EmailAPIKey:    "initial-key",
		EmailFrom:      "noreply@example.com",
	}
	first := authService(s, base)
	if got := authService(s, base); got != first {
		t.Fatal("identical config rebuilt authService")
	}
	variants := []config.Auth{
		{Secret: []byte(strings.Repeat("d", 32)), PreviousSecret: base.PreviousSecret, SMTPURL: base.SMTPURL, EmailAPIKey: base.EmailAPIKey, EmailFrom: base.EmailFrom},
		{Secret: base.Secret, PreviousSecret: []byte(strings.Repeat("c", 32)), SMTPURL: base.SMTPURL, EmailAPIKey: base.EmailAPIKey, EmailFrom: base.EmailFrom},
		{Secret: base.Secret, PreviousSecret: nil, SMTPURL: base.SMTPURL, EmailAPIKey: base.EmailAPIKey, EmailFrom: base.EmailFrom},
		{Secret: base.Secret, PreviousSecret: base.PreviousSecret, SMTPURL: "smtp://127.0.0.1:2025", EmailAPIKey: base.EmailAPIKey, EmailFrom: base.EmailFrom},
		{Secret: base.Secret, PreviousSecret: base.PreviousSecret, SMTPURL: base.SMTPURL, EmailAPIKey: "", EmailFrom: base.EmailFrom},
		{Secret: base.Secret, PreviousSecret: base.PreviousSecret, SMTPURL: base.SMTPURL, EmailAPIKey: "new-key", EmailFrom: base.EmailFrom},
		{Secret: base.Secret, PreviousSecret: base.PreviousSecret, SMTPURL: base.SMTPURL, EmailAPIKey: "new-key", EmailFrom: "other@example.com"},
	}
	prev := first
	for i, cfg := range variants {
		next := authService(s, cfg)
		if next == prev {
			t.Fatalf("variant %d did not rebuild authService", i)
		}
		if string(next.Keys.Previous) != string(cfg.PreviousSecret) {
			t.Fatalf("variant %d PreviousSecret mismatch: got %q want %q", i, next.Keys.Previous, cfg.PreviousSecret)
		}
		if cached := authService(s, cfg); cached != next {
			t.Fatalf("variant %d repeat call rebuilt authService", i)
		}
		prev = next
	}
}
