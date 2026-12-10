package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func GET(w http.ResponseWriter, r *http.Request) { api.GetPlatforms(w, r) }

func PUT(w http.ResponseWriter, r *http.Request) { api.PutPlatforms(w, r) }
