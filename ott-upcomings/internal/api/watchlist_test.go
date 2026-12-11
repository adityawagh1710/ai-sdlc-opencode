package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/db"
	"ott-tracker/internal/httpx"
)

// callURL is call with a full request target (for query parameters).
func callURL(h func(http.ResponseWriter, *http.Request), method, target, body, cookie string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.RemoteAddr = "10.2.2.2:1234"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Origin", testOrigin)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

// setupUser creates a signed-in user and one title (id 42, on Netflix) and returns the session.
func setupUser(t *testing.T) (*db.Store, string) {
	t.Helper()
	s, box, tok := setupUserBox(t)
	_ = box
	return s, tok
}

// setupUserBox is setupUser also returning the mailbox, for signing in more users.
func setupUserBox(t *testing.T) (*db.Store, *inbox, string) {
	t.Helper()
	s, box := setupAccounts(t)
	old := userWriteLimiter
	userWriteLimiter = httpx.NewLimiter(6000, 1000)
	t.Cleanup(func() { userWriteLimiter = old })
	for _, q := range []string{
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (42, 't42', 'Pushpa 3', 'pushpa 3', 'movie', 'tmdb')`,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (42, 'netflix', '2027-01-19T00:00:00Z', 'day', 'tmdb')`,
	} {
		if _, err := s.Writer.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return s, box, signUpAndIn(t, box, "asha@example.com", 1)
}

func TestWatchlistEndpoints(t *testing.T) {
	_, tok := setupUser(t)
	for range 2 {
		if w := call(PutWatchlist, "PUT", `{"title_id":42}`, tok); w.Code != http.StatusOK {
			t.Fatalf("put: %d %s", w.Code, w.Body)
		}
	}
	w := callURL(GetWatchlist, "GET", "/api/watchlist?ids_only=1", "", tok)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"default_ids":[42],"other_ids":[],"title_ids":[42]}` {
		t.Fatalf("ids: %d %s", w.Code, w.Body)
	}
	w = callURL(GetWatchlist, "GET", "/api/watchlist", "", tok)
	var list struct {
		Entries []struct {
			TitleID int64 `json:"title_id"`
			Title   struct {
				Name string `json:"name"`
			} `json:"title"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Entries) != 1 || list.Entries[0].Title.Name != "Pushpa 3" {
		t.Fatalf("list: %s %v", w.Body, err)
	}
	for _, c := range []struct {
		body, code string
		status     int
	}{
		{`{"title_id":999999}`, httpx.CodeNotFound, 404},
		{`{"title_id":42,"preferred_platform":"zee5"}`, httpx.CodeInvalidParam, 400},
		{`{"title_id":0}`, httpx.CodeInvalidParam, 400},
		{`nope`, CodeInvalidBody, 400},
	} {
		if w := call(PutWatchlist, "PUT", c.body, tok); w.Code != c.status || errCode(t, w) != c.code {
			t.Errorf("%s: %d %s", c.body, w.Code, w.Body)
		}
	}
	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=42", "", tok); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=x", "", tok); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", w.Code)
	}
}

