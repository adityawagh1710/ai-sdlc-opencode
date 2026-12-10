// Starts the production build for the signed-in Lighthouse run: a fresh seeded
// catalog plus one user with a session, a watchlist and chosen platforms, so
// the per-user home rows render. Lighthouse sends the session cookie
// (lighthouserc.signed-in.json). Local, throwaway data only.
import { spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'

const PORT = '3401'
const DIR = join(tmpdir(), 'ott-lighthouse-signed-in')
// Low-entropy, test-only values for a database that exists only for this run.
const SESSION_TOKEN = 'lighthouse-'.repeat(4)
const AUTH_SECRET = 'lh'.repeat(16)

rmSync(DIR, { recursive: true, force: true })
mkdirSync(DIR, { recursive: true })
const db = join(DIR, 'releases.db')
const child = spawn('npx', ['next', 'start', '-p', PORT], {
  stdio: 'inherit',
  env: {
    ...process.env,
    NODE_ENV: 'production',
    PORT,
    SEED_DEV_DATA: '1',
    DATABASE_PATH: db,
    SYNC_TOKEN: '',
    TMDB_READ_TOKEN: '',
    WATCHMODE_API_KEY: '',
    APP_URL: `http://127.0.0.1:${PORT}`,
    AUTH_SECRET,
    EMAIL_FROM: 'OTT Tracker <no-reply@localhost>',
    SMTP_URL: 'smtp://127.0.0.1:1',
  },
})
for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => child.kill(signal))
child.on('exit', (code) => process.exit(code ?? 0))

async function healthy() {
  for (let i = 0; i < 120; i++) {
    try {
      // A catalog read answers only once the database is migrated and seeded.
      if ((await fetch(`http://127.0.0.1:${PORT}/api/releases?page_size=1`)).ok) return
    } catch {
      // not up, or not migrated and seeded yet
    }
    await new Promise((r) => setTimeout(r, 500))
  }
  throw new Error('lighthouse-signed-in: the app did not start')
}

await healthy()
const sql = new DatabaseSync(db)
const now = new Date().toISOString().replace(/\.\d{3}Z$/, 'Z')
const later = new Date(Date.now() + 7 * 86_400_000).toISOString().replace(/\.\d{3}Z$/, 'Z')
sql.exec('PRAGMA busy_timeout = 5000')
const user = sql
  .prepare(
    `INSERT INTO users (email, display_name, status, consent_at, notice_version, created_at) VALUES ('lighthouse@example.com', 'Lighthouse', 'active', ?, '2026-12-09', ?)`,
  )
  .run(now, now).lastInsertRowid
sql
  .prepare(
    `INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at, device_label) VALUES (?, ?, ?, ?, ?, 'Lighthouse')`,
  )
  .run(user, createHash('sha256').update(SESSION_TOKEN).digest(), now, now, later)
const list = sql
  .prepare(
    `INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) VALUES (?, 'Watchlist', 'watchlist', 1, ?)`,
  )
  .run(user, now).lastInsertRowid
sql
  .prepare(`INSERT INTO watchlist_items (list_id, title_id, added_at) SELECT ?, id, ? FROM titles ORDER BY id LIMIT 8`)
  .run(list, now)
for (const p of ['netflix', 'prime-video', 'jiohotstar'])
  sql.prepare(`INSERT INTO user_platforms VALUES (?, ?)`).run(user, p)
sql.close()
console.log('LIGHTHOUSE SIGNED-IN READY')
