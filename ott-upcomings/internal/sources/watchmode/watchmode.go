// Package watchmode is the Watchmode source on the free plan: discovery of
// titles on Indian OTT services (list-titles, queried per platform so each
// hit's platform is known) and platform resolution for TMDB titles that have
// a date but no platform (title sources). Every request first reserves a
// credit from a daily budget persisted in SQLite. The paid /releases endpoint
// is used only when explicitly enabled.
package watchmode

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/outbound"
	"ott-tracker/internal/releases"
	"ott-tracker/internal/sources"
)

// Host and BaseURL are fixed; tests inject a server through the unexported field.
const (
	Host    = "api.watchmode.com"
	BaseURL = "https://" + Host

	maxPagesPerPlatform = 2
	maxDetailLookups    = 40
)

// Batch statuses.
const (
	StatusPlanUnsupported = "plan_unsupported"
	StatusBudgetExhausted = "budget_exhausted"
)

// channelName matches Watchmode sources that are channels inside another service.
var channelName = regexp.MustCompile(`(?i)\(via |\bchannel\b`)

var (
	// ErrUnauthorized means the key was rejected; the source failed.
	ErrUnauthorized   = errors.New("watchmode: API key rejected")
	errBudget         = errors.New("watchmode: daily credit budget used")
	errPlan           = errors.New("watchmode: endpoint not in plan")
	errRateLimited    = errors.New("watchmode: rate limited")
	errEndpointFailed = errors.New("watchmode: request failed")
	// errUnknownTitle is a 404 from a per-title endpoint: Watchmode doesn't know
	// the title (common for TMDB ids of new releases). It is an answer, not a failure.
	errUnknownTitle = errors.New("watchmode: title not known")
)

// Getter is the subset of outbound.Client the adapter uses.
type Getter interface {
	Get(ctx context.Context, rawURL string, header http.Header) (*outbound.Response, error)
}

// Config configures the adapter.
type Config struct {
	APIKey       string
	DailyCredits int  // WATCHMODE_DAILY_CREDITS, default 80
	Paid         bool // WATCHMODE_PAID=1 enables /v1/releases
}

// Adapter fetches Watchmode data within the credit budget.
type Adapter struct {
	cfg  Config
	base string
	get  Getter
	db   *sql.DB
	now  func() time.Time
}

// New returns an adapter using the restricted outbound client and the writer DB.
func New(cfg Config, writer *sql.DB) *Adapter {
	if cfg.DailyCredits == 0 {
		cfg.DailyCredits = DefaultDailyCredits
	}
	return &Adapter{cfg: cfg, base: BaseURL, get: outbound.New(Host), db: writer, now: time.Now}
}

// NewWithClient returns an adapter for another base URL and client; it is
// used only with outbound.TestOverride for end-to-end tests.
func NewWithClient(cfg Config, writer *sql.DB, base string, get Getter) *Adapter {
	a := New(cfg, writer)
	a.base, a.get = base, get
	return a
}

// Name implements sources.Source.
func (a *Adapter) Name() string { return sources.Watchmode }

// Configured reports whether a key is set.
func (a *Adapter) Configured() bool { return a.cfg.APIKey != "" }

// Input carries what the TMDB pass learned: titles it dated but couldn't map
// to a platform, and the dates of every TMDB title, so discovery hits it
// already knows need no detail lookup.
type Input struct {
	Candidates []sources.Candidate
	Known      map[string]sources.Candidate // title key -> date and precision
}

// Fetch implements sources.Source with no TMDB input.
func (a *Adapter) Fetch(ctx context.Context, w sources.Window) (sources.Batch, error) {
	return a.FetchWith(ctx, w, Input{})
}

type run struct {
	a        *Adapter
	day      string
	b        *sources.Batch
	plan     map[string]bool // endpoint kinds rejected by the plan
	stopped  error           // budget or rate limit: no more requests this run
	sources  map[int]string
	titles   map[string]bool
	releases map[string]bool
	// issues counts why the batch became incomplete, reported as skips.
	issues map[string]int
}

// note records one reason the batch is incomplete.
func (r *run) note(kind, reason string) {
	r.b.Complete = false
	if r.issues == nil {
		r.issues = map[string]int{}
	}
	r.issues[kind+": "+reason]++
}

