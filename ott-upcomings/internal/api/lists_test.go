package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/httpx"
)

type handler = func(http.ResponseWriter, *http.Request)

func withID(h func(http.ResponseWriter, *http.Request, string), id string) handler {
	return func(w http.ResponseWriter, r *http.Request) { h(w, r, id) }
}

func withItem(h func(http.ResponseWriter, *http.Request, string, string), id, title string) handler {
	return func(w http.ResponseWriter, r *http.Request) { h(w, r, id, title) }
}

type listJSON struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
	ItemCount int    `json:"item_count"`
	Contains  *bool  `json:"contains"`
}

func decodeLists(t *testing.T, w *httptest.ResponseRecorder) []listJSON {
	t.Helper()
	var body struct {
		Lists []listJSON `json:"lists"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("lists body %q: %v", w.Body, err)
	}
	return body.Lists
}

func createList(t *testing.T, tok, name string) listJSON {
	t.Helper()
	w := call(PostList, "POST", fmt.Sprintf(`{"name":%q}`, name), tok)
	if w.Code != http.StatusCreated {
		t.Fatalf("create %q: %d %s", name, w.Code, w.Body)
	}
	var body struct {
		List listJSON `json:"list"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return body.List
}

// The list endpoints create, list, rename and delete, with the default first.
func TestListEndpoints(t *testing.T) {
	_, tok := setupUser(t)
	kids := createList(t, tok, " Weekend binge ")
	if kids.Name != "Weekend binge" || kids.IsDefault || kids.ItemCount != 0 {
		t.Fatalf("created %+v", kids)
	}
	lists := decodeLists(t, callURL(GetLists, "GET", "/api/lists", "", tok))
	if len(lists) != 2 || !lists[0].IsDefault || lists[0].Name != "Watchlist" || lists[1].ID != kids.ID {
		t.Fatalf("lists %+v", lists)
	}
	id := fmt.Sprint(kids.ID)
	if w := call(withItem(PutListItem, id, "42"), "PUT", "", tok); w.Code != http.StatusOK {
		t.Fatalf("put item: %d %s", w.Code, w.Body)
	}
	lists = decodeLists(t, callURL(GetLists, "GET", "/api/lists?title_id=42", "", tok))
	if *lists[0].Contains || !*lists[1].Contains || lists[1].ItemCount != 1 {
		t.Fatalf("contains %+v", lists)
	}
	w := call(withID(PatchList, id), "PATCH", `{"name":"Binge"}`, tok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Binge"`) || !strings.Contains(w.Body.String(), `"item_count":1`) {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	w = call(withID(GetList, id), "GET", "", tok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"entries":[{"title_id":42`) {
		t.Fatalf("get list: %d %s", w.Code, w.Body)
	}
	if w := call(withItem(DeleteListItem, id, "42"), "DELETE", "", tok); w.Code != http.StatusNoContent {
		t.Fatalf("delete item: %d %s", w.Code, w.Body)
	}
	if w := call(withID(DeleteList, id), "DELETE", "", tok); w.Code != http.StatusNoContent {
		t.Fatalf("delete list: %d %s", w.Code, w.Body)
	}
	if w := call(withID(DeleteList, fmt.Sprint(lists[0].ID)), "DELETE", "", tok); w.Code != http.StatusConflict || errCode(t, w) != CodeConflict {
		t.Fatalf("delete default: %d %s", w.Code, w.Body)
	}
}

// Every validation failure returns the error envelope with the spec's status and code.
func TestListValidation(t *testing.T) {
	_, tok := setupUser(t)
	kids := createList(t, tok, "Kids")
	id := fmt.Sprint(kids.ID)
	cases := []struct {
		name   string
		h      handler
		method string
		body   string
		status int
		code   string
	}{
		{"duplicate", PostList, "POST", `{"name":"kids"}`, 409, CodeConflict},
		{"empty", PostList, "POST", `{"name":""}`, 400, httpx.CodeInvalidParam},
		{"too long", PostList, "POST", fmt.Sprintf(`{"name":%q}`, strings.Repeat("a", 61)), 400, httpx.CodeInvalidParam},
		{"not a string", PostList, "POST", `{"name":5}`, 400, httpx.CodeInvalidParam},
		{"missing", PostList, "POST", `{}`, 400, httpx.CodeInvalidParam},
		{"not json", PostList, "POST", `[`, 400, CodeInvalidBody},
		{"rename bad id", withID(PatchList, "abc"), "PATCH", `{"name":"x"}`, 400, httpx.CodeInvalidParam},
		{"rename duplicate", withID(PatchList, id), "PATCH", `{"name":"WATCHLIST"}`, 409, CodeConflict},
		{"get bad id", withID(GetList, "-1"), "GET", ``, 400, httpx.CodeInvalidParam},
		{"get missing", withID(GetList, "99999"), "GET", ``, 404, httpx.CodeNotFound},
		{"delete bad id", withID(DeleteList, "x"), "DELETE", ``, 400, httpx.CodeInvalidParam},
		{"item bad title", withItem(PutListItem, id, "abc"), "PUT", ``, 400, httpx.CodeInvalidParam},
		{"item bad list", withItem(PutListItem, "abc", "42"), "PUT", ``, 400, httpx.CodeInvalidParam},
		{"item unknown title", withItem(PutListItem, id, "999999"), "PUT", ``, 404, httpx.CodeNotFound},
		{"item unknown list", withItem(PutListItem, "99999", "42"), "PUT", ``, 404, httpx.CodeNotFound},
		{"remove item bad title", withItem(DeleteListItem, id, "0"), "DELETE", ``, 400, httpx.CodeInvalidParam},
	}
	for _, c := range cases {
		w := call(c.h, c.method, c.body, tok)
		if w.Code != c.status || errCode(t, w) != c.code {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body)
		}
	}
	if w := callURL(GetLists, "GET", "/api/lists?title_id=abc", "", tok); w.Code != 400 || errCode(t, w) != httpx.CodeInvalidParam {
		t.Errorf("lists bad title_id: %d %s", w.Code, w.Body)
	}
}

