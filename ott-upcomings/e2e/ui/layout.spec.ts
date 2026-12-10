import { expect, test } from '@playwright/test'
import { pickTheme, TMDB_NOTICE, uiClient } from './helpers'

test.use(uiClient)

for (const path of ['/', '/browse', '/title/1', '/title/999999']) {
  test(`footer attribution and freshness on ${path}`, async ({ page }) => {
    await page.goto(path)
    const footer = page.getByRole('contentinfo')
    await expect(footer).toContainText(TMDB_NOTICE)
    await expect(footer.getByRole('link', { name: 'JustWatch' })).toHaveAttribute('rel', 'noopener noreferrer')
    // The main e2e app runs without a Watchmode key.
    await expect(footer).not.toContainText('Watchmode')
    await expect(page.getByRole('banner')).toContainText('Last updated')
  })
}

test('the saved light theme applies before any app JavaScript runs', async ({ page }) => {
  // A dark device, so only the saved choice can make the first paint light.
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/')
  await expect(page.locator('html')).toHaveClass(/\bdark\b/)
  await pickTheme(page, 'Light')
  await expect(page.locator('html')).toHaveClass(/\blight\b/)
  expect(await page.evaluate(() => localStorage.getItem('theme'))).toBe('light')

  // With every Next.js chunk blocked, only the inline pre-paint script can set the class.
  await page.route('**/_next/static/chunks/**', (route) => route.abort())
  const firstPaintClass = page.waitForResponse(
    (r) => r.url().endsWith('/') && r.request().resourceType() === 'document',
  )
  await page.reload()
  await firstPaintClass
  const html = page.locator('html')
  await expect(html).toHaveClass(/\blight\b/)
  await expect(html).not.toHaveClass(/\bdark\b/)
})

test('the theme menu switches back to dark and the choice persists', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/')
  await page.evaluate(() => localStorage.setItem('theme', 'light'))
  await page.reload()
  await pickTheme(page, 'Dark')
  await expect(page.locator('html')).toHaveClass(/\bdark\b/)
  await page.reload()
  await expect(page.locator('html')).toHaveClass(/\bdark\b/)
  await expect(page.getByRole('button', { name: 'Theme' })).toHaveAttribute('title', 'Theme: Dark')
})
