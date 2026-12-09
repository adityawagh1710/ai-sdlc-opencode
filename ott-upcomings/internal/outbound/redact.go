package outbound

import (
	"regexp"
	"strings"
)

const redacted = "[redacted]"

var (
	// Authorization / X-API-Key header lines and Bearer credentials.
	headerRe = regexp.MustCompile(`(?i)(authorization|x-api-key|api-key)\s*[:=]\s*(bearer\s+)?[^\s,;"']+`)
	bearerRe = regexp.MustCompile(`(?i)bearer\s+[^\s,;"']+`)
	// key=, api_key=, apikey=, token=, access_token=, secret=, password= in URLs, JSON-ish or text.
	paramRe = regexp.MustCompile(`(?i)([a-z_]*(?:key|token|secret|password))("?\s*[:=]\s*"?)[^\s&,;"']+`)
	// JWTs such as TMDB v4 read tokens.
	jwtRe = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
)

// Redact removes credentials from s before it reaches logs, sync_runs.error or
// an API response: every known secret value, header and Bearer credentials,
// key/token-style parameters and JWTs.
func Redact(s string, secrets ...string) string {
	for _, sec := range secrets {
		if len(sec) >= 4 {
			s = strings.ReplaceAll(s, sec, redacted)
		}
	}
	s = headerRe.ReplaceAllString(s, "${1}: "+redacted)
	s = bearerRe.ReplaceAllString(s, "Bearer "+redacted)
	s = paramRe.ReplaceAllString(s, "${1}${2}"+redacted)
	return jwtRe.ReplaceAllString(s, redacted)
}
