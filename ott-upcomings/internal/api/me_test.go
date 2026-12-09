package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"ott-tracker/internal/auth"
)

func TestMeEndpoints(t *testing.T) {
	_, box := setupAccounts(t)
	token := signUpAndIn(t, box, "asha@example.com", 1)

	if w := call(GetMe, "GET", "", ""); w.Code != http.StatusUnauthorized || errCode(t, w) != CodeUnauthenticated {
		t.Errorf("signed out: %d %s", w.Code, w.Body)
	}
	w := call(GetMe, "GET", "", token)
	var body struct{ User auth.Profile }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.User.Email != "asha@example.com" ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("get me %d %s %v", w.Code, w.Body, w.Header())
	}
	if w := call(PatchMe, "PATCH", `{"display_name":"Asha K"}`, token); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"display_name":"Asha K"`) {
		t.Errorf("patch %d %s", w.Code, w.Body)
	}
	if w := call(PatchMe, "PATCH", `{"display_name":"<b>x</b>"}`, token); w.Code != http.StatusBadRequest || errCode(t, w) != CodeInvalidDisplayName {
		t.Errorf("bad name %d %s", w.Code, w.Body)
	}
	if w := call(PatchMe, "PATCH", `{}`, token); w.Code != http.StatusBadRequest {
		t.Errorf("empty patch %d", w.Code)
	}
	w = call(ExportMe, "GET", "", token)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") ||
		!strings.Contains(w.Body.String(), `"sessions":[{`) || strings.Contains(w.Body.String(), "token") {
		t.Errorf("export %d %v %s", w.Code, w.Header(), w.Body)
	}
	if w := call(DeleteMe, "DELETE", "", token); w.Code != http.StatusNoContent || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("delete %d %v", w.Code, w.Header())
	}
	if w := call(GetMe, "GET", "", token); w.Code != http.StatusUnauthorized {
		t.Errorf("deleted account still signed in: %d", w.Code)
	}
}
