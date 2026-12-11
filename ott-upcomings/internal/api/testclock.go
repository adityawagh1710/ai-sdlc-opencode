package api

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

// ClockOffsetHeader shifts a request's clock by whole seconds, only with NODE_ENV=test.
const ClockOffsetHeader = "X-Test-Clock-Offset"

// clockRange is the inclusive range of offsets an endpoint accepts from ClockOffsetHeader.
type clockRange struct{ min, max time.Duration }

var (
	jobClockRange  = clockRange{-400 * 24 * time.Hour, 400 * 24 * time.Hour}
	authClockRange = clockRange{0, time.Hour}
)

// testClock is now(), shifted by ClockOffsetHeader when NODE_ENV=test and the offset is within allowed.
// Outside test mode the header is ignored and logged; a malformed or out-of-range value is ignored.
func testClock(r *http.Request, allowed clockRange) time.Time {
	t := now()
	raw := r.Header.Get(ClockOffsetHeader)
	if raw == "" {
		return t
	}
	if getenv("NODE_ENV") != "test" {
		slog.Warn("api: clock offset header ignored outside test mode", "path", r.URL.Path)
		return t
	}
	secs, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || secs < int64(allowed.min/time.Second) || secs > int64(allowed.max/time.Second) {
		return t
	}
	return t.Add(time.Duration(secs) * time.Second)
}
