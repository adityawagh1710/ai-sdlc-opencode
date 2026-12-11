package httpx

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
)

// PublicCache is the Cache-Control value for successful public catalog reads.
const PublicCache = "public, max-age=60, stale-while-revalidate=600"

// ETag builds a weak validator from the catalog data version, the IST date
// (statuses change at IST midnight without a data change) and the normalised
// request.
func ETag(dataVersion int64, istDate, canonical string) string {
	sum := sha256.Sum256([]byte(canonical))
	return `W/"v` + strconv.FormatInt(dataVersion, 10) + "-" + strings.ReplaceAll(istDate, "-", "") +
		"-" + hex.EncodeToString(sum[:8]) + `"`
}

// NotModified reports whether If-None-Match matches etag using weak
// comparison (RFC 9110 13.1.2): "*" or any listed tag with equal opaque value.
func NotModified(r *http.Request, etag string) bool {
	inm := r.Header.Get("If-None-Match")
	if inm == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, tag := range strings.Split(inm, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == want {
			return true
		}
	}
	return false
}

// WildcardMatch reports whether If-None-Match lists "*", which matches only a
// resource that exists.
func WildcardMatch(r *http.Request) bool {
	for _, tag := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimSpace(tag) == "*" {
			return true
		}
	}
	return false
}

// WriteNotModified sends 304 with the validator and caching headers only.
func WriteNotModified(w http.ResponseWriter, etag string) {
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", PublicCache)
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusNotModified)
}
