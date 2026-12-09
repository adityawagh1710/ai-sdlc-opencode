package auth

import (
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestNormalizeEmail(t *testing.T) {
	ok := map[string]string{
		"  Asha@Example.COM ":                    "asha@example.com",
		"asha.k+ott@mail.example.co.in":          "asha.k+ott@mail.example.co.in",
		"o'brien@example.com":                    "o'brien@example.com",
		"a@b-c.example":                          "a@b-c.example",
		strings.Repeat("a", 64) + "@example.com": strings.Repeat("a", 64) + "@example.com",
	}
	for in, want := range ok {
		got, err := NormalizeEmail(in)
		if err != nil || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "   ", "asha", "asha@@example", "asha@example", "@example.com", "asha@",
		"a@b@example.com", "asha@exa mple.com", "as ha@example.com", "asha@-example.com",
		"asha@example-.com", "asha@example..com", "asha@.example.com", "asha@example.com.",
		".asha@example.com", "asha.@example.com", "as..ha@example.com", "asha@exam_ple.com",
		"asha\r\n@example.com", "\"asha\"@example.com", "asha<x>@example.com", "आशा@example.com",
		"asha@例え.jp", strings.Repeat("a", 65) + "@example.com",
		"a@" + strings.Repeat("b", 64) + ".com",                                                // a DNS label over 63 characters
		strings.Repeat("a", 60) + "@" + strings.Repeat(strings.Repeat("b", 60)+".", 4) + "com", // over 254
		strings.Repeat("a", 300),
	}
	for _, in := range bad {
		if got, err := NormalizeEmail(in); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want ErrInvalidEmail", in, got, err)
		}
	}
}

func TestNormalizeEmailProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rapid.OneOf(
			rapid.String(),
			rapid.StringMatching(`[ A-Za-z0-9._+'-]{0,70}@[A-Za-z0-9.-]{0,70}`),
		).Draw(t, "in")
		out, err := NormalizeEmail(in)
		if err != nil {
			if !errors.Is(err, ErrInvalidEmail) || out != "" {
				t.Fatalf("rejection %q, %v", out, err)
			}
			return
		}
		again, err := NormalizeEmail(out)
		if err != nil || again != out {
			t.Fatalf("not idempotent: %q -> %q -> %q, %v", in, out, again, err)
		}
		if out != strings.ToLower(out) || strings.TrimSpace(out) != out || len(out) > 254 || strings.Count(out, "@") != 1 {
			t.Fatalf("accepted a non-normal address %q", out)
		}
	})
}

func TestNormalizeDisplayName(t *testing.T) {
	ok := map[string]string{
		"":                      "",
		"   ":                   "",
		"  Asha K ":             "Asha K",
		"आशा":                   "आशा",
		"O'Brien-Smith":         "O'Brien-Smith",
		strings.Repeat("é", 40): strings.Repeat("é", 40),
		"Dr. Rao":               "Dr. Rao",
	}
	for in, want := range ok {
		got, err := NormalizeDisplayName(in)
		if err != nil || got != want {
			t.Errorf("NormalizeDisplayName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		strings.Repeat("a", 41), "<b>x</b>", "a > b", "visit https://evil.test", "HTTP://x", "www.evil.test",
		"go to evil.com now", "ftp://x.y", "tab\there", "new\nline", "nul\x00", "bidi\u202eabc", "zero\u200bwidth",
	}
	for _, in := range bad {
		if got, err := NormalizeDisplayName(in); !errors.Is(err, ErrInvalidDisplayName) {
			t.Errorf("NormalizeDisplayName(%q) = %q, %v; want ErrInvalidDisplayName", in, got, err)
		}
	}
}

func TestNormalizeDisplayNameNeverPanics(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		out, err := NormalizeDisplayName(rapid.String().Draw(t, "in"))
		if err == nil {
			if again, err2 := NormalizeDisplayName(out); err2 != nil || again != out {
				t.Fatalf("not idempotent: %q -> %q, %v", out, again, err2)
			}
		}
	})
}