func TestWatchlistLimitIs409(t *testing.T) {
	s, tok := setupUser(t)
	if _, err := s.Writer.Exec(`WITH RECURSIVE n(i) AS (SELECT 1000 UNION ALL SELECT i + 1 FROM n WHERE i < 1499)
		INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) SELECT i, 'k' || i, 'n', 'n', 'movie', 'tmdb' FROM n`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Writer.Exec(`INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) SELECT id, 'Watchlist', 'watchlist', 1, 't' FROM users`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Writer.Exec(`INSERT INTO watchlist_items (list_id, title_id, added_at) SELECT l.id, t.id, 't' FROM watchlists l, titles t WHERE t.id >= 1000`); err != nil {
		t.Fatal(err)
	}
	if w := call(PutWatchlist, "PUT", `{"title_id":42}`, tok); w.Code != http.StatusConflict || errCode(t, w) != CodeLimitReached {
		t.Fatalf("501st: %d %s", w.Code, w.Body)
	}
}

func TestSignedOutAndCSRF(t *testing.T) {
	_, tok := setupUser(t)
	for name, h := range map[string]func(http.ResponseWriter, *http.Request){
		"get": GetWatchlist, "put": PutWatchlist, "delete": DeleteWatchlist, "platforms": GetPlatforms, "set platforms": PutPlatforms,
	} {
		if w := call(h, "PUT", `{}`, ""); w.Code != http.StatusUnauthorized || errCode(t, w) != CodeUnauthenticated {
			t.Errorf("%s signed out: %d %s", name, w.Code, w.Body)
		}
	}
	r := httptest.NewRequest("PUT", "/api/watchlist", strings.NewReader(`{"title_id":42}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://evil.example")
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: tok})
	w := httptest.NewRecorder()
	PutWatchlist(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin put: %d", w.Code)
	}
}

// The 61st write in a minute is refused; reads are not counted.
func TestPerUserWriteLimit(t *testing.T) {
	_, tok := setupUser(t)
	userWriteLimiter = httpx.NewLimiter(UserWritesPerMinute, UserWritesPerMinute)
	for i := range UserWritesPerMinute {
		if w := call(PutWatchlist, "PUT", `{"title_id":42}`, tok); w.Code != http.StatusOK {
			t.Fatalf("write %d: %d", i+1, w.Code)
		}
		callURL(GetWatchlist, "GET", "/api/watchlist?ids_only=1", "", tok)
	}
	w := call(PutPlatforms, "PUT", `{"platforms":["netflix"]}`, tok)
	if w.Code != http.StatusTooManyRequests || errCode(t, w) != httpx.CodeRateLimited || w.Header().Get("Retry-After") == "" {
		t.Fatalf("61st write: %d %s", w.Code, w.Body)
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?ids_only=1", "", tok); w.Code != http.StatusOK {
		t.Fatalf("read after limit: %d", w.Code)
	}
}

func TestPlatformEndpointsAndExport(t *testing.T) {
	_, tok := setupUser(t)
	if w := call(PutPlatforms, "PUT", `{"platforms":["netflix","jiohotstar"]}`, tok); w.Code != http.StatusOK {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if w := call(PutPlatforms, "PUT", `{"platforms":["fakeflix"]}`, tok); w.Code != http.StatusBadRequest || errCode(t, w) != httpx.CodeInvalidParam {
		t.Fatalf("fakeflix: %d %s", w.Code, w.Body)
	}
	if w := call(PutPlatforms, "PUT", `[`, tok); w.Code != http.StatusBadRequest {
		t.Fatalf("bad body: %d", w.Code)
	}
	w := call(GetPlatforms, "GET", "", tok)
	if strings.TrimSpace(w.Body.String()) != `{"platforms":["jiohotstar","netflix"]}` {
		t.Fatalf("get: %s", w.Body)
	}
	w = call(ExportMe, "GET", "", tok)
	if !strings.Contains(w.Body.String(), `"platforms":["jiohotstar","netflix"]`) {
		t.Fatalf("export lacks platforms: %s", w.Body)
	}
}

func TestWatchlistRange(t *testing.T) {
	_, tok := setupUser(t)
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?from=2027-01-01&to=2027-01-31", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", w.Code)
	}
	if w := call(PutWatchlist, "PUT", `{"title_id":42}`, tok); w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	w := callURL(GetWatchlist, "GET", "/api/watchlist?from=2027-01-01&to=2027-01-31", "", tok)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"titles":[{"title_id":42,"days":["2027-01-19"]}]}` {
		t.Fatalf("range: %d %s", w.Code, w.Body)
	}
	w = callURL(GetWatchlist, "GET", "/api/watchlist?from=2027-02-01&to=2027-02-28", "", tok)
	if strings.TrimSpace(w.Body.String()) != `{"titles":[]}` {
		t.Fatalf("empty: %s", w.Body)
	}
	for _, q := range []string{"from=2027-01-01", "to=2027-01-31", "from=x&to=2027-01-31", "from=2027-01-31&to=2027-01-01", "from=2027-01-01&to=2027-03-04"} {
		if w := callURL(GetWatchlist, "GET", "/api/watchlist?"+q, "", tok); w.Code != http.StatusBadRequest || errCode(t, w) != "invalid_param" {
			t.Errorf("%s: %d %s", q, w.Code, w.Body)
		}
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?from=2027-01-01&to=2027-03-03", "", tok); w.Code != http.StatusOK {
		t.Fatalf("62-day window: %d %s", w.Code, w.Body)
	}
}

// A PUT without a platforms list is rejected and keeps the saved list; an explicit empty list clears it and returns [].
func TestPutPlatformsNeedsAList(t *testing.T) {
	_, tok := setupUser(t)
	if w := call(PutPlatforms, "PUT", `{"platforms":["netflix"]}`, tok); w.Code != http.StatusOK {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	for _, body := range []string{`{}`, `{"platforms":null}`} {
		if w := call(PutPlatforms, "PUT", body, tok); w.Code != http.StatusBadRequest || errCode(t, w) != httpx.CodeInvalidParam {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if w := call(GetPlatforms, "GET", "", tok); strings.TrimSpace(w.Body.String()) != `{"platforms":["netflix"]}` {
		t.Fatalf("saved list changed: %s", w.Body)
	}
	if w := call(PutPlatforms, "PUT", `{"platforms":[]}`, tok); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"platforms":[]}` {
		t.Fatalf("empty list: %d %s", w.Code, w.Body)
	}
}

// A body field of the wrong JSON type is invalid_param, like the same mistake in a query string; malformed JSON stays invalid_body.
func TestWronglyTypedBodyFieldIsInvalidParam(t *testing.T) {
	_, tok := setupUser(t)
	for name, c := range map[string]struct {
		h    func(http.ResponseWriter, *http.Request)
		body string
		code string
	}{
		"watchlist string id":  {PutWatchlist, `{"title_id":"abc"}`, httpx.CodeInvalidParam},
		"reminders string id":  {PutReminders, `{"title_id":"abc","offsets":["1d"]}`, httpx.CodeInvalidParam},
		"reminders bad offset": {PutReminders, `{"title_id":42,"offsets":"1d"}`, httpx.CodeInvalidParam},
		"not json":             {PutWatchlist, `{"title_id":`, CodeInvalidBody},
		"top-level string":     {PutWatchlist, `"abc"`, CodeInvalidBody},
		"top-level array":      {PutWatchlist, `[1]`, CodeInvalidBody},
		"top-level number":     {PutReminders, `42`, CodeInvalidBody},
	} {
		if w := call(c.h, "PUT", c.body, tok); w.Code != http.StatusBadRequest || errCode(t, w) != c.code {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}
