package textnorm

import (
	"testing"

	"pgregory.net/rapid"
)

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"  Pushpa   3 ": "pushpa 3",
		"Café Société":  "cafe societe",
		"ＦＵＬＬ ＷＩＤＴＨ":    "full width",
		"PANCHAYAT\tS5": "panchayat s5",
		"":              "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeIdempotent(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := rapid.String().Draw(t, "s")
		once := Normalize(s)
		if twice := Normalize(once); twice != once {
			t.Fatalf("not idempotent: %q -> %q -> %q", s, once, twice)
		}
	})
}
