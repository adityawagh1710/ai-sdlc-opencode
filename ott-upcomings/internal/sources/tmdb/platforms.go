package tmdb

import (
	"sort"

	"ott-tracker/internal/sources"
)

// Mapping links a catalog platform slug to TMDB's India watch-provider ids and
// TV network ids. Release-date notes are matched by sources.PlatformForName.
//
// Ids were resolved on 2026-12-09 from /3/watch/providers/{movie,tv}?watch_region=IN
// and from the networks of known Indian originals via /3/tv/{id} (TMDB has no
// network search). Amazon "channel" providers are deliberately not mapped: a
// title on, say, the SonyLIV Amazon Channel isn't a SonyLIV premiere.
type Mapping struct {
	Slug      string
	Providers []int
	Networks  []int
}

var platformMappings = []Mapping{
	{Slug: "netflix", Providers: []int{8, 175}, Networks: []int{213}},
	{Slug: "prime-video", Providers: []int{119, 2100}, Networks: []int{1024}},
	// JioHotstar absorbed the Disney+ Hotstar, JioCinema and Voot networks.
	{Slug: "jiohotstar", Providers: []int{2336}, Networks: []int{8036, 3919, 4008, 2532}},
	{Slug: "sonyliv", Providers: []int{237}, Networks: []int{2646}},
	{Slug: "zee5", Providers: []int{232}, Networks: []int{2590}},
	{Slug: "aha", Providers: []int{532}, Networks: []int{3758}},
	// Sun NXT has no TMDB network; its provider id and name cover it.
	{Slug: "sunnxt", Providers: []int{309}},
	{Slug: "apple-tv", Providers: []int{350}, Networks: []int{2552}},
	{Slug: "mx-player", Providers: []int{515, 1898}, Networks: []int{2964}},
	{Slug: "hoichoi", Providers: []int{315}, Networks: []int{2139}},
}

var (
	byProvider = map[int]string{}
	byNetwork  = map[int]string{}
)

func init() {
	for _, m := range platformMappings {
		for _, id := range m.Providers {
			byProvider[id] = m.Slug
		}
		for _, id := range m.Networks {
			byNetwork[id] = m.Slug
		}
	}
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
// platform slug.
func PlatformForNote(note string) (string, bool) { return sources.PlatformForName(note) }

// NetworkIDs returns every mapped TV network id, sorted, for discover queries.
func NetworkIDs() []int {
	ids := make([]int, 0, len(byNetwork))
	for id := range byNetwork {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}
