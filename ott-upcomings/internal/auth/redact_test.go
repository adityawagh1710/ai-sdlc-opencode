package auth

import "testing"

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{
		"asha@example.com": "a***@example.com",
		"a@example.com":    "a***@example.com",
		"@example.com":     "***",
		"no-at-sign":       "***",
		"":                 "***",
	} {
		if got := MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}
