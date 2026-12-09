package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func GET(w http.ResponseWriter, r *http.Request) { api.GetMe(w, r) }

func PATCH(w http.ResponseWriter, r *http.Request) { api.PatchMe(w, r) }

func DELETE(w http.ResponseWriter, r *http.Request) { api.DeleteMe(w, r) }
