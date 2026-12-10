package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"ott-tracker/internal/httpx"
	"ott-tracker/internal/watchlist"
)

// CodeConflict is the 409 code for valid input that clashes with existing
// state: a duplicate list name, or deleting the default list.
const CodeConflict = "conflict"

// pathID parses a positive integer path segment, writing 400 when it is not one.
func pathID(w http.ResponseWriter, raw, name string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, name+" must be a positive integer.")
		return 0, false
	}
	return id, true
}

// listName reads {name} from the body, writing 400 when the body is not JSON
// or name is not a string.
func listName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Name json.RawMessage `json:"name"`
	}
	if !decodeBody(w, r, &body) {
		return "", false
	}
	var name string
	if err := json.Unmarshal(body.Name, &name); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "name must be a string.")
		return "", false
	}
	return name, true
}

// writeListError maps list errors to responses; false means err was nil.
// limitMsg is the message for a cap, which differs between lists and entries.
func writeListError(w http.ResponseWriter, r *http.Request, err error, limitMsg string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, watchlist.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "No such list.")
	case errors.Is(err, watchlist.ErrTitleNotFound):
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "No such title.")
	case errors.Is(err, watchlist.ErrInvalidName):
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "List names are 1 to 60 characters.")
	case errors.Is(err, watchlist.ErrDuplicateName):
		httpx.Error(w, http.StatusConflict, CodeConflict, "You already have a list with that name.")
	case errors.Is(err, watchlist.ErrDefaultList):
		httpx.Error(w, http.StatusConflict, CodeConflict, "Your default list can't be deleted.")
	case errors.Is(err, watchlist.ErrLimitReached):
		httpx.Error(w, http.StatusConflict, CodeLimitReached, limitMsg)
	default:
		httpx.Internal(w, r, err)
	}
	return true
}

const (
	listsFullMsg = "You have 20 lists. Delete one to make another."
	listFullMsg  = "This list is full (500 titles). Remove one to add another."
)

// GetLists handles GET /api/lists[?title_id=]; title_id adds "contains" to each list.
func GetLists(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	var titleID int64
	if r.URL.Query().Has("title_id") {
		if titleID, ok = titleIDParam(w, r); !ok {
			return
		}
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if _, err := watchlist.EnsureDefault(ctx, store.Writer, s.UserID, now()); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	lists, err := watchlist.Lists(ctx, store.Reader, s.UserID, titleID, now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]watchlist.Overview{"lists": lists})
}

// PostList handles POST /api/lists {name}.
func PostList(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	name, ok := listName(w, r)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	in, err := watchlist.CreateList(ctx, store.Writer, s.UserID, name, now())
	if !writeListError(w, r, err, listsFullMsg) {
		httpx.JSON(w, http.StatusCreated, map[string]watchlist.Info{"list": in})
	}
}

// GetList handles GET /api/lists/{id}: the list and its entries, soonest release first.
func GetList(w http.ResponseWriter, r *http.Request, rawID string) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, rawID, "id")
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	in, entries, err := watchlist.ListEntries(ctx, store.Reader, s.UserID, id, now())
	if !writeListError(w, r, err, listFullMsg) {
		httpx.JSON(w, http.StatusOK, map[string]any{"list": in, "entries": entries})
	}
}

// PatchList handles PATCH /api/lists/{id} {name}.
func PatchList(w http.ResponseWriter, r *http.Request, rawID string) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, rawID, "id")
	if !ok {
		return
	}
	name, ok := listName(w, r)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	in, err := watchlist.RenameList(ctx, store.Writer, s.UserID, id, name)
	if !writeListError(w, r, err, listsFullMsg) {
		httpx.JSON(w, http.StatusOK, map[string]watchlist.Info{"list": in})
	}
}

// DeleteList handles DELETE /api/lists/{id}; the default list is 409.
func DeleteList(w http.ResponseWriter, r *http.Request, rawID string) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, rawID, "id")
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if !writeListError(w, r, watchlist.DeleteList(ctx, store.Writer, s.UserID, id), listsFullMsg) {
		noContent(w)
	}
}

// listItemIDs parses the list and title path segments of an items route.
func listItemIDs(w http.ResponseWriter, rawID, rawTitle string) (int64, int64, bool) {
	id, ok := pathID(w, rawID, "id")
	if !ok {
		return 0, 0, false
	}
	titleID, ok := pathID(w, rawTitle, "titleId")
	return id, titleID, ok
}

// PutListItem handles PUT /api/lists/{id}/items/{titleId}, idempotently.
func PutListItem(w http.ResponseWriter, r *http.Request, rawID, rawTitle string) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	id, titleID, ok := listItemIDs(w, rawID, rawTitle)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	e, err := watchlist.AddItem(ctx, store.Writer, s.UserID, id, titleID, now())
	if !writeListError(w, r, err, listFullMsg) {
		httpx.JSON(w, http.StatusOK, map[string]watchlist.Entry{"entry": e})
	}
}

// DeleteListItem handles DELETE /api/lists/{id}/items/{titleId}; an absent entry is fine, an unknown title is 404.
func DeleteListItem(w http.ResponseWriter, r *http.Request, rawID, rawTitle string) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	id, titleID, ok := listItemIDs(w, rawID, rawTitle)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	_, err := watchlist.RemoveItem(ctx, store.Writer, s.UserID, id, titleID)
	if !writeListError(w, r, err, listFullMsg) {
		noContent(w)
	}
}
