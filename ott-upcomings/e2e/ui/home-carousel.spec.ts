import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { expect, test, type Locator, type Page } from '@playwright/test'
import fakes from '../fakes/config.json' with { type: 'json' }
import { expectNoSeriousAxeViolations, pickTheme, uiClient, waitForHydration } from './helpers'

test.use(uiClient)

const carouselApp = `http://127.0.0.1:${fakes.carouselPort}`
const ADVANCE_MS = 2000
const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
)
const backdropOf = (id: number) => `https://image.tmdb.org/t/p/w1280/e2e-carousel-backdrop-${id}.jpg`

const hero = (page: Page) => page.getByRole('region', { name: 'Most anticipated this week' })
const slideButtons = (page: Page) => hero(page).getByRole('button', { name: /^Show slide/ })
const current = (page: Page) => hero(page).locator('button[aria-current="true"]')
const IDENTITY = 'matrix(1, 0, 0, 1, 0, 0)'

/** Waits until slide n is current and the track has scrolled to it; smooth scrolls run on real time, not the test clock. */
async function settledOn(page: Page, n: number): Promise<void> {
  await expect(current(page)).toHaveAccessibleName(new RegExp(`^Show slide ${n}:`))
  const firstSlide = hero(page).locator('[aria-roledescription="slide"]').first()
  await expect
    .poll(() =>
      firstSlide.evaluate((s) => (s.parentElement ? s.parentElement.scrollLeft / s.parentElement.clientWidth : -1)),
    )
    .toBeCloseTo(n - 1, 1)
}

/** The CSS animations running on an element, as "name:playState". */
async function animationsOf(locator: Locator): Promise<string[]> {
  return locator.evaluate((el) => el.getAnimations().map((a) => `${(a as CSSAnimation).animationName}:${a.playState}`))
}

/** Labels ("N of M") of the slides whose backdrop has a zoom animation. */
async function zoomingSlides(page: Page): Promise<string[]> {
  return page.evaluate(() =>
    Array.from(document.querySelectorAll('img[data-hero-zoom]'))
      .filter((img) => img.getAnimations().some((a) => (a as CSSAnimation).animationName.startsWith('hero-zoom-')))
      .map((img) => img.closest('[aria-roledescription="slide"]')?.getAttribute('aria-label') ?? ''),
  )
}

/** Gives every carousel-app title a poster, and every one but Monsoon Protocol a backdrop; returns ids by "name S<season>". */
function giveTitlesImages(): Map<string, number> {
  const db = new DatabaseSync(join(tmpdir(), `ott-e2e-carousel-${fakes.carouselPort}`, 'releases.db'))
  try {
    db.exec('PRAGMA busy_timeout = 5000')
    const rows = db.prepare('SELECT id, name, season FROM titles').all() as {
      id: number
      name: string
      season: number | null
    }[]
    const update = db.prepare('UPDATE titles SET poster_url = ?, backdrop_url = ? WHERE id = ?')
    for (const { id, name } of rows) {
      const poster = `https://image.tmdb.org/t/p/w500/e2e-carousel-poster-${id}.jpg`
      update.run(poster, name === 'Monsoon Protocol' ? null : backdropOf(id), id)
    }
    db.exec("UPDATE meta SET value = CAST(CAST(value AS INTEGER) + 1 AS TEXT) WHERE key = 'data_version'")
    return new Map(rows.map((r) => [`${r.name} S${r.season ?? '-'}`, r.id]))
  } finally {
    db.close()
  }
}

/** Answers every optimised image with a local 1x1 PNG and records the source URLs asked for. */
async function serveFixtureImages(page: Page): Promise<string[]> {
  const requested: string[] = []
  await page.route('**/_next/image**', async (route) => {
    requested.push(new URL(route.request().url()).searchParams.get('url') ?? '')
    await route.fulfill({ contentType: 'image/png', body: PNG })
  })
  return requested
}

