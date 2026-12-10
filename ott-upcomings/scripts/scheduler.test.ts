import fc from 'fast-check'
import { describe, expect, test } from 'vitest'
import {
  createScheduler,
  istHour,
  JOBS,
  msUntilNextHour,
  RETRY_DELAYS_MS,
  syncMode,
  type LogEntry,
} from './scheduler.mjs'

const HOUR = 3_600_000
const env = { SYNC_TOKEN: 's'.repeat(40), JOBS_TOKEN: 'j'.repeat(40) }

/** A UTC instant for an IST wall-clock time on 2026-12-<day>. */
const ist = (day: number, hour: number, minute = 0) => new Date(Date.UTC(2026, 11, day, hour, minute) - 330 * 60_000)

interface Request {
  path: string
  body: unknown
  at: Date
  auth: string
}

type Reply = number | 'network'

/**
 * A scheduler on a fake clock: sleeping advances time (and jumps over any
 * `asleep` window, as a suspended laptop would), and every request is recorded.
 */
function harness(
  start: Date,
  opts: { reply?: (req: Request) => Reply; asleep?: [Date, Date]; syncBody?: object } = {},
) {
  let t = start.getTime()
  const requests: Request[] = []
  const logs: LogEntry[] = []
  const sleeps: number[] = []
  const scheduler = createScheduler({
    baseUrl: 'http://app:3000/',
    env,
    now: () => new Date(t),
    sleep: async (ms) => {
      sleeps.push(ms)
      t += ms
      const [from, to] = opts.asleep ?? []
      if (from && to && t > from.getTime() && t < to.getTime()) t = to.getTime()
    },
    log: (e) => logs.push(e),
    fetchFn: async (url, init) => {
      const req: Request = {
        path: new URL(url).pathname,
        body: init.body ? JSON.parse(String(init.body)) : undefined,
        at: new Date(t),
        auth: String((init.headers as Record<string, string>).Authorization),
      }
      requests.push(req)
      const reply = opts.reply?.(req) ?? 200
      if (reply === 'network') throw new TypeError('fetch failed', { cause: { code: 'ECONNREFUSED' } })
      const body = req.path === '/api/admin/sync' ? (opts.syncBody ?? { status: 'skipped' }) : { status: 'ok' }
      return new Response(JSON.stringify(body), { status: reply })
    },
  })
  const runFor = (hours: number) => {
    const end = start.getTime() + hours * HOUR
    return scheduler.run(() => t >= end)
  }
  return { scheduler, requests, logs, sleeps, runFor }
}

const syncs = (reqs: Request[]) => reqs.filter((r) => r.path === '/api/admin/sync')
const fulls = (reqs: Request[]) => syncs(reqs).filter((r) => (r.body as { mode: string }).mode === 'full')

describe('clock helpers', () => {
  test('IST hour and the next top of the hour', () => {
    expect(istHour(ist(9, 2, 0))).toBe(2)
    expect(istHour(ist(9, 23, 59))).toBe(23)
    expect(msUntilNextHour(ist(9, 10, 0))).toBe(HOUR)
    expect(msUntilNextHour(new Date(ist(9, 10, 59).getTime() + 59_000))).toBe(1000)
    // UTC 10:00 is IST 15:30: the next IST hour is half an hour away.
    expect(msUntilNextHour(new Date(Date.UTC(2026, 11, 9, 10, 0)))).toBe(HOUR / 2)
    expect(syncMode(ist(9, 2), false)).toBe('full')
    expect(syncMode(ist(9, 2), true)).toBe('if_stale')
    expect(syncMode(ist(9, 3), false)).toBe('if_stale')
  })
})

