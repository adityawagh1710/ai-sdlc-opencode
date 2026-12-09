package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func GET(w http.ResponseWriter, r *http.Request) { api.GetWatchlist(w, r) }

func PUT(w http.ResponseWriter, r *http.Request) { api.PutWatchlist(w, r) }

func DELETE(w http.ResponseWriter, r *http.Request) { api.DeleteWatchlist(w, r) }
