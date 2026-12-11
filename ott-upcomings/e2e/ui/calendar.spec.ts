import { expect, test, type Page } from '@playwright/test'
import { addMonths, busyDay, istToday, quietDay } from '../calendar-data'
import { waitForHydration } from './helpers'

// Calendar tests get their own client address, apart from the other UI specs.
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '192.0.2.31' } })

const LONG_DAY = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'UTC',
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  year: 'numeric',
})
const MONTH = new Intl.DateTimeFormat('en-GB', { timeZone: 'UTC', month: 'long', year: 'numeric' })
const longDay = (day: string) => LONG_DAY.format(Date.parse(`${day}T00:00:00Z`)).replace(',', '')
const monthTitle = (month: string) => MONTH.format(Date.parse(`${month}-01T00:00:00Z`))

const grid = (page: Page) => page.getByRole('grid')
const cell = (page: Page, day: string) => page.getByRole('grid').locator(`[data-date="${day}"]`)
const dayHeading = (page: Page, day: string) => page.getByRole('heading', { level: 2, name: longDay(day) })

test('a shared link restores the month, filter and selected day, and lists its titles', async ({ page }) => {
  const busy = await busyDay(page.request)
  await page.goto(`/calendar?month=${busy.month}&platform=${busy.platform}&day=${busy.day}`)
  await expect(page.getByRole('heading', { level: 2, name: monthTitle(busy.month), exact: true })).toBeVisible()
  await expect(page.getByRole('group', { name: 'Platforms' }).locator('[aria-pressed="true"]')).toHaveCount(1)
  await expect(cell(page, busy.day).locator('..')).toHaveAttribute('aria-selected', 'true')
  await expect(dayHeading(page, busy.day)).toBeVisible()
  const dayList = page.getByRole('region', { name: longDay(busy.day) })
  await expect(dayList.getByRole('link', { name: busy.title }).first()).toBeVisible()
  await expect(dayList.getByText('00:00 IST')).toHaveCount(0)
})

// Whether el, or an element around it, keeps its place on screen as the page scrolls.
const isSticky = (page: Page) =>
  grid(page).evaluate((el) => {
    for (let n: Element | null = el; n; n = n.parentElement) {
      if (getComputedStyle(n).position === 'sticky') return true
    }
    return false
  })

test('on a wide screen the day list sits beside the grid, which stays in view while the list scrolls', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const busy = await busyDay(page.request)
  await page.goto(`/calendar?month=${busy.month}&day=${busy.day}`)
  const dayList = page.getByRole('region', { name: longDay(busy.day) })
  await expect(dayList.getByRole('link', { name: busy.title }).first()).toBeVisible()
  const [g, l] = [await grid(page).boundingBox(), await dayList.boundingBox()]
  expect(l && g && l.x >= g.x + g.width).toBe(true)
  expect(await isSticky(page)).toBe(true)
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
  await expect(grid(page)).toBeInViewport()

  await page.setViewportSize({ width: 1440, height: 700 })
  expect(await isSticky(page)).toBe(false)
})

test('invalid params are ignored, and a day outside the month selects nothing', async ({ page }) => {
  const current = istToday().slice(0, 7)
  const res = await page.goto('/calendar?month=2026-13&day=nope&platform=fake&page=-2&junk=<b>')
  expect(res?.status()).toBe(200)
  await expect(page.getByRole('heading', { level: 2, name: monthTitle(current), exact: true })).toBeVisible()
  await expect(page.getByRole('group', { name: 'Platforms' }).locator('[aria-pressed="true"]')).toHaveCount(0)
  await expect(grid(page).locator('[aria-selected="true"]')).toHaveCount(0)

  const next = addMonths(current, 1)
  await page.goto(`/calendar?month=${current}&day=${next}-03`)
  await expect(page.getByRole('heading', { level: 2, name: monthTitle(current), exact: true })).toBeVisible()
  await expect(grid(page).locator('[aria-selected="true"]')).toHaveCount(0)
  await expect(dayHeading(page, `${next}-03`)).toHaveCount(0)
})

test('selecting a day updates the URL without a reload and lists its titles', async ({ page }) => {
  const busy = await busyDay(page.request)
  await page.goto(`/calendar?month=${busy.month}`)
  await page.evaluate(() => Object.assign(window, { __sameDocument: true }))
  await waitForHydration(cell(page, busy.day))
  await cell(page, busy.day).click()
  await expect(page).toHaveURL(new RegExp(`day=${busy.day}`))
  await expect(dayHeading(page, busy.day)).toBeVisible()
  await expect(page.getByText(new RegExp(`^${busy.count} titles?$`))).toBeVisible()
  expect(await page.evaluate(() => (window as { __sameDocument?: boolean }).__sameDocument)).toBe(true)
})

test('an empty day says so', async ({ page }) => {
  const { month } = await busyDay(page.request)
  const day = await quietDay(page.request, month)
  await page.goto(`/calendar?month=${month}`)
  await expect(cell(page, day)).toHaveAttribute(
    'aria-label',
    `${Number(day.slice(8))}, no releases, ${longDay(day)}${day === istToday() ? ', today' : ''}`,
  )
  await waitForHydration(cell(page, day))
  await cell(page, day).click()
  await expect(page).toHaveURL(new RegExp(`day=${day}`))
  await expect(page.getByText('No releases on this day').filter({ visible: true })).toBeVisible()
})

