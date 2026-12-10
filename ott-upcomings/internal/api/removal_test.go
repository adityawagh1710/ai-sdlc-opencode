package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"ott-tracker/internal/httpx"
)

// Removing a title that does not exist is 404 on both DELETE endpoints; an
// existing title missing from the list stays 204, and another user's list stays "No such list".
func TestRemoveUnknownTitle(t *testing.T) {
	s, box, tok := setupUserBox(t)
	if _, err := s.Writer.Exec(`INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source)
		VALUES (43, 't43', 'Kantara 2', 'kantara 2', 'movie', 'tmdb')`); err != nil {
		t.Fatal(err)
	}
	kids := createList(t, tok, "Kids")
	id := fmt.Sprint(kids.ID)

	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=999999", "", tok); w.Code != http.StatusNotFound || errCode(t, w) != httpx.CodeNotFound {
		t.Errorf("watchlist unknown title: %d %s", w.Code, w.Body)
	}
	if w := call(withItem(DeleteListItem, id, "999999"), "DELETE", "", tok); w.Code != http.StatusNotFound || errCode(t, w) != httpx.CodeNotFound {
		t.Errorf("list item unknown title: %d %s", w.Code, w.Body)
	}
	if w := call(withItem(DeleteListItem, id, "43"), "DELETE", "", tok); w.Code != http.StatusNoContent {
		t.Errorf("list item not on list: %d %s", w.Code, w.Body)
	}
	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=43", "", tok); w.Code != http.StatusNoContent {
		t.Errorf("watchlist not on list: %d %s", w.Code, w.Body)
	}
	other := signUpAndIn(t, box, "ravi@example.com", 1)
	w := call(withItem(DeleteListItem, id, "999999"), "DELETE", "", other)
	if w.Code != http.StatusNotFound || errCode(t, w) != httpx.CodeNotFound || !strings.Contains(w.Body.String(), "No such list.") {
		t.Errorf("other user's list: %d %s", w.Code, w.Body)
	}
}

// DELETE /api/watchlist?scope=all takes the title off every list; any other
// scope is 400 with no change, an unknown title is 404, and no session is 401.
func TestRemoveFromEveryList(t *testing.T) {
	_, tok := setupUser(t)
	kids := createList(t, tok, "Kids")
	if w := call(PutWatchlist, "PUT", `{"title_id":42}`, tok); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
	if w := call(withItem(PutListItem, fmt.Sprint(kids.ID), "42"), "PUT", "", tok); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}

	w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=42&scope=some", "", tok)
	if w.Code != http.StatusBadRequest || errCode(t, w) != httpx.CodeInvalidParam {
		t.Errorf("bad scope: %d %s", w.Code, w.Body)
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?ids_only=1", "", tok); !strings.Contains(w.Body.String(), `"default_ids":[42],"other_ids":[42]`) {
		t.Fatalf("bad scope changed a list: %s", w.Body)
	}
	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=42&scope=all", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}
	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=999999&scope=all", "", tok); w.Code != http.StatusNotFound || errCode(t, w) != httpx.CodeNotFound {
		t.Errorf("unknown title: %d %s", w.Code, w.Body)
	}
	if w := callURL(DeleteWatchlist, "DELETE", "/api/watchlist?title_id=42&scope=all", "", tok); w.Code != http.StatusNoContent {
		t.Fatalf("scope=all: %d %s", w.Code, w.Body)
	}
	if w := callURL(GetWatchlist, "GET", "/api/watchlist?ids_only=1", "", tok); !strings.Contains(w.Body.String(), `"title_ids":[]`) {
		t.Fatalf("title still listed: %s", w.Body)
	}
}
