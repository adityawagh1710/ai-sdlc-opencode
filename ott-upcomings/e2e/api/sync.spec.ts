import { expect, test, type APIRequestContext } from '@playwright/test'

import fakes from '../fakes/config.json' with { type: 'json' }

// Sync app A uses the fake TMDB and Watchmode servers; app B has no API keys;
// the main app (baseURL) has no SYNC_TOKEN. See scripts/e2e-server.mjs.
const syncApp = `http://127.0.0.1:${fakes.syncPort}`
const noKeysApp = `http://127.0.0.1:${fakes.noKeysPort}`
const tmdbControl = `http://127.0.0.1:${fakes.tmdbPort}/__control/delay`
const auth = { Authorization: `Bearer ${fakes.syncToken}` }

interface SourceSummary {
  status: string
  releases: number
  unmapped?: number
}
interface Summary {
  run_id: number
  status: string
  rows_inserted: number
  rows_updated: number
  rows_staled: number
  sources: { tmdb: SourceSummary; watchmode: SourceSummary; ours: SourceSummary }
}
interface ListItem {
  id: number
  name: string
  metadata_source: string
  releases: { platform: string; source: string }[]
}

async function sync(request: APIRequestContext, base: string, body?: object) {
  return request.post(`${base}/api/admin/sync`, { headers: auth, data: body ?? {} })
}

async function find(request: APIRequestContext, q: string): Promise<ListItem | undefined> {
  const res = await request.get(`${syncApp}/api/releases?q=${encodeURIComponent(q)}`)
  expect(res.status()).toBe(200)
  const body = (await res.json()) as { items: ListItem[] }
  return body.items.find((i) => i.name === q)
}

test('sync is disabled (503) when SYNC_TOKEN is not configured', async ({ request }) => {
  const res = await request.post('/api/admin/sync', { headers: auth })
  expect(res.status()).toBe(503)
  expect((await res.json()).error.code).toBe('sync_disabled')
  expect(res.headers()['cache-control']).toBe('no-store')
})

test('a run without API keys loads only the curated dataset', async ({ request }) => {
  const res = await sync(request, noKeysApp)
  expect(res.status()).toBe(200)
  const sum = (await res.json()) as Summary
  expect(sum.status).toBe('success')
  expect(sum.sources.tmdb.status).toBe('not_configured')
  expect(sum.sources.watchmode.status).toBe('not_configured')
  expect(sum.sources.ours.status).toBe('ok')
})

