package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 60

func POST(w http.ResponseWriter, r *http.Request) { api.AdminMaintenance(w, r) }
