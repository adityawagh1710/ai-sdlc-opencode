import { expect, test, type APIRequestContext, type APIResponse } from '@playwright/test'

// Every test uses its own client address so per-IP rate limits never interfere.
let ipCounter = 10
function client(): Record<string, string> {
  ipCounter += 1
  return { 'X-Forwarded-For': `198.51.100.${ipCounter}` }
}

interface Release {
  platform: string
  release_date: string | null
  date_precision: 'day' | 'month' | 'tba'
  status: 'upcoming' | 'released' | 'stale'
  source: string
}
interface Title {
  id: number
  name: string
  type: string
  season: number | null
  languages: string[]
  genres: string[]
  metadata_source: string
  releases: Release[]
}
interface ListBody {
  items: Title[]
  page: number
  page_size: number
  total: number
  last_updated: string | null
}

async function list(request: APIRequestContext, query = ''): Promise<{ res: APIResponse; body: ListBody }> {
  const res = await request.get(`/api/releases${query}`, { headers: client() })
  expect(res.status(), await res.text()).toBe(200)
  return { res, body: (await res.json()) as ListBody }
}

async function expectError(res: APIResponse, status: number, code: string) {
  expect(res.status()).toBe(status)
  expect(res.headers()['content-type']).toContain('application/json')
  expect(res.headers()['cache-control']).toBe('no-store')
  expect(res.headers()['etag']).toBeUndefined()
  const body = await res.json()
  expect(body.error.code).toBe(code)
  expect(typeof body.error.message).toBe('string')
}

function must<T>(value: T | null | undefined, what = 'value'): T {
  if (value === null || value === undefined) throw new Error(`expected ${what}`)
  return value
}

// IST calendar date (YYYY-MM-DD) n days from today.
function istDate(offsetDays: number): string {
  const ist = new Date(Date.now() + 5.5 * 3600_000 + offsetDays * 86_400_000)
  return ist.toISOString().slice(0, 10)
}

test.describe('list', () => {
  test('default listing: upcoming titles, page 1, 20 per page, with caching headers', async ({ request }) => {
    const { res, body } = await list(request)
    expect(body.page).toBe(1)
    expect(body.page_size).toBe(20)
    expect(body.items).toHaveLength(20)
    expect(body.total).toBeGreaterThan(20)
    expect(body.last_updated).toBeNull()
    for (const t of body.items) {
      expect(t.releases.length).toBeGreaterThan(0)
      for (const r of t.releases) expect(r.status).toBe('upcoming')
    }
    expect(res.headers()['cache-control']).toBe('public, max-age=60, stale-while-revalidate=600')
    expect(res.headers()['x-content-type-options']).toBe('nosniff')
    expect(res.headers()['etag']).toMatch(/^W\/"v\d+-\d{8}-[0-9a-f]+"$/)
  })

  test('same title on two platforms is one item with two releases', async ({ request }) => {
    const { body } = await list(request, '?q=monsoon')
    expect(body.items).toHaveLength(1)
    expect(
      must(body.items[0])
        .releases.map((r) => r.platform)
        .sort(),
    ).toEqual(['netflix', 'prime-video'])
  })

  test('seasons are separate titles', async ({ request }) => {
    const { body } = await list(request, `?q=code+saffron`)
    expect(body.items.map((t) => t.season).sort()).toEqual([3, 4])
  })

  test('filters: platform + type, repeated platform, genre, language', async ({ request }) => {
    let { body } = await list(request, '?platform=netflix&type=movie')
    expect(body.items.length).toBeGreaterThan(0)
    for (const t of body.items) {
      expect(t.type).toBe('movie')
      for (const r of t.releases) expect(r.platform).toBe('netflix')
    }
    ;({ body } = await list(request, '?platform=zee5&platform=hoichoi'))
    for (const t of body.items) for (const r of t.releases) expect(['zee5', 'hoichoi']).toContain(r.platform)
    ;({ body } = await list(request, '?genre=thriller'))
    for (const t of body.items) expect(t.genres).toContain('thriller')
    ;({ body } = await list(request, '?language=ta'))
    expect(body.items.length).toBeGreaterThan(0)
    for (const t of body.items) expect(t.languages).toContain('ta')
  })

  test('search is case-insensitive substring and literal', async ({ request }) => {
    let { body } = await list(request, '?q=ONSOO')
    expect(body.items.map((t) => t.name)).toEqual(['Monsoon Protocol'])
    ;({ body } = await list(request, '?q=fe'))
    expect(body.items.map((t) => t.name)).toContain('The Last Ferry')
    for (const q of ['"a" OR title:*', 'NEAR(x)', "%_'", "x'); DROP TABLE releases;--"]) {
      const r = await list(request, `?q=${encodeURIComponent(q)}`)
      expect(r.body.total).toBe(0)
    }
    const after = await list(request)
    expect(after.body.total).toBeGreaterThan(20)
  })

  test('IST date window includes only exact dates in range', async ({ request }) => {
    const { body } = await list(request, `?from=${istDate(0)}&to=${istDate(6)}&page_size=50`)
    expect(body.items.length).toBeGreaterThan(0)
    const start = Date.parse(`${istDate(0)}T00:00:00+05:30`)
    const end = Date.parse(`${istDate(7)}T00:00:00+05:30`)
    for (const t of body.items) {
      for (const r of t.releases) {
        expect(r.date_precision).toBe('day')
        const at = Date.parse(must(r.release_date))
        expect(at).toBeGreaterThanOrEqual(start)
        expect(at).toBeLessThan(end)
      }
    }
  })

  test('past releases appear as released inside a window covering them', async ({ request }) => {
    const { body } = await list(request, `?from=${istDate(-5)}&to=${istDate(-1)}`)
    const velvet = body.items.find((t) => t.name === 'Velvet Heist')
    expect(velvet?.releases[0]?.status).toBe('released')
  })

  test('sorting: date_asc puts exact dates before month and TBA; other sorts accepted', async ({ request }) => {
    const { body } = await list(request, '?platform=netflix&page_size=50')
    const precisions = body.items.map((t) => must(t.releases[0]).date_precision)
    const firstMonth = precisions.indexOf('month')
    const lastDay = precisions.lastIndexOf('day')
    expect(firstMonth).toBeGreaterThan(lastDay)
    expect(precisions[precisions.length - 1]).toBe('tba')
    for (const sort of ['date_desc', 'popularity', 'title_asc']) {
      const r = await list(request, `?sort=${sort}`)
      expect(r.body.items.length).toBeGreaterThan(0)
    }
    const byTitle = (await list(request, '?sort=title_asc&page_size=50')).body.items.map((t) => t.name.toLowerCase())
    expect([...byTitle].sort()).toEqual(byTitle)
  })

  test('pagination and page beyond the end', async ({ request }) => {
    const first = await list(request, '?page_size=5')
    const second = await list(request, '?page_size=5&page=2')
    expect(second.body.items).toHaveLength(5)
    expect(must(second.body.items[0]).id).not.toBe(must(first.body.items[0]).id)
    const beyond = await list(request, '?page=999')
    expect(beyond.body.items).toEqual([])
    expect(beyond.body.total).toBe(first.body.total)
  })

  test('ETag and 304', async ({ request }) => {
    const headers = client()
    const first = await request.get('/api/releases?platform=zee5', { headers })
    const etag = must(first.headers()['etag'], 'etag')
    const again = await request.get('/api/releases?platform=zee5', { headers: { ...headers, 'If-None-Match': etag } })
    expect(again.status()).toBe(304)
    expect(await again.body()).toHaveLength(0)
    const other = await request.get('/api/releases?platform=netflix', {
      headers: { ...headers, 'If-None-Match': etag },
    })
    expect(other.status()).toBe(200)
  })
})

