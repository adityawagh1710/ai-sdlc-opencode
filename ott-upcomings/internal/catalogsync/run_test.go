package catalogsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/sources"
	"ott-tracker/internal/sources/watchmode"
)

const secret = "super-secret-token-0123456789"

type fakeTMDB struct {
	configured bool
	batch      sources.Batch
	err        error
	calls      atomic.Int32
	enrichRefs []sources.EnrichRef
	metadata   []sources.Metadata
}

func (f *fakeTMDB) Configured() bool { return f.configured }
func (f *fakeTMDB) Fetch(context.Context, sources.Window) (sources.Batch, error) {
	f.calls.Add(1)
	return f.batch, f.err
}
func (f *fakeTMDB) Enrich(_ context.Context, refs []sources.EnrichRef, _ time.Time) ([]sources.Metadata, int, error) {
	f.enrichRefs = append(f.enrichRefs, refs...)
	return f.metadata, 0, nil
}

type fakeWM struct {
	configured bool
	batch      sources.Batch
	err        error
	calls      atomic.Int32
	input      watchmode.Input
}

func (f *fakeWM) Configured() bool { return f.configured }
func (f *fakeWM) FetchWith(_ context.Context, _ sources.Window, in watchmode.Input) (sources.Batch, error) {
	f.calls.Add(1)
	f.input = in
	return f.batch, f.err
}

type fakeOurs struct {
	batch sources.Batch
	err   error
	calls atomic.Int32
}

func (f *fakeOurs) Name() string { return "ours" }
func (f *fakeOurs) Fetch(context.Context, sources.Window) (sources.Batch, error) {
	f.calls.Add(1)
	return f.batch, f.err
}

func oursBatch() sources.Batch {
	b := batch("ours", []sources.TitleRecord{title("ours:kaala-sach", "Kaala Sach")}, rel("ours:kaala-sach", "zee5", day("2027-01-09"), "day"))
	b.OldCurated = 1
	return b
}

func tmdbBatch() sources.Batch {
	b := batch("tmdb", []sources.TitleRecord{title("tmdb:movie:1", "Film One"), title("tmdb:movie:2", "No Platform")},
		rel("tmdb:movie:1", "netflix", day("2026-12-20"), "day"))
	b.Unresolved = []sources.Candidate{{TitleKey: "tmdb:movie:2", TMDBID: 2, TMDBType: "movie", ReleaseAt: *day("2026-12-22"), Precision: "day"}}
	b.Unmapped = 1
	return b
}

func runner(s *db.Store, t *fakeTMDB, w *fakeWM, o *fakeOurs, now time.Time) *Runner {
	return &Runner{Store: s, TMDB: t, Watchmode: w, Ours: o, Now: func() time.Time { return now }, Secrets: []string{secret}}
}

func lastSync(t *testing.T, s *db.Store) string {
	t.Helper()
	ls, err := db.LastSyncAt(context.Background(), s.Writer)
	if err != nil {
		t.Fatal(err)
	}
	if ls == nil {
		return ""
	}
	return ts(*ls)
}

func TestFullRunAllSources(t *testing.T) {
	s := openStore(t)
	tm := &fakeTMDB{configured: true, batch: tmdbBatch(), metadata: []sources.Metadata{{TitleKey: "tmdb:movie:1", Synopsis: "Rich."}}}
	wm := &fakeWM{configured: true, batch: batch("watchmode", nil, rel("tmdb:movie:2", "sonyliv", day("2026-12-22"), "day"))}
	r := runner(s, tm, wm, &fakeOurs{batch: oursBatch()}, testNow)
	sum, err := r.Run(context.Background(), ModeFull)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != StatusSuccess || sum.Inserted != 6 || sum.Error != "" { // 3 titles, 3 releases
		t.Fatalf("summary = %+v", sum)
	}
	if got := sum.Sources["tmdb"]; got.Status != "ok" || got.Unmapped != 0 || got.Releases != 1 {
		t.Fatalf("tmdb summary = %+v (watchmode resolved the only candidate)", got)
	}
	if sum.Sources["ours"].OldCurated != 1 {
		t.Fatal("old curated count missing")
	}
	if len(wm.input.Candidates) != 1 || wm.input.Known["tmdb:movie:1"].ReleaseAt.IsZero() {
		t.Fatalf("watchmode input = %+v", wm.input)
	}
	if len(tm.enrichRefs) != 2 {
		t.Fatalf("enrich refs = %+v", tm.enrichRefs)
	}
	if lastSync(t, s) != ts(testNow) {
		t.Fatal("last_sync_at not set")
	}
	var status, summaryJSON string
	var inserted int
	if err := s.Writer.QueryRow("SELECT status, rows_inserted, summary_json FROM sync_runs WHERE id = ?", sum.RunID).
		Scan(&status, &inserted, &summaryJSON); err != nil {
		t.Fatal(err)
	}
	var stored map[string]SourceSummary
	if status != "success" || inserted != 6 || json.Unmarshal([]byte(summaryJSON), &stored) != nil || stored["watchmode"].Releases != 1 {
		t.Fatalf("run row: %s %d %s", status, inserted, summaryJSON)
	}
	// The lock is released after the run.
	if ok, _, _ := Claim(context.Background(), s.Writer, 999, testNow); !ok {
		t.Fatal("lock still held")
	}
}

