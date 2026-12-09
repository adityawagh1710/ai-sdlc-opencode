// Package tmdb is the TMDB source: discovery of India digital film releases
// and OTT series seasons, with metadata. It authenticates with the v4 read
// token in the Authorization header only, never a URL parameter.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/outbound"
	"ott-tracker/internal/sources"
)

// Host and BaseURL are fixed; tests inject a server through the unexported field.
const (
	Host    = "api.themoviedb.org"
	BaseURL = "https://" + Host

	defaultMaxPages = 10
	ratePerSecond   = 20
	concurrency     = 4
	maxRetries      = 2
)

// ErrUnauthorized means the token was rejected; the run should not retry.
var ErrUnauthorized = errors.New("tmdb: token rejected")

// Getter is the subset of outbound.Client the adapter uses.
type Getter interface {
	Get(ctx context.Context, rawURL string, header http.Header) (*outbound.Response, error)
}

// Adapter fetches TMDB data for a sync window.
type Adapter struct {
	token    string
	base     string
	get      Getter
	pace     *sources.Pacer
	maxPages int
	sleep    func(context.Context, time.Duration) error
}

// New returns an adapter using the restricted outbound client.
func New(token string) *Adapter {
	return &Adapter{
		token: token, base: BaseURL, get: outbound.New(Host),
		pace: sources.NewPacer(ratePerSecond, concurrency), maxPages: defaultMaxPages, sleep: sleepCtx,
	}
}

// NewWithClient returns an adapter for another base URL and client; it is
// used only with outbound.TestOverride for end-to-end tests.
func NewWithClient(token, base string, get Getter) *Adapter {
	a := New(token)
	a.base, a.get = base, get
	return a
}

// Name implements sources.Source.
func (a *Adapter) Name() string { return sources.TMDB }

// Configured reports whether a token is set.
func (a *Adapter) Configured() bool { return a.token != "" }

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// getJSON GETs base+path?params into out, retrying 429 and 5xx a few times.
func (a *Adapter) getJSON(ctx context.Context, path string, params url.Values, out any, requests *int) error {
	u := a.base + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	header := http.Header{"Authorization": {"Bearer " + a.token}, "Accept": {"application/json"}}
	for attempt := 0; ; attempt++ {
		var res *outbound.Response
		err := a.pace.Do(ctx, func() error {
			var e error
			res, e = a.get.Get(ctx, u, header)
			return e
		})
		*requests++
		if err != nil {
			return err
		}
		switch {
		case res.Status == http.StatusOK:
			if err := json.Unmarshal(res.Body, out); err != nil {
				return fmt.Errorf("tmdb: %s: invalid JSON", path)
			}
			return nil
		case res.Status == http.StatusUnauthorized:
			return ErrUnauthorized
		case (res.Status == http.StatusTooManyRequests || res.Status >= 500) && attempt < maxRetries:
			wait := time.Second
			if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s > 0 && s <= 10 {
				wait = time.Duration(s) * time.Second
			}
			if err := a.sleep(ctx, wait); err != nil {
				return err
			}
		default:
			return fmt.Errorf("tmdb: %s: HTTP %d", path, res.Status)
		}
	}
}

// --- response shapes ---

type discoverPage struct {
	Page       int `json:"page"`
	TotalPages int `json:"total_pages"`
	Results    []struct {
		ID int `json:"id"`
	} `json:"results"`
}

type releaseDate struct {
	ReleaseDate string `json:"release_date"`
	Type        int    `json:"type"`
	Note        string `json:"note"`
}

