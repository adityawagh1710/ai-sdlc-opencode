import { afterEach, beforeEach, expect, test, vi } from 'vitest'

const revalidateTag = vi.fn()
vi.mock('next/cache', () => ({ revalidateTag: (...args: unknown[]) => revalidateTag(...args) }))
vi.mock('@/lib/catalog/api', () => ({ catalogTag: 'catalog' }))

const TOKEN = 'x'.repeat(40)

async function freshRoute() {
  vi.resetModules()
  return (await import('./route')).POST
}

function request(auth?: string, headers: Record<string, string> = {}) {
  return new Request('http://localhost/api/internal/revalidate', {
    method: 'POST',
    headers: { ...(auth ? { Authorization: auth } : {}), ...headers },
  })
}

async function errorCode(res: Response) {
  return ((await res.json()) as { error: { code: string; message: string } }).error
}

beforeEach(() => {
  vi.stubEnv('SYNC_TOKEN', TOKEN)
  revalidateTag.mockReset()
})
afterEach(() => vi.unstubAllEnvs())

test('every response is no-store, and the valid token revalidates the catalog', async () => {
  const POST = await freshRoute()
  const ok = POST(request(`Bearer ${TOKEN}`))
  expect(ok.status).toBe(204)
  expect(ok.headers.get('Cache-Control')).toBe('no-store')
  expect(revalidateTag).toHaveBeenCalledWith('catalog', { expire: 0 })

  const bad = POST(request('Bearer wrong'))
  expect(bad.status).toBe(401)
  expect(bad.headers.get('Cache-Control')).toBe('no-store')

  vi.stubEnv('SYNC_TOKEN', '')
  const disabled = POST(request(`Bearer ${TOKEN}`))
  expect(disabled.status).toBe(503)
  expect(disabled.headers.get('Cache-Control')).toBe('no-store')
})

test('a declared body over 16 KB is 413 and revalidates nothing', async () => {
  const POST = await freshRoute()
  const res = POST(request(`Bearer ${TOKEN}`, { 'Content-Length': String(1 << 20) }))
  expect(res.status).toBe(413)
  expect(await errorCode(res)).toMatchObject({ code: 'payload_too_large', message: expect.any(String) })
  expect(res.headers.get('Cache-Control')).toBe('no-store')
  expect(revalidateTag).not.toHaveBeenCalled()
})

test('wrong tokens get 401, then 429 with Retry-After, and never block the valid token', async () => {
  const POST = await freshRoute()
  const codes: number[] = []
  let limited: Response | undefined
  for (let i = 0; i < 20; i++) {
    const res = POST(request(i % 2 ? 'Bearer wrong' : undefined))
    codes.push(res.status)
    if (res.status === 429) limited = res
  }
  expect(codes.slice(0, 5)).toEqual([401, 401, 401, 401, 401])
  expect(codes.at(-1)).toBe(429)
  expect(limited?.headers.get('Retry-After')).toMatch(/^[1-9]\d*$/)
  expect(await errorCode(limited as Response)).toMatchObject({ code: 'rate_limited' })
  expect(POST(request(`Bearer ${TOKEN}`)).status).toBe(204)
})
