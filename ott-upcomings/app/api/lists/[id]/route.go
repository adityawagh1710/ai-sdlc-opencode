package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func GET(w http.ResponseWriter, r *http.Request) { api.GetList(w, r, r.PathValue("id")) }

func PATCH(w http.ResponseWriter, r *http.Request) { api.PatchList(w, r, r.PathValue("id")) }

func DELETE(w http.ResponseWriter, r *http.Request) { api.DeleteList(w, r, r.PathValue("id")) }
