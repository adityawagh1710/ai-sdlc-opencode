import { afterEach, expect, test, vi } from 'vitest'
import { settleWithin } from './settle'

afterEach(() => vi.useRealTimers())

test('returns the value when the promise settles before the deadline', async () => {
  await expect(settleWithin(Promise.resolve(42), 100)).resolves.toEqual({ ready: true, value: 42 })
})

test('reports pending when the deadline passes first, leaving the promise usable', async () => {
  vi.useFakeTimers()
  let resolve!: (v: string) => void
  const slow = new Promise<string>((r) => (resolve = r))
  const early = settleWithin(slow, 100)
  await vi.advanceTimersByTimeAsync(100)
  await expect(early).resolves.toEqual({ ready: false })
  resolve('late')
  await expect(slow).resolves.toBe('late')
})

test('a fast rejection is left for the streamed branch to rethrow', async () => {
  const failing = Promise.reject(new Error('catalog down'))
  await expect(settleWithin(failing, 100)).resolves.toEqual({ ready: false })
  await expect(failing).rejects.toThrow('catalog down')
})

test('clears its timer once the promise wins', async () => {
  vi.useFakeTimers()
  await settleWithin(Promise.resolve('x'), 100)
  expect(vi.getTimerCount()).toBe(0)
})
