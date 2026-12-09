package api

import (
	"errors"
	"net/http"
	"strconv"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/db"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/prefs"
	"ott-tracker/internal/watchlist"
)

// CodeLimitReached is the 409 code for the watchlist and reminder caps.
const CodeLimitReached = "limit_reached"

// UserWritesPerMinute is the per-user write limit for watchlist, reminders and preferences.
const UserWritesPerMinute = 60

var userWriteLimiter = httpx.NewLimiter(UserWritesPerMinute, UserWritesPerMinute)

// userRequest runs the account checks, resolves the session and, for writes,
// applies the per-user limit. It returns false after writing the response.
func userRequest(w http.ResponseWriter, r *http.Request) (*db.Store, auth.Session, bool) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return nil, auth.Session{}, false
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return nil, auth.Session{}, false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead &&
		!httpx.RateLimitKey(w, userWriteLimiter, "u:"+strconv.FormatInt(s.UserID, 10), now()) {
		return nil, auth.Session{}, false
	}
	return store, s, true
}

// titleIDParam reads ?title_id=, writing 400 when it is missing or malformed.
func titleIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.URL.Query().Get("title_id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "title_id must be a positive integer.")
		return 0, false
	}
	return id, true
}

// GetWatchlist handles GET /api/watchlist; ?ids_only=1 returns just the title ids.
func GetWatchlist(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if r.URL.Query().Get("ids_only") == "1" {
		ids, err := watchlist.IDs(ctx, store.Reader, s.UserID)
		if err != nil {
			httpx.Internal(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string][]int64{"title_ids": ids})
		return
	}
	entries, err := watchlist.List(ctx, store.Reader, s.UserID, now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]watchlist.Entry{"entries": entries})
}

// PutWatchlist handles PUT /api/watchlist {title_id, preferred_platform?}.
func PutWatchlist(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		TitleID           int64   `json:"title_id"`
		PreferredPlatform *string `json:"preferred_platform"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.TitleID <= 0 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "title_id must be a positive integer.")
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	e, err := watchlist.Add(ctx, store.Writer, s.UserID, body.TitleID, body.PreferredPlatform, now())
	if !writeWatchlistError(w, r, err) {
		httpx.JSON(w, http.StatusOK, map[string]watchlist.Entry{"entry": e})
	}
}

// writeWatchlistError maps watchlist errors to responses; false means err was nil.
func writeWatchlistError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, watchlist.ErrTitleNotFound):
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "No such title.")
	case errors.Is(err, watchlist.ErrPlatformNotOffered):
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "That title is not on that platform.")
	case errors.Is(err, watchlist.ErrLimitReached):
		httpx.Error(w, http.StatusConflict, CodeLimitReached, "Your watchlist is full (500 titles). Remove one to add another.")
	default:
		httpx.Internal(w, r, err)
	}
	return true
}

// DeleteWatchlist handles DELETE /api/watchlist?title_id=; removing an absent entry is fine.
func DeleteWatchlist(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	id, ok := titleIDParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if _, err := watchlist.Remove(ctx, store.Writer, s.UserID, id); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	noContent(w)
}

// GetPlatforms handles GET /api/me/platforms.
func GetPlatforms(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	list, err := prefs.Get(ctx, store.Reader, s.UserID)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]string{"platforms": list})
}

// PutPlatforms handles PUT /api/me/platforms {platforms: [...]}, replacing the list.
func PutPlatforms(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		Platforms []string `json:"platforms"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	list, err := prefs.Set(ctx, store.Writer, s.UserID, body.Platforms)
	switch {
	case errors.Is(err, prefs.ErrInvalid):
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "Choose up to 20 platforms from the catalog list.")
	case err != nil:
		httpx.Internal(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, map[string][]string{"platforms": list})
	}
}
