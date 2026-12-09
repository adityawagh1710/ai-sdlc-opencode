import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

// Its own client IP, so the API tests' rate-limit bursts never throttle the page.
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '192.0.2.10' } })

const cards = (page: Page) => page.locator('main .grid > button')

async function openPreview(page: Page) {
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('OTT Upcoming Releases')
  await expect(cards(page).first()).toBeVisible()
}

async function expectNoAxeViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa']).analyze()
  expect(violations.map((v) => `${v.id}: ${v.help} (${v.nodes.length})`)).toEqual([])
}

test('lists seeded titles with their platform releases', async ({ page }) => {
  await openPreview(page)
  expect(await cards(page).count()).toBeGreaterThan(1)
  await expect(page.getByText(/\d+ titles/)).toBeVisible()
  await expect(page.getByText('Monsoon Protocol')).toBeVisible()
})

test('a platform filter shows only that platform', async ({ page }) => {
  await openPreview(page)
  const chip = page.getByRole('group', { name: 'Platforms' }).getByRole('button', { name: 'Netflix' })
  const filtered = page.waitForResponse((r) => r.url().includes('/api/releases?platform=netflix') && r.ok())
  await chip.click()
  await filtered
  await expect(chip).toHaveAttribute('aria-pressed', 'true')
  await expect(cards(page).first()).toBeVisible()
  const platforms = await page.locator('main .grid > button li > span:first-child').allTextContents()
  expect(platforms.length).toBeGreaterThan(0)
  expect(new Set(platforms)).toEqual(new Set(['Netflix']))
})

test('a card opens the detail panel and Escape closes it', async ({ page }) => {
  await openPreview(page)
  await page.getByRole('button', { name: /Monsoon Protocol/ }).click()
  const dialog = page.getByRole('dialog', { name: 'Monsoon Protocol' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('heading', { level: 2 })).toHaveText('Monsoon Protocol')
  await expect(dialog.getByText('Where & when')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('has no WCAG 2 A/AA violations on the list or the detail panel', async ({ page }) => {
  await openPreview(page)
  await expectNoAxeViolations(page)
  await page.getByRole('button', { name: /Monsoon Protocol/ }).click()
  await expect(page.getByRole('dialog', { name: 'Monsoon Protocol' })).toBeVisible()
  await expectNoAxeViolations(page)
})
