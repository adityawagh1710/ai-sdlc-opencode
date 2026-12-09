package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const appOrigin = "http://localhost:3000"

func mutation(method, origin, contentType, body string) *http.Request {
	r := httptest.NewRequest(method, "/api/auth/logout-all", strings.NewReader(body))
	if body == "" {
		r = httptest.NewRequest(method, "/api/auth/logout-all", nil)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	return r
}

func TestCheckMutation(t *testing.T) {
	cases := []struct {
		name                     string
		method, origin, ct, body string
		wantOK                   bool
		wantStatus               int
		wantCode                 string
	}{
		{"same origin JSON", http.MethodPost, appOrigin, "application/json", `{}`, true, 0, ""},
		{"JSON with charset", http.MethodPatch, appOrigin, "application/json; charset=utf-8", `{}`, true, 0, ""},
		{"same origin, no body", http.MethodPost, appOrigin, "", "", true, 0, ""},
		{"delete without body", http.MethodDelete, appOrigin, "", "", true, 0, ""},
		{"missing origin", http.MethodPost, "", "application/json", `{}`, false, 403, CodeForbiddenOrigin},
		{"cross-site origin", http.MethodPost, "https://evil.example", "application/json", `{}`, false, 403, CodeForbiddenOrigin},
		{"origin with path trick", http.MethodPost, appOrigin + ".evil.example", "application/json", `{}`, false, 403, CodeForbiddenOrigin},
		{"null origin", http.MethodPut, "null", "application/json", `{}`, false, 403, CodeForbiddenOrigin},
		{"cross-site form post", http.MethodPost, "https://evil.example", "application/x-www-form-urlencoded", "a=1", false, 403, CodeForbiddenOrigin},
		{"same origin form post", http.MethodPost, appOrigin, "application/x-www-form-urlencoded", "a=1", false, 415, CodeUnsupportedMediaType},
		{"text/plain body", http.MethodPost, appOrigin, "text/plain", `{}`, false, 415, CodeUnsupportedMediaType},
		{"body without type", http.MethodPost, appOrigin, "", `{}`, false, 415, CodeUnsupportedMediaType},
		{"GET is not checked", http.MethodGet, "", "", "", true, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			ok := CheckMutation(w, mutation(c.method, c.origin, c.ct, c.body), appOrigin)
			if ok != c.wantOK {
				t.Fatalf("ok = %v", ok)
			}
			if !ok && (w.Code != c.wantStatus || !strings.Contains(w.Body.String(), `"code":"`+c.wantCode+`"`)) {
				t.Fatalf("status %d body %s", w.Code, w.Body)
			}
		})
	}
}

func TestChunkedBodyNeedsJSON(t *testing.T) {
	r := mutation(http.MethodPost, appOrigin, "text/plain", "x")
	r.ContentLength = -1 // chunked
	w := httptest.NewRecorder()
	if CheckMutation(w, r, appOrigin) || w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("chunked non-JSON body accepted: %d", w.Code)
	}
}

func TestPrivateHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	w.Header().Set("ETag", `"shared"`)
	w.Header().Set("Cache-Control", "public, max-age=60")
	Private(w)
	h := w.Header()
	if h.Get("Cache-Control") != "no-store" || h.Get("Vary") != "Cookie" || h.Get("ETag") != "" {
		t.Fatalf("headers %v", h)
	}
}
