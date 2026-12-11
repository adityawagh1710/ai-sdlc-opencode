package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"ott-tracker/internal/httpx"
)

func withAuthEnv(t *testing.T, mode string) {
	t.Helper()
	withEnv(t, map[string]string{"AUTH_SECRET": strings.Repeat("s", 32), "APP_URL": testOrigin, "NODE_ENV": mode})
}

func requestCodeAt(email string, offset int) int {
	hdr := []string{}
	if offset >= 0 {
		hdr = []string{ClockOffsetHeader, strconv.Itoa(offset)}
	}
	return call(RequestCode, "POST", `{"email":"`+email+`"}`, "", hdr...).Code
}

// In test mode a request-code 31 s ahead passes the cooldown, and its code arrives and signs in on the real clock.
func TestRequestCodeHonoursTheClockInTestMode(t *testing.T) {
	store, box := setupAccounts(t)
	withAuthEnv(t, "test")
	const email = "clock@example.com"
	signUpAndIn(t, box, email, 1)
	if got := requestCodeAt(email, -1); got != http.StatusTooManyRequests {
		t.Fatalf("unshifted resend: %d", got)
	}
	if got := requestCodeAt(email, 31); got != http.StatusAccepted {
		t.Fatalf("shifted resend: %d", got)
	}
	code := box.codeFor(t, email, 2)
	if w := call(VerifyCode, "POST", `{"email":"`+email+`","code":"`+code+`"}`, ""); w.Code != http.StatusOK {
		t.Fatalf("verify the shifted code: %d %s", w.Code, w.Body)
	}
	c, _ := authConfig(httptest.NewRecorder())
	if got := authService(store, c).Now(); !got.Equal(fixedNow) {
		t.Fatalf("shared service clock moved to %v", got)
	}
}

// Signup honours the clock too, and the hourly limit still holds: the sixth code in an hour is refused.
func TestShiftedCodeRequestsKeepTheHourlyLimit(t *testing.T) {
	_, box := setupAccounts(t)
	withAuthEnv(t, "test")
	const email = "hourly@example.com"
	if w := call(Signup, "POST", `{"email":"`+email+`","consent":true}`, ""); w.Code != http.StatusAccepted {
		t.Fatalf("signup %d", w.Code)
	}
	box.codeFor(t, email, 1)
	if w := call(Signup, "POST", `{"email":"`+email+`","consent":true}`, "", ClockOffsetHeader, "31"); w.Code != http.StatusAccepted {
		t.Fatalf("shifted signup %d", w.Code)
	}
	box.codeFor(t, email, 2)
	for i, offset := range []int{62, 93, 124} {
		if got := requestCodeAt(email, offset); got != http.StatusAccepted {
			t.Fatalf("offset %d: %d", offset, got)
		}
		box.codeFor(t, email, 3+i)
	}
	w := call(RequestCode, "POST", `{"email":"`+email+`"}`, "", ClockOffsetHeader, "155")
	if w.Code != http.StatusTooManyRequests || errCode(t, w) != httpx.CodeRateLimited || w.Header().Get("Retry-After") == "" {
		t.Fatalf("sixth code in the hour: %d %s", w.Code, w.Body)
	}
}

// Outside test mode, and for out-of-range values, the header changes nothing: the resend is still refused.
func TestCodeRequestClockIgnoredOutsideTestModeOrRange(t *testing.T) {
	for _, tc := range []struct{ mode, offset string }{
		{"production", "31"}, {"", "31"}, {"test", "-31"}, {"test", "3601"}, {"test", "86400"}, {"test", "abc"},
	} {
		t.Run(tc.mode+"/"+tc.offset, func(t *testing.T) {
			_, box := setupAccounts(t)
			withAuthEnv(t, tc.mode)
			email := "ignored" + strings.NewReplacer("-", "m").Replace(tc.offset) + "@example.com"
			signUpAndIn(t, box, email, 1)
			w := call(RequestCode, "POST", `{"email":"`+email+`"}`, "", ClockOffsetHeader, tc.offset)
			if w.Code != http.StatusTooManyRequests || errCode(t, w) != httpx.CodeRateLimited {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
		})
	}
}
