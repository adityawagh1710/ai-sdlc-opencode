package releases

import (
	"net/url"
	"strings"
	"time"
)

// URL kinds with their own host allow-lists.
const (
	URLImage   = "image"
	URLTrailer = "trailer"
)

var allowedHosts = map[string]map[string]bool{
	URLImage:   {"image.tmdb.org": true},
	URLTrailer: {"www.youtube.com": true, "youtube.com": true, "m.youtube.com": true, "youtu.be": true},
}

// SafeURL returns raw only if it is an absolute https URL on the allow-list for
// kind, with no credentials or explicit port; otherwise nil.
func SafeURL(kind string, raw *string) *string {
	if raw == nil {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(*raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" {
		return nil
	}
	if !allowedHosts[kind][strings.ToLower(u.Hostname())] {
		return nil
	}
	if kind == URLImage && !strings.HasPrefix(u.Path, "/t/p/") {
		return nil
	}
	s := u.String()
	return &s
}

// DeriveStatus reports a release's public status: stored "stale" wins; a
// day-precision release before the start of today (IST) is "released".
func DeriveStatus(stored, precision string, releaseAt *string, todayStart time.Time) string {
	if stored == "stale" {
		return "stale"
	}
	if precision == "day" && releaseAt != nil {
		if t, err := time.Parse(time.RFC3339, *releaseAt); err == nil && t.Before(todayStart) {
			return "released"
		}
	}
	return "upcoming"
}
