import { expect, test } from '@playwright/test'
import { expectNoSeriousAxeViolations, uiClient } from './helpers'

test.use(uiClient)

test('search shows an inline spinner while suggestions are in flight', async ({ page }) => {
  let release!: () => void
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/api/releases/suggest*', async (route) => {
    await gate
    await route.continue()
  })

  await page.goto('/')
  const box = page.getByRole('combobox', { name: 'Search titles' })
  await box.fill('paper')
  await expect(box).toHaveAttribute('aria-busy', 'true')
  await expect(page.locator('form[role="search"] [data-slot="spinner"]')).toBeVisible()
  release()
  await expect(box).toHaveAttribute('aria-busy', 'false')
  await expect(page.locator('form[role="search"] [data-slot="spinner"]')).toBeHidden()
})

test('signin submit button shows a spinner and aria-busy while pending', async ({ page }) => {
  let release!: () => void
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/api/auth/request-code', async (route) => {
    await gate
    await route.fulfill({
      status: 202,
      contentType: 'application/json',
      body: JSON.stringify({ status: 'code_sent' }),
    })
  })

  await page.goto('/signin')
  await page.getByLabel('Email').fill('reader@example.com')
  const submit = page.locator('form button[type="submit"]')
  await submit.click()
  await expect(submit).toHaveAttribute('aria-busy', 'true')
  await expect(submit).toBeDisabled()
  await expect(submit).toHaveText(/Sending…/)
  await expect(submit.locator('[data-slot="spinner"]')).toBeVisible()
  release()
  await expect(page.getByText(/6-digit code is on its way/)).toBeVisible()
})

test('reduced motion disables spinner and nav-progress animations', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  let release!: () => void
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/api/releases/suggest*', async (route) => {
    await gate
    await route.continue()
  })

  await page.goto('/')
  const box = page.getByRole('combobox', { name: 'Search titles' })
  await box.fill('paper')
  const spinner = page.locator('form[role="search"] [data-slot="spinner"]')
  await expect(spinner).toBeVisible()
  const anim = await spinner.evaluate((el) => getComputedStyle(el).animationName)
  expect(anim).toBe('none')
  release()
})

test('nav progress bar appears during delayed title navigation and passes axe', async ({ page }) => {
  await page.goto('/browse')
  await page.waitForLoadState('networkidle')
  let release!: () => void
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/title/*', async (route) => {
    await gate
    await route.continue()
  })
  await page.locator('main article a[href^="/title/"]').first().click()
  await expect(page.locator('[data-slot="nav-progress"]')).toBeAttached()
  release()
  await expect(page).toHaveURL(/\/title\/\d+$/)
  await expectNoSeriousAxeViolations(page)
})