test('the carousel holds the five most popular titles releasing this week, in order', async ({ page }) => {
  await page.goto('/')
  // Seed: Code Saffron S3 (95.3), Monsoon Protocol (92.5), Circuit of Stars (88) lead; Moonlit Mess (41) is sixth.
  await expect(slideButtons(page)).toHaveCount(5)
  await expect(slideButtons(page).nth(0)).toHaveAccessibleName('Show slide 1: Code Saffron · Season 3')
  await expect(slideButtons(page).nth(1)).toHaveAccessibleName('Show slide 2: Monsoon Protocol')
  await expect(slideButtons(page).nth(2)).toHaveAccessibleName('Show slide 3: Circuit of Stars')
  await expect(hero(page).getByRole('button', { name: /Moonlit Mess/ })).toHaveCount(0)
  const first = hero(page).getByRole('group', { name: '1 of 5' })
  await expect(first.getByRole('heading', { name: 'Code Saffron · Season 3' })).toBeVisible()
  await expect(first.getByRole('timer')).toHaveText(/^in (\d+d )?\d+h \d+m$/)
})

test('keyboard: Enter on next shows slide 2, marks it current and keeps focus', async ({ page }) => {
  await page.goto('/')
  const next = hero(page).getByRole('button', { name: 'Next slide' })
  await waitForHydration(next)
  await next.focus()
  await page.keyboard.press('Enter')
  await expect(current(page)).toHaveAccessibleName('Show slide 2: Monsoon Protocol')
  await expect(next).toBeFocused()
  await hero(page).getByRole('button', { name: 'Show slide 4: Paper Kites · Season 2' }).click()
  await expect(current(page)).toHaveAccessibleName('Show slide 4: Paper Kites · Season 2')
  await expect(hero(page).getByRole('group', { name: '4 of 5' })).toBeVisible()
})

test('auto-advances every 2 seconds, pauses while focused, and stops after a control', async ({ page }) => {
  await page.clock.install()
  await page.goto('/')
  const play = hero(page).getByRole('button', { name: 'Pause slideshow' })
  await waitForHydration(play)
  await page.clock.pauseAt(new Date((await page.evaluate(() => Date.now())) + 1000))
  await settledOn(page, 1)
  await page.clock.runFor(ADVANCE_MS)
  await settledOn(page, 2)

  await play.focus()
  await page.clock.runFor(ADVANCE_MS * 3)
  await settledOn(page, 2)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await page.clock.runFor(ADVANCE_MS)
  await settledOn(page, 3)

  await hero(page).getByRole('button', { name: 'Previous slide' }).click()
  await settledOn(page, 2)
  const resume = hero(page).getByRole('button', { name: 'Play slideshow' })
  await expect(resume).toBeVisible()
  await page.clock.runFor(ADVANCE_MS * 3)
  await settledOn(page, 2)

  await resume.click()
  await page.mouse.move(0, 0)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await page.clock.runFor(ADVANCE_MS)
  await settledOn(page, 3)
})

test('with reduced motion it never advances on its own, and the controls still work', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.clock.install()
  await page.goto('/')
  const resume = hero(page).getByRole('button', { name: 'Play slideshow' })
  await expect(resume).toBeVisible()
  await waitForHydration(resume)
  await page.clock.runFor(ADVANCE_MS * 3)
  await expect(current(page)).toHaveAccessibleName(/^Show slide 1:/)
  await hero(page).getByRole('button', { name: 'Next slide' }).click()
  await expect(current(page)).toHaveAccessibleName(/^Show slide 2:/)
})

test('only the first slide requests images until the carousel moves; one image on the page is high priority', async ({
  page,
}) => {
  const ids = giveTitlesImages()
  const requested = await serveFixtureImages(page)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto(`${carouselApp}/`)
  await expect(current(page)).toHaveAccessibleName(/^Show slide 1: Code Saffron/)
  await page.waitForLoadState('networkidle')
  const first = ids.get('Code Saffron S3') ?? 0
  expect(requested.filter((u) => u.includes('e2e-carousel-backdrop-'))).toEqual([backdropOf(first)])
  await expect(page.locator('img[fetchpriority="high"]')).toHaveCount(1)
  await expect(hero(page).getByRole('group', { name: '1 of 5' }).locator('img').first()).toHaveAttribute(
    'fetchpriority',
    'high',
  )
  await expect(
    hero(page)
      .getByRole('group', { name: /^[2-5] of 5$/ })
      .locator('img'),
  ).toHaveCount(0)

  await hero(page).getByRole('button', { name: 'Next slide' }).click()
  const second = hero(page).getByRole('group', { name: '2 of 5' })
  await expect(second.locator('img')).toHaveCount(1)
  await expect(second.locator('img')).toHaveAttribute('loading', 'lazy')
})

