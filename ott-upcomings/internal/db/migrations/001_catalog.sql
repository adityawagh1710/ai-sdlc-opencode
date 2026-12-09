-- Catalog schema: titles, one release per (title, platform), per-source records.
-- Release instants are RFC3339 UTC strings ("2026-12-19T03:30:00Z"); month
-- precision stores the first day of the month at 00:00 IST.

CREATE TABLE titles (
    id               INTEGER PRIMARY KEY,
    title_key        TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    name_norm        TEXT NOT NULL,
    type             TEXT NOT NULL CHECK (type IN ('movie', 'series')),
    season           INTEGER CHECK (season IS NULL OR season > 0),
    synopsis         TEXT NOT NULL DEFAULT '',
    cast_json        TEXT NOT NULL DEFAULT '[]',
    poster_url       TEXT,
    backdrop_url     TEXT,
    trailer_url      TEXT,
    popularity       REAL NOT NULL DEFAULT 0,
    metadata_source  TEXT NOT NULL CHECK (metadata_source IN ('tmdb', 'watchmode', 'ours', 'seed')),
    created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX titles_popularity ON titles (popularity DESC, id);
CREATE INDEX titles_name_norm ON titles (name_norm, season, id);

CREATE TABLE title_genres (
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    genre    TEXT NOT NULL,
    PRIMARY KEY (title_id, genre)
) WITHOUT ROWID;
CREATE INDEX title_genres_genre ON title_genres (genre, title_id);

CREATE TABLE title_languages (
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    lang     TEXT NOT NULL,
    PRIMARY KEY (title_id, lang)
) WITHOUT ROWID;
CREATE INDEX title_languages_lang ON title_languages (lang, title_id);

CREATE TABLE releases (
    id              INTEGER PRIMARY KEY,
    title_id        INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    platform        TEXT NOT NULL,
    release_at      TEXT,
    date_precision  TEXT NOT NULL CHECK (date_precision IN ('day', 'month', 'tba')),
    status          TEXT NOT NULL DEFAULT 'upcoming' CHECK (status IN ('upcoming', 'stale')),
    source          TEXT NOT NULL CHECK (source IN ('tmdb', 'watchmode', 'ours', 'seed')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    -- day < month (end of that IST month) < tba, as plain string ordering
    sort_key        TEXT NOT NULL GENERATED ALWAYS AS (
        CASE date_precision
            WHEN 'day' THEN release_at
            WHEN 'month' THEN strftime('%Y-%m-%dT%H:%M:%SZ', release_at,
                '+330 minutes', 'start of month', '+1 month', '-330 minutes', '-1 second')
            ELSE '9999-12-31T23:59:59Z'
        END
    ) STORED,
    UNIQUE (title_id, platform),
    CHECK ((date_precision = 'tba') = (release_at IS NULL))
);

CREATE INDEX releases_platform_status_sort ON releases (platform, status, sort_key, title_id);
CREATE INDEX releases_status_sort ON releases (status, sort_key, title_id);
CREATE INDEX releases_day_at ON releases (release_at) WHERE date_precision = 'day';
-- Covering index for the per-title aggregate in list queries (index-only scan).
CREATE INDEX releases_title_cover ON releases (title_id, status, date_precision, release_at, sort_key, platform);

CREATE TABLE release_sources (
    id              INTEGER PRIMARY KEY,
    release_id      INTEGER NOT NULL REFERENCES releases (id) ON DELETE CASCADE,
    source          TEXT NOT NULL CHECK (source IN ('tmdb', 'watchmode', 'ours', 'seed')),
    external_id     TEXT NOT NULL,
    platform        TEXT NOT NULL,
    release_at      TEXT,
    date_precision  TEXT NOT NULL CHECK (date_precision IN ('day', 'month', 'tba')),
    first_seen_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    last_seen_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    stale           INTEGER NOT NULL DEFAULT 0 CHECK (stale IN (0, 1)),
    UNIQUE (source, external_id, platform)
);
CREATE INDEX release_sources_release ON release_sources (release_id);

CREATE TABLE meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) WITHOUT ROWID;
INSERT INTO meta (key, value) VALUES ('data_version', '0');

-- Substring search over normalised names.
CREATE VIRTUAL TABLE titles_fts USING fts5 (
    name_norm,
    content = 'titles',
    content_rowid = 'id',
    tokenize = 'trigram'
);

CREATE TRIGGER titles_fts_ai AFTER INSERT ON titles BEGIN
    INSERT INTO titles_fts (rowid, name_norm) VALUES (new.id, new.name_norm);
END;
CREATE TRIGGER titles_fts_ad AFTER DELETE ON titles BEGIN
    INSERT INTO titles_fts (titles_fts, rowid, name_norm) VALUES ('delete', old.id, old.name_norm);
END;
CREATE TRIGGER titles_fts_au AFTER UPDATE OF name_norm ON titles BEGIN
    INSERT INTO titles_fts (titles_fts, rowid, name_norm) VALUES ('delete', old.id, old.name_norm);
    INSERT INTO titles_fts (rowid, name_norm) VALUES (new.id, new.name_norm);
END;
