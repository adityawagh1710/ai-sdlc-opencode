-- Watchlist, reminders and platform preferences (add-watchlist-and-reminders).
-- Times are RFC3339 UTC strings, like the rest of the schema.

CREATE TABLE watchlist (
    user_id             INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id            INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    preferred_platform  TEXT,
    added_at            TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id)
) WITHOUT ROWID;
CREATE INDEX watchlist_title ON watchlist (title_id);

-- One row per (user, title, lead). lead is the reminder offset: on the
-- release day, 1 day before or 1 week before.
CREATE TABLE reminders (
    id                  INTEGER PRIMARY KEY,
    user_id             INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id            INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    lead                TEXT NOT NULL CHECK (lead IN ('release_day', '1d', '1w')),
    target_release_id   INTEGER REFERENCES releases (id) ON DELETE SET NULL,
    target_at           TEXT,
    due_at              TEXT,
    state               TEXT NOT NULL CHECK (state IN ('waiting', 'scheduled', 'paused', 'sent', 'skipped', 'suppressed')),
    sent_for_target_at  TEXT,
    note                TEXT CHECK (note IS NULL OR note IN ('date_changed', 'date_announced')),
    note_old_at         TEXT,
    created_at          TEXT NOT NULL,
    UNIQUE (user_id, title_id, lead)
);
CREATE INDEX reminders_due ON reminders (state, due_at);
CREATE INDEX reminders_title ON reminders (title_id);

-- Idempotency ledger: a reminder is emailed at most once per target date.
CREATE TABLE reminder_sends (
    reminder_id  INTEGER NOT NULL REFERENCES reminders (id) ON DELETE CASCADE,
    target_at    TEXT NOT NULL,
    sent_at      TEXT NOT NULL,
    PRIMARY KEY (reminder_id, target_at)
) WITHOUT ROWID;

CREATE TABLE user_platforms (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    platform  TEXT NOT NULL,
    PRIMARY KEY (user_id, platform)
) WITHOUT ROWID;

ALTER TABLE users ADD COLUMN reminder_emails_enabled INTEGER NOT NULL DEFAULT 1 CHECK (reminder_emails_enabled IN (0, 1));

-- Cross-process job exclusivity (next dev runs one process per route).
CREATE TABLE job_lock (
    name        TEXT PRIMARY KEY,
    holder      TEXT NOT NULL,
    expires_at  TEXT NOT NULL
) WITHOUT ROWID;

-- Extra email headers (List-Unsubscribe) as a JSON object.
ALTER TABLE email_outbox ADD COLUMN headers_json TEXT NOT NULL DEFAULT '{}';
CREATE INDEX email_outbox_user_kind ON email_outbox (user_id, kind, created_at);

-- Finds releases whose status flipped since the reminders job last looked.
CREATE INDEX releases_updated ON releases (updated_at);