type movieDetail struct {
	ID               int     `json:"id"`
	Title            string  `json:"title"`
	OriginalLanguage string  `json:"original_language"`
	Overview         string  `json:"overview"`
	Popularity       float64 `json:"popularity"`
	Genres           []struct {
		ID int `json:"id"`
	} `json:"genres"`
	SpokenLanguages []struct {
		ISO string `json:"iso_639_1"`
	} `json:"spoken_languages"`
	ReleaseDates struct {
		Results []struct {
			Country string        `json:"iso_3166_1"`
			Dates   []releaseDate `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
	WatchProviders struct {
		Results map[string]struct {
			Flatrate []struct {
				ProviderID int `json:"provider_id"`
			} `json:"flatrate"`
		} `json:"results"`
	} `json:"watch/providers"`
}

type tvDetail struct {
	ID               int      `json:"id"`
	Name             string   `json:"name"`
	OriginalLanguage string   `json:"original_language"`
	Languages        []string `json:"languages"`
	Overview         string   `json:"overview"`
	Popularity       float64  `json:"popularity"`
	Genres           []struct {
		ID int `json:"id"`
	} `json:"genres"`
	Networks []struct {
		ID int `json:"id"`
	} `json:"networks"`
	Seasons []struct {
		AirDate      string `json:"air_date"`
		SeasonNumber int    `json:"season_number"`
		Overview     string `json:"overview"`
	} `json:"seasons"`
}

// Fetch implements sources.Source.
func (a *Adapter) Fetch(ctx context.Context, w sources.Window) (sources.Batch, error) {
	b := sources.Batch{Source: sources.TMDB, Complete: true}
	if !a.Configured() {
		b.Complete = false
		b.Status = "not_configured"
		return b, nil
	}
	var mu sync.Mutex
	movieIDs, movieDone, err := a.discover(ctx, "/3/discover/movie", url.Values{
		"region":            {"IN"},
		"with_release_type": {"4|6"},
		"release_date.gte":  {w.From.String()},
		"release_date.lte":  {w.To.String()},
		"sort_by":           {"popularity.desc"},
	}, &b.Requests)
	if err != nil {
		return b, err
	}
	networks := make([]string, 0)
	for _, id := range NetworkIDs() {
		networks = append(networks, strconv.Itoa(id))
	}
	tvIDs, tvDone, err := a.discover(ctx, "/3/discover/tv", url.Values{
		"with_networks": {strings.Join(networks, "|")},
		"air_date.gte":  {w.From.String()},
		"air_date.lte":  {w.To.String()},
		"sort_by":       {"popularity.desc"},
	}, &b.Requests)
	if err != nil {
		return b, err
	}
	b.Complete = movieDone && tvDone

	var wg sync.WaitGroup
	failed := false
	run := func(fn func(*sources.Batch, *int) error) {
		defer wg.Done()
		var local sources.Batch
		requests := 0
		err := fn(&local, &requests)
		mu.Lock()
		defer mu.Unlock()
		b.Requests += requests
		if err != nil {
			failed = true
			return
		}
		b.Titles = append(b.Titles, local.Titles...)
		b.Releases = append(b.Releases, local.Releases...)
		b.Unresolved = append(b.Unresolved, local.Unresolved...)
	}
	for _, id := range movieIDs {
		wg.Add(1)
		go run(func(lb *sources.Batch, n *int) error { return a.movie(ctx, id, w, lb, n) })
	}
	for _, id := range tvIDs {
		wg.Add(1)
		go run(func(lb *sources.Batch, n *int) error { return a.series(ctx, id, w, lb, n) })
	}
	wg.Wait()
	if ctx.Err() != nil {
		return b, ctx.Err()
	}
	if failed {
		b.Complete = false
	}
	b.Unmapped = len(b.Unresolved)
	sortBatch(&b)
	return b, nil
}

// discover pages through a discover endpoint; done is false when pages were left unfetched.
func (a *Adapter) discover(ctx context.Context, path string, params url.Values, requests *int) (ids []int, done bool, err error) {
	seen := map[int]bool{}
	for page := 1; ; page++ {
		params.Set("page", strconv.Itoa(page))
		var p discoverPage
		if err := a.getJSON(ctx, path, params, &p, requests); err != nil {
			return nil, false, err
		}
		for _, r := range p.Results {
			if !seen[r.ID] {
				seen[r.ID] = true
				ids = append(ids, r.ID)
			}
		}
		if page >= p.TotalPages {
			return ids, true, nil
		}
		if page >= a.maxPages {
			return ids, false, nil
		}
	}
}

var monthNote = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+(\d{4})\b`)

var monthIndex = map[string]time.Month{
	"jan": time.January, "feb": time.February, "mar": time.March, "apr": time.April,
	"may": time.May, "jun": time.June, "jul": time.July, "aug": time.August,
	"sep": time.September, "sept": time.September, "oct": time.October, "nov": time.November, "dec": time.December,
}

// parseDay turns TMDB's "2026-12-19T00:00:00.000Z" (or "2026-12-19") into
// 00:00 IST of that calendar day.
func parseDay(s string) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	d, err := ist.ParseDate(s[:10])
	if err != nil {
		return time.Time{}, false
	}
	return d.Start(), true
}

// noteMonth returns the IST month start when a note gives only a month, e.g. "Netflix, January 2027".
func noteMonth(note string) (time.Time, bool) {
	m := monthNote.FindStringSubmatch(note)
	if m == nil {
		return time.Time{}, false
	}
	year, err := strconv.Atoi(m[2])
	if err != nil || year < 2000 || year > 2200 {
		return time.Time{}, false
	}
	return time.Date(year, monthIndex[strings.ToLower(m[1])], 1, 0, 0, 0, 0, ist.Location).UTC(), true
}

type dated struct {
	at        time.Time
	precision string
}

func (d dated) earlier(o dated) bool {
	return d.at.Before(o.at)
}

func (a *Adapter) movie(ctx context.Context, id int, w sources.Window, b *sources.Batch, requests *int) error {
	var m movieDetail
	if err := a.getJSON(ctx, "/3/movie/"+strconv.Itoa(id), url.Values{"append_to_response": {"release_dates,watch/providers"}}, &m, requests); err != nil {
		return err
	}
	key := fmt.Sprintf("tmdb:movie:%d", m.ID)
	byPlatform := map[string]dated{}
	var earliest *dated
	for _, c := range m.ReleaseDates.Results {
		if c.Country != "IN" {
			continue
		}
		for _, rd := range c.Dates {
			if rd.Type != 4 && rd.Type != 6 {
				continue
			}
			at, ok := parseDay(rd.ReleaseDate)
			if !ok {
				continue
			}
			d := dated{at: at, precision: sources.PrecisionDay}
			if ms, ok := noteMonth(rd.Note); ok {
				d = dated{at: ms, precision: sources.PrecisionMonth}
			}
			if (d.precision == sources.PrecisionDay && !w.Contains(d.at)) ||
				(d.precision == sources.PrecisionMonth && !w.ContainsMonth(d.at)) {
				continue
			}
			if earliest == nil || d.earlier(*earliest) {
				e := d
				earliest = &e
			}
			if slug, ok := PlatformForNote(rd.Note); ok {
				if cur, seen := byPlatform[slug]; !seen || d.earlier(cur) {
					byPlatform[slug] = d
				}
			}
		}
	}
	if earliest == nil {
		return nil // no IN digital release in the window
	}
	if len(byPlatform) == 0 {
		for _, p := range m.WatchProviders.Results["IN"].Flatrate {
			if slug, ok := PlatformForProvider(p.ProviderID); ok {
				byPlatform[slug] = *earliest
			}
		}
	}
	genreIDs := make([]int, 0, len(m.Genres))
	for _, g := range m.Genres {
		genreIDs = append(genreIDs, g.ID)
	}
	spoken := make([]string, 0, len(m.SpokenLanguages))
	for _, l := range m.SpokenLanguages {
		spoken = append(spoken, l.ISO)
	}
	b.Titles = append(b.Titles, sources.TitleRecord{
		Key: key, TMDBID: m.ID, TMDBType: "movie", Name: strings.TrimSpace(m.Title), Type: "movie",
		Languages: mapLanguages(m.OriginalLanguage, spoken), Genres: mapGenres(genreIDs),
		Synopsis: strings.TrimSpace(m.Overview), Popularity: m.Popularity,
	})
	if len(byPlatform) == 0 {
		b.Unresolved = append(b.Unresolved, sources.Candidate{
			TitleKey: key, TMDBID: m.ID, TMDBType: "movie", ReleaseAt: earliest.at, Precision: earliest.precision,
		})
		return nil
	}
	for slug, d := range byPlatform {
		at := d.at
		b.Releases = append(b.Releases, sources.ReleaseRecord{
			TitleKey: key, ExternalID: fmt.Sprintf("movie:%d", m.ID), Platform: slug, ReleaseAt: &at, Precision: d.precision,
		})
	}
	return nil
}

func (a *Adapter) series(ctx context.Context, id int, w sources.Window, b *sources.Batch, requests *int) error {
	var s tvDetail
	if err := a.getJSON(ctx, "/3/tv/"+strconv.Itoa(id), nil, &s, requests); err != nil {
		return err
	}
	var platforms []string
	seen := map[string]bool{}
	for _, n := range s.Networks {
		if slug, ok := PlatformForNetwork(n.ID); ok && !seen[slug] {
			seen[slug] = true
			platforms = append(platforms, slug)
		}
	}
	genreIDs := make([]int, 0, len(s.Genres))
	for _, g := range s.Genres {
		genreIDs = append(genreIDs, g.ID)
	}
	for _, season := range s.Seasons {
		if season.SeasonNumber < 1 {
			continue // specials
		}
		at, ok := parseDay(season.AirDate)
		if !ok || !w.Contains(at) {
			continue
		}
		key := fmt.Sprintf("tmdb:tv:%d:s%d", s.ID, season.SeasonNumber)
		synopsis := strings.TrimSpace(season.Overview)
		if synopsis == "" {
			synopsis = strings.TrimSpace(s.Overview)
		}
		b.Titles = append(b.Titles, sources.TitleRecord{
			Key: key, TMDBID: s.ID, TMDBType: "tv", Name: strings.TrimSpace(s.Name), Type: "series", Season: season.SeasonNumber,
			Languages: mapLanguages(s.OriginalLanguage, s.Languages), Genres: mapGenres(genreIDs),
			Synopsis: synopsis, Popularity: s.Popularity,
		})
		if len(platforms) == 0 {
			b.Unresolved = append(b.Unresolved, sources.Candidate{
				TitleKey: key, TMDBID: s.ID, TMDBType: "tv", ReleaseAt: at, Precision: sources.PrecisionDay,
			})
			continue
		}
		for _, slug := range platforms {
			t := at
			b.Releases = append(b.Releases, sources.ReleaseRecord{
				TitleKey: key, ExternalID: fmt.Sprintf("tv:%d:s%d", s.ID, season.SeasonNumber), Platform: slug,
				ReleaseAt: &t, Precision: sources.PrecisionDay,
			})
		}
	}
	return nil
}

// sortBatch makes output independent of goroutine scheduling.
func sortBatch(b *sources.Batch) {
	sort.Slice(b.Titles, func(i, j int) bool { return b.Titles[i].Key < b.Titles[j].Key })
	sort.Slice(b.Releases, func(i, j int) bool {
		if b.Releases[i].TitleKey != b.Releases[j].TitleKey {
			return b.Releases[i].TitleKey < b.Releases[j].TitleKey
		}
		return b.Releases[i].Platform < b.Releases[j].Platform
	})
	sort.Slice(b.Unresolved, func(i, j int) bool { return b.Unresolved[i].TitleKey < b.Unresolved[j].TitleKey })
}
