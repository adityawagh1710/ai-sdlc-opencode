package httpx

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"os"
)

const (
	// InternalHeader carries the secret the Next.js server attaches to its own
	// server-side catalog reads.
	InternalHeader = "X-Catalog-Internal"
	// InternalTokenEnv names the variable holding that secret. instrumentation.ts
	// generates it at server start, before the Go process inherits the environment.
	InternalTokenEnv = "CATALOG_INTERNAL_TOKEN"
	minInternalToken = 32
)

// EnvInternalToken returns the configured internal-read secret, or "".
func EnvInternalToken() string { return os.Getenv(InternalTokenEnv) }

// IsInternal reports whether r carries the internal-read secret. Page renders
// reach the API over loopback on behalf of many visitors, so they must not draw
// from one shared per-IP bucket. A missing or short configured token never
// matches, so a misconfiguration fails closed to normal rate limiting.
func IsInternal(r *http.Request, token string) bool {
	if len(token) < minInternalToken {
		return false
	}
	got := sha256.Sum256([]byte(r.Header.Get(InternalHeader)))
	want := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}
