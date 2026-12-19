package releases

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/linkhosts"
)

// Release is one platform availability of a title.
type Release struct {
	Platform      string  `json:"platform"`
	ReleaseDate   *string `json:"release_date"`
	DatePrecision string  `json:"date_precision"`
	Status        string  `json:"status"`
	Source        string  `json:"source"`
}

// TitleSummary is a list item.
type TitleSummary struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	Season         *int64    `json:"season"`
	Languages      []string  `json:"languages"`
	Genres         []string  `json:"genres"`
	PosterURL      *string   `json:"poster_url"`
	BackdropURL    *string   `json:"backdrop_url"`
	Popularity     float64   `json:"popularity"`
	MetadataSource string    `json:"metadata_source"`
	Releases       []Release `json:"releases"`
}

// ListResult is the list endpoint body.
type ListResult struct {
	Items       []TitleSummary `json:"items"`
	Page        int            `json:"page"`
	PageSize    int            `json:"page_size"`
	Total       int            `json:"total"`
	LastUpdated *time.Time     `json:"last_updated"`
}

// ReleaseDetail adds every contributing source to a release.
type ReleaseDetail struct {
	Release
	Sources      []string `json:"sources"`
	ReferenceURL *string  `json:"reference_url"`
}

// TitleDetail is the detail endpoint body.
type TitleDetail struct {
	ID             int64           `json:"id"`
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	Season         *int64          `json:"season"`
	Languages      []string        `json:"languages"`
	Genres         []string        `json:"genres"`
	Synopsis       string          `json:"synopsis"`
	Cast           []string        `json:"cast"`
	PosterURL      *string         `json:"poster_url"`
	BackdropURL    *string         `json:"backdrop_url"`
	TrailerURL     *string         `json:"trailer_url"`
	Popularity     float64         `json:"popularity"`
	MetadataSource string          `json:"metadata_source"`
	Releases       []ReleaseDetail `json:"releases"`
	LastUpdated    *time.Time      `json:"last_updated"`
}

// Suggestion is one search suggestion.
type Suggestion struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Season *int64 `json:"season"`
	Type   string `json:"type"`
}

// ErrNotFound is returned when a title does not exist.
var ErrNotFound = errors.New("not found")

// MaxSuggestions caps the suggestion list.
const MaxSuggestions = 8

type sqlArgs struct {
	conds []string
	args  []any
}

