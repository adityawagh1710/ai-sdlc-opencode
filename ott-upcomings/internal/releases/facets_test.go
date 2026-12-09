package releases

import (
	"slices"
	"testing"
)

func TestFacetsLoadedFromJSON(t *testing.T) {
	if !slices.Equal(Platforms(), []string{
		"netflix", "prime-video", "jiohotstar", "sonyliv", "zee5", "aha", "sunnxt",
		"apple-tv", "mx-player", "hoichoi", "others",
	}) {
		t.Fatalf("platform order changed: %v", Platforms())
	}
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{"thriller", ValidGenre("thriller")},
		{"hi", ValidLanguage("hi")},
		{"series", types["series"]},
		{"popularity", sorts["popularity"]},
	} {
		if !c.ok {
			t.Errorf("%s missing from embedded facets", c.name)
		}
	}
}

func TestMustLoadFacetsRejectsBadInput(t *testing.T) {
	for name, raw := range map[string]string{
		"not json":   "{",
		"empty list": `{"platforms":["netflix"],"types":[],"genres":["drama"],"languages":["hi"],"sorts":["date_asc"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()
			mustLoadFacets([]byte(raw))
		})
	}
}