test.describe('sync against fake sources', () => {
  // These share one app and its 5-calls-per-hour budget, so order matters.
  test.describe.configure({ mode: 'serial' })

  test('rejects a missing or wrong token without starting a run', async ({ request }) => {
    const attempts: Record<string, string>[] = [{}, { Authorization: 'Bearer wrong-token-wrong-token-wrong-token' }]
    for (const headers of attempts) {
      const res = await request.post(`${syncApp}/api/admin/sync`, { headers })
      expect(res.status()).toBe(401)
      expect((await res.json()).error.code).toBe('unauthorized')
    }
  })

  test('a full sync imports all three sources with provenance', async ({ request }) => {
    // The query itself is echoed in the page (result count, filter state), so
    // look for the title's result card heading, not the bare string.
    const browse = async () => {
      const page = await request.get(`${syncApp}/browse?q=E2E+Fake+Curated+Film`)
      expect(page.status()).toBe(200)
      const html = await page.text()
      expect(html).toContain('Browse releases')
      return /<h2[^>]*>E2E Fake Curated Film<\/h2>/.test(html) ? 'card: E2E Fake Curated Film' : 'no card'
    }
    expect(await browse()).toBe('no card')
    const before = await request.get(`${syncApp}/api/releases`)
    const etagBefore = before.headers()['etag']
    expect((await before.json()).last_updated).toBeNull()

    const res = await sync(request, syncApp)
    expect(res.status()).toBe(200)
    expect(res.headers()['cache-control']).toBe('no-store')
    const sum = (await res.json()) as Summary
    expect(sum.status).toBe('success')
    expect(sum.rows_inserted).toBeGreaterThan(0)
    expect(sum.sources.tmdb).toMatchObject({ status: 'ok', releases: 2 })
    // Watchmode resolved the only film TMDB couldn't place (0 is omitted from the JSON).
    expect(sum.sources.tmdb.unmapped ?? 0).toBe(0)
    expect(sum.sources.watchmode).toMatchObject({ status: 'ok', releases: 1 })
    expect(sum.sources.ours.status).toBe('ok')
    expect(sum.sources.ours.releases).toBeGreaterThan(0)
    expect(JSON.stringify(sum)).not.toContain(fakes.tmdbToken)

    const tmdbTitle = await find(request, 'E2E Fake Netflix Premiere')
    expect(tmdbTitle?.metadata_source).toBe('tmdb')
    expect(tmdbTitle?.releases).toEqual([expect.objectContaining({ platform: 'netflix', source: 'tmdb' })])

    const resolved = await find(request, 'E2E Fake Unplaced Film')
    expect(resolved?.releases).toEqual([expect.objectContaining({ platform: 'sonyliv', source: 'watchmode' })])

    const series = await find(request, 'E2E Fake Zee Series')
    expect(series?.releases).toEqual([expect.objectContaining({ platform: 'zee5', source: 'tmdb' })])

    const curated = await find(request, 'E2E Fake Curated Film')
    expect(curated?.metadata_source).toBe('ours')
    expect(curated?.releases).toEqual([expect.objectContaining({ platform: 'zee5', source: 'ours' })])
    const detail = await request.get(`${syncApp}/api/releases/${curated?.id}`)
    expect(detail.status()).toBe(200)
    expect((await detail.json()).releases).toEqual([
      expect.objectContaining({ platform: 'zee5', reference_url: 'https://www.zee5.com/e2e-fake' }),
    ])

    const after = await request.get(`${syncApp}/api/releases`)
    expect((await after.json()).last_updated).not.toBeNull()
    expect(after.headers()['etag']).not.toBe(etagBefore)
    expect(await browse()).toBe('card: E2E Fake Curated Film')
    const endpoint = `${syncApp}/api/internal/revalidate`
    expect((await request.post(endpoint, { headers: { Authorization: 'Bearer wrong' } })).status()).toBe(401)
    expect((await request.post(endpoint, { headers: auth })).status()).toBe(204)
    expect(await browse()).toBe('card: E2E Fake Curated Film')
  })

  test('a rerun with identical data changes nothing', async ({ request }) => {
    const etag = (await request.get(`${syncApp}/api/releases`)).headers()['etag']
    const sum = (await (await sync(request, syncApp)).json()) as Summary
    expect(sum).toMatchObject({ status: 'success', rows_inserted: 0, rows_updated: 0, rows_staled: 0 })
    expect((await request.get(`${syncApp}/api/releases`)).headers()['etag']).toBe(etag)
  })

  test('if_stale is skipped right after a successful run', async ({ request }) => {
    const sum = (await (await sync(request, syncApp, { mode: 'if_stale' })).json()) as Summary
    expect(sum.status).toBe('skipped')
  })

  test('a second trigger during a run gets 409', async ({ request }) => {
    await request.get(`${tmdbControl}?ms=3000`)
    try {
      const first = sync(request, syncApp)
      await new Promise((resolve) => setTimeout(resolve, 800))
      const second = await sync(request, syncApp)
      expect(second.status()).toBe(409)
      expect((await second.json()).error.code).toBe('sync_running')
      expect((await first).status()).toBe(200)
    } finally {
      await request.get(`${tmdbControl}?ms=0`)
    }
  })

  test('the sixth call within an hour gets 429 with Retry-After', async ({ request }) => {
    // Five accepted calls so far: full, rerun, if_stale, and the two in the 409 test.
    const res = await sync(request, syncApp)
    expect(res.status()).toBe(429)
    expect((await res.json()).error.code).toBe('rate_limited')
    expect(Number(res.headers()['retry-after'])).toBeGreaterThan(0)
  })
})

test('revalidate: a wrong-token flood is limited apart from the sync token, and nothing is cached', async ({
  request,
}) => {
  const endpoint = `${noKeysApp}/api/internal/revalidate`
  const statuses: number[] = []
  let limited
  for (let i = 0; i < 20; i++) {
    const res = await request.post(endpoint, { headers: { Authorization: 'Bearer wrong' } })
    statuses.push(res.status())
    expect(res.headers()['cache-control']).toBe('no-store')
    expect(((await res.json()) as { error: { code: string } }).error.code).toMatch(/^(unauthorized|rate_limited)$/)
    if (res.status() === 429) limited = res
  }
  expect(statuses[0]).toBe(401)
  expect(statuses.at(-1)).toBe(429)
  expect(limited?.headers()['retry-after']).toMatch(/^[1-9]\d*$/)
  const ok = await request.post(endpoint, { headers: auth })
  expect(ok.status()).toBe(204)
  expect(ok.headers()['cache-control']).toBe('no-store')
})
