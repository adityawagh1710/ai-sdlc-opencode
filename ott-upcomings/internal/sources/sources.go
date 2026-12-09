// Package sources defines the normalised records every release source
// (tmdb, watchmode, ours) produces, so the sync can merge them uniformly.
package sources

import (
	"context"
	"time"

	"ott-tracker/internal/ist"
)

// Source names, also the values of release_sources.source.
const (
	TMDB      = "tmdb"
	Watchmode = "watchmode"
	Ours      = "ours"
)

// Date precisions, matching the catalog schema.
const (
	PrecisionDay   = "day"
	PrecisionMonth = "month"
	PrecisionTBA   = "tba"
)

// Window is the inclusive range of IST calendar days a sync imports.
type Window struct {
	From, To ist.Date
}

// SyncWindow returns [today-7, today+90] in IST, as specs/release-sync requires.
func SyncWindow(now time.Time) Window {
	today := ist.Today(now)
	return Window{From: today.AddDays(-7), To: today.AddDays(90)}
}

// Contains reports whether instant t falls on a day inside the window.
func (w Window) Contains(t time.Time) bool {
	d := ist.DateOf(t)
	return !d.Before(w.From) && !w.To.Before(d)
}

// ContainsMonth reports whether any day of the IST month starting at t overlaps the window.
func (w Window) ContainsMonth(monthStart time.Time) bool {
	first := ist.DateOf(monthStart)
	last := ist.DateOf(monthStart.In(ist.Location).AddDate(0, 1, 0)).AddDays(-1)
	return !last.Before(w.From) && !w.To.Before(first)
}

// TitleRecord is one title (a film or one season of a series) as a source sees it.
type TitleRecord struct {
	Key        string // title_key: tmdb:movie:<id>, tmdb:tv:<id>:s<n>, ours:<slug>
	TMDBID     int
	TMDBType   string // "movie" or "tv", when TMDBID is set
	Name       string
	Type       string // "movie" or "series"
	Season     int    // 0 for films
	Languages  []string
	Genres     []string
	Synopsis   string
	Popularity float64
}

// ReleaseRecord is one source's claim that a title is on a platform at a date.
type ReleaseRecord struct {
	TitleKey   string
	ExternalID string // the source's own id; with Platform it identifies the record
	Platform   string
	ReleaseAt  *time.Time // nil exactly when Precision is tba
	Precision  string
	Reference  string // reference URL, for ours
}

// Candidate is a TMDB title with a date but no platform, for Watchmode to resolve.
type Candidate struct {
	TitleKey  string
	TMDBID    int
	TMDBType  string
	ReleaseAt time.Time
	Precision string
}

// EnrichRef asks for TMDB metadata for one title; RefreshedAt is when it was last enriched.
type EnrichRef struct {
	TitleKey    string
	TMDBID      int
	TMDBType    string
	RefreshedAt *time.Time
}

// Metadata is a title's display metadata. URLs are https on allow-listed hosts, or empty.
type Metadata struct {
	TitleKey    string
	Synopsis    string
	Cast        []string
	PosterURL   string
	BackdropURL string
	TrailerURL  string
	Popularity  float64
}

// Skip is an entry a source rejected, reported in the run record.
type Skip struct {
	Entry  string `json:"entry"`
	Reason string `json:"reason"`
}

// Batch is everything one source returned for a run.
type Batch struct {
	Source     string
	Titles     []TitleRecord
	Releases   []ReleaseRecord
	Unresolved []Candidate
	Skipped    []Skip
	Unmapped   int
	Requests   int
	// OldCurated counts curated entries last reviewed more than 60 days ago.
	OldCurated int
	// Complete is true only when the source was fetched in full; only then may
	// its missing records be marked stale.
	Complete bool
	// Status is set when the source didn't run normally: not_configured,
	// plan_unsupported or budget_exhausted.
	Status string
}

// Source fetches one source's records for a window.
type Source interface {
	Name() string
	Fetch(ctx context.Context, w Window) (Batch, error)
}
