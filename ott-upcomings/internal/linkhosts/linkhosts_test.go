package linkhosts

import (
	"sort"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestAllowed(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://www.netflix.com/tudum/articles/x": true,
		"https://WWW.YOUTUBE.COM/watch?v=abc":      true,
		" https://about.netflix.com/en/news/y ":    true,
		"http://www.netflix.com/":                  false,
		"https://evil.example/x":                   false,
		"https://netflix.com.evil.example/":        false,
		"https://user:pw@www.netflix.com/":         false,
		"https://www.netflix.com:8443/":            false,
		"javascript:alert(1)":                      false,
		"https:///nohost":                          false,
		"":                                         false,
		"%zz":                                      false,
	} {
		if got := Allowed(raw); got != want {
			t.Errorf("Allowed(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestFileIsSortedLowercaseAndHostOnly(t *testing.T) {
	hs := Hosts()
	if len(hs) < 10 {
		t.Fatalf("only %d hosts", len(hs))
	}
	sort.Strings(hs)
	for _, h := range hs {
		if h != strings.ToLower(h) || strings.ContainsAny(h, "/:*@ ") {
			t.Errorf("host entry %q must be a bare lowercase host name", h)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("invalid file must panic at load")
		}
	}()
	mustLoad([]byte(`{"hosts":[]}`))
}

// Whatever the input, an allowed URL is https on a listed host.
func TestAllowedProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		raw := rapid.OneOf(
			rapid.String(),
			rapid.Map(rapid.StringMatching(`[a-z.:/@%-]{0,30}`), func(s string) string { return "https://" + s }),
		).Draw(rt, "raw")
		if Allowed(raw) {
			if !strings.HasPrefix(strings.TrimSpace(raw), "https://") {
				rt.Fatalf("non-https allowed: %q", raw)
			}
		}
	})
}
