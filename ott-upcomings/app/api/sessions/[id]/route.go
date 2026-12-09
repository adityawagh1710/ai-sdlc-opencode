package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func DELETE(w http.ResponseWriter, r *http.Request) { api.RevokeSession(w, r, r.PathValue("id")) }
