package catalogsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/outbound"
	"ott-tracker/internal/sources"
	"ott-tracker/internal/sources/watchmode"
)

// Run modes.
const (
	ModeFull    = "full"
	ModeIfStale = "if_stale"
)

// Run and per-source statuses.
const (
	StatusSuccess       = "success"
	StatusPartial       = "partial"
	StatusFailed        = "failed"
	StatusSkipped       = "skipped"
	SourceOK            = "ok"
	SourceNotConfigured = "not_configured"
)

// DefaultBudget bounds a whole run (specs/release-sync: 4-minute total budget).
const DefaultBudget = 4 * time.Minute

// ErrRunning means another sync holds the lock.
var ErrRunning = errors.New("catalogsync: a sync is already running")

// TMDBSource is the TMDB adapter as the runner uses it.
type TMDBSource interface {
	Configured() bool
	Fetch(ctx context.Context, w sources.Window) (sources.Batch, error)
	Enrich(ctx context.Context, refs []sources.EnrichRef, now time.Time) ([]sources.Metadata, int, error)
}

// WatchmodeSource is the Watchmode adapter as the runner uses it.
type WatchmodeSource interface {
	Configured() bool
	FetchWith(ctx context.Context, w sources.Window, in watchmode.Input) (sources.Batch, error)
}

// Runner runs syncs against one store.
type Runner struct {
	Store     *db.Store
	TMDB      TMDBSource
	Watchmode WatchmodeSource
	Ours      sources.Source
	Now       func() time.Time
	// Secrets are scrubbed from every stored or returned error.
	Secrets   []string
	Budget    time.Duration
	Heartbeat time.Duration
}

// SourceSummary reports one source's part of a run.
type SourceSummary struct {
	Status     string         `json:"status"`
	Titles     int            `json:"titles"`
	Releases   int            `json:"releases"`
	Unmapped   int            `json:"unmapped,omitempty"`
	Requests   int            `json:"requests,omitempty"`
	Skipped    []sources.Skip `json:"skipped,omitempty"`
	OldCurated int            `json:"old_curated,omitempty"`
	Error      string         `json:"error,omitempty"`
}

// Summary is a run's outcome, stored in sync_runs and returned by the endpoint.
type Summary struct {
	RunID      int64                    `json:"run_id"`
	Mode       string                   `json:"mode"`
	Status     string                   `json:"status"`
	StartedAt  string                   `json:"started_at"`
	FinishedAt string                   `json:"finished_at"`
	DurationMS int64                    `json:"duration_ms"`
	Inserted   int                      `json:"rows_inserted"`
	Updated    int                      `json:"rows_updated"`
	Staled     int                      `json:"rows_staled"`
	Sources    map[string]SourceSummary `json:"sources,omitempty"`
	Error      string                   `json:"error,omitempty"`
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) redact(s string) string { return outbound.Redact(s, r.Secrets...) }

// Run performs one sync. In if_stale mode it records a skipped run and
// contacts no source when a recent run succeeded.
func (r *Runner) Run(ctx context.Context, mode string) (Summary, error) {
	if mode != ModeIfStale {
		mode = ModeFull
	}
	w := r.Store.Writer
	start := r.now()
	sum := Summary{Mode: mode, StartedAt: ts(start)}
	if mode == ModeIfStale {
		fresh, err := Fresh(ctx, w, start)
		if err != nil {
			return sum, err
		}
		if fresh {
			sum.Status, sum.FinishedAt = StatusSkipped, ts(start)
			res, err := w.ExecContext(ctx, `INSERT INTO sync_runs (mode, status, started_at, finished_at) VALUES (?, ?, ?, ?)`,
				mode, StatusSkipped, sum.StartedAt, sum.FinishedAt)
			if err != nil {
				return sum, err
			}
			sum.RunID, _ = res.LastInsertId()
			return sum, nil
		}
	}
	res, err := w.ExecContext(ctx, `INSERT INTO sync_runs (mode, status, started_at) VALUES (?, 'running', ?)`, mode, sum.StartedAt)
	if err != nil {
		return sum, err
	}
	sum.RunID, _ = res.LastInsertId()
	ok, prev, err := Claim(ctx, w, sum.RunID, start)
	if err != nil || !ok {
		_, _ = w.ExecContext(context.WithoutCancel(ctx), "DELETE FROM sync_runs WHERE id = ?", sum.RunID)
		if err != nil {
			return Summary{}, err
		}
		return Summary{}, ErrRunning
	}
	defer func() { _ = Release(context.WithoutCancel(ctx), w, sum.RunID) }()
	if prev != nil {
		_, _ = w.ExecContext(ctx, `UPDATE sync_runs SET status = 'failed', finished_at = ?, error = 'run did not finish (lock expired)'
			WHERE id = ? AND status = 'running'`, ts(start), *prev)
	}

	budget := r.Budget
	if budget <= 0 {
		budget = DefaultBudget
	}
	budgetCtx, cancel := context.WithTimeout(ctx, budget)
	runCtx, lose := context.WithCancelCause(budgetCtx)
	stopBeat := r.heartbeat(ctx, sum.RunID, func() { lose(errLockLost) })
	counts, errs := r.execute(runCtx, start, &sum)
	if errors.Is(context.Cause(runCtx), errLockLost) {
		errs = append(errs, errLockLost.Error())
	}
	stopBeat()
	lose(nil)
	cancel()

	sum.Inserted, sum.Updated, sum.Staled = counts.Inserted, counts.Updated, counts.Staled
	if len(errs) > 0 {
		sum.Error = r.redact(strings.Join(errs, "; "))
	}
	end := r.now()
	sum.FinishedAt, sum.DurationMS = ts(end), end.Sub(start).Milliseconds()
	return sum, r.finish(context.WithoutCancel(ctx), &sum, end)
}

