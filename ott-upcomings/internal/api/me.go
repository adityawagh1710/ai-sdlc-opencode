package api

import (
	"errors"
	"net/http"

	"ott-tracker/internal/account"
	"ott-tracker/internal/auth"
	"ott-tracker/internal/httpx"
)

// GetMe handles GET /api/me.
func GetMe(w http.ResponseWriter, r *http.Request) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	p, err := auth.LoadProfile(ctx, store.Reader, s.UserID)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]auth.Profile{"user": p})
}

// PatchMe handles PATCH /api/me (display_name only).
func PatchMe(w http.ResponseWriter, r *http.Request) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return
	}
	var body struct {
		DisplayName *string `json:"display_name"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.DisplayName == nil {
		httpx.Error(w, http.StatusBadRequest, CodeInvalidBody, "Send display_name to change it.")
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	p, err := account.UpdateDisplayName(ctx, store.Writer, s.UserID, *body.DisplayName)
	switch {
	case errors.Is(err, auth.ErrInvalidDisplayName):
		httpx.Error(w, http.StatusBadRequest, CodeInvalidDisplayName, "Display names are up to 40 characters, without links or < >.")
	case err != nil:
		httpx.Internal(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, map[string]auth.Profile{"user": p})
	}
}

// DeleteMe handles DELETE /api/me: deletes the account and everything linked to it.
func DeleteMe(w http.ResponseWriter, r *http.Request) {
	c, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if err := account.Delete(ctx, store.Writer, auth.Keys{Current: c.Secret}, s.UserID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	auth.ClearSessionCookie(w)
	noContent(w)
}

// ExportMe handles GET /api/me/export as a JSON download.
func ExportMe(w http.ResponseWriter, r *http.Request) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	e, err := account.BuildExport(ctx, store.Reader, s.UserID, now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="ott-tracker-export.json"`)
	httpx.JSON(w, http.StatusOK, e)
}
