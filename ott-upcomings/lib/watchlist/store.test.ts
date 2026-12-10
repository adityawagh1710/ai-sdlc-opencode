import { afterEach, expect, test, vi } from 'vitest'
import { dismissWatchlistMessage, getWatchlistState, hydrateWatchlist, resetWatchlist, toggleWatchlist } from './store'
import { offsetStatus, leadLabel, type ReminderOffset } from './types'

afterEach(() => {
  resetWatchlist()
  vi.unstubAllGlobals()
})

function respond(...statuses: number[]) {
  const calls: { method?: string; url: string; body?: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ method: init?.method, url, body: init?.body ? String(init.body) : undefined })
      const status = statuses.shift() ?? 200
      return new Response(status === 204 ? null : JSON.stringify({ error: { code: 'rate_limited' } }), { status })
    }),
  )
  return calls
}

test('signed-out and not-yet-loaded states never call the API', async () => {
  const calls = respond()
  expect(await toggleWatchlist(1)).toBe('busy')
  hydrateWatchlist(null)
  expect(await toggleWatchlist(1)).toBe('signed-out')
  expect(calls).toHaveLength(0)
})

test('adding and removing are optimistic and call the API', async () => {
  const calls = respond(200, 204)
  hydrateWatchlist([5])
  const adding = toggleWatchlist(7, 'netflix')
  expect(getWatchlistState().ids.has(7)).toBe(true)
  expect(await adding).toBe('added')
  expect(calls[0]).toMatchObject({
    method: 'PUT',
    url: '/api/watchlist',
    body: '{"title_id":7,"preferred_platform":"netflix"}',
  })
  expect(await toggleWatchlist(5)).toBe('removed')
  expect(calls[1]).toMatchObject({ method: 'DELETE', url: '/api/watchlist?title_id=5' })
  expect([...getWatchlistState().ids]).toEqual([7])
})

test('a failed add rolls back and sets a message; a second click while pending is ignored', async () => {
  respond(429, 500)
  hydrateWatchlist([])
  const first = toggleWatchlist(9)
  expect(await toggleWatchlist(9)).toBe('busy')
  expect(await first).toBe('failed')
  expect(getWatchlistState().ids.has(9)).toBe(false)
  expect(getWatchlistState().message).toMatch(/Couldn't add.*Too many attempts/)
  dismissWatchlistMessage()
  expect(getWatchlistState().message).toBeNull()
  hydrateWatchlist([9])
  expect(await toggleWatchlist(9)).toBe('failed')
  expect(getWatchlistState().ids.has(9)).toBe(true)
  expect(getWatchlistState().message).toMatch(/Couldn't remove/)
})

test('offset labels and statuses read naturally', () => {
  const o = (state: ReminderOffset['state'], due: string | null = null): ReminderOffset => ({
    offset: '1d',
    state,
    due_at: null,
    due_at_ist: due,
    platform: null,
  })
  expect(leadLabel('1w')).toBe('A week before')
  expect(offsetStatus(o('scheduled', '12 Dec, 09:00 IST'))).toBe('Emails 12 Dec, 09:00 IST')
  expect(offsetStatus(o('scheduled'))).toBe('Scheduled')
  expect(offsetStatus(o('waiting'))).toMatch(/exact release date/)
  expect(offsetStatus(o('paused'))).toMatch(/Paused/)
  expect(offsetStatus(o('sent'))).toBe('Sent')
  expect(offsetStatus(o('skipped'))).toMatch(/already passed/)
  expect(offsetStatus(o('suppressed'))).toMatch(/emails are off/)
})