func TestAPIOutageIsPartialWithOursApplied(t *testing.T) {
	s := openStore(t)
	boom := errors.New("GET https://api.themoviedb.org/3/discover?api_key=" + secret + " failed: Bearer " + secret)
	r := runner(s, &fakeTMDB{configured: true, err: boom}, &fakeWM{configured: true, err: boom}, &fakeOurs{batch: oursBatch()}, testNow)
	sum, err := r.Run(context.Background(), ModeFull)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != StatusPartial || sum.Sources["tmdb"].Status != "failed" || sum.Sources["watchmode"].Status != "failed" ||
		sum.Sources["ours"].Status != "ok" {
		t.Fatalf("summary = %+v", sum)
	}
	if got := releasesOf(t, s, "ours:kaala-sach"); len(got) != 1 {
		t.Fatal("ours not applied")
	}
	var n int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM release_sources WHERE source <> 'ours'").Scan(&n)
	if n != 0 {
		t.Fatal("failed sources changed the catalog")
	}
	var stored string
	_ = s.Writer.QueryRow("SELECT error FROM sync_runs WHERE id = ?", sum.RunID).Scan(&stored)
	for _, txt := range []string{stored, sum.Error, sum.Sources["tmdb"].Error} {
		if strings.Contains(txt, secret) || txt == "" {
			t.Fatalf("error not redacted or missing: %q", txt)
		}
	}
	if lastSync(t, s) == "" {
		t.Fatal("a partial run must update last_sync_at")
	}
}

func TestTotalFailureChangesNothing(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	prev := testNow.Add(-26 * time.Hour)
	if err := db.SetLastSyncAt(ctx, s.Writer, prev); err != nil {
		t.Fatal(err)
	}
	v := dataVersion(t, s)
	boom := errors.New("down")
	r := runner(s, &fakeTMDB{configured: true, err: boom}, &fakeWM{configured: true, err: boom}, &fakeOurs{err: errors.New("dataset invalid")}, testNow)
	sum, err := r.Run(ctx, ModeFull)
	if err != nil {
		t.Fatal(err)
	}
	var titles int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM titles").Scan(&titles)
	if sum.Status != StatusFailed || titles != 0 || dataVersion(t, s) != v || lastSync(t, s) != ts(prev) {
		t.Fatalf("status=%s titles=%d version=%d last=%s", sum.Status, titles, dataVersion(t, s), lastSync(t, s))
	}
}

func TestNoKeysRunsOursOnly(t *testing.T) {
	s := openStore(t)
	tm, wm := &fakeTMDB{}, &fakeWM{}
	sum, err := runner(s, tm, wm, &fakeOurs{batch: oursBatch()}, testNow).Run(context.Background(), ModeFull)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != StatusSuccess || sum.Sources["tmdb"].Status != "not_configured" || sum.Sources["watchmode"].Status != "not_configured" {
		t.Fatalf("summary = %+v", sum)
	}
	if tm.calls.Load() != 0 || wm.calls.Load() != 0 || len(tm.enrichRefs) != 0 {
		t.Fatal("unconfigured sources were called")
	}
	// Nil adapters behave like unconfigured ones.
	if sum, err := (&Runner{Store: s, Ours: &fakeOurs{batch: oursBatch()}}).Run(context.Background(), ModeFull); err != nil || sum.Status != StatusSuccess {
		t.Fatalf("nil adapters: %+v %v", sum, err)
	}
}

