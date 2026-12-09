package httpx

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsInternal(t *testing.T) {
	token := strings.Repeat("k", 64)
	req := func(h string) bool {
		r := httptest.NewRequest("GET", "/api/releases", nil)
		if h != "" {
			r.Header.Set(InternalHeader, h)
		}
		return IsInternal(r, token)
	}
	if !req(token) {
		t.Fatal("matching token not recognised")
	}
	for _, bad := range []string{"", "wrong", token + "x", strings.Repeat("k", 63)} {
		if req(bad) {
			t.Fatalf("header %q accepted", bad)
		}
	}
}

func TestIsInternalRequiresAStrongConfiguredToken(t *testing.T) {
	for _, configured := range []string{"", "short-token"} {
		r := httptest.NewRequest("GET", "/api/releases", nil)
		r.Header.Set(InternalHeader, configured)
		if IsInternal(r, configured) {
			t.Fatalf("configured token %q must never match", configured)
		}
	}
}
