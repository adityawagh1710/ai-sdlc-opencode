package outbound

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestRedactExamples(t *testing.T) {
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJhdWQiOiJ4In0.c2lnbmF0dXJl"
	for in, leak := range map[string]string{
		"GET https://api.themoviedb.org/3/x?api_key=abcdef0123456789":  "abcdef0123456789",
		"Authorization: Bearer " + jwt:                                 jwt,
		"x-api-key: wm_live_123456789":                                 "wm_live_123456789",
		`{"token": "tok_9876543210"}`:                                  "tok_9876543210",
		"failed with secret=hunter2hunter2 and more":                   "hunter2hunter2",
		"bare jwt " + jwt + " in text":                                 jwt,
		"https://api.watchmode.com/v1/sources/?apiKey=WMKEY0000000000": "WMKEY0000000000",
	} {
		out := Redact(in)
		if strings.Contains(out, leak) || !strings.Contains(out, redacted) {
			t.Errorf("Redact(%q) = %q", in, out)
		}
	}
	if got := Redact("plain error: connection refused"); got != "plain error: connection refused" {
		t.Errorf("harmless text changed: %q", got)
	}
	if got := Redact("value 0123456789abcdef leaked", "0123456789abcdef"); strings.Contains(got, "0123456789abcdef") {
		t.Errorf("known secret kept: %q", got)
	}
	if got := Redact("ab cd", "ab"); got != "ab cd" {
		t.Errorf("too-short secret should be ignored to avoid shredding text: %q", got)
	}
}

// Any generated token, in any credential context, or anywhere when it is a
// known secret, never survives redaction.
func TestRedactProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		token := rapid.StringMatching(`[A-Za-z0-9_.-]{16,64}`).Draw(t, "token")
		filler := rapid.StringMatching(`[ a-zA-Z0-9:/?&=,;()]{0,40}`).Draw(t, "filler")
		contexts := []string{
			"?api_key=" + token,
			"&key=" + token,
			"token=" + token,
			"access_token: " + token,
			`"secret":"` + token + `"`,
			"Authorization: Bearer " + token,
			"authorization=" + token,
			"X-API-Key: " + token,
			"bearer " + token,
		}
		ctx := rapid.SampledFrom(contexts).Draw(t, "context")
		in := filler + ctx + filler
		if out := Redact(in); strings.Contains(out, token) {
			t.Fatalf("token survived pattern redaction: %q -> %q", in, out)
		}
		bare := filler + token + filler
		if out := Redact(bare, token); strings.Contains(out, token) {
			t.Fatalf("known secret survived: %q -> %q", bare, out)
		}
	})
}
