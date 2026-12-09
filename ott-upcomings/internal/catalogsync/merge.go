// Package catalogsync runs the daily release sync: it takes batches from the
// sources, merges them into the catalog with source precedence and
// provenance, applies the stale/purge lifecycle, enriches metadata and records
// every run. Writes go through the single writer connection in short
// transactions, each bumping data_version when it changed anything.
package catalogsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
	"ott-tracker/internal/sources"
	"ott-tracker/internal/textnorm"
)

// Release dates: ours > tmdb > watchmode. Metadata: tmdb > watchmode > ours.
var (
	releaseRank = map[string]int{sources.Ours: 3, sources.TMDB: 2, sources.Watchmode: 1}
	metaRank    = map[string]int{sources.TMDB: 3, sources.Watchmode: 2, sources.Ours: 1}
)

// batchSize is the number of source records written per transaction.
const batchSize = 200

// Counts are catalog changes made by a run.
type Counts struct {
	Inserted      int `json:"inserted"`       // new titles and releases
	Updated       int `json:"updated"`        // changed titles and releases
	Staled        int `json:"staled"`         // releases that became stale
	SourceChanges int `json:"source_changes"` // new or changed per-source records
}

func (c *Counts) add(o Counts) {
	c.Inserted += o.Inserted
	c.Updated += o.Updated
	c.Staled += o.Staled
	c.SourceChanges += o.SourceChanges
}

// Changed reports whether the catalog visibly changed.
func (c Counts) Changed() bool {
	return c.Inserted+c.Updated+c.Staled+c.SourceChanges > 0
}

type taggedRelease struct {
	sources.ReleaseRecord
	source string
}

type groupKey struct{ title, platform string }

func ts(t time.Time) string { return ist.FormatUTC(t) }

func nullableTS(t *time.Time) any {
	if t == nil {
		return nil
	}
	return ts(*t)
}

// Apply merges batches into the catalog. Every record seen is stamped with
// runStart as last_seen_at, which the lifecycle uses to find missing records.
func Apply(ctx context.Context, w *sql.DB, batches []sources.Batch, runStart time.Time) (Counts, map[string]int64, error) {
	var total Counts
	titles := map[string]sources.TitleRecord{}
	titleSource := map[string]string{}
	groups := map[groupKey][]taggedRelease{}
	for _, b := range batches {
		for _, t := range b.Titles {
			if cur, ok := titleSource[t.Key]; !ok || metaRank[b.Source] > metaRank[cur] {
				titles[t.Key], titleSource[t.Key] = t, b.Source
			}
		}
		for _, r := range b.Releases {
			k := groupKey{r.TitleKey, r.Platform}
			groups[k] = append(groups[k], taggedRelease{r, b.Source})
		}
	}

	keys := make([]string, 0, len(titles))
	for k := range titles {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ids := map[string]int64{}
	for start := 0; start < len(keys); start += batchSize {
		end := min(start+batchSize, len(keys))
		c, err := inTx(ctx, w, func(tx *sql.Tx) (Counts, error) {
			var c Counts
			for _, k := range keys[start:end] {
				id, ins, upd, err := upsertTitle(ctx, tx, titles[k], titleSource[k])
				if err != nil {
					return c, err
				}
				ids[k] = id
				if ins {
					c.Inserted++
				} else if upd {
					c.Updated++
				}
			}
			return c, nil
		})
		total.add(c)
		if err != nil {
			return total, ids, err
		}
	}

	// A release may reference a title imported in an earlier run (for example,
	// a curated date for a TMDB title that TMDB didn't return today).
	for k := range groups {
		if _, ok := ids[k.title]; ok {
			continue
		}
		var id int64
		err := w.QueryRowContext(ctx, "SELECT id FROM titles WHERE title_key = ?", k.title).Scan(&id)
		if err == nil {
			ids[k.title] = id
		} else if !errors.Is(err, sql.ErrNoRows) {
			return total, ids, err
		}
	}
	gks := make([]groupKey, 0, len(groups))
	for k := range groups {
		if _, ok := ids[k.title]; ok {
			gks = append(gks, k)
		}
	}
	sort.Slice(gks, func(i, j int) bool {
		if gks[i].title != gks[j].title {
			return gks[i].title < gks[j].title
		}
		return gks[i].platform < gks[j].platform
	})
	seen := ts(runStart)
	for start := 0; start < len(gks); {
		end, n := start, 0
		for end < len(gks) && (n == 0 || n+len(groups[gks[end]]) <= batchSize) {
			n += len(groups[gks[end]])
			end++
		}
		part := gks[start:end]
		c, err := inTx(ctx, w, func(tx *sql.Tx) (Counts, error) {
			var c Counts
			for _, g := range part {
				gc, err := mergeGroup(ctx, tx, ids[g.title], g.platform, groups[g], seen)
				if err != nil {
					return c, err
				}
				c.add(gc)
			}
			return c, nil
		})
		total.add(c)
		if err != nil {
			return total, ids, err
		}
		start = end
	}
	return total, ids, nil
}

// inTx runs fn in a write transaction and bumps data_version if it changed anything.
func inTx(ctx context.Context, w *sql.DB, fn func(*sql.Tx) (Counts, error)) (Counts, error) {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return Counts{}, err
	}
	c, err := fn(tx)
	if err == nil && c.Changed() {
		err = db.BumpDataVersion(ctx, tx)
	}
	if err != nil {
		_ = tx.Rollback()
		return Counts{}, err
	}
	return c, tx.Commit()
}

