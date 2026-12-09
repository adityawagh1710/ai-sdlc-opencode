package releases

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func mustParse(t *testing.T, raw string) Query {
	t.Helper()
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	q, err := ParseList(v)
	if err != nil {
		t.Fatalf("ParseList(%q): %v", raw, err)
	}
	return q
}

func TestParseListValid(t *testing.T) {
	q := mustParse(t, "")
	if q.Sort != "date_asc" || q.Page != 1 || q.PageSize != 20 || q.From != nil {
		t.Fatalf("defaults wrong: %+v", q)
	}
	q = mustParse(t, "platform=zee5&platform=netflix&platform=zee5&type=movie&genre=thriller&language=ta&q=+pushpa+&sort=popularity&page=3&page_size=50&from=2026-12-01&to=2026-12-31")
	if strings.Join(q.Platforms, ",") != "netflix,zee5" || q.Types[0] != "movie" || q.Genres[0] != "thriller" ||
		q.Languages[0] != "ta" || q.Q != "pushpa" || q.Sort != "popularity" || q.Page != 3 || q.PageSize != 50 ||
		q.From.String() != "2026-12-01" || q.To.String() != "2026-12-31" {
		t.Fatalf("parsed wrong: %+v", q)
	}
	// 62-day window is the maximum allowed.
	mustParse(t, "from=2026-12-01&to=2027-01-31")
	for _, s := range sortList {
		mustParse(t, "sort="+s)
	}
}

func TestParseListInvalid(t *testing.T) {
	cases := map[string]string{
		"platform=hulu-fake":            "platform",
		"platform=":                     "platform",
		"genre=sitcom":                  "genre",
		"language=xx":                   "language",
		"type=episode":                  "type",
		"orderBy=title":                 "orderBy",
		"q=a":                           "q",
		"q=++a++":                       "q",
		"q=" + strings.Repeat("x", 81):  "q",
		"q=ab&q=cd":                     "q",
		"page_size=500":                 "page_size",
		"page_size=0":                   "page_size",
		"page=0":                        "page",
		"page=-3":                       "page",
		"page=1.5":                      "page",
		"page=abc":                      "page",
		"page=99999999999":              "page",
		"sort=random":                   "sort",
		"from=2026-12-01":               "from",
		"to=2026-12-01":                 "from",
		"from=2026-13-01&to=2026-12-31": "from",
		"from=2026-12-31&to=2026-12-01": "to",
		"from=2026-12-01&to=2027-02-01": "to",
		"from=2026-12-01&from=2026-12-02&to=2026-12-03": "from",
	}
	for raw, param := range cases {
		v, _ := url.ParseQuery(raw)
		_, err := ParseList(v)
		var pe *ParamError
		if !errors.As(err, &pe) {
			t.Errorf("%q: expected ParamError, got %v", raw, err)
			continue
		}
		if pe.Param != param {
			t.Errorf("%q: param = %q, want %q", raw, pe.Param, param)
		}
		if strings.Contains(pe.Error(), "hulu-fake") {
			t.Errorf("%q: error echoes raw input", raw)
		}
	}
}

func TestParseSuggest(t *testing.T) {
	if q, err := ParseSuggest(url.Values{"q": {" pan "}}); err != nil || q != "pan" {
		t.Fatalf("got %q %v", q, err)
	}
	for _, v := range []url.Values{{}, {"q": {"a"}}, {"q": {"ab", "cd"}}, {"q": {"ab"}, "x": {"1"}}} {
		if _, err := ParseSuggest(v); err == nil {
			t.Errorf("accepted %v", v)
		}
	}
	if _, err := ParseSuggest(url.Values{"q": {"\xff\xfe"}}); err == nil {
		t.Error("accepted invalid UTF-8")
	}
}

func TestCanonicalKeyStable(t *testing.T) {
	a := mustParse(t, "platform=zee5&platform=netflix&sort=date_asc")
	b := mustParse(t, "platform=netflix&platform=zee5")
	if a.CanonicalKey() != b.CanonicalKey() {
		t.Fatalf("%q != %q", a.CanonicalKey(), b.CanonicalKey())
	}
	c := mustParse(t, "platform=netflix&q=abc&from=2026-12-01&to=2026-12-02")
	if c.CanonicalKey() == b.CanonicalKey() {
		t.Fatal("different queries share a key")
	}
}

// Any query string either parses to allow-listed values or returns a
// ParamError, and parsing never panics.
func TestParseListProperty(t *testing.T) {
	keys := []string{"platform", "genre", "language", "type", "q", "from", "to", "sort", "page", "page_size", "x", ""}
	vals := append(append(append([]string{}, platformList...), genreList...), "2026-12-01", "2027-01-31", "-1", "51", "abc", "", "zz", "<script>", "'; DROP TABLE titles;--")
	rapid.Check(t, func(t *rapid.T) {
		v := url.Values{}
		n := rapid.IntRange(0, 8).Draw(t, "n")
		for i := 0; i < n; i++ {
			k := rapid.SampledFrom(keys).Draw(t, "k")
			var val string
			if rapid.Bool().Draw(t, "random") {
				val = rapid.String().Draw(t, "val")
			} else {
				val = rapid.SampledFrom(vals).Draw(t, "val")
			}
			v.Add(k, val)
		}
		q, err := ParseList(v)
		if err != nil {
			var pe *ParamError
			if !errors.As(err, &pe) {
				t.Fatalf("non-ParamError %v", err)
			}
			return
		}
		for _, p := range q.Platforms {
			if !platforms[p] {
				t.Fatalf("platform %q not allow-listed", p)
			}
		}
		for _, g := range q.Genres {
			if !genres[g] {
				t.Fatalf("genre %q", g)
			}
		}
		for _, l := range q.Languages {
			if !languages[l] {
				t.Fatalf("language %q", l)
			}
		}
		for _, ty := range q.Types {
			if !types[ty] {
				t.Fatalf("type %q", ty)
			}
		}
		if !sorts[q.Sort] || q.Page < 1 || q.PageSize < 1 || q.PageSize > MaxPageSize {
			t.Fatalf("bad scalar values %+v", q)
		}
	})
}
