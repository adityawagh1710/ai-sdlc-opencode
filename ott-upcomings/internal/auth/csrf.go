package auth

import (
	"mime"
	"net/http"

	"ott-tracker/internal/httpx"
)

// Error codes for rejected state-changing requests (specs/user-sessions).
const (
	CodeForbiddenOrigin      = "forbidden_origin"
	CodeUnsupportedMediaType = "unsupported_media_type"
)

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// hasBody reports whether a request carries a body; Next.js forwards bodies
// with either a Content-Length or chunked encoding.
func hasBody(r *http.Request) bool {
	return r.ContentLength > 0 || (r.ContentLength < 0 && r.Body != nil && r.Body != http.NoBody)
}

// CheckMutation enforces the CSRF rules before any state changes: a
// state-changing request must come from appOrigin (403 forbidden_origin) and
// send any body as application/json (415 unsupported_media_type). It writes
// the error and returns false on failure. Reads pass untouched.
func CheckMutation(w http.ResponseWriter, r *http.Request, appOrigin string) bool {
	if !isMutating(r.Method) {
		return true
	}
	if o := r.Header.Get("Origin"); o == "" || o != appOrigin {
		httpx.Error(w, http.StatusForbidden, CodeForbiddenOrigin, "This request must come from the app itself.")
		return false
	}
	return CheckJSONBody(w, r)
}

// CheckJSONBody requires application/json for a request body. Admin routes,
// which authenticate with a bearer token and skip the Origin check, use it directly.
func CheckJSONBody(w http.ResponseWriter, r *http.Request) bool {
	if !hasBody(r) {
		return true
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		httpx.Error(w, http.StatusUnsupportedMediaType, CodeUnsupportedMediaType, "Send the request body as JSON.")
		return false
	}
	return true
}

// Private marks a response as user-specific: never stored by caches, varying
// on the cookie, and never carrying an ETag shared with anonymous responses.
func Private(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Add("Vary", "Cookie")
	h.Del("ETag")
}
