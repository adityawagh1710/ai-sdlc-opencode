package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 300

func POST(w http.ResponseWriter, r *http.Request) { api.AdminSync(w, r) }
