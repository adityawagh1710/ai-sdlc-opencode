import { expect, test, type APIRequestContext } from '@playwright/test'
import fakes from '../fakes/config.json' with { type: 'json' }
import { brokenApp, uiClient } from './helpers'

test.use(uiClient)

const uiSyncApp = `http://127.0.0.1:${fakes.uiSyncPort}`

async function seedTitleId(request: APIRequestContext, base: string, q: string): Promise<number> {
  const res = await request.get(`${base}/api/releases?q=${encodeURIComponent(q)}`)
  const body = (await res.json()) as { items: { id: number; name: string }[] }
  const id = body.items.find((i) => i.name === q)?.id
  expect(id, `${q} in catalog`).toBeTruthy()
  return id ?? 0
}

test('a title on two platforms lists an exact date with countdown and a month without', async ({ page, request }) => {
  // Seed: Neon Galli is on Zee5 (exact date) and MX Player (month precision).
  const id = await seedTitleId(request, '', 'Neon Galli')
  await page.goto(`/title/${id}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Neon Galli · Season 1')
  const releases = page.getByRole('region', { name: 'Where and when' }).getByRole('listitem')
  const zee5 = releases.filter({ hasText: 'Zee5' })
  const mx = releases.filter({ hasText: 'MX Player' })
  await expect(zee5.locator('time')).toHaveText(/^\d{1,2} [A-Z][a-z]{2} \d{4}$/)
  await expect(zee5.getByRole('timer')).toHaveText(/^in \d+d \d+h \d+m$/)
  await expect(mx).toContainText(/[A-Z][a-z]+ \d{4}/)
  await expect(mx.getByRole('timer')).toHaveCount(0)
  await expect(page.getByText('Sample data').first()).toBeVisible()
})

test('the trailer opens in a new tab, and is absent without a safe URL', async ({ page, request }) => {
  await page.goto(`/title/${await seedTitleId(request, '', 'Monsoon Protocol')}`)
  const trailer = page.getByRole('link', { name: /Watch trailer/ })
  await expect(trailer).toHaveAttribute('href', 'https://www.youtube.com/watch?v=seed0000001')
  await expect(trailer).toHaveAttribute('target', '_blank')
  await expect(trailer).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(page.locator('iframe')).toHaveCount(0)

  await page.goto(`/title/${await seedTitleId(request, '', 'Paper Kites')}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await expect(page.getByRole('link', { name: /Watch trailer/ })).toHaveCount(0)
})

test('an unknown title is a friendly 404', async ({ page }) => {
  for (const path of ['/title/999999', '/title/abc', '/title/0']) {
    const response = await page.goto(path)
    expect(response?.status(), path).toBe(404)
    await expect(page.getByRole('heading', { name: "We couldn't find that title" })).toBeVisible()
  }
})

test('a catalog failure on detail shows the retryable error state', async ({ page }) => {
  await page.goto(`${brokenApp}/title/1`)
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
})

test.describe('provenance from synced sources', () => {
  test.describe.configure({ mode: 'serial' })

  test.beforeAll(async ({ request }) => {
    // if_stale makes reruns against a reused local server free.
    const res = await request.post(`${uiSyncApp}/api/admin/sync`, {
      headers: { Authorization: `Bearer ${fakes.syncToken}`, 'X-Forwarded-For': '192.0.2.77' },
      data: { mode: 'if_stale' },
    })
    expect(res.status()).toBe(200)
    expect(['success', 'skipped']).toContain((await res.json()).status)
  })

  test('a curated release says Curated by us, links its reference and lists TMDB as also reporting', async ({
    page,
    request,
  }) => {
    const id = await seedTitleId(request, uiSyncApp, 'E2E Fake Netflix Premiere')
    await page.goto(`${uiSyncApp}/title/${id}`)
    const netflix = page
      .getByRole('region', { name: 'Where and when' })
      .getByRole('listitem')
      .filter({ hasText: 'Netflix' })
    await expect(netflix).toContainText('Curated by us')
    await expect(netflix).toContainText('Also reported by TMDB')
    const reference = netflix.getByRole('link', { name: /Reference/ })
    await expect(reference).toHaveAttribute('href', 'https://www.netflix.com/in/e2e-premiere')
    await expect(reference).toHaveAttribute('target', '_blank')
    await expect(reference).toHaveAttribute('rel', 'noopener noreferrer')
  })

  test('a watchmode-resolved release is labelled Watchmode', async ({ page, request }) => {
    const id = await seedTitleId(request, uiSyncApp, 'E2E Fake Unplaced Film')
    await page.goto(`${uiSyncApp}/title/${id}`)
    await expect(page.getByRole('region', { name: 'Where and when' })).toContainText('Date from Watchmode')
  })
})
