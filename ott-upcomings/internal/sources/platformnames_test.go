package sources

import (
	"testing"

	"ott-tracker/internal/releases"

	"pgregory.net/rapid"
)

func TestPlatformForName(t *testing.T) {
	for name, want := range map[string]string{
		"Netflix":                     "netflix",
		"Streaming on  NETFLIX India": "netflix",
		"Amazon Prime":                "prime-video",
		"Amazon MX Player":            "mx-player",
		"Hotstar":                     "jiohotstar",
		"JioCinema premiere":          "jiohotstar",
		"Sony LIV":                    "sonyliv",
		"ZEE5":                        "zee5",
		"aha Video":                   "aha",
		"Sun Nxt":                     "sunnxt",
		"Apple TV+":                   "apple-tv",
		"Hoichoi":                     "hoichoi",
	} {
		if got, ok := PlatformForName(name); !ok || got != want {
			t.Errorf("PlatformForName(%q) = %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"", "  ", "Theatrical", "Ahaan Panday", "Netflixed", "Primeval"} {
		if got, ok := PlatformForName(name); ok {
			t.Errorf("PlatformForName(%q) = %q, want no match", name, got)
		}
	}
	for _, slug := range releases.Platforms() {
		if slug != "others" && !HasNames(slug) {
			t.Errorf("platform %q has no names", slug)
		}
	}
}

func TestPlatformForNameProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		slug, ok := PlatformForName(rapid.String().Draw(rt, "name"))
		if ok != (slug != "") || (ok && (!releases.ValidPlatform(slug) || slug == "others")) {
			rt.Fatalf("got %q %v", slug, ok)
		}
	})
}
