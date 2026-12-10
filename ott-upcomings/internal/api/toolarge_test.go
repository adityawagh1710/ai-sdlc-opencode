package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/httpx"
)

// chunked builds a request whose JSON body is over the size limit and carries
// no Content-Length, so only reading it can find the size.
func chunked(method, target, field string) *http.Request {
	body := `{"` + field + `":"` + strings.Repeat("a", 20<<10) + `"}`
	r := httptest.NewRequest(method, target, nil)
	r.Body = io.NopCloser(strings.NewReader(body))
	r.ContentLength = -1
	r.RemoteAddr = "10.9.9.9:1234"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", testOrigin)
	return r
}

func expect413(t *testing.T, name string, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusRequestEntityTooLarge || errCode(t, w) != httpx.CodePayloadTooLarge {
		t.Errorf("%s: %d %s", name, w.Code, w.Body)
	}
}

// A JSON body that grows past 16 KB without a declared length is 413, not 400,
// on a session endpoint, the unsubscribe endpoint and the sync trigger.
func TestChunkedBodyTooLarge(t *testing.T) {
	_, tok := setupUser(t)
	r := chunked("PUT", "/api/watchlist", "title_id")
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: tok})
	w := httptest.NewRecorder()
	PutWatchlist(w, r)
	expect413(t, "watchlist", w)

	w = httptest.NewRecorder()
	PostUnsubscribe(w, chunked("POST", "/api/reminders/unsubscribe", "token"))
	expect413(t, "unsubscribe", w)

	setupSync(t, map[string]string{"SYNC_TOKEN": syncToken})
	r = chunked("POST", "/api/admin/sync", "mode")
	r.Header.Set("Authorization", "Bearer "+syncToken)
	w = httptest.NewRecorder()
	AdminSync(w, r)
	expect413(t, "sync", w)
}
