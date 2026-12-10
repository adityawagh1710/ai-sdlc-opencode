package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func PUT(w http.ResponseWriter, r *http.Request) {
	api.PutListItem(w, r, r.PathValue("id"), r.PathValue("titleId"))
}

func DELETE(w http.ResponseWriter, r *http.Request) {
	api.DeleteListItem(w, r, r.PathValue("id"), r.PathValue("titleId"))
}
