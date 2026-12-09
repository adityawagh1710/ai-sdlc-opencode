import { expect, test } from '@playwright/test'
import { call, uniqueEmail } from '../auth-client'
import { insertUser } from '../db'

const SAMPLES = 15

const median = (xs: number[]) => {
  const s = [...xs].sort((a, b) => a - b)
  return s[Math.floor(s.length / 2)] ?? 0
}

async function timed(email: string): Promise<number> {
  const start = performance.now()
  const res = await call('POST', '/api/auth/request-code', { email })
  const ms = performance.now() - start
  expect(res.status).toBe(202)
  return ms
}

// Known and unknown addresses answer in about the same time, so response time
// doesn't reveal who has an account.
test('request-code takes about as long for known and unknown addresses', async () => {
  const known: number[] = []
  const unknown: number[] = []
  for (let i = 0; i < SAMPLES; i++) {
    const email = uniqueEmail('timing-known')
    insertUser(email)
    known.push(await timed(email))
    unknown.push(await timed(uniqueEmail('timing-unknown')))
  }
  expect(Math.abs(median(known) - median(unknown))).toBeLessThan(50)
})
