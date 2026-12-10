package releases

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ott-tracker/internal/ist"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 50
	MaxPage         = 10000
	MinQueryLen     = 2
	MaxQueryLen     = 80
	MaxWindowDays   = 62
)

// Query is a validated list request.
type Query struct {
	Platforms []string
	Genres    []string
	Languages []string
	Types     []string
	Q         string // trimmed raw search text
	From, To  *ist.Date
	Sort      string
	Page      int
	PageSize  int
	// TitleIDs limits results to these titles. It is never parsed from a URL;
	// per-user rows (My watchlist) set it. A non-nil empty list matches nothing.
	TitleIDs []int64
}

// ParamError names the offending parameter without echoing its value.
type ParamError struct {
	Param  string
	Reason string
}

func (e *ParamError) Error() string {
	return fmt.Sprintf("invalid parameter %q: %s", e.Param, e.Reason)
}

var (
	multiParams  = map[string]map[string]bool{"platform": platforms, "genre": genres, "language": languages, "type": types}
	singleParams = map[string]bool{"q": true, "from": true, "to": true, "sort": true, "page": true, "page_size": true}
)

// ParseList validates list query parameters strictly: unknown parameters,
// repeated single-value parameters and values off the allow-lists are errors.
func ParseList(v url.Values) (Query, error) {
	q := Query{Sort: "date_asc", Page: 1, PageSize: DefaultPageSize}
	for key, vals := range v {
		if allowed, ok := multiParams[key]; ok {
			var out []string
			for _, x := range vals {
				if !allowed[x] {
					return Query{}, &ParamError{key, "unknown value"}
				}
				if !slices.Contains(out, x) {
					out = append(out, x)
				}
			}
			slices.Sort(out)
			switch key {
			case "platform":
				q.Platforms = out
			case "genre":
				q.Genres = out
			case "language":
				q.Languages = out
			case "type":
				q.Types = out
			}
			continue
		}
		if !singleParams[key] {
			return Query{}, &ParamError{key, "unknown parameter"}
		}
		if len(vals) != 1 {
			return Query{}, &ParamError{key, "must be given once"}
		}
		val := vals[0]
		switch key {
		case "q":
			s, err := parseSearch(val)
			if err != nil {
				return Query{}, err
			}
			q.Q = s
		case "from", "to":
			d, err := ist.ParseDate(val)
			if err != nil {
				return Query{}, &ParamError{key, "must be a date YYYY-MM-DD"}
			}
			if key == "from" {
				q.From = &d
			} else {
				q.To = &d
			}
		case "sort":
			if !sorts[val] {
				return Query{}, &ParamError{key, "unknown value"}
			}
			q.Sort = val
		case "page":
			n, err := parseInt(val, 1, MaxPage)
			if err != nil {
				return Query{}, &ParamError{key, err.Error()}
			}
			q.Page = n
		case "page_size":
			n, err := parseInt(val, 1, MaxPageSize)
			if err != nil {
				return Query{}, &ParamError{key, err.Error()}
			}
			q.PageSize = n
		}
	}
	if (q.From == nil) != (q.To == nil) {
		return Query{}, &ParamError{"from", "from and to must be given together"}
	}
	if q.From != nil {
		if q.To.Before(*q.From) {
			return Query{}, &ParamError{"to", "must not be before from"}
		}
		if q.From.DaysUntil(*q.To)+1 > MaxWindowDays {
			return Query{}, &ParamError{"to", fmt.Sprintf("window must be at most %d days", MaxWindowDays)}
		}
	}
	return q, nil
}

// ParseSuggest validates suggestion parameters: only q is allowed.
func ParseSuggest(v url.Values) (string, error) {
	for key, vals := range v {
		if key != "q" {
			return "", &ParamError{key, "unknown parameter"}
		}
		if len(vals) != 1 {
			return "", &ParamError{key, "must be given once"}
		}
	}
	if _, ok := v["q"]; !ok {
		return "", &ParamError{"q", "is required"}
	}
	return parseSearch(v.Get("q"))
}

func parseSearch(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !utf8.ValidString(s) {
		return "", &ParamError{"q", "must be valid text"}
	}
	n := utf8.RuneCountInString(s)
	if n < MinQueryLen || n > MaxQueryLen {
		return "", &ParamError{"q", fmt.Sprintf("must be %d to %d characters", MinQueryLen, MaxQueryLen)}
	}
	return s, nil
}

func parseInt(s string, lo, hi int) (int, error) {
	if s == "" || len(s) > 6 || strings.TrimLeft(s, "0123456789") != "" {
		return 0, fmt.Errorf("must be an integer from %d to %d", lo, hi)
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("must be an integer from %d to %d", lo, hi)
	}
	return n, nil
}

// CanonicalKey renders the query in a stable form for cache keys and ETags.
func (q Query) CanonicalKey() string {
	var b strings.Builder
	w := func(k string, vs ...string) {
		for _, v := range vs {
			b.WriteString(k)
			b.WriteByte('=')
			b.WriteString(url.QueryEscape(v))
			b.WriteByte('&')
		}
	}
	w("genre", q.Genres...)
	w("language", q.Languages...)
	w("platform", q.Platforms...)
	w("type", q.Types...)
	if q.Q != "" {
		w("q", q.Q)
	}
	if q.From != nil {
		w("from", q.From.String())
		w("to", q.To.String())
	}
	w("sort", q.Sort)
	w("page", strconv.Itoa(q.Page))
	w("page_size", strconv.Itoa(q.PageSize))
	return b.String()
}
