import { afterEach, expect, test, vi } from 'vitest'
import { CatalogNotFound, getTitle, listReleases } from './api'

afterEach(() => vi.unstubAllGlobals())

function health(revision = '1:2026-12-09') {
  return new Response(null, { headers: { 'X-Catalog-Revision': revision } })
}

test('detail distinguishes missing titles', async () => {
  vi.stubGlobal(
    'fetch',
    vi
      .fn()
      .mockResolvedValueOnce(health())
      .mockResolvedValue(new Response(null, { status: 404 })),
  )
  await expect(getTitle(42)).rejects.toBeInstanceOf(CatalogNotFound)
})

test.each([
  () => Promise.reject(new Error('private connection error')),
  () => Promise.resolve(new Response('private upstream message', { status: 503 })),
  () => Promise.resolve(new Response('malformed JSON')),
])('upstream failures expose only a generic message', async (fetchResponse) => {
  vi.stubGlobal('fetch', vi.fn(fetchResponse).mockResolvedValueOnce(health()))
  await expect(listReleases()).rejects.toThrow('The catalog is unavailable. Please try again.')
})

test('list uses a tagged, time-limited loopback fetch', async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(health())
    .mockResolvedValue(Response.json({ items: [] }))
  vi.stubGlobal('fetch', fetch)
  expect(await listReleases(new URLSearchParams({ q: 'example' }))).toEqual({ items: [] })
  expect(fetch).toHaveBeenCalledWith(`http://127.0.0.1:${process.env.PORT || '3000'}/api/releases?q=example`, {
    next: { revalidate: 300, tags: ['catalog'] },
    headers: { 'X-Catalog-Revision': '1:2026-12-09' },
    redirect: 'error',
  })
})

test('detail uses a fresh revision for each read, even for the same title', async () => {
  const fetch = vi.fn()
  for (const revision of ['1', '2']) {
    fetch.mockResolvedValueOnce(health(revision)).mockResolvedValueOnce(Response.json({ id: 42 }))
  }
  vi.stubGlobal('fetch', fetch)
  await getTitle(42)
  await getTitle(42)
  expect(fetch.mock.calls.map(([, options]) => options.cache ?? options.headers['X-Catalog-Revision'])).toEqual([
    'no-store',
    '1',
    'no-store',
    '2',
  ])
})
