package auth

import "strings"

type uaRule struct{ marker, name string }

// Order matters: Edge, Opera and Samsung Internet also say "Chrome", and Chrome also says "Safari".
var (
	browserRules = []uaRule{
		{"edg/", "Edge"}, {"edga/", "Edge"}, {"edgios/", "Edge"}, {"opr/", "Opera"}, {"samsungbrowser/", "Samsung Internet"},
		{"firefox/", "Firefox"}, {"fxios/", "Firefox"}, {"crios/", "Chrome"}, {"chrome/", "Chrome"}, {"safari/", "Safari"},
	}
	osRules = []uaRule{
		{"iphone", "iOS"}, {"ipad", "iPadOS"}, {"android", "Android"}, {"cros ", "ChromeOS"}, {"windows", "Windows"},
		{"mac os x", "macOS"}, {"macintosh", "macOS"}, {"linux", "Linux"},
	}
)

// DeviceLabel reduces a User-Agent to "Browser on OS"; the raw string is never stored.
func DeviceLabel(userAgent string) string {
	ua := strings.ToLower(userAgent)
	return match(ua, browserRules, "Unknown browser") + " on " + match(ua, osRules, "unknown OS")
}

func match(ua string, rules []uaRule, fallback string) string {
	for _, r := range rules {
		if strings.Contains(ua, r.marker) {
			return r.name
		}
	}
	return fallback
}
