import { expect, test } from '@playwright/test'
import { uiClient } from './helpers'

test.use(uiClient)

test('typing quickly sends at most one suggestion request per pause', async ({ page }) => {
  const requests: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('/api/releases/suggest')) requests.push(new URL(r.url()).searchParams.get('q') ?? '')
  })
  // A fake clock owns the 200 ms debounce, so a slow, loaded runner stretching the
  // real gaps between keystrokes cannot turn one pause into two.
  await page.clock.install()
  await page.goto('/')
  await page.clock.pauseAt(Date.now() + 60_000)
  const box = page.getByRole('combobox', { name: 'Search titles' })
  await box.pressSequentially('pa')
  await page.clock.runFor(100)
  await box.pressSequentially('per')
  await page.clock.runFor(100)
  expect(requests).toEqual([])
  await page.clock.runFor(150)
  const listbox = page.getByRole('listbox', { name: 'Suggestions' })
  await expect(listbox.getByRole('option').first()).toBeVisible()
  expect(requests).toEqual(['paper'])
  // Seed: Paper Kites and Paper Moon Detective.
  await expect(listbox.getByRole('option')).toHaveCount(2)
  await expect(box).toHaveAttribute('aria-expanded', 'true')
})

test('ArrowDown twice and Enter opens the second suggestion', async ({ page }) => {
  await page.goto('/')
  const box = page.getByRole('combobox', { name: 'Search titles' })
  await box.fill('paper')
  const options = page.getByRole('listbox', { name: 'Suggestions' }).getByRole('option')
  await expect(options).toHaveCount(2)
  const second = (await options.nth(1).textContent())?.replace(/, (movie|series)$/, '') ?? ''
  await box.press('ArrowDown')
  await box.press('ArrowDown')
  await expect(options.nth(1)).toHaveAttribute('aria-selected', 'true')
  await expect(box).toHaveAttribute('aria-activedescendant', (await options.nth(1).getAttribute('id')) ?? '')
  await box.press('Enter')
  await expect(page).toHaveURL(/\/title\/\d+$/)
  await expect(page.getByRole('heading', { level: 1 })).toContainText(second)
})

test('Enter without a highlighted suggestion searches the browse results', async ({ page }) => {
  await page.goto('/')
  const box = page.getByRole('combobox', { name: 'Search titles' })
  await box.fill('code')
  await box.press('Enter')
  await expect(page).toHaveURL(/\/browse\?q=code$/)
  await expect(page.getByText(/titles? for "code"/)).toBeVisible()
})

test('Escape closes the suggestions', async ({ page }) => {
  await page.goto('/')
  const box = page.getByRole('combobox', { name: 'Search titles' })
  await box.fill('paper')
  await expect(page.getByRole('listbox', { name: 'Suggestions' })).toBeVisible()
  await box.press('Escape')
  await expect(page.getByRole('listbox', { name: 'Suggestions' })).toBeHidden()
  await expect(box).toHaveAttribute('aria-expanded', 'false')
})