// FetchWith runs discovery and platform resolution.
func (a *Adapter) FetchWith(ctx context.Context, w sources.Window, in Input) (sources.Batch, error) {
	b := sources.Batch{Source: sources.Watchmode, Complete: true}
	if !a.Configured() {
		b.Complete, b.Status = false, "not_configured"
		return b, nil
	}
	r := &run{a: a, day: ist.Today(a.now()).String(), b: &b, plan: map[string]bool{},
		titles: map[string]bool{}, releases: map[string]bool{}}
	if err := r.loadSources(ctx); err != nil {
		return b, err
	}
	if r.stopped == nil && len(r.sources) > 0 {
		if a.cfg.Paid {
			if err := r.paidReleases(ctx, w); err != nil {
				return b, err
			}
		} else if err := r.discover(ctx, w, in); err != nil {
			return b, err
		}
		if err := r.resolve(ctx, in.Candidates); err != nil {
			return b, err
		}
	}
	switch {
	case errors.Is(r.stopped, errBudget):
		b.Complete, b.Status = false, StatusBudgetExhausted
	case r.stopped != nil:
		b.Complete = false
	}
	if len(r.plan) > 0 {
		b.Complete, b.Status = false, StatusPlanUnsupported
	}
	if ctx.Err() != nil {
		return b, ctx.Err()
	}
	reasons := make([]string, 0, len(r.issues))
	for k := range r.issues {
		reasons = append(reasons, k)
	}
	sort.Strings(reasons)
	for _, k := range reasons {
		b.Skipped = append(b.Skipped, sources.Skip{Entry: "watchmode " + k, Reason: strconv.Itoa(r.issues[k]) + "x"})
	}
	sort.Slice(b.Titles, func(i, j int) bool { return b.Titles[i].Key < b.Titles[j].Key })
	sort.Slice(b.Releases, func(i, j int) bool {
		if b.Releases[i].TitleKey != b.Releases[j].TitleKey {
			return b.Releases[i].TitleKey < b.Releases[j].TitleKey
		}
		return b.Releases[i].Platform < b.Releases[j].Platform
	})
	return b, nil
}

// call reserves a credit, then GETs path?params into out. Plan rejections and
// budget/rate stops are returned as sentinel errors; a rejected key is fatal.
func (r *run) call(ctx context.Context, kind, path string, params url.Values, out any) error {
	if r.stopped != nil {
		return r.stopped
	}
	if r.plan[kind] {
		return errPlan
	}
	ok, err := ReserveCredit(ctx, r.a.db, r.day, r.a.cfg.DailyCredits)
	if err != nil {
		return err
	}
	if !ok {
		r.stopped = errBudget
		return errBudget
	}
	u := r.a.base + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	r.b.Requests++
	res, err := r.a.get.Get(ctx, u, http.Header{"X-API-Key": {r.a.cfg.APIKey}, "Accept": {"application/json"}})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.note(kind, "request failed")
		return errEndpointFailed
	}
	switch {
	case res.Status == http.StatusOK:
		if err := json.Unmarshal(res.Body, out); err != nil {
			r.note(kind, "unexpected response shape")
			return errEndpointFailed
		}
		return nil
	case (res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden || res.Status == http.StatusPaymentRequired) &&
		strings.Contains(strings.ToLower(string(res.Body)), "plan"):
		r.plan[kind] = true
		return errPlan
	case res.Status == http.StatusUnauthorized:
		return ErrUnauthorized
	case res.Status == http.StatusNotFound && (kind == "title-sources" || kind == "details"):
		return errUnknownTitle
	case res.Status == http.StatusTooManyRequests:
		r.stopped = errRateLimited
		r.note(kind, "rate limited (HTTP 429)")
		return errRateLimited
	default:
		r.note(kind, "HTTP "+strconv.Itoa(res.Status))
		return errEndpointFailed
	}
}

// soft reports whether err only affects this call (the run continues).
func soft(err error) bool {
	return errors.Is(err, errPlan) || errors.Is(err, errBudget) || errors.Is(err, errRateLimited) ||
		errors.Is(err, errEndpointFailed) || errors.Is(err, errUnknownTitle)
}

type wmSource struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// loadSources fills the source-id -> platform map from the 7-day cache or
// /v1/sources; a list with no mapped platform marks the batch incomplete.
func (r *run) loadSources(ctx context.Context) error {
	if m, ok := loadSourceMap(ctx, r.a.db, r.a.now()); ok {
		r.sources = m
		return nil
	}
	var list []wmSource
	if err := r.call(ctx, "sources", "/v1/sources/", url.Values{"regions": {"IN"}}, &list); err != nil {
		if soft(err) {
			return nil
		}
		return err
	}
	m := map[int]string{}
	for _, s := range list {
		// Channels resold through another service (e.g. "Discovery+ (Via Amazon
		// Prime)", "AMC+ Amazon Channel") are not premieres on that service.
		if (s.Type != "sub" && s.Type != "free") || channelName.MatchString(s.Name) {
			continue
		}
		if slug, ok := sources.PlatformForName(s.Name); ok && releases.ValidPlatform(slug) {
			m[s.ID] = slug
		}
	}
	r.sources = m
	if len(m) == 0 {
		r.note("sources", "no mapped platforms")
		return nil
	}
	return saveSourceMap(ctx, r.a.db, m, r.a.now())
}

