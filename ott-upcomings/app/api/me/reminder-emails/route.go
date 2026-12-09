package route

import (
	"net/http"

	"ott-tracker/internal/api"
)

const MaxDuration = 10

func GET(w http.ResponseWriter, r *http.Request) { api.GetReminderEmails(w, r) }

func PUT(w http.ResponseWriter, r *http.Request) { api.PutReminderEmails(w, r) }