// errLockLost stops a run whose heartbeat found the lock held by another run.
var errLockLost = errors.New("run stopped: lock lost to another run")

// heartbeat extends the lock every HeartbeatEvery until stopped, calling lost
// once if the lock has passed to another run.
func (r *Runner) heartbeat(ctx context.Context, runID int64, lost func()) func() {
	every := r.Heartbeat
	if every <= 0 {
		every = HeartbeatEvery
	}
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				if held, err := Heartbeat(ctx, r.Store.Writer, runID, r.now()); err == nil && !held {
					lost()
					return
				}
			}
		}
	}()
	return func() {
		close(done)
		<-stopped
	}
}

func summarize(b sources.Batch, configured bool, err error, redact func(string) string) SourceSummary {
	switch {
	case !configured:
		return SourceSummary{Status: SourceNotConfigured}
	case err != nil:
		return SourceSummary{Status: StatusFailed, Requests: b.Requests, Error: redact(err.Error())}
	}
	s := SourceSummary{Status: SourceOK, Titles: len(b.Titles), Releases: len(b.Releases), Unmapped: b.Unmapped,
		Requests: b.Requests, Skipped: b.Skipped, OldCurated: b.OldCurated}
	if b.Status != "" {
		s.Status = b.Status
	} else if !b.Complete {
		s.Status = StatusPartial
	}
	return s
}

// execute fetches every source, applies what succeeded and runs the lifecycle.
func (r *Runner) execute(ctx context.Context, start time.Time, sum *Summary) (Counts, []string) {
	win := sources.SyncWindow(start)
	sum.Sources = map[string]SourceSummary{}
	var (
		applied []sources.Batch
		errs    []string
		total   Counts
	)
	fail := func(src string, err error) { errs = append(errs, src+": "+err.Error()) }

	var tmdbBatch sources.Batch
	tmdbOK := false
	if r.TMDB != nil && r.TMDB.Configured() {
		b, err := r.TMDB.Fetch(ctx, win)
		sum.Sources[sources.TMDB] = summarize(b, true, err, r.redact)
		if err != nil {
			fail(sources.TMDB, err)
		} else {
			tmdbBatch, tmdbOK = b, true
			applied = append(applied, b)
		}
	} else {
		sum.Sources[sources.TMDB] = summarize(sources.Batch{}, false, nil, r.redact)
	}

	if r.Watchmode != nil && r.Watchmode.Configured() {
		in := watchmode.Input{Candidates: tmdbBatch.Unresolved, Known: knownDates(tmdbBatch)}
		b, err := r.Watchmode.FetchWith(ctx, win, in)
		sum.Sources[sources.Watchmode] = summarize(b, true, err, r.redact)
		if err != nil {
			fail(sources.Watchmode, err)
		} else {
			applied = append(applied, b)
			if tmdbOK {
				tmdbSum := sum.Sources[sources.TMDB]
				tmdbSum.Unmapped = unresolvedAfter(tmdbBatch.Unresolved, b)
				sum.Sources[sources.TMDB] = tmdbSum
			}
		}
	} else {
		sum.Sources[sources.Watchmode] = summarize(sources.Batch{}, false, nil, r.redact)
	}

	if r.Ours != nil {
		b, err := r.Ours.Fetch(ctx, win)
		sum.Sources[sources.Ours] = summarize(b, true, err, r.redact)
		if err != nil {
			fail(sources.Ours, err)
		} else {
			applied = append(applied, b)
		}
	}

	if len(applied) == 0 {
		sum.Status = StatusFailed
		return total, errs
	}
	sum.Status = StatusSuccess
	for _, s := range sum.Sources {
		if s.Status != SourceOK && s.Status != SourceNotConfigured {
			sum.Status = StatusPartial
		}
	}

	c, _, err := Apply(ctx, r.Store.Writer, applied, start)
	total.add(c)
	if err != nil {
		fail("catalog", err)
		sum.Status = StatusFailed
		return total, errs
	}
	for _, b := range applied {
		if !b.Complete {
			continue // a partly fetched source must not mark anything stale
		}
		c, err := MarkStale(ctx, r.Store.Writer, b.Source, start, win)
		total.add(c)
		if err != nil {
			fail("lifecycle", err)
			sum.Status = StatusPartial
		}
	}
	c, err = PurgeWatchmode(ctx, r.Store.Writer, start)
	total.add(c)
	if err != nil {
		fail("lifecycle", err)
		sum.Status = StatusPartial
	}
	if tmdbOK {
		c, err := r.enrich(ctx, applied, start)
		total.add(c)
		if err != nil {
			fail("enrichment", err)
			sum.Status = StatusPartial
		}
	}
	return total, errs
}

