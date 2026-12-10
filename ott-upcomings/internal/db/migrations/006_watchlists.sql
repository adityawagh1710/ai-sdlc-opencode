-- Named watchlists (add-multiple-watchlists). Every user has at most one
-- default list; existing watchlist entries move into it.

CREATE TABLE watchlists (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    name_key    TEXT NOT NULL,
    is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    created_at  TEXT NOT NULL,
    UNIQUE (user_id, name_key)
);
CREATE UNIQUE INDEX watchlists_one_default ON watchlists (user_id) WHERE is_default = 1;

CREATE TABLE watchlist_items (
    list_id   INTEGER NOT NULL REFERENCES watchlists (id) ON DELETE CASCADE,
    title_id  INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    added_at  TEXT NOT NULL,
    PRIMARY KEY (list_id, title_id)
) WITHOUT ROWID;
CREATE INDEX watchlist_items_title ON watchlist_items (title_id);

-- One preferred platform per user and title, shared by all of the user's lists.
CREATE TABLE title_preferences (
    user_id             INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id            INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    preferred_platform  TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id)
) WITHOUT ROWID;

INSERT INTO watchlists (user_id, name, name_key, is_default, created_at)
    SELECT user_id, 'Watchlist', 'watchlist', 1, MIN(added_at) FROM watchlist GROUP BY user_id;

INSERT INTO watchlist_items (list_id, title_id, added_at)
    SELECT l.id, w.title_id, w.added_at
    FROM watchlist w JOIN watchlists l ON l.user_id = w.user_id AND l.is_default = 1;

INSERT INTO title_preferences (user_id, title_id, preferred_platform)
    SELECT user_id, title_id, preferred_platform FROM watchlist WHERE preferred_platform IS NOT NULL;

DROP INDEX watchlist_title;
DROP TABLE watchlist;
