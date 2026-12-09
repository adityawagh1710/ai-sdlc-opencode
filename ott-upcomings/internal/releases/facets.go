package releases

// Allow-lists for facet filters. Values outside these sets are rejected with
// 400 invalid_param, so filter values can never reach SQL unchecked.

var platformList = []string{
	"netflix", "prime-video", "jiohotstar", "sonyliv", "zee5", "aha", "sunnxt",
	"apple-tv", "mx-player", "hoichoi", "others",
}

var typeList = []string{"movie", "series"}

var genreList = []string{
	"action", "adventure", "animation", "biography", "comedy", "crime", "documentary",
	"drama", "family", "fantasy", "history", "horror", "kids", "music", "mystery",
	"reality", "romance", "sci-fi", "sport", "thriller", "war", "western",
}

// languageList holds the ISO 639-1 codes the catalog uses.
var languageList = []string{
	"as", "bn", "en", "gu", "hi", "kn", "ml", "mr", "or", "pa", "ta", "te", "ur",
	"ar", "de", "es", "fr", "it", "ja", "ko", "pt", "ru", "th", "tr", "zh",
}

var sortList = []string{"date_asc", "date_desc", "popularity", "title_asc"}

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