test.describe('validation and limits', () => {
  for (const [query, label] of [
    ['?platform=hulu-fake', 'unknown facet value'],
    ['?orderBy=title', 'unknown parameter'],
    ['?q=a', 'search too short'],
    [`?q=${'x'.repeat(81)}`, 'search too long'],
    ['?page_size=500', 'page size above cap'],
    ['?from=2026-12-31&to=2026-12-01', 'to before from'],
    ['?from=2026-12-01&to=2027-02-15', 'window too long'],
    ['?from=2026-13-01&to=2026-12-31', 'malformed date'],
    ['?sort=random', 'unknown sort'],
  ] as const) {
    test(`400 invalid_param: ${label}`, async ({ request }) => {
      const res = await request.get(`/api/releases${query}`, { headers: client() })
      await expectError(res, 400, 'invalid_param')
      expect(await res.text()).not.toContain('hulu-fake')
    })
  }

  test('414 for an over-long query string', async ({ request }) => {
    const res = await request.get(`/api/releases?q=${'a'.repeat(2100)}`, { headers: client() })
    await expectError(res, 414, 'uri_too_long')
  })

  test('413 for an oversized body', async ({ request }) => {
    const res = await request.fetch('/api/releases', {
      method: 'GET',
      headers: { ...client(), 'Content-Type': 'application/octet-stream' },
      data: Buffer.alloc(1 << 20),
    })
    await expectError(res, 413, 'payload_too_large')
  })

  test('429 with Retry-After after the burst; other clients unaffected', async ({ request }) => {
    const headers = client()
    let limited: APIResponse | undefined
    for (let i = 0; i < 40 && !limited; i++) {
      const res = await request.get('/api/health', { headers })
      if (res.status() === 429) limited = res
    }
    expect(limited, 'expected a 429 within 40 requests').toBeDefined()
    await expectError(must(limited), 429, 'rate_limited')
    expect(Number(must(limited).headers()['retry-after'])).toBeGreaterThanOrEqual(1)
    const other = await request.get('/api/health', { headers: client() })
    expect(other.status()).toBe(200)
  })
})

test.describe('detail and suggestions', () => {
  test('detail returns the full title with release sources', async ({ request }) => {
    const { body } = await list(request, '?q=monsoon')
    const res = await request.get(`/api/releases/${must(body.items[0]).id}`, { headers: client() })
    expect(res.status()).toBe(200)
    const d = await res.json()
    expect(d.name).toBe('Monsoon Protocol')
    expect(d.synopsis.length).toBeGreaterThan(10)
    expect(d.cast).toContain('Aarav Mehta')
    expect(d.trailer_url).toMatch(/^https:\/\/www\.youtube\.com\//)
    expect(d.releases).toHaveLength(2)
    expect(d.releases[0].sources).toEqual(['seed'])
    expect(res.headers()['etag']).toBeTruthy()
  })

  test('detail 404 and 400', async ({ request }) => {
    await expectError(await request.get('/api/releases/999999', { headers: client() }), 404, 'not_found')
    await expectError(await request.get('/api/releases/abc', { headers: client() }), 400, 'invalid_param')
  })

  test('suggestions: at most 8, best match first', async ({ request }) => {
    const res = await request.get('/api/releases/suggest?q=pa', { headers: client() })
    expect(res.status()).toBe(200)
    const { items } = await res.json()
    expect(items.length).toBeGreaterThan(0)
    expect(items.length).toBeLessThanOrEqual(8)
    expect(items[0].name.toLowerCase().startsWith('pa')).toBe(true)
    await expectError(await request.get('/api/releases/suggest?q=a', { headers: client() }), 400, 'invalid_param')
  })
})
