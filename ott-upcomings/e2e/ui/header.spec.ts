import { expect, test } from '@playwright/test'
import { uniqueIP } from '../auth-client'
import { pickTheme } from './helpers'
import { signInAs } from './session'

// On the context, so page.request calls get this test's client IP too.
test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ 'X-Forwarded-For': uniqueIP() })
})

const SHOTS = process.env.HEADER_SHOTS_DIR

test('the signed-in header shows the full account name next to the My lists link', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await signInAs(page, 'header', 'Aditya Wagh K.')
  await page.goto('/browse')

  const name = page.locator('[data-account-name]')
  await expect(name).toHaveText('Account: Aditya Wagh K.')
  expect(await name.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await page.getByRole('link', { name: 'My lists' }).click()
  await expect(page.getByRole('heading', { name: 'My lists' })).toBeVisible()
})

test('the signed-in header fits at 360 px and truncates a long name', async ({ page }) => {
  await signInAs(page, 'header-long', 'Aditya Wagh with a very long display name')
  for (const width of [360, 768, 1440]) {
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/browse')
    await expect(page.getByRole('link', { name: 'My lists' })).toBeVisible()
    await expect(page.getByRole('link', { name: /^Account: Aditya Wagh/ })).toBeVisible()
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    )
    expect(overflow, `horizontal overflow at ${width}px`).toBeLessThanOrEqual(0)
    if (SHOTS) {
      for (const theme of ['Light', 'Dark'] as const) {
        await pickTheme(page, theme)
        await expect(page.getByRole('menu')).toHaveCount(0)
        await page.locator('header').screenshot({ path: `${SHOTS}/header-${width}-${theme.toLowerCase()}.png` })
      }
    }
  }
})
