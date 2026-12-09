package releases

import (
	_ "embed"
	"encoding/json"
)

// Allow-lists for facet filters. Values outside these sets are rejected with
// 400 invalid_param, so filter values can never reach SQL unchecked.
// facets.json is the single source of truth: this package embeds it and the
// web UI's URL schema (lib/catalog/params.ts) imports the same file.

//go:embed facets.json
var facetsRaw []byte

type facetFile struct {
	Platforms []string `json:"platforms"`
	Types     []string `json:"types"`
	Genres    []string `json:"genres"`
	Languages []string `json:"languages"` // ISO 639-1 codes
	Sorts     []string `json:"sorts"`
}

var facetLists = mustLoadFacets(facetsRaw)

var (
	platformList = facetLists.Platforms
	typeList     = facetLists.Types
	genreList    = facetLists.Genres
	languageList = facetLists.Languages
	sortList     = facetLists.Sorts
)

// mustLoadFacets panics at startup if the embedded allow-lists are malformed
// or any list is empty, since every request depends on them.
func mustLoadFacets(b []byte) facetFile {
	var f facetFile
	if err := json.Unmarshal(b, &f); err != nil {
		panic("releases: facets.json is invalid: " + err.Error())
	}
	for _, l := range [][]string{f.Platforms, f.Types, f.Genres, f.Languages, f.Sorts} {
		if len(l) == 0 {
			panic("releases: facets.json has an empty list")
		}
	}
	return f
}

func set(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

var (
	platforms = set(platformList)
	types     = set(typeList)
	genres    = set(genreList)
	languages = set(languageList)
	sorts     = set(sortList)
)

// Platforms returns the platform allow-list (used by other packages).
func Platforms() []string { return append([]string(nil), platformList...) }

// ValidPlatform reports whether p is an allow-listed platform slug.
func ValidPlatform(p string) bool { return platforms[p] }

// ValidGenre reports whether g is an allow-listed genre slug.
func ValidGenre(g string) bool { return genres[g] }

// ValidLanguage reports whether l is an allow-listed ISO 639-1 code.
func ValidLanguage(l string) bool { return languages[l] }
