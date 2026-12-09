import { expect, test, type Page } from '@playwright/test'
import { brokenApp, emptyApp, uiClient } from './helpers'

test.use(uiClient)

const results = (page: Page) => page.getByRole('main').locator('article')
const chip = (page: Page, name: string) => page.getByRole('group', { name: 'Platforms' }).getByRole('button', { name })

test('a shared link restores filters, sort and list view, and the controls reflect them', async ({ page }) => {
  await page.goto('/browse?platform=netflix&genre=thriller&sort=popularity&view=list')
  await expect(chip(page, 'Netflix')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByLabel('Genre')).toHaveValue('thriller')
  await expect(page.getByLabel('Sort')).toHaveValue('popularity')
  await expect(page.getByRole('button', { name: 'List view' })).toHaveAttribute('aria-pressed', 'true')
  // Seed: two Netflix thrillers, most popular first.
  await expect(results(page)).toHaveCount(2)
  await expect(results(page).nth(0)).toContainText('Monsoon Protocol')
  await expect(results(page).nth(1)).toContainText('Echo Valley')
})

test('unknown or invalid params are ignored without an error', async ({ page }) => {
  const response = await page.goto('/browse?platform=fake&page=-3&foo=<script>')
  expect(response?.status()).toBe(200)
  await expect(page.getByRole('heading', { name: 'Browse releases' })).toBeVisible()
  await expect(page.getByText(/^\d+ titles$/)).toBeVisible()
  for (const button of await page.getByRole('group', { name: 'Platforms' }).getByRole('button').all()) {
    await expect(button).toHaveAttribute('aria-pressed', 'false')
  }
  await expect(page.getByText("We couldn't load releases")).toHaveCount(0)
})

test('filter changes update the URL and Back restores the previous state', async ({ page }) => {
  await page.goto('/browse')
  await chip(page, 'Netflix').click()
  await expect(page).toHaveURL(/\/browse\?platform=netflix$/)
  await page.getByLabel('Type').selectOption('movie')
  await expect(page).toHaveURL(/\/browse\?platform=netflix&type=movie$/)
  await expect(page.getByLabel('Type')).toHaveValue('movie')

  await page.goBack()
  await expect(page).toHaveURL(/\/browse\?platform=netflix$/)
  await expect(page.getByLabel('Type')).toHaveValue('')
  await expect(chip(page, 'Netflix')).toHaveAttribute('aria-pressed', 'true')
})

test('pagination moves between pages and keeps the sort', async ({ page }) => {
  // The seed has 25 titles with upcoming releases: two pages of 24.
  await page.goto('/browse?sort=title_asc')
  const pager = page.getByRole('navigation', { name: 'Pagination' })
  await expect(pager).toContainText('Page 1 of 2')
  await pager.getByRole('link', { name: 'Next' }).click()
  await expect(page).toHaveURL(/\/browse\?page=2&sort=title_asc$/)
  await expect(pager).toContainText('Page 2 of 2')
  await expect(results(page)).toHaveCount(1)
  await pager.getByRole('link', { name: 'Previous' }).click()
  await expect(page).toHaveURL(/\/browse\?sort=title_asc$/)
})

test('no results shows an empty state whose Clear filters resets the URL', async ({ page }) => {
  await page.goto('/browse?genre=western')
  await expect(page.getByRole('heading', { name: 'No titles match' })).toBeVisible()
  await page.getByRole('main').getByRole('link', { name: 'Clear filters' }).last().click()
  await expect(page).toHaveURL(/\/browse$/)
  await expect(results(page).first()).toBeVisible()
})

test('an empty catalog shows the empty state', async ({ page }) => {
  await page.goto(`${emptyApp}/browse`)
  await expect(page.getByRole('heading', { name: 'No titles match' })).toBeVisible()
})

test('a catalog failure shows Try again and no technical details', async ({ page }) => {
  await page.goto(`${brokenApp}/browse?platform=netflix`)
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
  const text = (await page.locator('#main').textContent()) ?? ''
  expect(text).not.toMatch(/\b(500|503|Error:|stack|digest)\b/i)
})
