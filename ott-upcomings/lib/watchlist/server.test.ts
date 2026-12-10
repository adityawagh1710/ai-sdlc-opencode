import { afterEach, beforeEach, expect, test, vi } from 'vitest'

const cookie = vi.hoisted(() => ({ value: undefined as string | undefined }))
vi.mock('next/headers', () => ({
  cookies: async () => ({ get: () => (cookie.value ? { value: cookie.value } : undefined) }),
}))

const { listData, listsData, personalRowsData, watchlistIds, watchlistWindow } = await import('./server')
const { NotFoundError } = await import('@/lib/auth/server')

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

test('the home rows read titles from every list, not just the default list', async () => {
  cookie.value = 'tok'
  const fetchMock = vi.fn(async (url: string) =>
    Response.json(url.includes('/api/me/platforms') ? { platforms: [] } : { entries: [{ title_id: 9 }] }),
  )
  vi.stubGlobal('fetch', fetchMock)
  const data = await personalRowsData()
  const urls = fetchMock.mock.calls.map(([url]) => url)
  expect(urls.some((u) => u.endsWith('/api/watchlist?scope=all'))).toBe(true)
  expect(data?.entries.map((e) => e.title_id)).toEqual([9])
})

test('signed out: the list reads make no request and return null', async () => {
  const fetchMock = respond(200, {})
  expect(await listsData()).toBeNull()
  expect(await listData(3)).toBeNull()
  expect(await watchlistIds()).toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
})

test('signed in: lists, one list, and the ids split by default and named lists', async () => {
  cookie.value = 'tok'
  const list = { id: 3, name: 'Kids', is_default: false, item_count: 0, created_at: 't' }
  let fetchMock = respond(200, { lists: [list] })
  expect(await listsData()).toEqual([list])
  expect((fetchMock.mock.calls[0] as unknown as [string])[0]).toMatch(/\/api\/lists$/)
  fetchMock = respond(200, { list, entries: [] })
  expect(await listData(3)).toEqual({ list, entries: [] })
  expect((fetchMock.mock.calls[0] as unknown as [string])[0]).toMatch(/\/api\/lists\/3$/)
  respond(200, { title_ids: [1, 2], default_ids: [1], other_ids: [2] })
  expect(await watchlistIds()).toEqual({ defaultIds: [1], otherIds: [2] })
})

test("another user's or a missing list throws NotFoundError; an expired session is null", async () => {
  cookie.value = 'tok'
  respond(404, { error: { code: 'not_found' } })
  await expect(listData(9)).rejects.toBeInstanceOf(NotFoundError)
  respond(401, {})
  expect(await listData(9)).toBeNull()
  expect(await listsData()).toBeNull()
})
