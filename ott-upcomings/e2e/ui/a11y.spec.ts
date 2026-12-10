import { expect, test, type Page } from '@playwright/test'
import { istToday } from '../calendar-data'
import { brokenApp, emptyApp, expectNoSeriousAxeViolations, uiClient } from './helpers'

test.use(uiClient)

async function monsoonPath(page: Page) {
  const res = await page.request.get('/api/releases?q=Monsoon%20Protocol')
  const { items } = (await res.json()) as { items: { id: number }[] }
  return `/title/${items[0]?.id ?? 1}`
}

// The calendar with today's IST day selected, so grid, day list and agenda all render.
const calendarDay = () => {
  const day = istToday()
  return `${day}&month=${day.slice(0, 7)}`
}

const pages: { name: string; url: (page: Page) => Promise<string> }[] = [
  { name: 'home', url: async () => '/' },
  { name: 'browse (filtered)', url: async () => '/browse?platform=netflix&genre=thriller&sort=popularity' },
  { name: 'detail', url: monsoonPath },
  { name: 'calendar (day selected)', url: async () => '/calendar?day=' + calendarDay() },
  { name: 'empty', url: async () => `${emptyApp}/browse` },
  { name: 'error', url: async () => `${brokenApp}/` },
]

// Each saved choice runs on the opposite device appearance, so the class proves the
// choice won; System runs with nothing saved on a dark device, so it proves the follow.
const themes = [
  { leg: 'dark', saved: 'dark', device: 'light', theme: 'dark' },
  { leg: 'light', saved: 'light', device: 'dark', theme: 'light' },
  { leg: 'system', saved: null, device: 'dark', theme: 'dark' },
] as const

for (const { leg, saved, device, theme } of themes) {
  for (const width of [360, 1280]) {
    test.describe(`${leg} theme at ${width}px`, () => {
      test.use({ viewport: { width, height: 900 }, colorScheme: device })
      for (const { name, url } of pages) {
        test(`${name} has no serious or critical axe violations`, async ({ page }) => {
          const target = await url(page)
          if (saved) await page.addInitScript((t) => localStorage.setItem('theme', t), saved)
          await page.goto(target)
          await page.waitForLoadState('networkidle')
          await expect(page.locator('html')).toHaveClass(new RegExp(`\\b${theme}\\b`))
          const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
          expect(overflow, 'no horizontal page overflow').toBeLessThanOrEqual(0)
          await expectNoSeriousAxeViolations(page)
        })
      }
    })
  }
}

test('keyboard-only browse: controls in order with a visible focus ring, Enter opens a title', async ({ page }) => {
  await page.goto('/browse')
  await page.waitForLoadState('networkidle')
  const seen: string[] = []
  for (let i = 0; i < 40; i++) {
    await page.keyboard.press('Tab')
    const info = await page.evaluate(() => {
      const el = document.activeElement as HTMLElement | null
      if (!el) return null
      const style = getComputedStyle(el)
      return {
        label: el.getAttribute('aria-label') ?? el.textContent?.trim().slice(0, 30) ?? el.tagName,
        tag: el.tagName,
        href: el.getAttribute('href'),
        ring: style.outlineStyle !== 'none' && parseFloat(style.outlineWidth) > 0,
      }
    })
    if (!info) break
    expect(info.ring, `visible focus on ${info.tag} "${info.label}" after ${seen.join(' > ')}`).toBe(true)
    seen.push(info.label)
    if (info.tag === 'A' && info.href?.startsWith('/title/')) break
  }
  const idx = (label: string) => seen.findIndex((s) => s.startsWith(label))
  expect(idx('Netflix')).toBeGreaterThan(-1)
  expect(idx('Netflix')).toBeLessThan(idx('Grid view'))
  expect(idx('Grid view')).toBeLessThan(seen.length - 1)
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/title\/\d+$/)
})

test('reduced motion: cards render without entry or hover animation', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/browse')
  await page.waitForLoadState('networkidle')
  const card = page.locator('main [data-motion]').first()
  await expect(card).toHaveCSS('animation-name', 'none')
  await expect(card).toHaveCSS('opacity', '1')
  await card.hover()
  await expect(card).toHaveCSS('transform', 'none')
})
