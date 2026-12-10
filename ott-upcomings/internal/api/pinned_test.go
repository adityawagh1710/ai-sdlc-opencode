package api

import (
	"net/http"
	"testing"

	"ott-tracker/internal/httpx"
)

// Endpoints outside the catalog list, suggest and calendar ignore query
// parameters they do not use instead of rejecting them.
func TestNonCatalogEndpointsIgnoreUnknownParams(t *testing.T) {
	setup(t)
	for name, rec := range map[string]int{
		"detail": do(func(w http.ResponseWriter, r *http.Request) { GetRelease(w, r, "1") }, "/api/releases/1?foo=1").Code,
		"health": do(Health, "/api/health?foo=1").Code,
	} {
		if rec != http.StatusOK {
			t.Errorf("%s with foo=1: %d", name, rec)
		}
	}
	_, tok := setupUser(t)
	for name, w := range map[string]int{
		"watchlist": callURL(GetWatchlist, "GET", "/api/watchlist?foo=1", "", tok).Code,
		"lists":     callURL(GetLists, "GET", "/api/lists?foo=1", "", tok).Code,
	} {
		if w != http.StatusOK {
			t.Errorf("%s with foo=1: %d", name, w)
		}
	}
}

// One user using up the per-user write limit does not limit another user.
func TestWriteLimitIsPerUser(t *testing.T) {
	_, box, asha := setupUserBox(t)
	ravi := signUpAndIn(t, box, "ravi@example.com", 1)
	userWriteLimiter = httpx.NewLimiter(UserWritesPerMinute, UserWritesPerMinute)
	limited := 0
	for range 70 {
		if w := call(PutWatchlist, "PUT", `{"title_id":42}`, asha); w.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited != 70-UserWritesPerMinute {
		t.Fatalf("asha: %d of 70 writes limited, want %d", limited, 70-UserWritesPerMinute)
	}
	if w := call(PutWatchlist, "PUT", `{"title_id":42}`, ravi); w.Code != http.StatusOK {
		t.Fatalf("ravi's write after asha hit the limit: %d %s", w.Code, w.Body)
	}
}
