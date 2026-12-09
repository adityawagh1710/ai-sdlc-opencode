package tmdb

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"ott-tracker/internal/releases"
	"ott-tracker/internal/sources"
)

// MetadataMaxAge is how long enriched metadata stays fresh (specs/release-sync).
const MetadataMaxAge = 7 * 24 * time.Hour

const (
	posterBase   = "https://image.tmdb.org/t/p/w500"
	backdropBase = "https://image.tmdb.org/t/p/w1280"
	maxCast      = 10
)

var (
	imagePath  = regexp.MustCompile(`^/[A-Za-z0-9_-]+\.(jpg|jpeg|png|webp)$`)
	youTubeKey = regexp.MustCompile(`^[A-Za-z0-9_-]{6,20}$`)
)

type detailWithExtras struct {
	Overview     string  `json:"overview"`
	Popularity   float64 `json:"popularity"`
	PosterPath   string  `json:"poster_path"`
	BackdropPath string  `json:"backdrop_path"`
	Credits      struct {
		Cast []struct {
			Name  string `json:"name"`
			Order int    `json:"order"`
		} `json:"cast"`
	} `json:"credits"`
	Videos struct {
		Results []struct {
			Key      string `json:"key"`
			Site     string `json:"site"`
			Type     string `json:"type"`
			Official bool   `json:"official"`
		} `json:"results"`
	} `json:"videos"`
}

// NeedsEnrichment reports whether metadata last fetched at refreshedAt is missing or stale.
func NeedsEnrichment(refreshedAt *time.Time, now time.Time) bool {
	return refreshedAt == nil || now.Sub(*refreshedAt) > MetadataMaxAge
}

func imageURL(base, path string) string {
	if !imagePath.MatchString(path) {
		return ""
	}
	u := base + path
	if releases.SafeURL(releases.URLImage, &u) == nil {
		return ""
	}
	return u
}

func trailerURL(d *detailWithExtras) string {
	for _, v := range d.Videos.Results {
		if v.Site == "YouTube" && v.Type == "Trailer" && v.Official && youTubeKey.MatchString(v.Key) {
			u := "https://www.youtube.com/watch?v=" + v.Key
			if releases.SafeURL(releases.URLTrailer, &u) != nil {
				return u
			}
		}
	}
	return ""
}

// Enrich fetches metadata for refs that are new or older than MetadataMaxAge.
// Seasons of one show share a single request. Titles that fail are left out,
// so their old metadata stays; the second result counts requests made.
func (a *Adapter) Enrich(ctx context.Context, refs []sources.EnrichRef, now time.Time) ([]sources.Metadata, int, error) {
	type target struct {
		typ  string
		id   int
		keys []string
	}
	byShow := map[string]*target{}
	var order []string
	for _, r := range refs {
		if r.TMDBID <= 0 || (r.TMDBType != "movie" && r.TMDBType != "tv") || !NeedsEnrichment(r.RefreshedAt, now) {
			continue
		}
		k := r.TMDBType + ":" + strconv.Itoa(r.TMDBID)
		if byShow[k] == nil {
			byShow[k] = &target{typ: r.TMDBType, id: r.TMDBID}
			order = append(order, k)
		}
		byShow[k].keys = append(byShow[k].keys, r.TitleKey)
	}
	if !a.Configured() || len(order) == 0 {
		return nil, 0, nil
	}
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		out      []sources.Metadata
		requests int
	)
	for _, k := range order {
		tg := byShow[k]
		wg.Add(1)
		go func() {
			defer wg.Done()
			var d detailWithExtras
			n := 0
			err := a.getJSON(ctx, fmt.Sprintf("/3/%s/%d", tg.typ, tg.id), url.Values{"append_to_response": {"credits,videos"}}, &d, &n)
			mu.Lock()
			defer mu.Unlock()
			requests += n
			if err != nil {
				return
			}
			cast := make([]string, 0, maxCast)
			for _, c := range d.Credits.Cast {
				if name := strings.TrimSpace(c.Name); name != "" && len(cast) < maxCast {
					cast = append(cast, name)
				}
			}
			for _, key := range tg.keys {
				out = append(out, sources.Metadata{
					TitleKey: key, Synopsis: strings.TrimSpace(d.Overview), Cast: cast,
					PosterURL: imageURL(posterBase, d.PosterPath), BackdropURL: imageURL(backdropBase, d.BackdropPath),
					TrailerURL: trailerURL(&d), Popularity: d.Popularity,
				})
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, requests, err
	}
	return out, requests, nil
}