func (s *sqlArgs) add(cond string, args ...any) {
	s.conds = append(s.conds, cond)
	s.args = append(s.args, args...)
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func anys(xs []string) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

const (
	statusNotIndexed = "+r.status = 'upcoming'"
	statusIndexed    = "r.status = 'upcoming'"
)

// indexableStatus lets a query walk releases_status_sort (status, sort_key) in order.
func indexableStatus(conds []string) []string {
	out := append([]string{}, conds...)
	for i, c := range out {
		if c == statusNotIndexed {
			out[i] = statusIndexed
		}
	}
	return out
}

// releaseConds filters releases (alias r) for a list query.
func releaseConds(q Query, todayStart time.Time) sqlArgs {
	var s sqlArgs
	// status is 'upcoming' or 'stale' (CHECK in migration 001). The unary + keeps
	// this term from steering COUNT/EXISTS onto the status index; the date-ordered
	// stream swaps in the indexable form (see indexableStatus).
	s.add(statusNotIndexed)
	if q.From != nil {
		start, end := ist.Window(*q.From, *q.To)
		s.add("r.date_precision = 'day' AND r.release_at >= ? AND r.release_at < ?", ist.FormatUTC(start), ist.FormatUTC(end))
	} else {
		s.add("(r.date_precision <> 'day' OR r.release_at >= ?)", ist.FormatUTC(todayStart))
	}
	if len(q.Platforms) > 0 {
		s.add("r.platform IN ("+placeholders(len(q.Platforms))+")", anys(q.Platforms)...)
	}
	if len(q.TitleIDs) > 0 {
		ids := make([]any, len(q.TitleIDs))
		for i, id := range q.TitleIDs {
			ids[i] = id
		}
		s.add("r.title_id IN ("+placeholders(len(ids))+")", ids...)
	}
	return s
}

// titleConds filters titles (alias t); ok is false when nothing can match.
func titleConds(q Query) (s sqlArgs, ok bool) {
	if len(q.Types) > 0 {
		s.add("t.type IN ("+placeholders(len(q.Types))+")", anys(q.Types)...)
	}
	if len(q.Genres) > 0 {
		s.add("t.id IN (SELECT g.title_id FROM title_genres g WHERE g.genre IN ("+placeholders(len(q.Genres))+"))", anys(q.Genres)...)
	}
	if len(q.Languages) > 0 {
		s.add("t.id IN (SELECT l.title_id FROM title_languages l WHERE l.lang IN ("+placeholders(len(q.Languages))+"))", anys(q.Languages)...)
	}
	if q.Q != "" {
		mode, term, _ := searchTerm(q.Q)
		switch mode {
		case searchNone:
			return s, false
		case searchContains:
			s.add("instr(t.name_norm, ?) > 0", term)
		case searchFTS:
			s.add("t.id IN (SELECT rowid FROM titles_fts WHERE titles_fts MATCH ?)", term)
		}
	}
	return s, true
}

// pageIDs returns the title ids for one page in the requested order. Date
// sorts stream releases in sort_key order and keep each title's first row
// (its earliest release for date_asc, latest for date_desc), stopping once the
// page is full; title sorts walk the titles index with an EXISTS filter.
// Ties always break by popularity (descending), then title id.
func pageIDs(ctx context.Context, r *sql.DB, q Query, rc, tc sqlArgs) ([]int64, error) {
	offset, limit := (q.Page-1)*q.PageSize, q.PageSize
	var ids []int64
	switch q.Sort {
	case "date_asc", "date_desc":
		dir := "ASC"
		if q.Sort == "date_desc" {
			dir = "DESC"
		}
		where := strings.Join(append(indexableStatus(rc.conds), tc.conds...), " AND ")
		// Fixed SQL fragments only; every value is a bound parameter.
		stream := "SELECT r.title_id FROM releases r JOIN titles t ON t.id = r.title_id WHERE " + // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
			where + " ORDER BY r.sort_key " + dir + ", t.popularity DESC, t.id ASC"
		rows, err := r.QueryContext(ctx, stream, append(append([]any{}, rc.args...), tc.args...)...)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		seen := map[int64]bool{}
		for rows.Next() && len(ids) < limit {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			if offset > 0 {
				offset--
				continue
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	default:
		order := "t.popularity DESC, t.id ASC"
		if q.Sort == "title_asc" {
			order = "t.name_norm ASC, t.season ASC, t.id ASC"
		}
		where := "EXISTS (SELECT 1 FROM releases r WHERE r.title_id = t.id AND " + strings.Join(rc.conds, " AND ") + ")"
		if len(tc.conds) > 0 {
			where += " AND " + strings.Join(tc.conds, " AND ")
		}
		args := append(append(append([]any{}, rc.args...), tc.args...), limit, offset)
		byTitle := "SELECT t.id FROM titles t WHERE " + where + " ORDER BY " + order + " LIMIT ? OFFSET ?" // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
		rows, err := r.QueryContext(ctx, byTitle, args...)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	}
}

// List returns one page of titles matching q, each with its matching releases.
func List(ctx context.Context, r *sql.DB, q Query, now time.Time) (ListResult, error) {
	res := ListResult{Items: []TitleSummary{}, Page: q.Page, PageSize: q.PageSize}
	last, err := db.LastSyncAt(ctx, r)
	if err != nil {
		return res, err
	}
	res.LastUpdated = last

	todayStart := ist.Today(now).Start()
	rc := releaseConds(q, todayStart)
	tc, ok := titleConds(q)
	if !ok || (q.TitleIDs != nil && len(q.TitleIDs) == 0) {
		return res, nil
	}
	from := "FROM releases r "
	if len(tc.conds) > 0 {
		from += "JOIN titles t ON t.id = r.title_id "
	}
	where := strings.Join(append(append([]string{}, rc.conds...), tc.conds...), " AND ")
	if err := r.QueryRowContext(ctx, "SELECT COUNT(DISTINCT r.title_id) "+from+"WHERE "+where,
		append(append([]any{}, rc.args...), tc.args...)...).Scan(&res.Total); err != nil {
		return res, err
	}
	if res.Total == 0 || (q.Page-1)*q.PageSize >= res.Total {
		return res, nil
	}
	pageIDList, err := pageIDs(ctx, r, q, rc, tc)
	if err != nil || len(pageIDList) == 0 {
		return res, err
	}
	index := map[int64]int{}
	ids := make([]any, len(pageIDList))
	for i, id := range pageIDList {
		index[id] = i
		ids[i] = id
	}
	res.Items = make([]TitleSummary, len(pageIDList))
	if err := loadTitles(ctx, r, ids, func(it TitleSummary) { res.Items[index[it.ID]] = it }); err != nil {
		return res, err
	}

	if err := loadFacets(ctx, r, ids, func(id int64, genre, lang string) {
		it := &res.Items[index[id]]
		if genre != "" {
			it.Genres = append(it.Genres, genre)
		} else {
			it.Languages = append(it.Languages, lang)
		}
	}); err != nil {
		return res, err
	}

	relSQL := "SELECT r.title_id, r.platform, r.release_at, r.date_precision, r.status, r.source FROM releases r WHERE r.title_id IN (" + // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
		placeholders(len(ids)) + ") AND " + strings.Join(rc.conds, " AND ") + " ORDER BY r.sort_key, r.platform"
	rrows, err := r.QueryContext(ctx, relSQL, append(append([]any{}, ids...), rc.args...)...)
	if err != nil {
		return res, err
	}
	defer func() { _ = rrows.Close() }()
	for rrows.Next() {
		var id int64
		var rel Release
		var status string
		if err := rrows.Scan(&id, &rel.Platform, &rel.ReleaseDate, &rel.DatePrecision, &status, &rel.Source); err != nil {
			return res, err
		}
		rel.Status = DeriveStatus(status, rel.DatePrecision, rel.ReleaseDate, todayStart)
		it := &res.Items[index[id]]
		it.Releases = append(it.Releases, rel)
	}
	return res, rrows.Err()
}

// loadTitles loads summary columns for ids, in any order. A title without a poster
// uses its backdrop as the card image, so cards show art rather than the placeholder.
func loadTitles(ctx context.Context, r *sql.DB, ids []any, fn func(TitleSummary)) error {
	q := "SELECT t.id, t.name, t.type, t.season, COALESCE(t.poster_url, t.backdrop_url), t.backdrop_url, t.popularity, t.metadata_source " + // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
		"FROM titles t WHERE t.id IN (" + placeholders(len(ids)) + ")"
	rows, err := r.QueryContext(ctx, q, ids...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var it TitleSummary
		if err := rows.Scan(&it.ID, &it.Name, &it.Type, &it.Season, &it.PosterURL, &it.BackdropURL, &it.Popularity, &it.MetadataSource); err != nil {
			return err
		}
		it.PosterURL = SafeURL(URLImage, it.PosterURL)
		it.BackdropURL = SafeURL(URLImage, it.BackdropURL)
		it.Languages, it.Genres, it.Releases = []string{}, []string{}, []Release{}
		fn(it)
	}
	return rows.Err()
}

// loadFacets streams genres and languages for ids; exactly one of genre/lang is set per call.
func loadFacets(ctx context.Context, r *sql.DB, ids []any, fn func(id int64, genre, lang string)) error {
	if len(ids) == 0 {
		return nil
	}
	ph := placeholders(len(ids))
	q := "SELECT title_id, genre, '' FROM title_genres WHERE title_id IN (" + ph + ") " + // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
		"UNION ALL SELECT title_id, '', lang FROM title_languages WHERE title_id IN (" + ph + ") ORDER BY 1, 2, 3"
	rows, err := r.QueryContext(ctx, q, append(append([]any{}, ids...), ids...)...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var g, l string
		if err := rows.Scan(&id, &g, &l); err != nil {
			return err
		}
		fn(id, g, l)
	}
	return rows.Err()
}

// Suggest returns up to MaxSuggestions titles whose name contains the search
// text, best match first (exact, then prefix, then substring), then popularity.
func Suggest(ctx context.Context, r *sql.DB, raw string) ([]Suggestion, error) {
	out := []Suggestion{}
	mode, term, norm := searchTerm(raw)
	var match string
	switch mode {
	case searchNone:
		return out, nil
	case searchContains:
		match = "instr(t.name_norm, ?) > 0"
	case searchFTS:
		match = "t.id IN (SELECT rowid FROM titles_fts WHERE titles_fts MATCH ?)"
	}
	q := "SELECT t.id, t.name, t.season, t.type FROM titles t WHERE " + match + // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
		" AND EXISTS (SELECT 1 FROM releases r WHERE r.title_id = t.id AND +r.status = 'upcoming')" +
		" ORDER BY CASE WHEN t.name_norm = ? THEN 0 WHEN substr(t.name_norm, 1, length(?)) = ? THEN 1 ELSE 2 END," +
		" t.popularity DESC, t.id ASC LIMIT ?"
	rows, err := r.QueryContext(ctx, q, term, norm, norm, norm, MaxSuggestions)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var s Suggestion
		if err := rows.Scan(&s.ID, &s.Name, &s.Season, &s.Type); err != nil {
			return out, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// sanitizeReferenceURL returns a trimmed allow-listed https reference URL, else nil.
func sanitizeReferenceURL(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if !linkhosts.Allowed(trimmed) {
		return nil
	}
	return &trimmed
}

// Get returns one title with all of its releases, including released and stale ones.
func Get(ctx context.Context, r *sql.DB, id int64, now time.Time) (TitleDetail, error) {
	var d TitleDetail
	var castJSON string
	err := r.QueryRowContext(ctx, `SELECT id, name, type, season, synopsis, cast_json, poster_url, backdrop_url,
		trailer_url, popularity, metadata_source FROM titles WHERE id = ?`, id).Scan(
		&d.ID, &d.Name, &d.Type, &d.Season, &d.Synopsis, &castJSON, &d.PosterURL, &d.BackdropURL,
		&d.TrailerURL, &d.Popularity, &d.MetadataSource)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.Cast = []string{}
	if err := json.Unmarshal([]byte(castJSON), &d.Cast); err != nil || d.Cast == nil {
		d.Cast = []string{}
	}
	d.PosterURL = SafeURL(URLImage, d.PosterURL)
	d.BackdropURL = SafeURL(URLImage, d.BackdropURL)
	d.TrailerURL = SafeURL(URLTrailer, d.TrailerURL)
	d.Languages, d.Genres, d.Releases = []string{}, []string{}, []ReleaseDetail{}
	if err := loadFacets(ctx, r, []any{id}, func(_ int64, g, l string) {
		if g != "" {
			d.Genres = append(d.Genres, g)
		} else {
			d.Languages = append(d.Languages, l)
		}
	}); err != nil {
		return d, err
	}
	if d.LastUpdated, err = db.LastSyncAt(ctx, r); err != nil {
		return d, err
	}
	todayStart := ist.Today(now).Start()
	rows, err := r.QueryContext(ctx, `SELECT r.platform, r.release_at, r.date_precision, r.status, r.source,
		COALESCE((SELECT group_concat(source, ',') FROM (SELECT DISTINCT s.source FROM release_sources s
		          WHERE s.release_id = r.id ORDER BY s.source)), ''),
		(SELECT s.reference_url FROM release_sources s WHERE s.release_id = r.id
		 AND r.source = 'ours' AND s.source = r.source AND s.release_at IS r.release_at
		 AND s.date_precision = r.date_precision ORDER BY s.stale, s.external_id LIMIT 1)
		FROM releases r WHERE r.title_id = ? ORDER BY r.sort_key, r.platform`, id)
	if err != nil {
		return d, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var rd ReleaseDetail
		var status, sources string
		if err := rows.Scan(&rd.Platform, &rd.ReleaseDate, &rd.DatePrecision, &status, &rd.Source, &sources, &rd.ReferenceURL); err != nil {
			return d, err
		}
		rd.Status = DeriveStatus(status, rd.DatePrecision, rd.ReleaseDate, todayStart)
		rd.ReferenceURL = sanitizeReferenceURL(rd.ReferenceURL)
		rd.Sources = []string{}
		if sources != "" {
			rd.Sources = strings.Split(sources, ",")
		}
		d.Releases = append(d.Releases, rd)
	}
	return d, rows.Err()
}

// Summaries loads list summaries with every release (upcoming, released and
// stale) for ids, keyed by title id; unknown ids are absent.
func Summaries(ctx context.Context, r *sql.DB, ids []int64, now time.Time) (map[int64]TitleSummary, error) {
	out := map[int64]TitleSummary{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	if err := loadTitles(ctx, r, args, func(it TitleSummary) { out[it.ID] = it }); err != nil {
		return nil, err
	}
	if err := loadFacets(ctx, r, args, func(id int64, genre, lang string) {
		it := out[id]
		if genre != "" {
			it.Genres = append(it.Genres, genre)
		} else {
			it.Languages = append(it.Languages, lang)
		}
		out[id] = it
	}); err != nil {
		return nil, err
	}
	todayStart := ist.Today(now).Start()
	rows, err := r.QueryContext(ctx, "SELECT title_id, platform, release_at, date_precision, status, source FROM releases WHERE title_id IN ("+ // #nosec G202 -- placeholders only; ids are bound parameters
		placeholders(len(args))+") ORDER BY sort_key, platform", args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var rel Release
		var status string
		if err := rows.Scan(&id, &rel.Platform, &rel.ReleaseDate, &rel.DatePrecision, &status, &rel.Source); err != nil {
			return nil, err
		}
		rel.Status = DeriveStatus(status, rel.DatePrecision, rel.ReleaseDate, todayStart)
		it := out[id]
		it.Releases = append(it.Releases, rel)
		out[id] = it
	}
	return out, rows.Err()
}
