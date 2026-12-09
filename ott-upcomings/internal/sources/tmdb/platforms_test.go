package tmdb

import (
	"testing"

	"ott-tracker/internal/releases"
	"ott-tracker/internal/sources"
)

func TestEveryPlatformHasAMapping(t *testing.T) {
	mapped := map[string]bool{}
	for _, m := range platformMappings {
		if len(m.Providers)+len(m.Networks) > 0 && sources.HasNames(m.Slug) {
			mapped[m.Slug] = true
		}
		if !releases.ValidPlatform(m.Slug) {
			t.Errorf("mapping for unknown slug %q", m.Slug)
		}
	}
	for _, slug := range releases.Platforms() {
		if slug == "others" {
			continue // the catch-all bucket has no source ids by design
		}
		if !mapped[slug] {
			t.Errorf("allow-listed platform %q has no TMDB mapping", slug)
		}
	}
}

func TestIDsMapToOnePlatform(t *testing.T) {
	providers, networks := map[int]string{}, map[int]string{}
	for _, m := range platformMappings {
		for _, id := range m.Providers {
			if prev, dup := providers[id]; dup {
				t.Errorf("provider %d mapped to %s and %s", id, prev, m.Slug)
			}
			providers[id] = m.Slug
		}
		for _, id := range m.Networks {
			if prev, dup := networks[id]; dup {
				t.Errorf("network %d mapped to %s and %s", id, prev, m.Slug)
			}
			networks[id] = m.Slug
		}
	}
}

func TestPinnedIDs(t *testing.T) {
	for id, want := range map[int]string{8: "netflix", 119: "prime-video", 2336: "jiohotstar", 237: "sonyliv", 232: "zee5"} {
		if got, ok := PlatformForProvider(id); !ok || got != want {
			t.Errorf("provider %d = %q, want %q", id, got, want)
		}
	}
	for id, want := range map[int]string{213: "netflix", 1024: "prime-video", 8036: "jiohotstar", 3919: "jiohotstar", 2646: "sonyliv", 2590: "zee5"} {
		if got, ok := PlatformForNetwork(id); !ok || got != want {
			t.Errorf("network %d = %q, want %q", id, got, want)
		}
	}
	if _, ok := PlatformForProvider(2792); ok {
		t.Error("Amazon channel providers must stay unmapped")
	}
	if _, ok := PlatformForNetwork(999999); ok {
		t.Error("unknown network mapped")
	}
	ids := NetworkIDs()
	for i := 1; i < len(ids); i++ {
		if ids[i-1] >= ids[i] {
			t.Fatalf("NetworkIDs not sorted and unique: %v", ids)
		}
	}
}

func TestPlatformForNoteDelegates(t *testing.T) {
	if got, ok := PlatformForNote("Releasing on Sony LIV"); !ok || got != "sonyliv" {
		t.Fatalf("PlatformForNote = %q %v", got, ok)
	}
}
