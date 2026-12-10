import { expect, test, type Page } from '@playwright/test'
import { pickTheme, uiClient } from './helpers'

test.use(uiClient)

const html = (page: Page) => page.locator('html')

// With every Next.js chunk blocked, only the inline pre-paint script can set the class.
async function loadWithoutAppJs(page: Page, path = '/') {
  await page.route('**/_next/static/chunks/**', (route) => route.abort())
  await page.goto(path)
}

test('a first visit on a light device paints light before app JavaScript runs', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await loadWithoutAppJs(page)
  await expect(html(page)).toHaveClass(/\blight\b/)
  await expect(html(page)).not.toHaveClass(/\bdark\b/)
  expect(await page.evaluate(() => localStorage.getItem('theme'))).toBeNull()
})

test('a first visit marks System as the current choice', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/')
  await expect(page.getByRole('button', { name: 'Theme' })).toHaveAttribute('title', 'Theme: System')
  await page.getByRole('button', { name: 'Theme' }).click()
  await expect(page.getByRole('menuitemradio', { name: 'System' })).toHaveAttribute('aria-checked', 'true')
  await expect(page.getByRole('menuitemradio', { name: 'Light' })).toHaveAttribute('aria-checked', 'false')
})

test('a saved dark choice overrides a light device', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.addInitScript(() => localStorage.setItem('theme', 'dark'))
  await loadWithoutAppJs(page)
  await expect(html(page)).toHaveClass(/\bdark\b/)
  await expect(html(page)).not.toHaveClass(/\blight\b/)
})

test('under System the theme follows a device change without a reload', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/')
  await page.waitForLoadState('networkidle')
  await expect(html(page)).toHaveClass(/\blight\b/)
  // A reload would wipe this marker.
  await page.evaluate(() => Object.assign(window, { __themeMarker: true }))
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(html(page)).toHaveClass(/\bdark\b/)
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(html(page)).toHaveClass(/\blight\b/)
  expect(await page.evaluate(() => (window as { __themeMarker?: boolean }).__themeMarker)).toBe(true)
})

test('a saved choice ignores a device change', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/')
  await pickTheme(page, 'Light')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(html(page)).toHaveClass(/\blight\b/)
})

test('picking System clears the saved choice and follows the device', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.addInitScript(() => {
    if (!sessionStorage.getItem('seeded')) {
      sessionStorage.setItem('seeded', '1')
      localStorage.setItem('theme', 'light')
    }
  })
  await page.goto('/')
  await expect(html(page)).toHaveClass(/\blight\b/)
  await pickTheme(page, 'System')
  await expect(html(page)).toHaveClass(/\bdark\b/)
  expect(await page.evaluate(() => localStorage.getItem('theme'))).toBeNull()
})

test('keyboard only: open the menu, move with Home and the arrows, Enter applies Light', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/')
  await page.waitForLoadState('networkidle')
  const trigger = page.getByRole('button', { name: 'Theme' })
  await trigger.focus()
  await page.keyboard.press('Enter')
  const menu = page.getByRole('menu')
  await expect(menu).toBeVisible()
  // Home moves to the first item whether focus starts on the menu or on an item.
  await page.keyboard.press('Home')
  await expect(page.getByRole('menuitemradio', { name: 'Light' })).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('menuitemradio', { name: 'Dark' })).toBeFocused()
  await page.keyboard.press('ArrowUp')
  await expect(page.getByRole('menuitemradio', { name: 'Light' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(menu).toBeHidden()
  await expect(html(page)).toHaveClass(/\blight\b/)
  await expect(trigger).toBeFocused()
  expect(await page.evaluate(() => localStorage.getItem('theme'))).toBe('light')
})
