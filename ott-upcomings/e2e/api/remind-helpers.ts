// Helpers for the reminders e2e app (NODE_ENV=test, its own database and
// curated overrides; see scripts/e2e-server.mjs).
import { writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { call, sessionFrom, uniqueIP } from '../auth-client'
import fakes from '../fakes/config.json' with { type: 'json' }
import { defaultListId } from '../db'
import { codeIn, waitForMessage } from '../mailpit'

export const remindApp = `http://127.0.0.1:${fakes.remindPort}`
const dir = join(tmpdir(), `ott-e2e-remind-${fakes.remindPort}`)

/** Signs up on another e2e app and returns the session token. */
export async function signInAt(base: string, email: string): Promise<string> {
  const ip = uniqueIP()
  const since = new Date(Date.now() - 1000)
  const res = await call('POST', '/api/auth/signup', { email, consent: true }, { base, ip })
  if (res.status !== 202) throw new Error(`signup: ${res.status}`)
  const code = codeIn(await waitForMessage(email, since))
  const verified = await call('POST', '/api/auth/verify-code', { email, code }, { base, ip })
  if (verified.status !== 200) throw new Error(`verify: ${verified.status}`)
  return sessionFrom(verified)
}

/** The curated dataset the next sync reads: one film on Netflix on `day`. */
export function curateFilm(name: string, day: string): void {
  writeFileSync(
    join(dir, 'overrides.json'),
    JSON.stringify([
      {
        name,
        type: 'movie',
        platform: 'netflix',
        release_date: day,
        languages: ['hi'],
        genres: ['drama'],
        reference_url: 'https://www.netflix.com/in/e2e-reminder',
        curated_at: day,
      },
    ]),
  )
}

export async function sync(): Promise<void> {
  const res = await fetch(`${remindApp}/api/admin/sync`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${fakes.syncToken}`, 'Content-Type': 'application/json' },
    body: '{"mode":"full"}',
  })
  if (res.status !== 200) throw new Error(`sync: ${res.status} ${await res.text()}`)
}

export interface JobResult {
  rescheduled: number
  suppressed: number
  digests: number
  reminders: number
}

/** Runs the hourly reminders job as if the clock read `at`. */
export async function runJob(at: Date): Promise<JobResult> {
  const offset = Math.ceil((at.getTime() - Date.now()) / 1000)
  const res = await fetch(`${remindApp}/api/admin/reminders`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${fakes.jobsToken}`, 'X-Test-Clock-Offset': String(Math.max(0, offset)) },
  })
  if (res.status !== 200) throw new Error(`job: ${res.status} ${await res.text()}`)
  return (await res.json()) as JobResult
}

/** Adds `n` throwaway titles to the user's watchlist directly, and returns the id of one more title. */
export function fillWatchlist(email: string, n: number): number {
  const db = new DatabaseSync(join(dir, 'releases.db'))
  try {
    db.exec('PRAGMA busy_timeout = 5000')
    const tag = email.split('@')[0] ?? 'u'
    const insertTitle = db.prepare(
      `INSERT INTO titles (title_key, name, name_norm, type, metadata_source) VALUES (?, ?, ?, 'movie', 'ours')`,
    )
    const ids: number[] = []
    db.exec('BEGIN')
    for (let i = 0; i <= n; i++) {
      const name = `cap ${tag} ${i}`
      ids.push(Number(insertTitle.run(`e2e:${tag}:${i}`, name, name).lastInsertRowid))
    }
    const listId = defaultListId(db, email)
    const add = db.prepare(
      `INSERT INTO watchlist_items (list_id, title_id, added_at) VALUES (?, ?, '2026-12-01T00:00:00Z')`,
    )
    for (const id of ids.slice(0, n)) add.run(listId, id)
    db.exec('COMMIT')
    return ids[n] ?? 0
  } finally {
    db.close()
  }
}

/** YYYY-MM-DD of today in IST plus `days`. */
export function istDay(days: number): string {
  const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' }).format(new Date())
  const d = new Date(`${today}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}

/** 09:01 IST on `day`, just after reminders for that day fall due. */
export function nineAmIST(day: string): Date {
  return new Date(`${day}T09:01:00+05:30`)
}
