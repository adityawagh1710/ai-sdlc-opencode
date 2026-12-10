import { expect, test, type Page } from '@playwright/test'
import { APP, uniqueIP } from '../auth-client'
import { ensureReleasedTitle } from '../db'
import { expectNoSeriousAxeViolations } from './helpers'
import { signInAs } from './session'

// On the context, so page.request calls get this test's client IP too.
test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ 'X-Forwarded-For': uniqueIP() })
})

const firstCardButton = (page: Page) => page.locator('[data-watchlist-button]').first()

test('signed out: the bookmark goes to sign in and back; no personal rows', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'My watchlist' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'New on your platforms' })).toHaveCount(0)
  await expect(firstCardButton(page)).toHaveAttribute('data-state', 'signed-out')
  await firstCardButton(page).click()
  await expect(page).toHaveURL(/\/signin\?next=%2F$/)
})

test('add and remove from a card; a refused add rolls back with a message', async ({ page }) => {
  await signInAs(page, 'wl-ui')
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'New on your platforms' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Choose your platforms' })).toBeVisible()
  const button = firstCardButton(page)
  await expect(button).toHaveAttribute('data-state', 'ready')
  await button.click()
  await expect(button).toHaveAttribute('aria-pressed', 'true')
  await page.reload()
  await expect(page.getByRole('heading', { name: 'My watchlist' })).toBeVisible()
  await expect(firstCardButton(page)).toHaveAttribute('aria-pressed', 'true')

  await page.route('**/api/watchlist', (route) =>
    route.request().method() === 'PUT'
      ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":{"code":"internal"}}' })
      : route.continue(),
  )
  const other = page.locator('[data-watchlist-button][aria-pressed="false"]').first()
  const otherId = await other.getAttribute('data-watchlist-button')
  await other.click()
  await expect(page.getByRole('status').filter({ hasText: "Couldn't add" })).toBeVisible()
  await expect(page.locator(`[data-watchlist-button="${otherId}"]`).first()).toHaveAttribute('aria-pressed', 'false')
})

test('with platforms chosen, home shows "New on your platforms"', async ({ page }) => {
  await signInAs(page, 'wl-platforms')
  const res = await page.request.put('/api/me/platforms', {
    data: { platforms: ['netflix', 'prime-video', 'jiohotstar', 'zee5', 'sonyliv'] },
    headers: { Origin: APP },
  })
  expect(res.status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'New on your platforms' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Choose your platforms' })).toHaveCount(0)
})

test('reminders on the detail page: set, change and clear', async ({ page }) => {
  await signInAs(page, 'wl-remind')
  await page.goto('/')
  await page.locator('main a[href^="/title/"]').first().click()
  await expect(page).toHaveURL(/\/title\/\d+$/)
  const form = page.locator('form', { has: page.getByRole('heading', { name: 'Reminder emails' }) })
  await form.getByLabel('On release day').check()
  await form.getByRole('button', { name: 'Save reminders' }).click()
  await expect(form.getByText('Reminders saved.')).toBeVisible()
  await expect(form.getByRole('list', { name: 'Reminder status' })).toContainText('On release day:')

  await form.getByLabel('The day before').check()
  await form.getByRole('button', { name: 'Save reminders' }).click()
  await expect(form.getByRole('list', { name: 'Reminder status' })).toContainText('The day before:')

  await form.getByLabel('On release day').uncheck()
  await form.getByLabel('The day before').uncheck()
  await form.getByRole('button', { name: 'Save reminders' }).click()
  await expect(form.getByText('Reminders cleared.')).toBeVisible()
  await expect(form.getByRole('list', { name: 'Reminder status' })).toHaveCount(0)
  await expectNoSeriousAxeViolations(page)
})

test('account sections: platforms, the email switch, and no axe violations', async ({ page }) => {
  await signInAs(page, 'wl-account')
  await expect(page.getByRole('heading', { name: 'Your platforms' })).toBeVisible()
  await page.getByLabel('Netflix').check()
  await page.getByRole('button', { name: 'Save platforms' }).click()
  await expect(page.getByText('Platforms saved.')).toBeVisible()
  await page.getByLabel('Send me reminder emails').uncheck()
  await expect(page.getByText('Reminder emails are off.')).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Netflix')).toBeChecked()
  await expect(page.getByLabel('Send me reminder emails')).not.toBeChecked()
  await expectNoSeriousAxeViolations(page)
})

test('the unsubscribe page changes nothing until confirmed, and rejects a bad link', async ({ page }) => {
  await page.goto('/unsubscribe?t=not-a-token')
  await expect(page.getByRole('button', { name: 'Unsubscribe from reminder emails' })).toBeVisible()
  await expectNoSeriousAxeViolations(page)
  await page.getByRole('button', { name: 'Unsubscribe from reminder emails' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'not valid' })).toBeVisible()
})

test('the My watchlist row leaves out released titles and See all opens /lists', async ({ page }) => {
  await signInAs(page, 'wl-home-row')
  const released = ensureReleasedTitle()
  const catalog = await page.request.get('/api/releases?page_size=1')
  const [upcoming] = ((await catalog.json()) as { items: { id: number }[] }).items
  if (!upcoming) throw new Error('the seeded catalog is empty')
  for (const id of [released, upcoming.id]) {
    const res = await page.request.put('/api/watchlist', { data: { title_id: id }, headers: { Origin: APP } })
    expect(res.status()).toBe(200)
  }

  await page.goto('/')
  const row = page.locator('section[aria-labelledby="row-watchlist"]')
  await expect(row.locator(`a[href="/title/${upcoming.id}"]`).first()).toBeVisible()
  await expect(row.locator(`a[href="/title/${released}"]`)).toHaveCount(0)
  await row.getByRole('link', { name: /See all/ }).click()
  await expect(page).toHaveURL(/\/lists$/)
})