// knownDates maps every title TMDB dated to its earliest date, so Watchmode
// discovery hits for those titles need no detail lookup.
func knownDates(b sources.Batch) map[string]sources.Candidate {
	known := map[string]sources.Candidate{}
	for _, c := range b.Unresolved {
		known[c.TitleKey] = c
	}
	for _, r := range b.Releases {
		if r.ReleaseAt == nil {
			continue
		}
		if cur, ok := known[r.TitleKey]; !ok || r.ReleaseAt.Before(cur.ReleaseAt) {
			known[r.TitleKey] = sources.Candidate{TitleKey: r.TitleKey, ReleaseAt: *r.ReleaseAt, Precision: r.Precision}
		}
	}
	return known
}

func unresolvedAfter(cands []sources.Candidate, wm sources.Batch) int {
	resolved := map[string]bool{}
	for _, r := range wm.Releases {
		resolved[r.TitleKey] = true
	}
	n := 0
	for _, c := range cands {
		if !resolved[c.TitleKey] {
			n++
		}
	}
	return n
}

// enrich fetches TMDB metadata for TMDB-linked titles seen this run that are new or stale.
func (r *Runner) enrich(ctx context.Context, applied []sources.Batch, now time.Time) (Counts, error) {
	keys := map[string]bool{}
	for _, b := range applied {
		for _, t := range b.Titles {
			keys[t.Key] = true
		}
		for _, rel := range b.Releases {
			keys[rel.TitleKey] = true
		}
	}
	var refs []sources.EnrichRef
	for k := range keys {
		ref, ok := tmdbRef(k)
		if !ok {
			continue
		}
		var refreshed sql.NullString
		err := r.Store.Writer.QueryRowContext(ctx, "SELECT metadata_refreshed_at FROM titles WHERE title_key = ?", k).Scan(&refreshed)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return Counts{}, err
		}
		if refreshed.Valid {
			if t, err := time.Parse(time.RFC3339, refreshed.String); err == nil {
				ref.RefreshedAt = &t
			}
		}
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].TitleKey < refs[j].TitleKey })
	md, _, err := r.TMDB.Enrich(ctx, refs, now)
	if err != nil {
		return Counts{}, err
	}
	return ApplyMetadata(ctx, r.Store.Writer, md, now)
}

// tmdbRef parses tmdb:movie:<id> and tmdb:tv:<id>:s<n> title keys.
func tmdbRef(key string) (sources.EnrichRef, bool) {
	parts := strings.Split(key, ":")
	if len(parts) < 3 || parts[0] != "tmdb" || (parts[1] != "movie" && parts[1] != "tv") {
		return sources.EnrichRef{}, false
	}
	id, err := strconv.Atoi(parts[2])
	if err != nil || id <= 0 {
		return sources.EnrichRef{}, false
	}
	return sources.EnrichRef{TitleKey: key, TMDBID: id, TMDBType: parts[1]}, true
}

// finish records the run and, for a success or partial run, the sync time.
func (r *Runner) finish(ctx context.Context, sum *Summary, end time.Time) error {
	detail, err := json.Marshal(sum.Sources)
	if err != nil {
		return err
	}
	tx, err := r.Store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var errText any
	if sum.Error != "" {
		errText = sum.Error
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sync_runs SET status = ?, finished_at = ?, rows_inserted = ?, rows_updated = ?,
		rows_staled = ?, summary_json = ?, error = ? WHERE id = ?`,
		sum.Status, sum.FinishedAt, sum.Inserted, sum.Updated, sum.Staled, string(detail), errText, sum.RunID); err != nil {
		return err
	}
	if sum.Status == StatusSuccess || sum.Status == StatusPartial {
		if err := db.SetLastSyncAt(ctx, tx, end); err != nil {
			return err
		}
	}
	return tx.Commit()
}
