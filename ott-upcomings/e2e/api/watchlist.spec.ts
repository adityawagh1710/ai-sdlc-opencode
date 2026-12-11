import { expect, test } from '@playwright/test'
import { APP, call, signIn, uniqueEmail, uniqueIP } from '../auth-client'
import facets from '../../internal/releases/facets.json' with { type: 'json' }
import { fillWatchlist, remindApp, signInAt } from './remind-helpers'

interface Item {
  id: number
  releases: { platform: string }[]
}

async function firstTitle(): Promise<Item> {
  const res = await fetch(`${APP}/api/releases?page_size=1`, { headers: { 'X-Forwarded-For': '198.18.250.1' } })
  const [item] = ((await res.json()) as { items: Item[] }).items
  if (!item) throw new Error('the seeded catalog is empty')
  return item
}

test('watchlist routes need a session: 401', async () => {
  for (const [method, path, body] of [
    ['GET', '/api/watchlist', undefined],
    ['PUT', '/api/watchlist', { title_id: 1 }],
    ['DELETE', '/api/watchlist?title_id=1', undefined],
  ] as const) {
    const res = await call(method, path, body)
    expect(res.status, `${method} ${path}`).toBe(401)
  }
})

test('an unknown title is 404, and a bad id or a platform the title is not on is 400', async () => {
  const token = await signIn(uniqueEmail('wl-errors'))
  const title = await firstTitle()
  const notFound = await call('PUT', '/api/watchlist', { title_id: 999_999_999 }, { cookie: token })
  expect(notFound.status).toBe(404)
  for (const [body, code] of [
    [{ title_id: 0 }, 'invalid_param'],
    [{ title_id: 'x' }, 'invalid_param'],
  ] as const) {
    const res = await call('PUT', '/api/watchlist', body, { cookie: token })
    expect(res.status).toBe(400)
    expect(((await res.json()) as { error: { code: string } }).error.code).toBe(code)
  }
  const elsewhere = facets.platforms.find((p) => !title.releases.some((r) => r.platform === p))
  const wrong = await call(
    'PUT',
    '/api/watchlist',
    { title_id: title.id, preferred_platform: elsewhere },
    { cookie: token },
  )
  expect(wrong.status).toBe(400)

  const added = await call('PUT', '/api/watchlist', { title_id: title.id }, { cookie: token })
  expect(added.status).toBe(200)
  const again = await call('PUT', '/api/watchlist', { title_id: title.id }, { cookie: token })
  expect(again.status).toBe(200)
  const ids = await call('GET', '/api/watchlist?ids_only=1', undefined, { cookie: token })
  expect(((await ids.json()) as { title_ids: number[] }).title_ids).toEqual([title.id])
})

test('the 501st watchlist title is refused with 409 limit_reached', async () => {
  const email = uniqueEmail('wl-cap')
  const token = await signInAt(remindApp, email)
  const extra = fillWatchlist(email, 500)
  const res = await call('PUT', '/api/watchlist', { title_id: extra }, { cookie: token, base: remindApp })
  expect(res.status).toBe(409)
  expect(((await res.json()) as { error: { code: string } }).error.code).toBe('limit_reached')
})

test('scope=all removes a title from every list; a bad scope is 400 and unknown titles are 404', async () => {
  const token = await signIn(uniqueEmail('wl-remove-all'))
  const title = await firstTitle()
  const created = await call('POST', '/api/lists', { name: 'Kids' }, { cookie: token })
  expect(created.status).toBe(201)
  const kids = ((await created.json()) as { list: { id: number } }).list.id
  expect((await call('PUT', '/api/watchlist', { title_id: title.id }, { cookie: token })).status).toBe(200)
  expect((await call('PUT', `/api/lists/${kids}/items/${title.id}`, undefined, { cookie: token })).status).toBe(200)

  const badScope = await call('DELETE', `/api/watchlist?title_id=${title.id}&scope=some`, undefined, { cookie: token })
  expect(badScope.status).toBe(400)
  expect(((await badScope.json()) as { error: { code: string; message: string } }).error).toMatchObject({
    code: 'invalid_param',
    message: expect.any(String),
  })
  for (const path of [
    '/api/watchlist?title_id=999999999',
    '/api/watchlist?title_id=999999999&scope=all',
    `/api/lists/${kids}/items/999999999`,
  ]) {
    const res = await call('DELETE', path, undefined, { cookie: token })
    expect(res.status, path).toBe(404)
    expect(((await res.json()) as { error: { code: string } }).error.code, path).toBe('not_found')
  }

  const removed = await call('DELETE', `/api/watchlist?title_id=${title.id}&scope=all`, undefined, { cookie: token })
  expect(removed.status).toBe(204)
  const ids = await call('GET', '/api/watchlist?ids_only=1', undefined, { cookie: token })
  expect(((await ids.json()) as { title_ids: number[] }).title_ids).toEqual([])
  const notOnList = await call('DELETE', `/api/lists/${kids}/items/${title.id}`, undefined, { cookie: token })
  expect(notOnList.status).toBe(204)
})

test('a JSON body over 16 KB sent chunked, with no Content-Length, is 413 payload_too_large', async () => {
  const token = await signIn(uniqueEmail('wl-chunked'))
  const chunk = new TextEncoder().encode(`{"title_id":1,"pad":"${'a'.repeat(20 << 10)}"}`)
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (let i = 0; i < chunk.length; i += 4096) controller.enqueue(chunk.slice(i, i + 4096))
      controller.close()
    },
  })
  const res = await fetch(`${APP}/api/watchlist`, {
    method: 'PUT',
    headers: {
      'Content-Type': 'application/json',
      Cookie: `__Host-ott_session=${token}`,
      Origin: APP,
      'X-Forwarded-For': uniqueIP(),
    },
    body,
    duplex: 'half',
  } as RequestInit & { duplex: 'half' })
  expect(res.status).toBe(413)
  expect(((await res.json()) as { error: { code: string } }).error.code).toBe('payload_too_large')
})
