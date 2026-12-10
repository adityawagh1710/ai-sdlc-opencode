import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page } from '@playwright/test'
import fakes from '../fakes/config.json' with { type: 'json' }

export const emptyApp = `http://127.0.0.1:${fakes.emptyPort}`
export const brokenApp = `http://127.0.0.1:${fakes.brokenPort}`

export const TMDB_NOTICE = 'This product uses the TMDB API but is not endorsed or certified by TMDB.'

// UI tests send their own client IP so API rate-limit bursts never throttle pages.
export const uiClient = { extraHTTPHeaders: { 'X-Forwarded-For': '192.0.2.10' } }

/** Picks Light, Dark or System from the header theme menu. */
export async function pickTheme(page: Page, choice: 'Light' | 'Dark' | 'System') {
  const menu = page.getByRole('menu')
  // A menu closed by an earlier pick stays mounted until its exit animation ends.
  await expect(menu).toHaveCount(0)
  // A click before hydration doesn't open the menu, so retry until it shows. Only
  // click while no menu exists: a click on an opening menu's trigger closes it.
  await expect(async () => {
    if ((await menu.count()) === 0) await page.getByRole('button', { name: 'Theme' }).click()
    await expect(menu).toBeVisible({ timeout: 2000 })
  }).toPass()
  await menu.getByRole('menuitemradio', { name: choice }).click()
}

/**
 * Waits until React has hydrated the element, so a click or key press reaches
 * its handler instead of landing on server-rendered markup and being lost.
 */
export async function waitForHydration(target: Locator) {
  await expect.poll(() => target.evaluate((el) => Object.keys(el).some((k) => k.startsWith('__reactProps')))).toBe(true)
}

/**
 * Waits for every finite animation (card fade-ins, menu transitions) to end, so
 * colour checks never measure a half-faded element. Looping ones, such as
 * skeleton pulses, are skipped.
 */
export async function settleAnimations(page: Page) {
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getComputedTiming().iterations !== Infinity)
        .map((a) => a.finished.catch(() => undefined)),
    ),
  )
}

export async function expectNoSeriousAxeViolations(page: Page) {
  await settleAnimations(page)
  const { violations } = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'])
    .analyze()
  const serious = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')
  const report = serious.map((v) => {
    const where = v.nodes
      .slice(0, 3)
      .map((n) => `${n.target.join(' ')} -> ${n.failureSummary?.split('\n').at(-1)?.trim()}`)
    return `${v.id}: ${v.help} (${v.nodes.length}) e.g. ${where.join(' | ')}`
  })
  expect(report).toEqual([])
}