// platformSourceIDs groups mapped source ids by platform, in slug order.
func (r *run) platformSourceIDs() ([]string, map[string][]string) {
	by := map[string][]string{}
	for id, slug := range r.sources {
		by[slug] = append(by[slug], strconv.Itoa(id))
	}
	slugs := make([]string, 0, len(by))
	for s, ids := range by {
		sort.Strings(ids)
		slugs = append(slugs, s)
	}
	sort.Strings(slugs)
	return slugs, by
}

type listTitles struct {
	Titles []struct {
		ID       int    `json:"id"`
		Title    string `json:"title"`
		Type     string `json:"type"`
		TMDBID   int    `json:"tmdb_id"`
		TMDBType string `json:"tmdb_type"`
	} `json:"titles"`
	Page       int `json:"page"`
	TotalPages int `json:"total_pages"`
}

type titleDetails struct {
	ID               int      `json:"id"`
	Title            string   `json:"title"`
	Type             string   `json:"type"`
	ReleaseDate      string   `json:"release_date"`
	PlotOverview     string   `json:"plot_overview"`
	OriginalLanguage string   `json:"original_language"`
	GenreNames       []string `json:"genre_names"`
	TMDBID           int      `json:"tmdb_id"`
	TMDBType         string   `json:"tmdb_type"`
}

func ymd(d ist.Date) string { return strings.ReplaceAll(d.String(), "-", "") }

func titleKey(wmID, tmdbID int, tmdbType string) string {
	switch {
	case tmdbID > 0 && tmdbType == "movie":
		return fmt.Sprintf("tmdb:movie:%d", tmdbID)
	case tmdbID > 0 && tmdbType == "tv":
		return fmt.Sprintf("tmdb:tv:%d:s1", tmdbID) // list-titles dates are a series' first release
	}
	return fmt.Sprintf("wm:%d", wmID)
}

func isSeries(t string) bool { return strings.HasPrefix(t, "tv_") }

// discover lists titles per platform whose release date falls in the window.
func (r *run) discover(ctx context.Context, w sources.Window, in Input) error {
	slugs, ids := r.platformSourceIDs()
	lookups := 0
	for _, slug := range slugs {
		for page := 1; page <= maxPagesPerPlatform; page++ {
			var lt listTitles
			err := r.call(ctx, "list-titles", "/v1/list-titles/", url.Values{
				"source_ids": {strings.Join(ids[slug], ",")}, "regions": {"IN"},
				"release_date_start": {ymd(w.From)}, "release_date_end": {ymd(w.To)},
				"sort_by": {"release_date_asc"}, "page": {strconv.Itoa(page)},
			}, &lt)
			if err != nil {
				if soft(err) {
					break
				}
				return err
			}
			for _, t := range lt.Titles {
				key := titleKey(t.ID, t.TMDBID, t.TMDBType)
				if known, ok := in.Known[key]; ok {
					r.addRelease(key, slug, known.ReleaseAt, known.Precision)
					continue
				}
				if lookups >= maxDetailLookups {
					r.note("details", "lookup cap reached")
					continue
				}
				lookups++
				if err := r.details(ctx, t.ID, key, slug, w); err != nil && !soft(err) {
					return err
				}
			}
			if page >= lt.TotalPages {
				break
			}
			if page == maxPagesPerPlatform {
				r.note("list-titles", "page cap reached for "+slug)
			}
		}
	}
	return nil
}

// details fetches one title's date and metadata (1 credit).
func (r *run) details(ctx context.Context, wmID int, key, slug string, w sources.Window) error {
	var d titleDetails
	if err := r.call(ctx, "details", fmt.Sprintf("/v1/title/%d/details/", wmID), url.Values{"regions": {"IN"}}, &d); err != nil {
		return err
	}
	if len(d.ReleaseDate) < 10 {
		return nil
	}
	day, err := ist.ParseDate(d.ReleaseDate[:10])
	if err != nil || !w.Contains(day.Start()) {
		return nil
	}
	if !r.titles[key] {
		r.titles[key] = true
		typ, season := "movie", 0
		if isSeries(d.Type) {
			typ, season = "series", 1
		}
		langs := []string{}
		if releases.ValidLanguage(d.OriginalLanguage) {
			langs = append(langs, d.OriginalLanguage)
		}
		r.b.Titles = append(r.b.Titles, sources.TitleRecord{
			Key: key, TMDBID: d.TMDBID, TMDBType: d.TMDBType, Name: strings.TrimSpace(d.Title), Type: typ, Season: season,
			Languages: langs, Genres: mapGenreNames(d.GenreNames), Synopsis: strings.TrimSpace(d.PlotOverview),
		})
	}
	r.addRelease(key, slug, day.Start(), sources.PrecisionDay)
	return nil
}

