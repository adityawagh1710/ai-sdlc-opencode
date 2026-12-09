package auth

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/db"
)

func userWithSession(t *testing.T, s *db.Store, email string, now time.Time) (int64, string) {
	t.Helper()
	addUser(t, s, email, "", "active")
	var id int64
	if err := s.Writer.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id, newSession(t, s, id, "", now)
}

func newSession(t *testing.T, s *db.Store, userID int64, old string, now time.Time) string {
	t.Helper()
	return inTx(t, s, func(tx *sql.Tx) (string, error) {
		return CreateSession(context.Background(), tx, userID, old, "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0", now)
	})
}

func lookup(t *testing.T, s *db.Store, token string, now time.Time) (Session, bool) {
	t.Helper()
	sess, ok, err := LookupSession(context.Background(), s.Reader, s.Writer, token, now)
	if err != nil {
		t.Fatal(err)
	}
	return sess, ok
}

func lastSeen(t *testing.T, s *db.Store, id int64) string {
	t.Helper()
	var v string
	if err := s.Writer.QueryRow(`SELECT last_seen_at FROM sessions WHERE id = ?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSessionTokenIs256BitsAndStoredHashed(t *testing.T) {
	s := openStore(t)
	_, token := userWithSession(t, s, "asha@example.com", t0)
	if len(token) != 43 { // 32 bytes, unpadded base64url
		t.Fatalf("token length %d", len(token))
	}
	var hash []byte
	var label string
	if err := s.Writer.QueryRow(`SELECT token_hash, device_label FROM sessions`).Scan(&hash, &label); err != nil {
		t.Fatal(err)
	}
	if string(hash) != string(tokenHash(token)) || strings.Contains(string(hash), token) || label != "Firefox on Linux" {
		t.Errorf("stored %x %q", hash, label)
	}
}

func TestIdleExpiry(t *testing.T) {
	s := openStore(t)
	_, token := userWithSession(t, s, "asha@example.com", t0)
	if _, ok := lookup(t, s, token, t0.Add(SessionIdle-time.Second)); !ok {
		t.Fatal("session expired before 7 idle days")
	}
	_, token = userWithSession(t, s, "ravi@example.com", t0)
	if _, ok := lookup(t, s, token, t0.Add(8*24*time.Hour)); ok {
		t.Fatal("session used 8 days after its last use still works")
	}
}

func TestAbsoluteExpiryDespiteDailyUse(t *testing.T) {
	s := openStore(t)
	_, token := userWithSession(t, s, "asha@example.com", t0)
	for day := 1; day < 30; day++ {
		if _, ok := lookup(t, s, token, t0.Add(time.Duration(day)*24*time.Hour)); !ok {
			t.Fatalf("session lost on day %d", day)
		}
	}
	if _, ok := lookup(t, s, token, t0.Add(SessionLifetime)); ok {
		t.Fatal("session still works at 30 days")
	}
}

func TestLastSeenIsWrittenAtMostEveryFiveMinutes(t *testing.T) {
	s := openStore(t)
	_, token := userWithSession(t, s, "asha@example.com", t0)
	sess, _ := lookup(t, s, token, t0.Add(4*time.Minute))
	if got := lastSeen(t, s, sess.ID); got != t0.Format(timeLayout) {
		t.Fatalf("touched after 4 minutes: %s", got)
	}
	lookup(t, s, token, t0.Add(5*time.Minute))
	if got := lastSeen(t, s, sess.ID); got != t0.Add(5*time.Minute).Format(timeLayout) {
		t.Fatalf("not touched after 5 minutes: %s", got)
	}
}

func TestSignInReplacesTheBrowsersExistingSession(t *testing.T) {
	s := openStore(t)
	id, old := userWithSession(t, s, "asha@example.com", t0)
	fresh := newSession(t, s, id, old, t0.Add(time.Minute))
	if fresh == old {
		t.Fatal("token reused")
	}
	if _, ok := lookup(t, s, old, t0.Add(time.Minute)); ok {
		t.Fatal("the pre-sign-in token still authenticates")
	}
	if _, ok := lookup(t, s, fresh, t0.Add(time.Minute)); !ok {
		t.Fatal("the new token does not authenticate")
	}
}

func TestUnknownAndEmptyTokensDoNotAuthenticate(t *testing.T) {
	s := openStore(t)
	for _, tok := range []string{"", "not-a-token", strings.Repeat("A", 43)} {
		if _, ok := lookup(t, s, tok, t0); ok {
			t.Errorf("token %q authenticated", tok)
		}
	}
}

func TestListRevokeAndRevokeAll(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	asha, laptop := userWithSession(t, s, "asha@example.com", t0)
	phone := newSession(t, s, asha, "", t0.Add(time.Minute))
	ravi, raviTok := userWithSession(t, s, "ravi@example.com", t0)
	phoneSess, _ := lookup(t, s, phone, t0.Add(time.Minute))
	laptopSess, _ := lookup(t, s, laptop, t0.Add(time.Minute))

	list, err := ListSessions(ctx, s.Reader, asha, phoneSess.ID, t0.Add(2*time.Minute))
	if err != nil || len(list) != 2 || !list[0].Current || list[1].Current || list[0].DeviceLabel != "Firefox on Linux" {
		t.Fatalf("list %+v %v", list, err)
	}
	// Another user's session id is not found and stays.
	raviSess, _ := lookup(t, s, raviTok, t0)
	if ok, err := RevokeSession(ctx, s.Writer, asha, raviSess.ID); ok || err != nil {
		t.Fatalf("revoked another user's session: %v %v", ok, err)
	}
	if ok, _ := RevokeSession(ctx, s.Writer, asha, laptopSess.ID); !ok {
		t.Fatal("own session not revoked")
	}
	if _, ok := lookup(t, s, laptop, t0.Add(time.Minute)); ok {
		t.Fatal("revoked laptop session still works")
	}
	if _, ok := lookup(t, s, phone, t0.Add(time.Minute)); !ok {
		t.Fatal("the phone was signed out too")
	}
	if err := RevokeAllSessions(ctx, s.Writer, asha); err != nil {
		t.Fatal(err)
	}
	if _, ok := lookup(t, s, phone, t0.Add(time.Minute)); ok {
		t.Fatal("logout-all left a session")
	}
	if _, ok := lookup(t, s, raviTok, t0.Add(time.Minute)); !ok || ravi == asha {
		t.Fatal("logout-all touched another user")
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	w := httptest.NewRecorder()
	SetSessionCookie(w, "tok")
	h := w.Header().Get("Set-Cookie")
	for _, want := range []string{"__Host-ott_session=tok", "Path=/", "HttpOnly", "Secure", "SameSite=Lax", "Max-Age=2592000"} {
		if !strings.Contains(h, want) {
			t.Errorf("Set-Cookie %q misses %q", h, want)
		}
	}
	if strings.Contains(strings.ToLower(h), "domain=") {
		t.Errorf("Set-Cookie has a Domain: %q", h)
	}
	w = httptest.NewRecorder()
	ClearSessionCookie(w)
	if h := w.Header().Get("Set-Cookie"); !strings.Contains(h, "__Host-ott_session=;") || !strings.Contains(h, "Max-Age=0") {
		t.Errorf("clear cookie %q", h)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if SessionToken(r) != "" {
		t.Error("token without a cookie")
	}
	r.AddCookie(&http.Cookie{Name: CookieName, Value: "abc"})
	if SessionToken(r) != "abc" {
		t.Error("cookie not read")
	}
}

func TestDeviceLabel(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                                 "Firefox on Linux",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36":                        "Chrome on Windows",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36 Edg/141.0.0.0":          "Edge on Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15":                  "Safari on macOS",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/141.0 Mobile/15E148":              "Chrome on iOS",
		"Mozilla/5.0 (Linux; Android 15; SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/27.0 Chrome/125.0 Mobile Safari/537.36": "Samsung Internet on Android",
		"Mozilla/5.0 (X11; CrOS x86_64 16002.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36":                         "Chrome on ChromeOS",
		"curl/8.11.0": "Unknown browser on unknown OS",
		"":            "Unknown browser on unknown OS",
	} {
		if got := DeviceLabel(ua); got != want {
			t.Errorf("DeviceLabel(%q) = %q, want %q", ua, got, want)
		}
	}
}