describe('scheduler', () => {
  test('a normal night has exactly one full sync, at 02:00 IST; each tick runs sync then the jobs', async () => {
    const h = harness(ist(9, 22, 0))
    await h.runFor(6)
    expect(fulls(h.requests).map((r) => r.at.toISOString())).toEqual([ist(10, 2).toISOString()])
    expect(syncs(h.requests)).toHaveLength(6) // start (22:00) plus ticks at 23:00 to 03:00
    const first = h.requests.slice(0, 1 + JOBS.length).map((r) => r.path)
    expect(first).toEqual(['/api/admin/sync', ...JOBS.map((j) => j.path)])
    expect(h.requests.every((r) => r.auth.startsWith('Bearer '))).toBe(true)
  })

  test('asleep through 02:00: no full sync, and an if_stale sync runs within the hour of waking', async () => {
    const wake = ist(10, 8, 30)
    const h = harness(ist(9, 22, 0), { asleep: [ist(9, 23, 0), wake] })
    await h.runFor(12)
    expect(fulls(h.requests)).toHaveLength(0)
    const after = syncs(h.requests).filter((r) => r.at >= wake)
    expect(after[0]?.at.getTime()).toBeLessThanOrEqual(ist(10, 9, 0).getTime())
    expect(after[0]?.body).toEqual({ mode: 'if_stale' })
  })

  test('network errors and 5xx are retried with backoff, then succeed', async () => {
    let failures = 2
    const h = harness(ist(9, 10), {
      reply: (r) => (r.path === '/api/admin/maintenance' && failures-- > 0 ? 'network' : 200),
    })
    await h.scheduler.tick(true)
    const maint = h.logs.filter((l) => l.job === 'maintenance')
    expect(maint.map((l) => l.outcome)).toEqual(['retrying', 'retrying', 'ok'])
    expect(maint[0]?.error).toBe('ECONNREFUSED')
    expect(h.sleeps).toEqual(RETRY_DELAYS_MS.slice(0, 2))
  })

  test('a persistent 5xx gives up after three retries', async () => {
    const h = harness(ist(9, 10), { reply: (r) => (r.path === '/api/admin/maintenance' ? 503 : 200) })
    await h.scheduler.tick(true)
    const maint = h.logs.filter((l) => l.job === 'maintenance')
    expect(maint).toHaveLength(1 + RETRY_DELAYS_MS.length)
    expect(maint.at(-1)).toMatchObject({ level: 'error', outcome: 'failed', status: 503 })
  })

  test.each([401, 409, 429])('%i is logged and not retried until the next hour', async (status) => {
    const h = harness(ist(9, 10), { reply: (r) => (r.path === '/api/admin/maintenance' ? status : 200) })
    await h.scheduler.tick(true)
    expect(h.requests.filter((r) => r.path === '/api/admin/maintenance')).toHaveLength(1)
    expect(h.logs.find((l) => l.job === 'maintenance')).toMatchObject({ level: 'error', status, outcome: 'failed' })
    expect(h.sleeps).toEqual([])
  })

  test('revalidates only after a sync that changed data', async () => {
    const changed = harness(ist(9, 10), { syncBody: { status: 'success', rows_inserted: 0, rows_updated: 3 } })
    await changed.scheduler.tick(true)
    expect(changed.requests.map((r) => r.path)).toContain('/api/internal/revalidate')

    const unchanged = harness(ist(9, 10), { syncBody: { status: 'success', rows_inserted: 0, rows_updated: 0 } })
    await unchanged.scheduler.tick(true)
    expect(unchanged.requests.map((r) => r.path)).not.toContain('/api/internal/revalidate')
  })

  test('logs name job, status and duration and never contain a token', async () => {
    const h = harness(ist(9, 10), { syncBody: { status: 'success', rows_inserted: 1 } })
    await h.scheduler.tick(true)
    expect(h.logs.map((l) => l.job)).toEqual(['sync:if_stale', 'revalidate', ...JOBS.map((j) => j.name)])
    for (const l of h.logs) expect(l).toMatchObject({ status: 200, duration_ms: expect.any(Number) })
    const text = JSON.stringify(h.logs)
    expect(text).not.toContain(env.SYNC_TOKEN)
    expect(text).not.toContain(env.JOBS_TOKEN)
  })

  test('every IST day gets exactly one full sync when awake all day', async () => {
    await fc.assert(
      fc.asyncProperty(
        fc.integer({ min: 0, max: 60 * 24 * 30 }),
        fc.integer({ min: 24, max: 96 }),
        async (startMinute, hours) => {
          const start = new Date(ist(1, 0).getTime() + startMinute * 60_000)
          const h = harness(start)
          await h.runFor(hours)
          const end = start.getTime() + hours * HOUR
          const fullTimes = fulls(h.requests).map((r) => r.at.getTime())
          // Every 02:00 IST strictly after start (the start tick is if_stale) and before end gets one
          // full sync; runFor stops once the clock reaches end, so a tick due exactly at end never runs.
          const expected: number[] = []
          for (let d = ist(0, 2).getTime(); d < end; d += 24 * HOUR) {
            if (d > start.getTime()) expected.push(d)
          }
          expect(fullTimes).toEqual(expected)
        },
      ),
      { numRuns: 60, examples: [[0, 26]] },
    )
  })
})

describe('jobs and the test clock', () => {
  test('reminders run before maintenance, both with the jobs token', async () => {
    const h = harness(ist(9, 10))
    await h.scheduler.tick(false)
    const jobs = h.requests.slice(1)
    expect(jobs.map((r) => r.path)).toEqual(['/api/admin/reminders', '/api/admin/maintenance'])
    expect(jobs.every((r) => r.auth === `Bearer ${env.JOBS_TOKEN}`)).toBe(true)
  })

  test('a positive tickMs ticks at that interval instead of the top of the hour', async () => {
    const h = harness(ist(9, 10, 17))
    const syncs = () => h.requests.filter((r) => r.path === '/api/admin/sync').length
    await h.scheduler.run(() => syncs() >= 3, 5_000)
    expect(h.sleeps).toEqual([5_000, 5_000])
    expect(syncs()).toBe(3)
  })
})
