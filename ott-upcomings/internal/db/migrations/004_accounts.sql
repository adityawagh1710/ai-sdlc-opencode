-- Passwordless accounts: users, one-time login codes, rate-limit events,
-- sessions and the email outbox. Additive only. Times are UTC RFC 3339 text,
-- like the rest of the schema. No raw IP address, code or session token is stored.

CREATE TABLE users (
    id              INTEGER PRIMARY KEY,
    email           TEXT NOT NULL UNIQUE,
    display_name    TEXT,
    status          TEXT NOT NULL CHECK (status IN ('pending', 'active')),
    consent_at      TEXT NOT NULL,
    notice_version  TEXT NOT NULL,
    created_at      TEXT NOT NULL
);
CREATE INDEX users_pending_created ON users (created_at) WHERE status = 'pending';

-- One row per email: issuing a new code replaces the previous one (upsert).
CREATE TABLE login_codes (
    email       TEXT PRIMARY KEY,
    code_hmac   BLOB NOT NULL,
    key_id      INTEGER NOT NULL,
    expires_at  TEXT NOT NULL,
    attempts    INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    used_at     TEXT,
    created_at  TEXT NOT NULL
);
CREATE INDEX login_codes_expires ON login_codes (expires_at);

-- Per-address limit events; email_hash = HMAC(AUTH_SECRET, email).
CREATE TABLE auth_events (
    id          INTEGER PRIMARY KEY,
    email_hash  BLOB NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('code_sent', 'verify_failed')),
    at          TEXT NOT NULL
);
CREATE INDEX auth_events_lookup ON auth_events (email_hash, kind, at);
CREATE INDEX auth_events_at ON auth_events (at);

-- Per-IP limit events; ip_hash is keyed with a daily key derived from AUTH_SECRET.
CREATE TABLE ip_events (
    id       INTEGER PRIMARY KEY,
    ip_hash  BLOB NOT NULL,
    kind     TEXT NOT NULL CHECK (kind IN ('code_request')),
    at       TEXT NOT NULL
);
CREATE INDEX ip_events_lookup ON ip_events (ip_hash, kind, at);
CREATE INDEX ip_events_at ON ip_events (at);

-- token_hash = SHA-256(token); the token itself only lives in the cookie.
CREATE TABLE sessions (
    id            INTEGER PRIMARY KEY,
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash    BLOB NOT NULL UNIQUE,
    created_at    TEXT NOT NULL,
    last_seen_at  TEXT NOT NULL,
    expires_at    TEXT NOT NULL,
    device_label  TEXT NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expires ON sessions (expires_at);
CREATE INDEX sessions_last_seen ON sessions (last_seen_at);

CREATE TABLE email_outbox (
    id               INTEGER PRIMARY KEY,
    to_email         TEXT NOT NULL,
    kind             TEXT NOT NULL,
    subject          TEXT NOT NULL,
    body_text        TEXT NOT NULL,
    body_html        TEXT NOT NULL,
    attempts         INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at  TEXT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sending', 'sent', 'failed')),
    created_at       TEXT NOT NULL,
    user_id          INTEGER REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX email_outbox_due ON email_outbox (status, next_attempt_at);
CREATE INDEX email_outbox_user ON email_outbox (user_id);
CREATE INDEX email_outbox_to ON email_outbox (to_email);
