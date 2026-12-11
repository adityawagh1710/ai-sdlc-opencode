import { afterEach, expect, test, vi } from 'vitest'
import {
  dismissWatchlistMessage,
  getWatchlistState,
  hydrateWatchlist,
  resetWatchlist,
  setTitleLists,
  toggleWatchlist,
} from './store'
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

test('a title only on a named list stays watched while the bookmark adds and removes it from the default list', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => Response.json({ entry: {} })),
  )
  hydrateWatchlist([], [4])
  expect(getWatchlistState().otherIds.has(4)).toBe(true)
  expect(await toggleWatchlist(4)).toBe('added')
  expect(getWatchlistState().ids.has(4)).toBe(true)
  expect(await toggleWatchlist(4)).toBe('removed')
  expect(getWatchlistState().ids.has(4)).toBe(false)
  expect(getWatchlistState().otherIds.has(4)).toBe(true)
})

test('setTitleLists records picker changes and messages only once the store is ready', () => {
  setTitleLists(5, true, false)
  expect(getWatchlistState().ids.has(5)).toBe(false)
  hydrateWatchlist([])
  setTitleLists(5, false, true)
  expect(getWatchlistState().otherIds.has(5)).toBe(true)
  setTitleLists(5, true, false, 'x')
  expect(getWatchlistState().ids.has(5)).toBe(true)
  expect(getWatchlistState().otherIds.has(5)).toBe(false)
  expect(getWatchlistState().message).toBe('x')
})

test('a refresh while a toggle is in flight keeps its optimistic state, and keeps a rollback message', async () => {
  let finish: (r: Response) => void = () => {}
  vi.stubGlobal(
    'fetch',
    vi.fn(() => new Promise<Response>((resolve) => (finish = resolve))),
  )
  hydrateWatchlist([5])
  const adding = toggleWatchlist(7)
  hydrateWatchlist([5])
  expect(getWatchlistState().ids.has(7)).toBe(true)
  finish(new Response(JSON.stringify({ error: { code: 'internal' } }), { status: 500 }))
  expect(await adding).toBe('failed')
  const message = getWatchlistState().message
  expect(message).toMatch(/Couldn't add/)
  hydrateWatchlist([5])
  expect(getWatchlistState().message).toBe(message)
  expect(getWatchlistState().ids.has(7)).toBe(false)
})
