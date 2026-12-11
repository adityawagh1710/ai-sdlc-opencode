import { expect, test, type Page } from '@playwright/test'
import { brokenApp, emptyApp, uiClient } from './helpers'

test.use(uiClient)

const row = (page: Page, name: string) => page.getByRole('region', { name })

test('the hero leads with the most popular title releasing this week', async ({ page }) => {
  await page.goto('/')
  // Seed: Code Saffron S3 (95.3, +3 days) beats Monsoon Protocol (92.5) and Circuit of Stars (88).
  const hero = page.getByRole('region', { name: 'Most anticipated this week' })
  const first = hero.getByRole('group', { name: '1 of 5' })
  await expect(first.getByRole('heading', { name: 'Code Saffron · Season 3' })).toBeVisible()
  await expect(first.getByText('JioHotstar')).toBeVisible()
  await expect(first.getByRole('timer')).toHaveText(/^in (\d+d )?\d+h \d+m$/)
  await expect(first.locator('img').first()).toHaveAttribute('fetchpriority', 'high')
})

test('rows group titles by IST week, month and later', async ({ page }) => {
  await page.goto('/')
  const headings = await page.getByRole('heading', { level: 2 }).allTextContents()
  const rows = headings.filter((h) => ['Releasing this week', 'Coming this month', 'Later'].includes(h))
  expect(rows[0]).toBe('Releasing this week')
  expect(rows.at(-1)).toBe('Later')

  const week = row(page, 'Releasing this week')
  await expect(week.getByRole('heading', { name: 'Monsoon Protocol' })).toBeVisible()
  await expect(week.getByRole('heading', { name: 'Moonlit Mess' })).toBeVisible()
  const later = row(page, 'Later')
  // Month precision and TBA only ever appear in Later.
  await expect(later.getByRole('heading', { name: 'Little Elephant' })).toBeVisible()
  await expect(later.getByRole('heading', { name: 'Paper Moon Detective' })).toBeVisible()
  await expect(week.getByRole('heading', { name: 'Balloon Wala' })).toHaveCount(0)
  await expect(week.getByRole('timer').first()).toBeVisible()
})

test('a card opens its detail page', async ({ page }) => {
  await page.goto('/')
  await row(page, 'Releasing this week').getByRole('link', { name: 'Monsoon Protocol', exact: true }).click()
  await expect(page).toHaveURL(/\/title\/\d+$/)
})

test('an empty catalog has no hero and shows the empty state', async ({ page }) => {
  await page.goto(`${emptyApp}/`)
  await expect(page.getByRole('heading', { name: 'No upcoming releases yet' })).toBeVisible()
  await expect(page.getByText('Most anticipated this week')).toHaveCount(0)
})

test('a catalog failure shows a friendly, retryable error', async ({ page }) => {
  await page.goto(`${brokenApp}/`)
  await expect(page.getByRole('heading', { name: "We couldn't load releases" })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
  const text = (await page.locator('#main').textContent()) ?? ''
  expect(text).not.toMatch(/\b(500|503|Error:|stack|digest)\b/i)
})
