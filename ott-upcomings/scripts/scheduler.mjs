// Runs the tracker's time-based jobs against the app (specs/scheduled-operations):
//   node scripts/scheduler.mjs
// Every tick: a sync (full at 02:00 IST, otherwise if_stale), a catalog
// revalidation when the sync changed data, then the hourly jobs in JOBS order.
// It ticks once at start and at every top of the hour, so a 02:00 run missed
// while the machine slept is made up by the next if_stale check. Logs are JSON
// lines and never contain tokens. Dependency-free so it runs from the app image.
import { fileURLToPath } from 'node:url'

const IST_OFFSET_MS = (5 * 60 + 30) * 60_000
const HOUR_MS = 3_600_000
export const FULL_SYNC_IST_HOUR = 2
export const RETRY_DELAYS_MS = [2_000, 8_000, 30_000]
// Statuses that a retry can't fix before the next tick.
const NO_RETRY = new Set([401, 409, 429])
const REQUEST_TIMEOUT_MS = 310_000

// Hourly jobs, run in order after the sync. Each calls POST <path> with the named token.
// Reminders go before maintenance, so maintenance delivers the queued digests.
export const JOBS = [
  { name: 'reminders', path: '/api/admin/reminders', tokenEnv: 'JOBS_TOKEN' },
  { name: 'maintenance', path: '/api/admin/maintenance', tokenEnv: 'JOBS_TOKEN' },
]

/** The hour (0-23) in India Standard Time, a fixed +05:30 offset. */
export function istHour(date) {
  return new Date(date.getTime() + IST_OFFSET_MS).getUTCHours()
}

/** Milliseconds from `date` to the next top of an IST hour (never 0); IST is offset by half an hour from UTC. */
export function msUntilNextHour(date) {
  return HOUR_MS - ((date.getTime() + IST_OFFSET_MS) % HOUR_MS)
}

/** The sync mode for a tick: full only on the hourly tick at 02:00 IST. */
export function syncMode(date, isStartup) {
  return !isStartup && istHour(date) === FULL_SYNC_IST_HOUR ? 'full' : 'if_stale'
}

function syncChanged(body) {
  if (!body || typeof body !== 'object') return false
  return (body.rows_inserted ?? 0) + (body.rows_updated ?? 0) + (body.rows_staled ?? 0) > 0
}

/**
 * Builds a scheduler over injectable fetch, clock, sleep and log, so tests can
 * drive whole days of ticks without waiting.
 */
export function createScheduler({ baseUrl, env, fetchFn = fetch, now = () => new Date(), sleep, log }) {
  const base = baseUrl.replace(/\/+$/, '')

  // One POST with retries on network errors and 5xx; returns { status, body }.
  async function call(job, path, tokenEnv, body) {
    const token = env[tokenEnv] ?? ''
    for (let attempt = 0; ; attempt++) {
      const started = now().getTime()
      let status = 0
      let payload = null
      let error
      try {
        const res = await fetchFn(`${base}${path}`, {
          method: 'POST',
          headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
          body: body === undefined ? undefined : JSON.stringify(body),
          signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
        })
        status = res.status
        payload = await res.json().catch(() => null)
      } catch (err) {
        error = err?.cause?.code ?? err?.name ?? 'error'
      }
      const durationMs = now().getTime() - started
      const retryable = (status === 0 || status >= 500) && !NO_RETRY.has(status)
      const willRetry = retryable && attempt < RETRY_DELAYS_MS.length
      const ok = status >= 200 && status < 300
      log({
        level: ok ? 'info' : willRetry ? 'warn' : 'error',
        job,
        status: status || undefined,
        error,
        outcome: ok ? (payload?.status ?? 'ok') : willRetry ? 'retrying' : 'failed',
        attempt: attempt + 1,
        duration_ms: durationMs,
      })
      if (!willRetry) return { status, body: payload }
      await sleep(RETRY_DELAYS_MS[attempt])
    }
  }

  /** One scheduled run: sync, revalidate on change, then every hourly job. */
  async function tick(isStartup = false) {
    const mode = syncMode(now(), isStartup)
    const sync = await call(`sync:${mode}`, '/api/admin/sync', 'SYNC_TOKEN', { mode })
    if (sync.status >= 200 && sync.status < 300 && syncChanged(sync.body)) {
      await call('revalidate', '/api/internal/revalidate', 'SYNC_TOKEN')
    }
    for (const job of JOBS) {
      await call(job.name, job.path, job.tokenEnv)
    }
  }

  /**
   * Ticks at start, then at every top of the hour until `shouldStop` returns
   * true. A positive `tickMs` is the test clock: it ticks every `tickMs` instead.
   */
  async function run(shouldStop = () => false, tickMs = 0) {
    await tick(true)
    while (!shouldStop()) {
      await sleep(tickMs > 0 ? tickMs : msUntilNextHour(now()))
      if (shouldStop()) break
      await tick(false)
    }
  }

  return { call, tick, run }
}

function logLine(entry) {
  const clean = Object.fromEntries(Object.entries(entry).filter(([, v]) => v !== undefined))
  process.stdout.write(`${JSON.stringify({ time: new Date().toISOString(), ...clean })}\n`)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const missing = ['SYNC_TOKEN', 'JOBS_TOKEN'].filter((n) => (process.env[n] ?? '').length < 32)
  if (missing.length > 0) {
    logLine({ level: 'error', msg: 'scheduler: tokens missing or shorter than 32 characters', variables: missing })
    process.exit(1)
  }
  const scheduler = createScheduler({
    baseUrl: process.env.APP_INTERNAL_URL || 'http://127.0.0.1:3000',
    env: process.env,
    sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
    log: logLine,
  })
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => process.exit(0))
  // SCHEDULER_TICK_MS (test clock, unset in production) ticks every N ms instead of hourly.
  const tickMs = Number(process.env.SCHEDULER_TICK_MS ?? '')
  await scheduler.run(() => false, Number.isFinite(tickMs) && tickMs >= 1000 ? tickMs : 0)
}
