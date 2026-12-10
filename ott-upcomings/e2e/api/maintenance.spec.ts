import { expect, test } from '@playwright/test'

import { APP } from '../auth-client'
import fakes from '../fakes/config.json' with { type: 'json' }

// The main app has JOBS_TOKEN set and no SYNC_TOKEN (scripts/e2e-server.mjs).
const maintenance = (headers: Record<string, string>) =>
  fetch(`${APP}/api/admin/maintenance`, { method: 'POST', headers: { 'X-Forwarded-For': '198.19.0.1', ...headers } })

test('the sync token is rejected with 401, and so is no token', async () => {
  const attempts: Record<string, string>[] = [{ Authorization: `Bearer ${fakes.syncToken}` }, {}]
  for (const headers of attempts) {
    const res = await maintenance(headers)
    expect(res.status).toBe(401)
    expect((await res.json()).error.code).toBe('unauthorized')
  }
})

test('the jobs token runs the clean-up without an Origin header', async () => {
  const res = await maintenance({ Authorization: `Bearer ${fakes.jobsToken}` })
  expect(res.status).toBe(200)
  expect(await res.json()).toMatchObject({ pending_accounts: expect.any(Number), sessions: expect.any(Number) })
})

test('a flood of no-token calls does not rate limit the jobs token', async () => {
  const ip = { 'X-Forwarded-For': '198.19.0.77' }
  const statuses: number[] = []
  for (let i = 0; i < 20; i++) {
    const res = await maintenance(ip)
    statuses.push(res.status)
    const code = (await res.json()).error.code
    expect(code).toBe(res.status === 429 ? 'rate_limited' : 'unauthorized')
  }
  expect(new Set(statuses)).toEqual(new Set([401, 429]))
  const res = await maintenance({ ...ip, Authorization: `Bearer ${fakes.jobsToken}` })
  expect(res.status).toBe(200)
})
