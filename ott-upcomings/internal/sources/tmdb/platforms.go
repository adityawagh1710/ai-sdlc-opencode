package tmdb

import (
	"regexp"
	"sort"
	"strings"
)

// Mapping links a catalog platform slug to TMDB's India watch-provider ids,
// TV network ids and release-date note synonyms.
//
// Ids were resolved on 2026-12-09 from /3/watch/providers/{movie,tv}?watch_region=IN
// and from the networks of known Indian originals via /3/tv/{id} (TMDB has no
// network search). Amazon "channel" providers are deliberately not mapped: a
// title on, say, the SonyLIV Amazon Channel isn't a SonyLIV premiere.
type Mapping struct {
	Slug      string
	Providers []int
	Networks  []int
	Notes     []string
}

var platformMappings = []Mapping{
	{Slug: "netflix", Providers: []int{8, 175}, Networks: []int{213}, Notes: []string{"netflix"}},
	{
		Slug: "prime-video", Providers: []int{119, 2100}, Networks: []int{1024},
		Notes: []string{"amazon prime video", "prime video", "amazon prime"},
	},
	{
		// JioHotstar absorbed Disney+ Hotstar and JioCinema (which had absorbed Voot).
		Slug: "jiohotstar", Providers: []int{2336}, Networks: []int{8036, 3919, 4008, 2532},
		Notes: []string{"jiohotstar", "jio hotstar", "disney+ hotstar", "disney plus hotstar", "hotstar", "jiocinema", "jio cinema", "voot"},
	},
	{Slug: "sonyliv", Providers: []int{237}, Networks: []int{2646}, Notes: []string{"sonyliv", "sony liv"}},
	{Slug: "zee5", Providers: []int{232}, Networks: []int{2590}, Notes: []string{"zee5", "zee 5"}},
	{Slug: "aha", Providers: []int{532}, Networks: []int{3758}, Notes: []string{"aha video", "aha"}},
	// Sun NXT has no TMDB network; providers and notes cover it.
	{Slug: "sunnxt", Providers: []int{309}, Notes: []string{"sun nxt", "sunnxt"}},
	{Slug: "apple-tv", Providers: []int{350}, Networks: []int{2552}, Notes: []string{"apple tv+", "apple tv plus", "apple tv"}},
	{Slug: "mx-player", Providers: []int{515, 1898}, Networks: []int{2964}, Notes: []string{"amazon mx player", "mx player"}},
	{Slug: "hoichoi", Providers: []int{315}, Networks: []int{2139}, Notes: []string{"hoichoi"}},
}

var (
	byProvider = map[int]string{}
	byNetwork  = map[int]string{}
	noteRules  []noteRule
)

type noteRule struct {
	slug string
	re   *regexp.Regexp
	n    int
}

func init() {
	for _, m := range platformMappings {
		for _, id := range m.Providers {
			byProvider[id] = m.Slug
		}
		for _, id := range m.Networks {
			byNetwork[id] = m.Slug
		}
		for _, n := range m.Notes {
			// Whole words only, so "aha" never matches inside "ahaan".
			re := regexp.MustCompile(`(^|[^a-z0-9])` + regexp.QuoteMeta(normNote(n)) + `($|[^a-z0-9])`)
			noteRules = append(noteRules, noteRule{slug: m.Slug, re: re, n: len(n)})
		}
	}
	// Longest synonym first, so "amazon mx player" wins over "mx player" and "amazon prime".
	sort.SliceStable(noteRules, func(i, j int) bool { return noteRules[i].n > noteRules[j].n })
}

func normNote(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// PlatformForProvider maps an India watch-provider id to a platform slug.
func PlatformForProvider(id int) (string, bool) {
	s, ok := byProvider[id]
	return s, ok
}

// PlatformForNetwork maps a TV network id to a platform slug.
func PlatformForNetwork(id int) (string, bool) {
	s, ok := byNetwork[id]
	return s, ok
}

// PlatformForNote maps a release-date note such as "Streaming on Netflix" to a
// platform slug, preferring the longest matching synonym.
func PlatformForNote(note string) (string, bool) {
	n := normNote(note)
	if n == "" {
		return "", false
	}
	for _, r := range noteRules {
		if r.re.MatchString(n) {
			return r.slug, true
		}
	}
	return "", false
}

// NetworkIDs returns every mapped TV network id, sorted, for discover queries.
func NetworkIDs() []int {
	ids := make([]int, 0, len(byNetwork))
	for id := range byNetwork {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}
