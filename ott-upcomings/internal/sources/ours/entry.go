package ours

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/linkhosts"
	"ott-tracker/internal/releases"
	"ott-tracker/internal/sources"
	"ott-tracker/internal/textnorm"
)

// rawEntry is the on-disk schema shared by both layers (design decision 4).
type rawEntry struct {
	TitleKey     string   `json:"title_key"`
	TMDBID       int      `json:"tmdb_id"`
	TMDBType     string   `json:"tmdb_type"`
	Season       int      `json:"season"`
	Name         string   `json:"name"`
	Type         string   `json:"type"`
	Platform     string   `json:"platform"`
	ReleaseDate  *string  `json:"release_date"`
	Languages    []string `json:"languages"`
	Genres       []string `json:"genres"`
	ReferenceURL string   `json:"reference_url"`
	Synopsis     string   `json:"synopsis"`
	Note         string   `json:"note"`
	CuratedAt    string   `json:"curated_at"`
}

// entry is a validated curated release.
type entry struct {
	rawEntry
	releaseAt *time.Time
	precision string
	curatedAt *time.Time
}

const (
	maxName     = 200
	maxSynopsis = 2000
)

var (
	keyPattern  = regexp.MustCompile(`^(tmdb:movie:[1-9][0-9]*|tmdb:tv:[1-9][0-9]*:s[1-9][0-9]*|ours:[a-z0-9]+(-[a-z0-9]+)*)$`)
	monthFormat = regexp.MustCompile(`^\d{4}-\d{2}$`)
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
)

func slugify(name string) string {
	return strings.Trim(nonSlug.ReplaceAllString(textnorm.Normalize(name), "-"), "-")
}

func validate(r json.RawMessage) (entry, error) {
	var e entry
	dec := json.NewDecoder(bytes.NewReader(r))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e.rawEntry); err != nil {
		return e, errors.New("not a valid entry object")
	}
	e.Name = strings.TrimSpace(e.Name)
	e.Synopsis = strings.TrimSpace(e.Synopsis)
	switch {
	case e.Name == "" || utf8.RuneCountInString(e.Name) > maxName:
		return e, errors.New("name is missing or too long")
	case utf8.RuneCountInString(e.Synopsis) > maxSynopsis:
		return e, errors.New("synopsis is too long")
	case e.Type != "movie" && e.Type != "series":
		return e, errors.New("type must be movie or series")
	case !releases.ValidPlatform(e.Platform):
		return e, fmt.Errorf("unknown platform %q", e.Platform)
	case e.Season < 0 || (e.Type == "movie" && e.Season != 0):
		return e, errors.New("season is only valid for series, and must be positive")
	case !linkhosts.Allowed(e.ReferenceURL):
		return e, errors.New("reference_url must be https on an allow-listed host")
	}
	for _, l := range e.Languages {
		if !releases.ValidLanguage(l) {
			return e, fmt.Errorf("unknown language %q", l)
		}
	}
	for _, g := range e.Genres {
		if !releases.ValidGenre(g) {
			return e, fmt.Errorf("unknown genre %q", g)
		}
	}
	if err := e.resolveKey(); err != nil {
		return e, err
	}
	if err := e.parseDate(); err != nil {
		return e, err
	}
	if e.CuratedAt != "" {
		d, err := ist.ParseDate(e.CuratedAt)
		if err != nil {
			return e, errors.New("curated_at must be YYYY-MM-DD")
		}
		t := d.Start()
		e.curatedAt = &t
	}
	return e, nil
}

// resolveKey sets TitleKey from title_key, the TMDB link, or the name.
func (e *entry) resolveKey() error {
	if e.TMDBID < 0 || (e.TMDBID > 0 && e.TMDBType != "movie" && e.TMDBType != "tv") || (e.TMDBID == 0 && e.TMDBType != "") {
		return errors.New("tmdb_id needs tmdb_type movie or tv")
	}
	var derived string
	switch {
	case e.TMDBID > 0 && e.TMDBType == "movie":
		if e.Type != "movie" {
			return errors.New("a TMDB movie must have type movie")
		}
		derived = fmt.Sprintf("tmdb:movie:%d", e.TMDBID)
	case e.TMDBID > 0:
		if e.Type != "series" || e.Season < 1 {
			return errors.New("a TMDB series entry needs type series and a season")
		}
		derived = fmt.Sprintf("tmdb:tv:%d:s%d", e.TMDBID, e.Season)
	default:
		slug := slugify(e.Name)
		if slug == "" && e.TitleKey == "" {
			return errors.New("name has no Latin-script slug; set title_key")
		}
		if e.Season > 0 {
			slug += fmt.Sprintf("-s%d", e.Season)
		}
		derived = "ours:" + slug
	}
	if e.TitleKey == "" {
		e.TitleKey = derived
	}
	if !keyPattern.MatchString(e.TitleKey) || (e.TMDBID > 0 && e.TitleKey != derived) {
		return errors.New("title_key is malformed or doesn't match tmdb_id")
	}
	return nil
}

// parseDate sets precision from the date format: YYYY-MM-DD day, YYYY-MM month, null tba.
func (e *entry) parseDate() error {
	if e.ReleaseDate == nil {
		e.precision = sources.PrecisionTBA
		return nil
	}
	s := *e.ReleaseDate
	if monthFormat.MatchString(s) {
		d, err := ist.ParseDate(s + "-01")
		if err != nil {
			return errors.New("release_date month is invalid")
		}
		t := d.Start()
		e.releaseAt, e.precision = &t, sources.PrecisionMonth
		return nil
	}
	d, err := ist.ParseDate(s)
	if err != nil {
		return errors.New("release_date must be YYYY-MM-DD, YYYY-MM or null")
	}
	t := d.Start()
	e.releaseAt, e.precision = &t, sources.PrecisionDay
	return nil
}

func (e *entry) key() string { return e.TitleKey + "|" + e.Platform }

func (e *entry) inWindow(w sources.Window) bool {
	switch e.precision {
	case sources.PrecisionDay:
		return w.Contains(*e.releaseAt)
	case sources.PrecisionMonth:
		return w.ContainsMonth(*e.releaseAt)
	}
	return true // TBA stays upcoming until a date is announced
}

func (e *entry) title() sources.TitleRecord {
	tmdbType := ""
	if e.TMDBID > 0 {
		tmdbType = e.TMDBType
	}
	return sources.TitleRecord{
		Key: e.TitleKey, TMDBID: e.TMDBID, TMDBType: tmdbType, Name: e.Name, Type: e.Type, Season: e.Season,
		Languages: append([]string{}, e.Languages...), Genres: append([]string{}, e.Genres...), Synopsis: e.Synopsis,
	}
}

func (e *entry) release() sources.ReleaseRecord {
	return sources.ReleaseRecord{
		TitleKey: e.TitleKey, ExternalID: e.TitleKey, Platform: e.Platform,
		ReleaseAt: e.releaseAt, Precision: e.precision, Reference: strings.TrimSpace(e.ReferenceURL),
	}
}
