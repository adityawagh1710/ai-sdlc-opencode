// Direct access to the main e2e app's SQLite database, for states the UI
// cannot reach quickly: an existing account, an expired code, a second device.
import { createHash, randomBytes } from 'node:crypto'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'

const path = join(tmpdir(), `ott-e2e-main-${process.env.E2E_PORT ?? '3300'}`, 'releases.db')

function withDB<T>(fn: (db: DatabaseSync) => T): T {
  const db = new DatabaseSync(path)
  try {
    db.exec('PRAGMA busy_timeout = 5000')
    return fn(db)
  } finally {
    db.close()
  }
}

const iso = (d: Date) => d.toISOString().replace(/\.\d{3}Z$/, 'Z')

/** Creates an active account and returns its id. */
export function insertUser(email: string, displayName: string | null = null): number {
  return withDB((db) => {
    const now = iso(new Date())
    const r = db
      .prepare(
        `INSERT INTO users (email, display_name, status, consent_at, notice_version, created_at) VALUES (?, ?, 'active', ?, '2026-12-09', ?)`,
      )
      .run(email, displayName, now, now)
    return Number(r.lastInsertRowid)
  })
}

/** Adds a session on another device for the account. */
export function insertSession(email: string, deviceLabel: string): void {
  withDB((db) => {
    const now = new Date()
    const hash = createHash('sha256').update(randomBytes(32).toString('base64url')).digest()
    db.prepare(
      `INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at, device_label)
       SELECT id, ?, ?, ?, ?, ? FROM users WHERE email = ?`,
    ).run(hash, iso(now), iso(now), iso(new Date(now.getTime() + 86_400_000)), deviceLabel, email)
  })
}

/** Moves the address's current code past its expiry. */
export function expireCode(email: string): void {
  withDB((db) => {
    db.prepare(`UPDATE login_codes SET expires_at = ? WHERE email = ?`).run(iso(new Date(Date.now() - 60_000)), email)
  })
}

export function noticeVersionOf(email: string): string | undefined {
  return withDB(
    (db) =>
      (db.prepare(`SELECT notice_version FROM users WHERE email = ?`).get(email) as { notice_version?: string })
        ?.notice_version,
  )
}

/** Creates the account's default list if needed and returns its id. */
export function defaultListId(db: DatabaseSync, email: string): number {
  db.prepare(
    `INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) SELECT id, 'Watchlist', 'watchlist', 1, ? FROM users WHERE email = ? ON CONFLICT DO NOTHING`,
  ).run(iso(new Date()), email)
  const row = db
    .prepare(`SELECT l.id FROM watchlists l JOIN users u ON u.id = l.user_id WHERE u.email = ? AND l.is_default = 1`)
    .get(email) as { id: number }
  return row.id
}

/** Puts a title on the account's default list. */
export function addToWatchlist(email: string, titleId: number): void {
  withDB((db) => {
    db.prepare(`INSERT INTO watchlist_items (list_id, title_id, added_at) VALUES (?, ?, ?)`).run(
      defaultListId(db, email),
      titleId,
      iso(new Date()),
    )
  })
}

/**
 * Adds, once, a title whose only release was 400 days ago and returns its id.
 * That is outside every calendar and upcoming window the other specs read, so
 * their counts are unchanged.
 */
export function ensureReleasedTitle(): number {
  return withDB((db) => {
    const at = iso(new Date(Date.now() - 400 * 86_400_000))
    db.prepare(
      `INSERT OR IGNORE INTO titles (title_key, name, name_norm, type, metadata_source) VALUES ('e2e:long-gone', 'Long Gone', 'long gone', 'movie', 'seed')`,
    ).run()
    const { id } = db.prepare(`SELECT id FROM titles WHERE title_key = 'e2e:long-gone'`).get() as { id: number }
    db.prepare(
      `INSERT OR IGNORE INTO releases (title_id, platform, release_at, date_precision, source) VALUES (?, 'netflix', ?, 'day', 'seed')`,
    ).run(id, at)
    return Number(id)
  })
}
