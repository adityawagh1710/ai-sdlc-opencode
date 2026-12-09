import { expect, test, type Page } from '@playwright/test'
import { uiClient } from './helpers'

test.use(uiClient)

declare global {
  interface Window {
    __cspViolations: string[]
    __pwned?: boolean
  }
}

// Records every CSP violation the page reports, from the first script on.
async function watchCsp(page: Page) {
  await page.addInitScript(() => {
    window.__cspViolations = []
    document.addEventListener('securitypolicyviolation', (e) =>
      window.__cspViolations.push(`${e.violatedDirective} ${e.blockedURI}`),
    )
  })
  const console: string[] = []
  page.on('console', (m) => {
    if (/Content Security Policy/i.test(m.text())) console.push(m.text())
  })
  return async () => [...(await page.evaluate(() => window.__cspViolations)), ...console]
}

async function titlePath(page: Page) {
  const res = await page.request.get('/api/releases?q=Monsoon%20Protocol')
  const { items } = (await res.json()) as { items: { id: number }[] }
  return `/title/${items[0]?.id ?? 1}`
}

async function visitAll(page: Page, visit: (path: string) => Promise<void>) {
  for (const path of [
    '/',
    '/browse?platform=netflix&view=grid',
    await titlePath(page),
    '/title/999999',
    '/calendar?platform=netflix',
  ]) {
    await visit(path)
  }
}

test('no page reports a CSP violation, including while animations and countdowns run', async ({ page }) => {
  const violations = await watchCsp(page)
  await visitAll(page, async (path) => {
    await page.goto(path)
    await page.waitForLoadState('networkidle')
    // Let staggered entry, hover lift and at least one countdown tick run.
    const card = page.locator('main [data-motion]').first()
    if (await card.count()) {
      // Cards start at opacity 0.4, offset; the CSS entry animation settles them.
      await expect(card).toHaveCSS('opacity', '1')
      await card.hover()
    }
    await page.waitForTimeout(1500)
  })
  await page.getByRole('button', { name: /Switch to (light|dark) theme/ }).click()
  expect(await violations()).toEqual([])
})

test('every request while browsing goes to the app origin', async ({ page, baseURL }) => {
  const origin = new URL(baseURL ?? '').origin
  const foreign: string[] = []
  page.on('request', (r) => {
    const url = new URL(r.url())
    if (!['data:', 'blob:'].includes(url.protocol) && url.origin !== origin) foreign.push(r.url())
  })
  await visitAll(page, async (path) => {
    await page.goto(path)
    await page.waitForLoadState('networkidle')
  })
  await page.getByRole('combobox', { name: 'Search titles' }).fill('paper')
  await expect(page.getByRole('option').first()).toBeVisible()
  expect(foreign).toEqual([])
  await expect(page.locator('iframe')).toHaveCount(0)
})

test('client storage holds only the theme', async ({ page }) => {
  await visitAll(page, async (path) => {
    await page.goto(path)
    await page.waitForLoadState('networkidle')
  })
  await page.getByRole('button', { name: 'Switch to light theme' }).click()
  const storage = await page.evaluate(async () => ({
    local: Object.keys(localStorage),
    session: Object.keys(sessionStorage),
    idb: (await indexedDB.databases()).map((d) => d.name),
  }))
  expect(storage).toEqual({ local: ['theme'], session: [], idb: [] })
})

test('an injected script without the nonce is blocked and reported', async ({ page }) => {
  const violations = await watchCsp(page)
  // Simulate stored XSS: the payload arrives inside the server's HTML.
  await page.route('**/', async (route) => {
    const response = await route.fetch()
    const html = (await response.text()).replace('</body>', '<script>window.__pwned = true</script></body>')
    await route.fulfill({ response, body: html })
  })
  await page.goto('/')
  await expect.poll(violations).toContainEqual(expect.stringMatching(/^script-src.* inline$/))
  expect(await page.evaluate(() => window.__pwned)).toBeUndefined()
})
