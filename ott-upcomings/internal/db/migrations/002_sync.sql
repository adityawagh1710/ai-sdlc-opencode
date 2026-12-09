-- Daily release sync: run history, trigger-rate counter, a restart-safe run
-- lock, the release date-change log, the Watchmode credit budget and a
-- per-title metadata refresh time. Additive only.

CREATE TABLE sync_runs (
    id             INTEGER PRIMARY KEY,
    mode           TEXT NOT NULL CHECK (mode IN ('full', 'if_stale')),
    status         TEXT NOT NULL CHECK (status IN ('running', 'success', 'partial', 'failed', 'skipped')),
    started_at     TEXT NOT NULL,
    finished_at    TEXT,
    rows_inserted  INTEGER NOT NULL DEFAULT 0,
    rows_updated   INTEGER NOT NULL DEFAULT 0,
    rows_staled    INTEGER NOT NULL DEFAULT 0,
    -- Per-source status, counts, unmapped and skipped entries (JSON object).
    summary_json   TEXT NOT NULL DEFAULT '{}',
    -- Sanitised; never contains credentials.
    error          TEXT
);
CREATE INDEX sync_runs_status_finished ON sync_runs (status, finished_at);
CREATE INDEX sync_runs_started ON sync_runs (started_at);

-- Every authenticated trigger call, including rejected and skipped ones,
-- for the DB-backed 5-per-hour limit that holds across processes.
CREATE TABLE sync_calls (
    id  INTEGER PRIMARY KEY,
    at  TEXT NOT NULL
);
CREATE INDEX sync_calls_at ON sync_calls (at);

-- Single-row lock; claimed with UPDATE ... WHERE expires_at < now.
CREATE TABLE sync_lock (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    run_id      INTEGER,
    expires_at  TEXT NOT NULL
);
INSERT INTO sync_lock (id, run_id, expires_at) VALUES (1, NULL, '1970-01-01T00:00:00Z');

-- Date changes, written by trigger so Go code can't forget them. The reminders
-- change consumes rows and sets processed_at.
CREATE TABLE release_changes (
    id              INTEGER PRIMARY KEY,
    release_id      INTEGER NOT NULL REFERENCES releases (id) ON DELETE CASCADE,
    old_release_at  TEXT,
    old_precision   TEXT NOT NULL,
    new_release_at  TEXT,
    new_precision   TEXT NOT NULL,
    changed_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    processed_at    TEXT
);
CREATE INDEX release_changes_pending ON release_changes (changed_at) WHERE processed_at IS NULL;
CREATE INDEX release_changes_release ON release_changes (release_id);

CREATE TRIGGER releases_date_change AFTER UPDATE OF release_at, date_precision ON releases
WHEN old.release_at IS NOT new.release_at OR old.date_precision IS NOT new.date_precision
BEGIN
    INSERT INTO release_changes (release_id, old_release_at, old_precision, new_release_at, new_precision)
    VALUES (new.id, old.release_at, old.date_precision, new.release_at, new.date_precision);
END;

-- Watchmode credits reserved per IST day, persisted across runs.
CREATE TABLE watchmode_credits (
    day   TEXT PRIMARY KEY,
    used  INTEGER NOT NULL DEFAULT 0 CHECK (used >= 0)
) WITHOUT ROWID;

-- When TMDB metadata was last fetched; NULL means never.
ALTER TABLE titles ADD COLUMN metadata_refreshed_at TEXT;

-- Lifecycle sweeps: stale marking per source and the 30-day Watchmode purge.
CREATE INDEX release_sources_source_seen ON release_sources (source, last_seen_at);
