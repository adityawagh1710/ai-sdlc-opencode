// Package httpx holds the cross-cutting HTTP rules every Go API endpoint
// follows: JSON responses, the error envelope, request limits, client IP
// extraction, rate limiting and conditional requests.
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Limits from specs/api-request-safety.
const (
	MaxBodyBytes = 16 << 10
	// MaxDrainBytes matches Next.js's default proxyClientMaxBodySize (10 MB).
	// An oversized body is discarded up to this size before answering 413, so
	// Next finishes forwarding it instead of failing with EPIPE and a 500.
	MaxDrainBytes = 10 << 20
	MaxQueryBytes = 2 << 10
)

// DBTimeout bounds a request's database work; a variable so tests can shorten it.
var DBTimeout = 5 * time.Second

// Error codes used in the envelope.
const (
	CodeInvalidParam    = "invalid_param"
	CodeNotFound        = "not_found"
	CodeRateLimited     = "rate_limited"
	CodePayloadTooLarge = "payload_too_large"
	CodeURITooLong      = "uri_too_long"
	CodeTimeout         = "timeout"
	CodeInternal        = "internal"
	CodeUnavailable     = "unavailable"
)

var bufPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// SetCommonHeaders sets headers every API response carries.
func SetCommonHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", "no-store")
	}
}

// JSON writes v with status. Callers that allow caching set Cache-Control first.
func JSON(w http.ResponseWriter, status int, v any) {
	buf := bufPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufPool.Put(buf)
	if err := json.NewEncoder(buf).Encode(v); err != nil {
		slog.Error("httpx: encode response", "err", err)
		status = http.StatusInternalServerError
		buf.Reset()
		buf.WriteString(`{"error":{"code":"internal","message":"Something went wrong."}}` + "\n")
	}
	SetCommonHeaders(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Error writes the uniform error envelope. Errors are never cacheable and
// never carry an ETag.
func Error(w http.ResponseWriter, status int, code, message string) {
	h := w.Header()
	h.Del("ETag")
	h.Set("Cache-Control", "no-store")
	var b errorBody
	b.Error.Code, b.Error.Message = code, message
	JSON(w, status, b)
}

// Internal logs err server-side and returns a generic 500 (or 503 when the
// database work hit its deadline). No detail reaches the client.
func Internal(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("httpx: request timed out", "path", r.URL.Path)
		Error(w, http.StatusServiceUnavailable, CodeTimeout, "The request took too long. Please try again.")
		return
	}
	slog.Error("httpx: internal error", "path", r.URL.Path, "err", err)
	Error(w, http.StatusInternalServerError, CodeInternal, "Something went wrong.")
}

// CheckRequest enforces body and query-string limits. It returns false after
// writing a 413/414 response; on success the body is wrapped in a MaxBytesReader.
func CheckRequest(w http.ResponseWriter, r *http.Request) bool {
	if len(r.URL.RawQuery) > MaxQueryBytes {
		Error(w, http.StatusRequestURITooLong, CodeURITooLong, "The query string is too long.")
		return false
	}
	if r.ContentLength > MaxBodyBytes {
		if r.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, MaxDrainBytes))
		}
		RejectTooLarge(w)
		return false
	}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	}
	return true
}

// TooLarge reports whether err came from reading past the MaxBytesReader limit.
func TooLarge(err error) bool {
	var tooLarge *http.MaxBytesError
	return errors.As(err, &tooLarge)
}

// RejectTooLarge writes the 413 payload_too_large response.
func RejectTooLarge(w http.ResponseWriter) {
	Error(w, http.StatusRequestEntityTooLarge, CodePayloadTooLarge, "The request body is too large.")
}

// DBContext bounds database work for one request.
func DBContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), DBTimeout)
}