func TestIfStaleSkipsWithoutContactingSources(t *testing.T) {
	s := openStore(t)
	o := &fakeOurs{batch: oursBatch()}
	tm := &fakeTMDB{configured: true, batch: tmdbBatch()}
	if _, err := runner(s, tm, &fakeWM{}, o, testNow).Run(context.Background(), ModeFull); err != nil {
		t.Fatal(err)
	}
	sum, err := runner(s, tm, &fakeWM{}, o, testNow.Add(3*time.Hour)).Run(context.Background(), ModeIfStale)
	if err != nil || sum.Status != StatusSkipped || tm.calls.Load() != 1 || o.calls.Load() != 1 {
		t.Fatalf("skip: %+v calls=%d/%d err=%v", sum, tm.calls.Load(), o.calls.Load(), err)
	}
	// 31 hours later (the machine slept through 02:00) a full sync runs.
	sum, err = runner(s, tm, &fakeWM{}, o, testNow.Add(31*time.Hour)).Run(context.Background(), ModeIfStale)
	if err != nil || sum.Status != StatusSuccess || tm.calls.Load() != 2 {
		t.Fatalf("catch-up: %+v err=%v", sum, err)
	}
	var skipped int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM sync_runs WHERE status = 'skipped'").Scan(&skipped)
	if skipped != 1 {
		t.Fatalf("skipped runs recorded = %d", skipped)
	}
}

func TestConcurrentRunIsRejectedAndCrashedRunTakenOver(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	// Simulate a run that died holding the lock.
	res, _ := s.Writer.Exec("INSERT INTO sync_runs (mode, status, started_at) VALUES ('full', 'running', ?)", ts(testNow))
	dead, _ := res.LastInsertId()
	if ok, _, _ := Claim(ctx, s.Writer, dead, testNow); !ok {
		t.Fatal("claim")
	}
	r := runner(s, &fakeTMDB{}, &fakeWM{}, &fakeOurs{batch: oursBatch()}, testNow.Add(time.Minute))
	if _, err := r.Run(ctx, ModeFull); !errors.Is(err, ErrRunning) {
		t.Fatalf("err = %v, want ErrRunning", err)
	}
	var runs int
	_ = s.Writer.QueryRow("SELECT COUNT(*) FROM sync_runs").Scan(&runs)
	if runs != 1 {
		t.Fatal("a rejected run left a record")
	}
	r.Now = func() time.Time { return testNow.Add(LockTTL + time.Minute) }
	if sum, err := r.Run(ctx, ModeFull); err != nil || sum.Status != StatusSuccess {
		t.Fatalf("takeover: %+v %v", sum, err)
	}
	var status, errText string
	_ = s.Writer.QueryRow("SELECT status, error FROM sync_runs WHERE id = ?", dead).Scan(&status, &errText)
	if status != "failed" || errText == "" {
		t.Fatalf("dead run = %s %q", status, errText)
	}
}

func TestIncompleteBatchNeverMarksStale(t *testing.T) {
	s := openStore(t)
	tm := &fakeTMDB{configured: true, batch: tmdbBatch()}
	if _, err := runner(s, tm, &fakeWM{}, &fakeOurs{batch: oursBatch()}, testNow).Run(context.Background(), ModeFull); err != nil {
		t.Fatal(err)
	}
	// Next day TMDB times out halfway: an incomplete batch without the film.
	tm.batch = sources.Batch{Source: "tmdb", Complete: false}
	sum, err := runner(s, tm, &fakeWM{}, &fakeOurs{batch: oursBatch()}, testNow.Add(24*time.Hour)).Run(context.Background(), ModeFull)
	if err != nil || sum.Status != StatusPartial || sum.Sources["tmdb"].Status != "partial" || sum.Staled != 0 {
		t.Fatalf("summary = %+v err=%v", sum, err)
	}
	if status(t, s, "tmdb:movie:1", "netflix") != "upcoming" {
		t.Fatal("a partly fetched source marked a release stale")
	}
	// The day after, a complete fetch without it does mark it stale.
	tm.batch = sources.Batch{Source: "tmdb", Complete: true}
	sum, _ = runner(s, tm, &fakeWM{}, &fakeOurs{batch: oursBatch()}, testNow.Add(48*time.Hour)).Run(context.Background(), ModeFull)
	if sum.Staled != 1 || status(t, s, "tmdb:movie:1", "netflix") != "stale" {
		t.Fatalf("summary = %+v", sum)
	}
}

func TestBatchStatusPropagates(t *testing.T) {
	s := openStore(t)
	wmb := sources.Batch{Source: "watchmode", Status: "budget_exhausted"}
	sum, err := runner(s, &fakeTMDB{}, &fakeWM{configured: true, batch: wmb}, &fakeOurs{batch: oursBatch()}, testNow).Run(context.Background(), ModeFull)
	if err != nil || sum.Status != StatusPartial || sum.Sources["watchmode"].Status != "budget_exhausted" {
		t.Fatalf("summary = %+v err=%v", sum, err)
	}
}

func TestTMDBRef(t *testing.T) {
	for key, ok := range map[string]bool{"tmdb:movie:5": true, "tmdb:tv:7:s2": true, "ours:x": false, "tmdb:person:1": false, "tmdb:movie:x": false, "tmdb:movie:0": false} {
		if _, got := tmdbRef(key); got != ok {
			t.Errorf("tmdbRef(%q) = %v", key, got)
		}
	}
}

