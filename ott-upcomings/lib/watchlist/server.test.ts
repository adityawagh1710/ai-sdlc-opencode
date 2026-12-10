import { afterEach, beforeEach, expect, test, vi } from 'vitest'

const cookie = vi.hoisted(() => ({ value: undefined as string | undefined }))
vi.mock('next/headers', () => ({
  cookies: async () => ({ get: () => (cookie.value ? { value: cookie.value } : undefined) }),
}))

const { watchlistWindow } = await import('./server')

beforeEach(() => {
  cookie.value = undefined
})
afterEach(() => vi.unstubAllGlobals())

function respond(status: number, body?: unknown) {
  const fetchMock = vi.fn(async () => new Response(body === undefined ? null : JSON.stringify(body), { status }))
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

test('signed out: no request and no highlights', async () => {
  const fetchMock = respond(200, { titles: [] })
  const w = await watchlistWindow('2027-01-01', '2027-01-31')
  expect(fetchMock).not.toHaveBeenCalled()
  expect(w.days.size + w.titles.size).toBe(0)
})

test('signed in: reads the window with the session cookie and collects days and titles', async () => {
  cookie.value = 'tok'
  const fetchMock = respond(200, { titles: [{ title_id: 7, days: ['2027-01-19'] }] })
  const w = await watchlistWindow('2027-01-01', '2027-01-31')
  const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
  expect(url).toMatch(/\/api\/watchlist\?from=2027-01-01&to=2027-01-31$/)
  expect(new Headers(init.headers).get('Cookie')).toBe('__Host-ott_session=tok')
  expect([...w.days]).toEqual(['2027-01-19'])
  expect([...w.titles]).toEqual([7])
})

test.each([
  ['an expired session (401)', 401],
  ['a failing account service', 500],
])('%s highlights nothing instead of breaking the page', async (_name, status) => {
  cookie.value = 'tok'
  respond(status, { error: { code: 'x' } })
  const w = await watchlistWindow('2027-01-01', '2027-01-31')
  expect(w.days.size + w.titles.size).toBe(0)
})
