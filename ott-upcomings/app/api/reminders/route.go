package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func GET(w http.ResponseWriter, r *http.Request) { api.GetReminders(w, r) }

func PUT(w http.ResponseWriter, r *http.Request) { api.PutReminders(w, r) }

func DELETE(w http.ResponseWriter, r *http.Request) { api.DeleteReminders(w, r) }
