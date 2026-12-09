package tmdb

import (
	"sort"

	"ott-tracker/internal/releases"
)

// TMDB genre ids (movie and TV lists) to catalog genre slugs. Genres with no
// catalog equivalent (TV Movie, News, Talk) are dropped.
var genreSlugs = map[int][]string{
	28:    {"action"},
	12:    {"adventure"},
	16:    {"animation"},
	35:    {"comedy"},
	80:    {"crime"},
	99:    {"documentary"},
	18:    {"drama"},
	10751: {"family"},
	14:    {"fantasy"},
	36:    {"history"},
	27:    {"horror"},
	10402: {"music"},
	9648:  {"mystery"},
	10749: {"romance"},
	878:   {"sci-fi"},
	53:    {"thriller"},
	10752: {"war"},
	37:    {"western"},
	10759: {"action", "adventure"}, // Action & Adventure (TV)
	10762: {"kids"},
	10764: {"reality"},
	10765: {"sci-fi", "fantasy"}, // Sci-Fi & Fantasy (TV)
	10766: {"drama"},             // Soap
	10768: {"war"},               // War & Politics
}

// mapGenres returns the sorted, de-duplicated, allow-listed slugs for ids.
func mapGenres(ids []int) []string {
	seen := map[string]bool{}
	for _, id := range ids {
		for _, g := range genreSlugs[id] {
			if releases.ValidGenre(g) {
				seen[g] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for g := range seen {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

// mapLanguages keeps allow-listed codes, original language first, without duplicates.
func mapLanguages(original string, others []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, l := range append([]string{original}, others...) {
		if l != "" && !seen[l] && releases.ValidLanguage(l) {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}
