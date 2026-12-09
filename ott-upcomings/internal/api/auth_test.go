package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func withEnv(t *testing.T, env map[string]string) {
	t.Helper()
	old := getenv
	getenv = func(k string) string { return env[k] }
	t.Cleanup(func() { getenv = old })
}

func TestAuthConfigAnswers503WithoutAUsableSecret(t *testing.T) {
	for name, secret := range map[string]string{"missing": "", "short": "only-20-bytes-secret"} {
		t.Run(name, func(t *testing.T) {
			withEnv(t, map[string]string{"AUTH_SECRET": secret})
			w := httptest.NewRecorder()
			if _, ok := authConfig(w); ok {
				t.Fatal("auth config accepted")
			}
			var body struct {
				Error struct{ Code string } `json:"error"`
			}
			if w.Code != http.StatusServiceUnavailable || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Error.Code != CodeAuthDisabled {
				t.Fatalf("status %d body %s", w.Code, w.Body)
			}
			if secret != "" && strings.Contains(w.Body.String(), secret) {
				t.Error("response leaks the secret")
			}
		})
	}
}

func TestAuthConfigAcceptsAValidSecret(t *testing.T) {
	withEnv(t, map[string]string{"AUTH_SECRET": strings.Repeat("k", 32)})
	w := httptest.NewRecorder()
	if c, ok := authConfig(w); !ok || len(c.Secret) != 32 || w.Body.Len() != 0 {
		t.Fatalf("ok=%v status=%d", ok, w.Code)
	}
}