test('changing slides never moves the hero or the rows below it', async ({ page }) => {
  giveTitlesImages()
  await serveFixtureImages(page)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto(`${carouselApp}/`)
  const next = hero(page).getByRole('button', { name: 'Next slide' })
  await waitForHydration(next)
  const week = page.getByRole('heading', { level: 2, name: 'Releasing this week' })
  const measure = async () => ({ hero: await hero(page).boundingBox(), row: (await week.boundingBox())?.y })
  const before = await measure()
  for (const slide of [2, 3]) {
    await next.click()
    await expect(current(page)).toHaveAccessibleName(new RegExp(`^Show slide ${slide}:`))
    expect(await measure()).toEqual(before)
  }
})

for (const theme of ['Light', 'Dark'] as const) {
  test(`the carousel has no serious accessibility violations in the ${theme.toLowerCase()} theme`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await page.goto('/')
    await pickTheme(page, theme)
    await expect(slideButtons(page)).toHaveCount(5)
    await expectNoSeriousAxeViolations(page)
  })
}

test('the current segment fills while rotating, freezes on hover, and is solid once stopped', async ({ page }) => {
  await page.goto('/')
  await waitForHydration(hero(page).getByRole('button', { name: 'Pause slideshow' }))
  const fill = () => current(page).locator('.hero-segment-fill')
  await expect.poll(async () => (await animationsOf(fill())).join()).toMatch(/^hero-fill-[ab]:running$/)
  await hero(page).hover()
  await expect.poll(async () => (await animationsOf(fill())).join()).toMatch(/^hero-fill-[ab]:paused$/)
  await hero(page).getByRole('button', { name: 'Next slide' }).click()
  await expect(hero(page).getByRole('button', { name: 'Play slideshow' })).toBeVisible()
  await expect(fill()).toHaveCSS('transform', IDENTITY)
  for (const segment of await hero(page).locator('.hero-segment-fill').all()) {
    expect(await animationsOf(segment)).toEqual([])
  }
})

test('with reduced motion no segment animates and the current one is solid', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/')
  await waitForHydration(hero(page).getByRole('button', { name: 'Play slideshow' }))
  await expect(current(page).locator('.hero-segment-fill')).toHaveCSS('transform', IDENTITY)
  for (const segment of await hero(page).locator('.hero-segment-fill').all()) {
    expect(await animationsOf(segment)).toEqual([])
  }
})

test("only the current slide's backdrop zooms while the carousel rotates", async ({ page }) => {
  giveTitlesImages()
  await serveFixtureImages(page)
  await page.clock.install()
  await page.goto(`${carouselApp}/`)
  await waitForHydration(hero(page).getByRole('button', { name: 'Pause slideshow' }))
  await page.clock.pauseAt(new Date((await page.evaluate(() => Date.now())) + 1000))
  await expect.poll(() => zoomingSlides(page)).toEqual(['1 of 5'])
  await page.clock.runFor(ADVANCE_MS)
  await settledOn(page, 2)
  await page.clock.runFor(ADVANCE_MS)
  await settledOn(page, 3)
  await expect.poll(() => zoomingSlides(page)).toEqual(['3 of 5'])
})

test('backdrops never zoom under reduced motion or on the title page', async ({ page }) => {
  const ids = giveTitlesImages()
  await serveFixtureImages(page)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto(`${carouselApp}/`)
  const next = hero(page).getByRole('button', { name: 'Next slide' })
  await waitForHydration(next)
  await next.click()
  await next.click()
  await expect(hero(page).locator('img[data-hero-zoom]').first()).toBeVisible()
  expect(await zoomingSlides(page)).toEqual([])

  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await page.goto(`${carouselApp}/title/${ids.get('Code Saffron S3')}`)
  const backdrop = page.locator('img[src*="e2e-carousel-backdrop"]')
  await expect(backdrop).toBeVisible()
  await expect(page.locator('img[data-hero-zoom]')).toHaveCount(0)
  expect(await animationsOf(backdrop)).toEqual([])
})
