package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func POST(w http.ResponseWriter, r *http.Request) { api.RequestCode(w, r) }
