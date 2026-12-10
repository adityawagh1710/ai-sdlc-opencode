package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func GET(w http.ResponseWriter, r *http.Request) { api.GetLists(w, r) }

func POST(w http.ResponseWriter, r *http.Request) { api.PostList(w, r) }
