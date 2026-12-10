package api

import (
	"net/http"
	"strings"
	"testing"

	"ott-tracker/internal/httpx"
)

func TestReminderEndpoints(t *testing.T) {
	s, tok := setupUser(t)
	w := call(PutReminders, "PUT", `{"title_id":42,"offsets":["1d","release_day"]}`, tok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"offset":"1d"`) || !strings.Contains(w.Body.String(), `"due_at_ist":"18 Jan 2027, 09:00 IST"`) {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?ids_only=1", "", tok); !strings.Contains(w.Body.String(), "[42]") {
		t.Fatalf("title not added to the watchlist: %s", w.Body)
	}
	for _, body := range []string{`{"title_id":42,"offsets":["2h"]}`, `{"title_id":42,"offsets":[]}`, `{"title_id":0,"offsets":["1d"]}`} {
		if w := call(PutReminders, "PUT", body, tok); w.Code != http.StatusBadRequest || errCode(t, w) != httpx.CodeInvalidParam {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if w := call(PutReminders, "PUT", `{`, tok); w.Code != http.StatusBadRequest {
		t.Errorf("bad json: %d", w.Code)
	}
	if w := call(PutReminders, "PUT", `{"title_id":999999,"offsets":["1d"]}`, tok); w.Code != http.StatusNotFound {
		t.Errorf("unknown title: %d %s", w.Code, w.Body)
	}
	w = callURL(GetReminders, "GET", "/api/reminders", "", tok)
	if w.Code != http.StatusOK || strings.Count(w.Body.String(), `"offset"`) != 2 {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
	if w := callURL(GetReminders, "GET", "/api/reminders?title_id=x", "", tok); w.Code != http.StatusBadRequest {
		t.Fatalf("bad filter: %d", w.Code)
	}
	if w := callURL(DeleteReminders, "DELETE", "/api/reminders?title_id=42", "", tok); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := callURL(GetReminders, "GET", "/api/reminders?title_id=42", "", tok); strings.TrimSpace(w.Body.String()) != `{"reminders":[]}` {
		t.Fatalf("after delete: %s", w.Body)
	}

	// The 51st title is refused with 409.
	if _, err := s.Writer.Exec(`WITH RECURSIVE n(i) AS (SELECT 1000 UNION ALL SELECT i + 1 FROM n WHERE i < 1049)
		INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) SELECT i, 'k' || i, 'n', 'n', 'movie', 'tmdb' FROM n`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Writer.Exec(`INSERT INTO reminders (user_id, title_id, lead, state, created_at) SELECT u.id, t.id, '1d', 'waiting', 't' FROM users u, titles t WHERE t.id >= 1000`); err != nil {
		t.Fatal(err)
	}
	if w := call(PutReminders, "PUT", `{"title_id":42,"offsets":["1d"]}`, tok); w.Code != http.StatusConflict || errCode(t, w) != CodeLimitReached {
		t.Fatalf("51st: %d %s", w.Code, w.Body)
	}
	if w := call(GetReminders, "GET", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", w.Code)
	}
}
