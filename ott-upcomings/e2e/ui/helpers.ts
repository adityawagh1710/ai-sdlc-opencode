import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'
import fakes from '../fakes/config.json' with { type: 'json' }

export const emptyApp = `http://127.0.0.1:${fakes.emptyPort}`
export const brokenApp = `http://127.0.0.1:${fakes.brokenPort}`

export const TMDB_NOTICE = 'This product uses the TMDB API but is not endorsed or certified by TMDB.'

// UI tests send their own client IP so API rate-limit bursts never throttle pages.
export const uiClient = { extraHTTPHeaders: { 'X-Forwarded-For': '192.0.2.10' } }

export async function expectNoSeriousAxeViolations(page: Page) {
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
