package api

import (
	"net/http"

	"ott-tracker/internal/config"
	"ott-tracker/internal/httpx"
)

// CodeAuthDisabled is returned while AUTH_SECRET is missing or too short.
const CodeAuthDisabled = "auth_disabled"

// authConfig loads the auth settings, or answers 503 so no auth route runs
// without a usable secret. The response never says which variable failed.
func authConfig(w http.ResponseWriter) (config.Auth, bool) {
	c, err := config.LoadAuth(getenv)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, CodeAuthDisabled, "Accounts are not configured on this server.")
		return config.Auth{}, false
	}
	return c, true
}