func sortedSet(xs []string) []string {
	m := map[string]bool{}
	for _, x := range xs {
		if x != "" {
			m[x] = true
		}
	}
	out := make([]string, 0, len(m))
	for x := range m {
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}

func readSet(ctx context.Context, tx *sql.Tx, query string, id int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// replaceSet makes table's rows for id equal want; it reports whether anything changed.
func replaceSet(ctx context.Context, tx *sql.Tx, table, col string, id int64, want []string) (bool, error) {
	// table and col come from the two fixed call sites below, never from input.
	cur, err := readSet(ctx, tx, "SELECT "+col+" FROM "+table+" WHERE title_id = ? ORDER BY 1", id) // #nosec G202 -- fixed table and column names
	if err != nil {
		return false, err
	}
	want = sortedSet(want)
	if strings.Join(cur, "\x00") == strings.Join(want, "\x00") {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE title_id = ?", id); err != nil { // #nosec G202 -- fixed table name
		return false, err
	}
	for _, v := range want {
		if _, err := tx.ExecContext(ctx, "INSERT INTO "+table+" (title_id, "+col+") VALUES (?, ?)", id, v); err != nil { // #nosec G202 -- fixed table and column names
			return false, err
		}
	}
	return true, nil
}

func nullSeason(s int) any {
	if s <= 0 {
		return nil
	}
	return s
}

// upsertTitle inserts a title or updates it when the incoming metadata source
// ranks at least as high as the stored one and something differs.
func upsertTitle(ctx context.Context, tx *sql.Tx, t sources.TitleRecord, src string) (id int64, inserted, updated bool, err error) {
	var (
		name, typ, synopsis, metaSrc string
		season                       sql.NullInt64
		popularity                   float64
	)
	err = tx.QueryRowContext(ctx, `SELECT id, name, type, season, synopsis, popularity, metadata_source FROM titles WHERE title_key = ?`, t.Key).
		Scan(&id, &name, &typ, &season, &synopsis, &popularity, &metaSrc)
	if errors.Is(err, sql.ErrNoRows) {
		res, err := tx.ExecContext(ctx, `INSERT INTO titles (title_key, name, name_norm, type, season, synopsis, popularity, metadata_source)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, t.Key, t.Name, textnorm.Normalize(t.Name), t.Type, nullSeason(t.Season), t.Synopsis, t.Popularity, src)
		if err != nil {
			return 0, false, false, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, false, false, err
		}
		if _, err := replaceSet(ctx, tx, "title_genres", "genre", id, t.Genres); err != nil {
			return 0, false, false, err
		}
		if _, err := replaceSet(ctx, tx, "title_languages", "lang", id, t.Languages); err != nil {
			return 0, false, false, err
		}
		return id, true, false, nil
	}
	if err != nil {
		return 0, false, false, err
	}
	if metaRank[src] < metaRank[metaSrc] {
		return id, false, false, nil
	}
	newSynopsis := t.Synopsis
	if newSynopsis == "" {
		newSynopsis = synopsis // never blank out a synopsis
	}
	res, err := tx.ExecContext(ctx, `UPDATE titles SET name = ?, name_norm = ?, type = ?, season = ?, synopsis = ?, popularity = ?,
		metadata_source = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ? AND (name IS NOT ? OR type IS NOT ? OR season IS NOT ? OR synopsis IS NOT ? OR popularity IS NOT ? OR metadata_source IS NOT ?)`,
		t.Name, textnorm.Normalize(t.Name), t.Type, nullSeason(t.Season), newSynopsis, t.Popularity, src,
		id, t.Name, t.Type, nullSeason(t.Season), newSynopsis, t.Popularity, src)
	if err != nil {
		return id, false, false, err
	}
	n, _ := res.RowsAffected()
	g, err := replaceSet(ctx, tx, "title_genres", "genre", id, t.Genres)
	if err != nil {
		return id, false, false, err
	}
	l, err := replaceSet(ctx, tx, "title_languages", "lang", id, t.Languages)
	if err != nil {
		return id, false, false, err
	}
	return id, false, n > 0 || g || l, nil
}

// winner picks the release record whose date wins: highest source rank, then
// the lowest external id for a stable choice within one source.
func winner(recs []taggedRelease) taggedRelease {
	best := recs[0]
	for _, r := range recs[1:] {
		if releaseRank[r.source] > releaseRank[best.source] ||
			(releaseRank[r.source] == releaseRank[best.source] && r.ExternalID < best.ExternalID) {
			best = r
		}
	}
	return best
}

func mergeGroup(ctx context.Context, tx *sql.Tx, titleID int64, platform string, recs []taggedRelease, seen string) (Counts, error) {
	var c Counts
	var releaseID int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM releases WHERE title_id = ? AND platform = ?", titleID, platform).Scan(&releaseID)
	fresh := errors.Is(err, sql.ErrNoRows)
	if err != nil && !fresh {
		return c, err
	}
	if fresh {
		win := winner(recs)
		res, err := tx.ExecContext(ctx, `INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (?, ?, ?, ?, ?)`,
			titleID, platform, nullableTS(win.ReleaseAt), win.Precision, win.source)
		if err != nil {
			return c, err
		}
		if releaseID, err = res.LastInsertId(); err != nil {
			return c, err
		}
		c.Inserted++
	}
	for _, r := range recs {
		changed, err := upsertSourceRecord(ctx, tx, releaseID, r, seen)
		if err != nil {
			return c, err
		}
		if changed && !fresh {
			c.SourceChanges++
		}
	}
	if !fresh {
		changed, staled, err := recompute(ctx, tx, releaseID)
		if err != nil {
			return c, err
		}
		if staled {
			c.Staled++
		} else if changed {
			c.Updated++
		}
	}
	return c, nil
}

// upsertSourceRecord writes one source's record and stamps last_seen_at; it
// reports whether the record is new or its content (date, release, staleness) changed.
func upsertSourceRecord(ctx context.Context, tx *sql.Tx, releaseID int64, r taggedRelease, seen string) (bool, error) {
	var (
		id, curRelease int64
		curAt          sql.NullString
		curPrecision   string
		stale          int
	)
	var oldReference, reference sql.NullString
	if r.source == sources.Ours && r.Reference != "" {
		reference = sql.NullString{String: r.Reference, Valid: true}
	}
	err := tx.QueryRowContext(ctx, `SELECT id, release_id, release_at, date_precision, stale, reference_url FROM release_sources
		WHERE source = ? AND external_id = ? AND platform = ?`, r.source, r.ExternalID, r.Platform).
		Scan(&id, &curRelease, &curAt, &curPrecision, &stale, &oldReference)
	at := nullableTS(r.ReleaseAt)
	if errors.Is(err, sql.ErrNoRows) {
		_, err := tx.ExecContext(ctx, `INSERT INTO release_sources (release_id, source, external_id, platform, release_at, date_precision, first_seen_at, last_seen_at, reference_url)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, releaseID, r.source, r.ExternalID, r.Platform, at, r.Precision, seen, seen, reference)
		return true, err
	}
	if err != nil {
		return false, err
	}
	newAt := sql.NullString{}
	if s, ok := at.(string); ok {
		newAt = sql.NullString{String: s, Valid: true}
	}
	changed := curRelease != releaseID || curAt != newAt || curPrecision != r.Precision || stale != 0 || oldReference != reference
	_, err = tx.ExecContext(ctx, `UPDATE release_sources SET release_id = ?, release_at = ?, date_precision = ?, stale = 0, last_seen_at = ?, reference_url = ? WHERE id = ?`,
		releaseID, at, r.Precision, seen, reference, id)
	return changed, err
}

// liveRecords returns a release's non-stale source records.
func liveRecords(ctx context.Context, tx *sql.Tx, releaseID int64) ([]taggedRelease, error) {
	rows, err := tx.QueryContext(ctx, `SELECT source, external_id, release_at, date_precision FROM release_sources
		WHERE release_id = ? AND stale = 0`, releaseID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var live []taggedRelease
	for rows.Next() {
		var r taggedRelease
		var at sql.NullString
		if err := rows.Scan(&r.source, &r.ExternalID, &at, &r.Precision); err != nil {
			return nil, err
		}
		if at.Valid {
			t, err := time.Parse(time.RFC3339, at.String)
			if err != nil {
				return nil, err
			}
			r.ReleaseAt = &t
		}
		live = append(live, r)
	}
	return live, rows.Err()
}

// recompute sets a release's date, precision and source from its
// highest-precedence non-stale record, or marks it stale when none is live.
func recompute(ctx context.Context, tx *sql.Tx, releaseID int64) (changed, staled bool, err error) {
	live, err := liveRecords(ctx, tx, releaseID)
	if err != nil {
		return false, false, err
	}
	if len(live) == 0 {
		res, err := tx.ExecContext(ctx, `UPDATE releases SET status = 'stale', updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ? AND status <> 'stale'`, releaseID)
		if err != nil {
			return false, false, err
		}
		n, _ := res.RowsAffected()
		return n > 0, n > 0, nil
	}
	win := winner(live)
	at := nullableTS(win.ReleaseAt)
	res, err := tx.ExecContext(ctx, `UPDATE releases SET release_at = ?, date_precision = ?, source = ?, status = 'upcoming',
		updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ? AND (release_at IS NOT ? OR date_precision IS NOT ? OR source IS NOT ? OR status IS NOT 'upcoming')`,
		at, win.Precision, win.source, releaseID, at, win.Precision, win.source)
	if err != nil {
		return false, false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, false, nil
}

// ApplyMetadata stores enrichment results; refreshed_at is always stamped,
// but only real content changes count.
func ApplyMetadata(ctx context.Context, w *sql.DB, md []sources.Metadata, now time.Time) (Counts, error) {
	sort.Slice(md, func(i, j int) bool { return md[i].TitleKey < md[j].TitleKey })
	var total Counts
	for start := 0; start < len(md); start += batchSize {
		part := md[start:min(start+batchSize, len(md))]
		c, err := inTx(ctx, w, func(tx *sql.Tx) (Counts, error) {
			var c Counts
			for _, m := range part {
				cast, err := json.Marshal(m.Cast)
				if err != nil {
					return c, err
				}
				if m.Cast == nil {
					cast = []byte("[]")
				}
				res, err := tx.ExecContext(ctx, `UPDATE titles SET
					synopsis = CASE WHEN ? <> '' THEN ? ELSE synopsis END, cast_json = ?, poster_url = ?, backdrop_url = ?,
					trailer_url = ?, popularity = ?, metadata_source = 'tmdb', updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
					WHERE title_key = ? AND (synopsis IS NOT (CASE WHEN ? <> '' THEN ? ELSE synopsis END) OR cast_json IS NOT ?
					  OR poster_url IS NOT ? OR backdrop_url IS NOT ? OR trailer_url IS NOT ? OR popularity IS NOT ? OR metadata_source IS NOT 'tmdb')`,
					m.Synopsis, m.Synopsis, string(cast), nullStr(m.PosterURL), nullStr(m.BackdropURL), nullStr(m.TrailerURL), m.Popularity,
					m.TitleKey, m.Synopsis, m.Synopsis, string(cast), nullStr(m.PosterURL), nullStr(m.BackdropURL), nullStr(m.TrailerURL), m.Popularity)
				if err != nil {
					return c, err
				}
				if n, _ := res.RowsAffected(); n > 0 {
					c.Updated++
				}
				if _, err := tx.ExecContext(ctx, "UPDATE titles SET metadata_refreshed_at = ? WHERE title_key = ?", ts(now), m.TitleKey); err != nil {
					return c, err
				}
			}
			return c, nil
		})
		total.add(c)
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
