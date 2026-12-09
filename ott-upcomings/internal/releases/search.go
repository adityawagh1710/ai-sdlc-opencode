package releases

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"ott-tracker/internal/textnorm"
)

// searchMode says how a normalised search term is matched.
type searchMode int

const (
	searchNone     searchMode = iota // term normalises to nothing: match no titles
	searchContains                   // under 3 runes: instr(name_norm, term) > 0
	searchFTS                        // 3+ runes: FTS5 trigram phrase (substring) match
)

// searchTerm normalises user input and decides how to match it. arg is the
// value to bind for the match condition and norm the normalised text; both
// are always bound as SQL parameters, never concatenated into SQL.
func searchTerm(raw string) (mode searchMode, arg, norm string) {
	// Control characters (including NUL, which ends FTS5 string literals early)
	// never occur in titles, so they are dropped before matching.
	n := textnorm.Normalize(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw))
	switch {
	case n == "":
		return searchNone, "", ""
	case utf8.RuneCountInString(n) < 3:
		return searchContains, n, n
	default:
		return searchFTS, ftsPhrase(n), n
	}
}

// ftsPhrase wraps text as a single FTS5 string literal: inner double quotes are
// doubled, so operators like OR, NEAR, * or column filters are matched literally.
func ftsPhrase(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
