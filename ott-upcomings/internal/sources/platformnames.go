package sources

import (
	"regexp"
	"sort"
	"strings"
)

// platformNames lists the names sources use for each platform: TMDB
// release-date notes and Watchmode source names. Matching is whole-word and
// case-insensitive, longest synonym first.
var platformNames = map[string][]string{
	"netflix":     {"netflix"},
	"prime-video": {"amazon prime video", "prime video", "amazon prime"},
	// JioHotstar absorbed Disney+ Hotstar and JioCinema (which had absorbed Voot).
	"jiohotstar": {"jiohotstar", "jio hotstar", "disney+ hotstar", "disney plus hotstar", "hotstar", "jiocinema", "jio cinema", "voot"},
	"sonyliv":    {"sonyliv", "sony liv"},
	"zee5":       {"zee5", "zee 5"},
	"aha":        {"aha video", "aha"},
	"sunnxt":     {"sun nxt", "sunnxt"},
	"apple-tv":   {"apple tv+", "apple tv plus", "apple tv", "appletv+", "appletv"},
	"mx-player":  {"amazon mx player", "mx player"},
	"hoichoi":    {"hoichoi"},
}

type nameRule struct {
	slug string
	re   *regexp.Regexp
	n    int
}

var nameRules = buildNameRules()

func buildNameRules() []nameRule {
	var rules []nameRule
	for slug, names := range platformNames {
		for _, n := range names {
			re := regexp.MustCompile(`(^|[^a-z0-9])` + regexp.QuoteMeta(normName(n)) + `($|[^a-z0-9])`)
			rules = append(rules, nameRule{slug: slug, re: re, n: len(n)})
		}
	}
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].n != rules[j].n {
			return rules[i].n > rules[j].n
		}
		return rules[i].slug < rules[j].slug
	})
	return rules
}

func normName(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// PlatformForName maps a platform name or a note such as "Streaming on
// Netflix" to a catalog platform slug, preferring the longest synonym.
func PlatformForName(name string) (string, bool) {
	n := normName(name)
	if n == "" {
		return "", false
	}
	for _, r := range nameRules {
		if r.re.MatchString(n) {
			return r.slug, true
		}
	}
	return "", false
}

// HasNames reports whether slug has at least one name synonym.
func HasNames(slug string) bool { return len(platformNames[slug]) > 0 }
