import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { expect, test, type Page } from '@playwright/test'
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
  await expect(current(page)).toHaveAccessibleName(/^Show slide 1:/)
  await page.clock.runFor(ADVANCE_MS)
  await expect(current(page)).toHaveAccessibleName(/^Show slide 2:/)

  await play.focus()
  await page.clock.runFor(ADVANCE_MS * 3)
  await expect(current(page)).toHaveAccessibleName(/^Show slide 2:/)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await page.clock.runFor(ADVANCE_MS)
  await expect(current(page)).toHaveAccessibleName(/^Show slide 3:/)

  await hero(page).getByRole('button', { name: 'Previous slide' }).click()
  await expect(current(page)).toHaveAccessibleName(/^Show slide 2:/)
  const resume = hero(page).getByRole('button', { name: 'Play slideshow' })
  await expect(resume).toBeVisible()
  await page.clock.runFor(ADVANCE_MS * 3)
  await expect(current(page)).toHaveAccessibleName(/^Show slide 2:/)

  await resume.click()
  await page.mouse.move(0, 0)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await page.clock.runFor(ADVANCE_MS)
  await expect(current(page)).toHaveAccessibleName(/^Show slide 3:/)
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
