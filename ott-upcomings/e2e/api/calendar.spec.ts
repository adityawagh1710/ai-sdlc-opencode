import { expect, test as base, type APIRequestContext } from '@playwright/test'
import { addMonths, busyDay, dayList, istToday, monthCounts } from '../calendar-data'

// Every test uses its own client address so per-IP rate limits never interfere.
let ipCounter = 10
const test = base.extend<{ request: APIRequestContext }>({
  request: async ({ playwright, baseURL }, provide) => {
    ipCounter += 1
    const ctx = await playwright.request.newContext({
      baseURL,
      extraHTTPHeaders: { 'X-Forwarded-For': `198.51.101.${ipCounter}` },
    })
    await provide(ctx)
    await ctx.dispose()
  },
})

// Cross-checks per day stay within the per-client burst limit.
const CHECKED_DAYS = 10

test('month counts list each IST day once with its distinct title count', async ({ request }) => {
  const { month } = await busyDay(request)
  const body = await monthCounts(request, `month=${month}`)
  expect(body.month).toBe(month)
  expect(typeof body.month_only_count).toBe('number')
  const dates = body.days.map((d) => d.date)
  expect(dates).toEqual([...dates].sort())
  expect(new Set(dates).size).toBe(dates.length)
  for (const d of body.days) {
    expect(d.date.startsWith(month)).toBe(true)
    expect(d.count).toBeGreaterThan(0)
  }
  for (const d of body.days.slice(0, CHECKED_DAYS)) {
    // The day list for the same IST day has exactly that many distinct titles.
    expect((await dayList(request, d.date)).total).toBe(d.count)
  }
})

test('filters narrow the counts, as for the list', async ({ request }) => {
  const { month, day, platform } = await busyDay(request)
  const all = await monthCounts(request, `month=${month}`)
  const filtered = await monthCounts(request, `month=${month}&platform=${platform}`)
  const total = new Map(all.days.map((d) => [d.date, d.count]))
  expect(filtered.days.find((d) => d.date === day)?.count).toBeGreaterThan(0)
  for (const d of filtered.days.slice(0, CHECKED_DAYS)) {
    expect(d.count).toBeLessThanOrEqual(total.get(d.date) ?? 0)
    expect((await dayList(request, d.date, `&platform=${platform}`)).total).toBe(d.count)
  }
})

test('invalid months and unknown parameters get 400 invalid_param', async ({ request }) => {
  const current = istToday().slice(0, 7)
  for (const query of [
    'month=2026-13',
    'month=26-12',
    `month=${addMonths(current, 25)}`,
    `month=${addMonths(current, -25)}`,
    '',
    `month=${current}&sort=title_asc`,
    `month=${current}&platform=not-a-platform`,
  ]) {
    const res = await request.get(`/api/releases/calendar?${query}`)
    expect(res.status(), query).toBe(400)
    expect(((await res.json()) as { error: { code: string } }).error.code).toBe('invalid_param')
  }
})

test('a repeat request with the ETag gets 304 and no body', async ({ request }) => {
  const query = `/api/releases/calendar?month=${istToday().slice(0, 7)}`
  const first = await request.get(query)
  expect(first.status()).toBe(200)
  const etag = first.headers()['etag'] ?? ''
  expect(etag).not.toBe('')
  expect(first.headers()['cache-control']).toContain('max-age')
  const again = await request.get(query, { headers: { 'If-None-Match': etag } })
  expect(again.status()).toBe(304)
  expect(await again.text()).toBe('')
})
