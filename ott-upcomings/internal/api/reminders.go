package api

import (
	"errors"
	"net/http"
	"strconv"

	"ott-tracker/internal/httpx"
	"ott-tracker/internal/reminders"
	"ott-tracker/internal/watchlist"
)

// GetReminders handles GET /api/reminders[?title_id=].
func GetReminders(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	var only int64
	if raw := r.URL.Query().Get("title_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "title_id must be a positive integer.")
			return
		}
		only = id
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	list, err := reminders.List(ctx, store.Reader, s.UserID, only)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]reminders.TitleReminders{"reminders": list})
}

// PutReminders handles PUT /api/reminders {title_id, offsets}, replacing that title's set.
func PutReminders(w http.ResponseWriter, r *http.Request) {
	store, s, ok := userRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		TitleID int64    `json:"title_id"`
		Offsets []string `json:"offsets"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	leads, err := reminders.ParseLeads(body.Offsets)
	if err != nil || body.TitleID <= 0 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, "Send a title_id and one or more of release_day, 1d and 1w.")
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	err = reminders.Set(ctx, store.Writer, s.UserID, body.TitleID, leads, now())
	switch {
	case errors.Is(err, reminders.ErrLimitReached):
		httpx.Error(w, http.StatusConflict, CodeLimitReached, "You have reminders on 50 titles. Clear one to add another.")
		return
	case errors.Is(err, watchlist.ErrTitleNotFound), errors.Is(err, watchlist.ErrLimitReached):
		writeWatchlistError(w, r, err)
		return
	case err != nil:
		httpx.Internal(w, r, err)
		return
	}
	list, err := reminders.List(ctx, store.Writer, s.UserID, body.TitleID)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]reminders.TitleReminders{"reminders": list})
}

// DeleteReminders handles DELETE /api/reminders?title_id=.
func DeleteReminders(w http.ResponseWriter, r *http.Request) {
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
	if err := reminders.Clear(ctx, store.Writer, s.UserID, id); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	noContent(w)
}
