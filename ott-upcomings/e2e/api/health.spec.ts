import { expect, test } from '@playwright/test'

test('health reports ok without caching', async ({ request }) => {
  const res = await request.get('/api/health', { headers: { 'X-Forwarded-For': '203.0.113.1' } })
  expect(res.status()).toBe(200)
  // The main e2e app is seeded but never synced, so its catalog counts as stale.
  expect(await res.json()).toEqual({ status: 'ok', sync: 'stale' })
  expect(res.headers()['cache-control']).toBe('no-store')
  expect(res.headers()['x-content-type-options']).toBe('nosniff')
})