// Creating a 21st list and adding a 501st title are 409 limit_reached.
func TestListLimits(t *testing.T) {
	s, tok := setupUser(t)
	kids := createList(t, tok, "Kids")
	for i := range 18 {
		createList(t, tok, fmt.Sprint("L", i))
	}
	if w := call(PostList, "POST", `{"name":"one more"}`, tok); w.Code != 409 || errCode(t, w) != CodeLimitReached {
		t.Fatalf("21st list: %d %s", w.Code, w.Body)
	}
	if _, err := s.Writer.Exec(`WITH RECURSIVE n(i) AS (SELECT 1000 UNION ALL SELECT i + 1 FROM n WHERE i < 1499)
		INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) SELECT i, 'k' || i, 'n', 'n', 'movie', 'tmdb' FROM n`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Writer.Exec(`INSERT INTO watchlist_items (list_id, title_id, added_at) SELECT ?, id, 't' FROM titles WHERE id >= 1000`, kids.ID); err != nil {
		t.Fatal(err)
	}
	if w := call(withItem(PutListItem, fmt.Sprint(kids.ID), "42"), "PUT", "", tok); w.Code != 409 || errCode(t, w) != CodeLimitReached {
		t.Fatalf("501st title: %d %s", w.Code, w.Body)
	}
}

// Another user's list is 404 for every endpoint and stays unchanged.
func TestListsArePrivateOverHTTP(t *testing.T) {
	_, box, tok := setupUserBox(t)
	theirs := createList(t, tok, "Theirs")
	if w := call(withItem(PutListItem, fmt.Sprint(theirs.ID), "42"), "PUT", "", tok); w.Code != 200 {
		t.Fatal(w.Code)
	}
	other := signUpAndIn(t, box, "ravi@example.com", 1)
	id := fmt.Sprint(theirs.ID)
	for name, c := range map[string]struct {
		h      handler
		method string
		body   string
	}{
		"get":         {withID(GetList, id), "GET", ""},
		"rename":      {withID(PatchList, id), "PATCH", `{"name":"Mine"}`},
		"delete":      {withID(DeleteList, id), "DELETE", ""},
		"add item":    {withItem(PutListItem, id, "42"), "PUT", ""},
		"remove item": {withItem(DeleteListItem, id, "42"), "DELETE", ""},
	} {
		if w := call(c.h, c.method, c.body, other); w.Code != 404 || errCode(t, w) != httpx.CodeNotFound {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	w := call(withID(GetList, id), "GET", "", tok)
	if !strings.Contains(w.Body.String(), `"name":"Theirs"`) || !strings.Contains(w.Body.String(), `"item_count":1`) {
		t.Fatalf("owner's list changed: %s", w.Body)
	}
}

// Signed-out requests are 401 and cross-origin writes are 403 on every list endpoint.
func TestListsSignedOutAndCSRF(t *testing.T) {
	_, tok := setupUser(t)
	for name, h := range map[string]handler{
		"lists": GetLists, "create": PostList, "get": withID(GetList, "1"), "rename": withID(PatchList, "1"),
		"delete": withID(DeleteList, "1"), "add item": withItem(PutListItem, "1", "42"), "remove item": withItem(DeleteListItem, "1", "42"),
	} {
		if w := call(h, "POST", `{}`, ""); w.Code != http.StatusUnauthorized || errCode(t, w) != CodeUnauthenticated {
			t.Errorf("%s signed out: %d %s", name, w.Code, w.Body)
		}
		r := httptest.NewRequest("POST", "/api/lists", strings.NewReader(`{"name":"x"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://evil.example")
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: tok})
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s cross-origin: %d", name, w.Code)
		}
	}
}

// Removing a title from the default list keeps its reminders while it is on
// another list; setting reminders on a title only on a named list does not
// add it to the default list.
func TestRemindersWithNamedLists(t *testing.T) {
	s, tok := setupUser(t)
	kids := createList(t, tok, "Kids")
	if w := call(withItem(PutListItem, fmt.Sprint(kids.ID), "42"), "PUT", "", tok); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := call(PutReminders, "PUT", `{"title_id":42,"offsets":["1d"]}`, tok); w.Code != 200 {
		t.Fatalf("reminders: %d %s", w.Code, w.Body)
	}
	var onDefault int
	if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id WHERE l.is_default = 1`).Scan(&onDefault); err != nil || onDefault != 0 {
		t.Fatalf("title added to the default list: %d %v", onDefault, err)
	}
	if w := call(PutWatchlist, "PUT", `{"title_id":42}`, tok); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=42", "", tok); w.Code != http.StatusNoContent {
		t.Fatal(w.Code)
	}
	var n int
	if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM reminders`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("reminders after leaving the default list but staying on Kids = %d %v", n, err)
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?ids_only=1", "", tok); strings.TrimSpace(w.Body.String()) != `{"default_ids":[],"other_ids":[42],"title_ids":[42]}` {
		t.Fatalf("ids on any list: %s", w.Body)
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist", "", tok); !strings.Contains(w.Body.String(), `{"entries":[]}`) {
		t.Fatalf("default list entries: %s", w.Body)
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?scope=all", "", tok); !strings.Contains(w.Body.String(), `"title_id":42`) {
		t.Fatalf("entries on any list: %s", w.Body)
	}
	if w := call(withItem(DeleteListItem, fmt.Sprint(kids.ID), "42"), "DELETE", "", tok); w.Code != http.StatusNoContent {
		t.Fatal(w.Code)
	}
	if err := s.Writer.QueryRow(`SELECT COUNT(*) FROM reminders`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("reminders after leaving the last list = %d %v", n, err)
	}
}

// GET /api/lists carries each list's preview and next release, and never
// another user's titles.
func TestListPreviews(t *testing.T) {
	s, box, tok := setupUserBox(t)
	other := signUpAndIn(t, box, "ravi@example.com", 1)
	for _, q := range []string{
		`UPDATE titles SET poster_url = 'https://image.tmdb.org/t/p/w342/p42.jpg' WHERE id = 42`,
		`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source, poster_url) VALUES (43, 't43', 'Secret', 'secret', 'movie', 'tmdb', 'https://image.tmdb.org/t/p/w342/p43.jpg')`,
		`INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (43, 'netflix', '2027-01-02T00:00:00Z', 'day', 'tmdb')`,
	} {
		if _, err := s.Writer.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if w := call(PutWatchlist, "PUT", `{"title_id":42}`, tok); w.Code != http.StatusOK {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if w := call(PutWatchlist, "PUT", `{"title_id":43}`, other); w.Code != http.StatusOK {
		t.Fatalf("put other: %d %s", w.Code, w.Body)
	}
	w := callURL(GetLists, "GET", "/api/lists", "", tok)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `"preview":["https://image.tmdb.org/t/p/w342/p42.jpg"]`) ||
		!strings.Contains(body, `"next_release":{"title_id":42,"name":"Pushpa 3","date":"2027-01-19T00:00:00Z","date_precision":"day"}`) {
		t.Fatalf("lists: %d %s", w.Code, body)
	}
	if strings.Contains(body, "Secret") || strings.Contains(body, "p43") {
		t.Fatalf("another user's title leaked: %s", body)
	}
	kids := createList(t, tok, "Kids")
	w = callURL(GetLists, "GET", "/api/lists", "", tok)
	if !strings.Contains(w.Body.String(), fmt.Sprintf(`"id":%d,"name":"Kids","is_default":false,"item_count":0,"created_at":`, kids.ID)) ||
		!strings.Contains(w.Body.String(), `"preview":[],"next_release":null`) {
		t.Fatalf("empty list overview: %s", w.Body)
	}
}
