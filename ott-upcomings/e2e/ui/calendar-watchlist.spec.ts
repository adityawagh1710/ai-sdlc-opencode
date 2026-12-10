import { expect, test } from '@playwright/test'
import { uniqueIP } from '../auth-client'
import { busyDay, dayList } from '../calendar-data'
import { addToWatchlist } from '../db'
import { waitForHydration } from './helpers'
import { signInAs } from './session'

// On the context, so page.request calls get this test's client IP too.
test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ 'X-Forwarded-For': uniqueIP() })
})

const LEGEND = 'Days with a dot include titles on your watchlist.'

test('signed in: a watchlisted title highlights its day and its card, with text labels', async ({ page }) => {
  const busy = await busyDay(page.request)
  const titleId = (await dayList(page.request, busy.day)).items.find((t) => t.name === busy.title)?.id
  expect(titleId).toBeDefined()
  const email = await signInAs(page, 'cal-hl')
  addToWatchlist(email, titleId ?? 0)

  await page.goto(`/calendar?month=${busy.month}`)
  const day = page.getByRole('grid').locator(`[data-date="${busy.day}"]`)
  await expect(day).toHaveAttribute('aria-label', /includes your watchlist/)
  await expect(page.getByText(LEGEND)).toBeVisible()

  await waitForHydration(day)
  await day.click()
  const card = page
    .getByRole('link', { name: busy.title })
    .first()
    .locator('xpath=ancestor::*[self::li or self::article][1]')
  await expect(card.getByText('On your watchlist')).toBeVisible()
})

test('signed out: no highlights and no legend', async ({ page }) => {
  const busy = await busyDay(page.request)
  await page.goto(`/calendar?month=${busy.month}&day=${busy.day}`)
  await expect(page.getByRole('grid').locator(`[data-date="${busy.day}"]`)).not.toHaveAttribute(
    'aria-label',
    /includes your watchlist/,
  )
  await expect(page.getByText(LEGEND)).toHaveCount(0)
  await expect(page.getByText('On your watchlist')).toHaveCount(0)
})