test('next month keeps the filters', async ({ page }) => {
  const current = istToday().slice(0, 7)
  await page.goto(`/calendar?month=${current}&platform=zee5`)
  await page.getByRole('link', { name: 'Next month' }).click()
  await expect(page).toHaveURL(new RegExp(`/calendar\\?month=${addMonths(current, 1)}&platform=zee5$`))
  await expect(
    page.getByRole('heading', { level: 2, name: monthTitle(addMonths(current, 1)), exact: true }),
  ).toBeVisible()
  await page.getByRole('link', { name: 'Previous month' }).click()
  await expect(page).toHaveURL(new RegExp(`month=${current}&platform=zee5$`))
  await page.getByRole('link', { name: 'Today' }).click()
  await expect(page).toHaveURL(new RegExp(`day=${istToday()}`))
})

test('keyboard only: ArrowDown from the 10th then Enter selects the 17th', async ({ page }) => {
  const month = addMonths(istToday().slice(0, 7), 1)
  await page.goto(`/calendar?month=${month}`)
  // Tab into the grid: its single tab stop is the 1st of a month without today.
  const start = cell(page, `${month}-01`)
  await expect(start).toHaveAttribute('tabindex', '0')
  await waitForHydration(start)
  await start.focus()
  for (let i = 1; i < 10; i++) await page.keyboard.press('ArrowRight')
  await expect(cell(page, `${month}-10`)).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(cell(page, `${month}-17`)).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`day=${month}-17`))
  await expect(dayHeading(page, `${month}-17`)).toBeVisible()
  await page.keyboard.press('PageDown')
  await expect(page).toHaveURL(new RegExp(`month=${addMonths(month, 1)}$`))
  await expect(cell(page, `${addMonths(month, 1)}-17`)).toBeFocused()
})

test.describe('phone width', () => {
  test.use({ viewport: { width: 360, height: 800 } })

  test('shows a week strip and agenda, with no horizontal scrolling', async ({ page }) => {
    const busy = await busyDay(page.request)
    await page.goto(`/calendar?month=${busy.month}&day=${busy.day}`)
    await expect(grid(page)).toBeHidden()
    const week = page.getByRole('list', { name: 'Week' })
    await expect(week.getByRole('link')).toHaveCount(7)
    await expect(
      week.getByRole('link', { name: new RegExp(`, ${busy.count} releases?, ${longDay(busy.day)}`) }),
    ).toHaveAttribute('aria-current', 'date')
    const agenda = page.getByRole('region', { name: 'Week agenda' })
    await expect(agenda.getByRole('heading', { name: longDay(busy.day) })).toBeVisible()
    await expect(agenda.getByRole('link', { name: busy.title }).first()).toBeVisible()
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
    expect(overflow).toBeLessThanOrEqual(0)
  })

  test('tapping a strip day lists only that day, under a strip that stays below the header', async ({ page }) => {
    const busy = await busyDay(page.request)
    const monday =
      Date.parse(`${busy.day}T00:00:00Z`) - ((new Date(`${busy.day}T00:00:00Z`).getUTCDay() + 6) % 7) * 864e5
    const other = new Date(monday + (busy.day === new Date(monday).toISOString().slice(0, 10) ? 864e5 : 0))
      .toISOString()
      .slice(0, 10)
    await page.goto(`/calendar?month=${other.slice(0, 7)}&day=${other}`)
    const week = page.getByRole('list', { name: 'Week' })
    const busyLink = week.getByRole('link', { name: new RegExp(`, ${longDay(busy.day)}`) })
    await waitForHydration(busyLink)
    await busyLink.click()
    await expect(page).toHaveURL(new RegExp(`day=${busy.day}`))
    const agenda = page.getByRole('region', { name: 'Week agenda' })
    await expect(agenda.locator('h3[id^="agenda-"]')).toHaveCount(1)
    await expect(agenda.getByRole('heading', { level: 3, name: longDay(busy.day) })).toBeVisible()
    await expect(agenda.getByRole('link', { name: busy.title }).first()).toBeVisible()

    await page.setViewportSize({ width: 360, height: 400 })
    const header = page.locator('#site-header')
    const headerHeight = (await header.boundingBox())?.height ?? 0
    const natural = (await week.boundingBox())?.y ?? 0
    await page.evaluate((y) => window.scrollTo(0, y), natural - headerHeight + 24)
    const strip = await week.boundingBox()
    expect(strip && Math.abs(strip.y - headerHeight) <= 1, JSON.stringify({ headerHeight, natural, strip })).toBe(true)
  })

  test('month buttons show only their arrows, on one line', async ({ page }) => {
    await page.goto('/calendar')
    for (const name of ['Previous month', 'Next month']) {
      const box = await page.getByRole('link', { name }).boundingBox()
      expect(box && box.height <= 40 && box.width <= 48, `${name}: ${JSON.stringify(box)}`).toBe(true)
    }
  })

  test('filters are folded behind a button that counts them', async ({ page }) => {
    await page.goto(`/calendar?platform=netflix&genre=drama`)
    const platforms = page.getByRole('group', { name: 'Platforms' })
    await expect(platforms).toBeHidden()
    const toggle = page.getByRole('button', { name: 'Filters (2)' })
    await waitForHydration(toggle)
    await toggle.click()
    await expect(platforms).toBeVisible()
    await expect(platforms.getByRole('button', { name: 'Netflix' })).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByLabel('Genre')).toHaveValue('drama')
  })
})