func (r *run) addRelease(key, slug string, at time.Time, precision string) {
	if r.releases[key+"|"+slug] {
		return
	}
	r.releases[key+"|"+slug] = true
	var p *time.Time
	if precision != sources.PrecisionTBA {
		t := at
		p = &t
	}
	r.b.Releases = append(r.b.Releases, sources.ReleaseRecord{
		TitleKey: key, ExternalID: key, Platform: slug, ReleaseAt: p, Precision: precision,
	})
}

type titleSource struct {
	SourceID int    `json:"source_id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Region   string `json:"region"`
}

// resolve finds platforms for TMDB candidates (1 credit each).
func (r *run) resolve(ctx context.Context, cands []sources.Candidate) error {
	for _, c := range cands {
		if c.TMDBID <= 0 || (c.TMDBType != "movie" && c.TMDBType != "tv") {
			continue
		}
		var list []titleSource
		err := r.call(ctx, "title-sources", fmt.Sprintf("/v1/title/%s-%d/sources/", c.TMDBType, c.TMDBID), url.Values{"regions": {"IN"}}, &list)
		if err != nil {
			if soft(err) {
				if r.stopped != nil || r.plan["title-sources"] {
					return nil
				}
				continue
			}
			return err
		}
		for _, s := range list {
			if s.Region != "" && s.Region != "IN" || (s.Type != "sub" && s.Type != "free") {
				continue
			}
			slug, ok := r.sources[s.SourceID]
			if !ok {
				slug, ok = sources.PlatformForName(s.Name)
			}
			if ok {
				r.addRelease(c.TitleKey, slug, c.ReleaseAt, c.Precision)
			}
		}
	}
	return nil
}

type paidList struct {
	Releases []struct {
		ID                int    `json:"id"`
		Title             string `json:"title"`
		Type              string `json:"type"`
		TMDBID            int    `json:"tmdb_id"`
		TMDBType          string `json:"tmdb_type"`
		SourceID          int    `json:"source_id"`
		SourceReleaseDate string `json:"source_release_date"`
	} `json:"releases"`
}

// paidReleases uses /v1/releases, available only on paid plans (WATCHMODE_PAID=1).
func (r *run) paidReleases(ctx context.Context, w sources.Window) error {
	var pl paidList
	err := r.call(ctx, "releases", "/v1/releases/", url.Values{
		"regions": {"IN"}, "start_date": {ymd(w.From)}, "end_date": {ymd(w.To)}, "limit": {"500"},
	}, &pl)
	if err != nil {
		if soft(err) {
			return nil
		}
		return err
	}
	for _, rel := range pl.Releases {
		slug, ok := r.sources[rel.SourceID]
		if !ok || len(rel.SourceReleaseDate) < 10 {
			continue
		}
		day, err := ist.ParseDate(rel.SourceReleaseDate[:10])
		if err != nil || !w.Contains(day.Start()) {
			continue
		}
		key := titleKey(rel.ID, rel.TMDBID, rel.TMDBType)
		if !r.titles[key] {
			r.titles[key] = true
			typ, season := "movie", 0
			if isSeries(rel.Type) {
				typ, season = "series", 1
			}
			r.b.Titles = append(r.b.Titles, sources.TitleRecord{
				Key: key, TMDBID: rel.TMDBID, TMDBType: rel.TMDBType, Name: strings.TrimSpace(rel.Title), Type: typ, Season: season,
			})
		}
		r.addRelease(key, slug, day.Start(), sources.PrecisionDay)
	}
	return nil
}

var genreNames = map[string]string{
	"action": "action", "adventure": "adventure", "animation": "animation", "biography": "biography",
	"comedy": "comedy", "crime": "crime", "documentary": "documentary", "drama": "drama", "family": "family",
	"fantasy": "fantasy", "history": "history", "horror": "horror", "kids": "kids", "music": "music",
	"musical": "music", "mystery": "mystery", "reality": "reality", "romance": "romance",
	"science fiction": "sci-fi", "sci-fi & fantasy": "sci-fi", "sports": "sport", "sport": "sport",
	"thriller": "thriller", "war": "war", "western": "western",
}

func mapGenreNames(names []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, n := range names {
		if g, ok := genreNames[strings.ToLower(strings.TrimSpace(n))]; ok && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	sort.Strings(out)
	return out
}