func TestHeartbeatRunsDuringALongRun(t *testing.T) {
	s := openStore(t)
	slow := &slowOurs{d: 120 * time.Millisecond, b: oursBatch(), store: s}
	clock := atomic.Int64{}
	clock.Store(testNow.UnixNano())
	r := &Runner{Store: s, Ours: slow, Heartbeat: 20 * time.Millisecond,
		Now: func() time.Time { return time.Unix(0, clock.Add(int64(time.Minute))) }}
	if _, err := r.Run(context.Background(), ModeFull); err != nil {
		t.Fatal(err)
	}
	if slow.lockSeen == "" || slow.lockSeen <= ts(testNow.Add(LockTTL+time.Minute)) {
		t.Fatalf("lock was not extended during the run: %q", slow.lockSeen)
	}
}

type slowOurs struct {
	d        time.Duration
	b        sources.Batch
	store    *db.Store
	lockSeen string
}

func (s *slowOurs) Name() string { return "ours" }
func (s *slowOurs) Fetch(ctx context.Context, _ sources.Window) (sources.Batch, error) {
	time.Sleep(s.d)
	_ = s.store.Writer.QueryRowContext(ctx, "SELECT expires_at FROM sync_lock WHERE id = 1").Scan(&s.lockSeen)
	return s.b, nil
}

// A run where TMDB failed records its error and is not fresh, so the next
// if_stale check retries; a run where only the Watchmode budget ran out is fresh.
func TestOnlyErrorFreePartialRunsAreFresh(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	outage := runner(s, &fakeTMDB{configured: true, err: errors.New("tmdb: 503")}, &fakeWM{}, &fakeOurs{batch: oursBatch()}, testNow)
	sum, err := outage.Run(ctx, ModeFull)
	if err != nil || sum.Status != StatusPartial || sum.Error == "" {
		t.Fatalf("outage run = %+v err=%v", sum, err)
	}
	if f, err := Fresh(ctx, s.Writer, testNow.Add(time.Hour)); f || err != nil {
		t.Fatalf("a run with a failed source counted as fresh (%v)", err)
	}

	s = openStore(t)
	wmb := sources.Batch{Source: "watchmode", Status: "budget_exhausted"}
	budget := runner(s, &fakeTMDB{configured: true, batch: tmdbBatch()}, &fakeWM{configured: true, batch: wmb}, &fakeOurs{batch: oursBatch()}, testNow)
	sum, err = budget.Run(ctx, ModeFull)
	if err != nil || sum.Status != StatusPartial || sum.Error != "" {
		t.Fatalf("budget run = %+v err=%v", sum, err)
	}
	var stored sql.NullString
	if err := s.Writer.QueryRow("SELECT error FROM sync_runs WHERE id = ?", sum.RunID).Scan(&stored); err != nil || stored.Valid {
		t.Fatalf("budget run stored error %+v %v", stored, err)
	}
	if f, err := Fresh(ctx, s.Writer, testNow.Add(time.Hour)); !f || err != nil {
		t.Fatalf("a budget-limited run must count as fresh (%v)", err)
	}
}

// stealOurs hands the sync lock to another run, then waits until its context
// ends or a second passes.
type stealOurs struct {
	b       sources.Batch
	store   *db.Store
	stopped bool
}

func (s *stealOurs) Name() string { return "ours" }
func (s *stealOurs) Fetch(ctx context.Context, _ sources.Window) (sources.Batch, error) {
	if _, err := s.store.Writer.ExecContext(ctx, "UPDATE sync_lock SET run_id = 999 WHERE id = 1"); err != nil {
		return sources.Batch{}, err
	}
	select {
	case <-ctx.Done():
		s.stopped = true
		return sources.Batch{}, ctx.Err()
	case <-time.After(time.Second):
		return s.b, nil
	}
}

// A run whose heartbeat finds the lock taken by another run stops, writes no releases, and records why.
func TestRunStopsWhenItLosesTheLock(t *testing.T) {
	s := openStore(t)
	steal := &stealOurs{b: oursBatch(), store: s}
	r := &Runner{Store: s, Ours: steal, Heartbeat: 20 * time.Millisecond, Now: func() time.Time { return testNow }}
	sum, err := r.Run(context.Background(), ModeFull)
	if err != nil {
		t.Fatal(err)
	}
	if !steal.stopped || sum.Inserted != 0 || !strings.Contains(sum.Error, "lock lost") {
		t.Fatalf("stopped=%v summary=%+v", steal.stopped, sum)
	}
}
