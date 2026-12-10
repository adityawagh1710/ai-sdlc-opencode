import fc from 'fast-check'
import { describe, expect, test } from 'vitest'
import { createTokenBucket, take, type BucketConfig } from './token-bucket'

const CFG: BucketConfig = { perMinute: 10, burst: 5 }

describe('take', () => {
  test('allows a burst, then refuses with the wait until the next token', () => {
    let state = { tokens: CFG.burst, last: 0 }
    for (let i = 0; i < CFG.burst; i++) {
      const r = take(state, 0, CFG)
      expect(r.allowed).toBe(true)
      state = r.state
    }
    const refused = take(state, 0, CFG)
    expect(refused).toMatchObject({ allowed: false, retryAfterMs: 6000 })
    expect(take(refused.state, 6000, CFG).allowed).toBe(true)
  })

  test('refills up to the burst, never beyond it', () => {
    const r = take({ tokens: 0, last: 0 }, 60 * 60_000, CFG)
    expect(r.allowed).toBe(true)
    expect(r.state.tokens).toBe(CFG.burst - 1)
  })

  test('does not change the state it was given', () => {
    const state = Object.freeze({ tokens: 2, last: 0 })
    take(state, 1000, CFG)
    expect(state).toEqual({ tokens: 2, last: 0 })
  })

  test('a clock that goes backwards adds no tokens', () => {
    expect(take({ tokens: 0, last: 10_000 }, 5_000, CFG).allowed).toBe(false)
  })

  test('in any 60 s window, allowed calls never exceed burst + per-minute rate', () => {
    fc.assert(
      fc.property(fc.array(fc.integer({ min: 0, max: 20_000 }), { minLength: 1, maxLength: 200 }), (gaps) => {
        let state = { tokens: CFG.burst, last: 0 }
        let now = 0
        const allowedAt: number[] = []
        for (const gap of gaps) {
          now += gap
          const r = take(state, now, CFG)
          if (r.allowed) allowedAt.push(now)
          state = r.state
        }
        for (const start of allowedAt) {
          const inWindow = allowedAt.filter((t) => t >= start && t < start + 60_000).length
          expect(inWindow).toBeLessThanOrEqual(CFG.burst + CFG.perMinute)
        }
      }),
    )
  })
})

test('createTokenBucket keeps state between calls and reports Retry-After seconds', () => {
  let clock = 0
  const bucket = createTokenBucket(CFG, () => clock)
  for (let i = 0; i < CFG.burst; i++) expect(bucket.take()).toEqual({ allowed: true, retryAfterSeconds: 0 })
  expect(bucket.take()).toEqual({ allowed: false, retryAfterSeconds: 6 })
  clock = 6000
  expect(bucket.take().allowed).toBe(true)
})
