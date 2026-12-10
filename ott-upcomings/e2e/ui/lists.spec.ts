import { expect, test, type Page } from '@playwright/test'
import { APP, uniqueIP } from '../auth-client'
import { busyDay, dayList } from '../calendar-data'
import { expectNoSeriousAxeViolations } from './helpers'
import { signInAs } from './session'

test.beforeEach(async ({ page }) => {
  await page.setExtraHTTPHeaders({ 'X-Forwarded-For': uniqueIP() })
})

const firstPicker = (page: Page) => page.locator('[data-save-to-list]:visible').first()

/** Opens the "Save to list" menu on the first card, retrying until hydration lets the click open it. */
async function openPicker(page: Page) {
  const menu = page.getByRole('menu')
  await expect(async () => {
    if ((await menu.count()) === 0) await firstPicker(page).click()
    await expect(menu).toBeVisible({ timeout: 2000 })
  }).toPass()
  return menu
}

/** Fills a name field and submits, retrying while an early pre-hydration edit is reset. */
async function submitName(page: Page, field: string, button: string, name: string, done: () => Promise<void>) {
  await expect(async () => {
    await page.getByRole('textbox', { name: field }).fill(name)
    await page.getByRole('button', { name: button }).click()
    await done()
  }).toPass()
}

/** Which of the user's lists hold the title, by name, read over the API. */
async function listsHolding(page: Page, titleId: number | string): Promise<string[]> {
  const res = await page.request.get(`/api/lists?title_id=${titleId}`)
  const { lists } = (await res.json()) as { lists: { name: string; contains?: boolean }[] }
  return lists.filter((l) => l.contains).map((l) => l.name)
}

/** Creates a list over the API as the signed-in page and returns its id. */
async function createList(page: Page, name: string): Promise<number> {
  const res = await page.request.post('/api/lists', { data: { name }, headers: { Origin: APP } })
  expect(res.status()).toBe(201)
  return ((await res.json()) as { list: { id: number } }).list.id
}

test('signed out: /lists goes to sign in, and cards carry no list control', async ({ page }) => {
  await page.goto('/lists')
  await expect(page).toHaveURL(/\/signin\?next=%2Flists$/)
  await page.goto('/')
  await expect(page.locator('[data-watchlist-button]').first()).toHaveAttribute('data-state', 'signed-out')
  await expect(page.locator('[data-save-to-list]')).toHaveCount(0)
})

test('create, rename, save a title from a card, remove it, and delete the list', async ({ page }) => {
  await signInAs(page, 'lists-crud')
  await page.getByRole('link', { name: 'My lists' }).click()
  await expect(page).toHaveURL(/\/lists$/)
  await expect(page.getByRole('link', { name: /Watchlist \(default\)/ })).toBeVisible()
  await expectNoSeriousAxeViolations(page)

  await submitName(page, 'New list name', 'Create', 'Kids', () =>
    expect(page.getByRole('link', { name: /^Kids/ })).toBeVisible({ timeout: 2000 }),
  )
  await page.getByRole('textbox', { name: 'New list name' }).fill('kids')
  await page.getByRole('button', { name: 'Create' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'You already have a list with that name.' })).toBeVisible()

  await page.getByRole('link', { name: /^Kids/ }).click()
  await submitName(page, 'List name', 'Rename', 'Family', () =>
    expect(page.getByRole('heading', { level: 1, name: 'Family' })).toBeVisible({ timeout: 2000 }),
  )
  const listUrl = page.url()

  await page.goto('/')
  const titleId = await firstPicker(page).getAttribute('data-save-to-list')
  const menu = await openPicker(page)
  const family = menu.getByRole('menuitemcheckbox', { name: 'Family' })
  await expect(family).toHaveAttribute('aria-checked', 'false')
  await family.click()
  await expect(family).toHaveAttribute('aria-checked', 'true')
  await page.keyboard.press('Escape')

  await page.goto(listUrl)
  await expect(page.getByText('1 title', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: /^Remove .* from this list$/ }).click()
  await expect(page.getByText('0 titles', { exact: true })).toBeVisible()
  expect(titleId).not.toBeNull()

  await page.getByRole('button', { name: 'Delete list' }).click()
  await expect(page.getByRole('dialog', { name: /Delete .Family./ })).toBeVisible()
  await page.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page).toHaveURL(/\/lists$/)
  await expect(page.getByRole('link', { name: /^Family/ })).toHaveCount(0)
})

test('the default list cannot be deleted', async ({ page }) => {
  await signInAs(page, 'lists-default')
  await page.goto('/lists')
  await page.getByRole('link', { name: /Watchlist \(default\)/ }).click()
  await expect(page.getByRole('button', { name: 'Rename' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Delete list' })).toHaveCount(0)
})

test("another user's list is not found", async ({ page, browser }) => {
  await signInAs(page, 'lists-owner')
  const id = await createList(page, 'Private')
  const other = await browser.newPage({ extraHTTPHeaders: { 'X-Forwarded-For': uniqueIP() } })
  await signInAs(other, 'lists-other')
  const res = await other.goto(`/lists/${id}`)
  expect(res?.status()).toBe(404)
  await expect(other.getByText('Private')).toHaveCount(0)
  await other.close()
})

test('a refused save in the picker rolls back with a message', async ({ page }) => {
  await signInAs(page, 'lists-rollback')
  await createList(page, 'Weekend')
  await page.route('**/api/lists/*/items/*', (route) =>
    route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":{"code":"internal"}}' }),
  )
  await page.goto('/')
  const menu = await openPicker(page)
  const weekend = menu.getByRole('menuitemcheckbox', { name: 'Weekend' })
  await weekend.click()
  await expect(weekend).toHaveAttribute('aria-checked', 'false')
  await expect(page.getByRole('status').filter({ hasText: 'Couldn\'t update "Weekend"' })).toBeVisible()
})

test('the picker works from the keyboard', async ({ page }) => {
  await signInAs(page, 'lists-keys')
  await page.goto('/')
  await expect(firstPicker(page)).toHaveAttribute('aria-haspopup', 'menu')
  await expect(async () => {
    await firstPicker(page).focus()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menu')).toBeVisible({ timeout: 2000 })
  }).toPass()
  const item = page.getByRole('menuitemcheckbox', { name: 'Watchlist' })
  await expect(item).toBeFocused()
  await page.keyboard.press(' ')
  await expect(item).toHaveAttribute('aria-checked', 'true')
  await page.keyboard.press('Escape')
  await expect(page.locator('[data-watchlist-button]').first()).toHaveAttribute('aria-pressed', 'true')
})

test('cancelling the delete confirmation keeps the list', async ({ page }) => {
  await signInAs(page, 'lists-cancel')
  const id = await createList(page, 'Keep me')
  await page.goto(`/lists/${id}`)
  await page.getByRole('button', { name: 'Delete list' }).click()
  await expect(page.getByRole('dialog', { name: /Delete .Keep me./ })).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: 'Keep me' })).toBeVisible()
})

test('saving to two lists by mouse ticks both', async ({ page }) => {
  await signInAs(page, 'lists-two')
  await createList(page, 'Kids')
  await createList(page, 'Weekend')
  await page.goto('/')
  const titleId = (await firstPicker(page).getAttribute('data-save-to-list')) ?? ''
  const menu = await openPicker(page)
  for (const name of ['Kids', 'Weekend']) {
    const item = menu.getByRole('menuitemcheckbox', { name })
    await item.click()
    await expect(item).toHaveAttribute('aria-checked', 'true')
  }
  await expect.poll(() => listsHolding(page, titleId)).toEqual(['Kids', 'Weekend'])
})

test('a title only on a named list looks followed and is highlighted on the calendar; the bookmark still toggles the default list', async ({
  page,
}) => {
  const busy = await busyDay(page.request)
  const titleId = (await dayList(page.request, busy.day)).items.find((t) => t.name === busy.title)?.id
  expect(titleId).toBeDefined()
  await signInAs(page, 'lists-named-only')
  const id = await createList(page, 'Weekend')
  const put = await page.request.put(`/api/lists/${id}/items/${titleId}`, { headers: { Origin: APP } })
  expect(put.status()).toBe(200)

  await page.goto(`/calendar?month=${busy.month}`)
  await expect(page.getByRole('grid').locator(`[data-date="${busy.day}"]`)).toHaveAttribute(
    'aria-label',
    /includes your watchlist/,
  )

  await page.goto(`/title/${titleId}`)
  const bookmark = page.locator(`[data-watchlist-button="${titleId}"]`).first()
  await expect(bookmark).toHaveAttribute('data-state', 'ready')
  await expect(bookmark).toHaveAttribute('aria-pressed', 'false')
  await expect(bookmark).toHaveClass(/text-signal-ink/)
  await bookmark.click()
  await expect(bookmark).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(() => listsHolding(page, titleId ?? 0)).toEqual(['Watchlist', 'Weekend'])
  await bookmark.click()
  await expect(bookmark).toHaveAttribute('aria-pressed', 'false')
  await expect(bookmark).toHaveClass(/text-signal-ink/)
  await expect.poll(() => listsHolding(page, titleId ?? 0)).toEqual(['Weekend'])
})

for (const { leg, saved, device, theme } of [
  { leg: 'light', saved: 'light', device: 'dark', theme: 'light' },
  { leg: 'dark', saved: 'dark', device: 'light', theme: 'dark' },
] as const) {
  test.describe(`${leg} theme`, () => {
    test.use({ colorScheme: device })
    test('/lists and a list page have no serious axe violations or overflow at 360 and 1280px', async ({ page }) => {
      await signInAs(page, `lists-a11y-${leg}`)
      const id = await createList(page, 'Weekend')
      await page.addInitScript((t) => localStorage.setItem('theme', t), saved)
      for (const width of [360, 1280]) {
        await page.setViewportSize({ width, height: 900 })
        for (const path of ['/lists', `/lists/${id}`]) {
          await page.goto(path)
          await page.waitForLoadState('networkidle')
          await expect(page.locator('html')).toHaveClass(new RegExp(`\\b${theme}\\b`))
          const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
          expect(overflow, `no horizontal overflow on ${path} at ${width}px`).toBeLessThanOrEqual(0)
          await expectNoSeriousAxeViolations(page)
        }
      }
    })
  })
}

test('signed-in browse loads no picker code and no lists until a picker is opened', async ({ page }) => {
  await signInAs(page, 'lists-lazy')
  const listCalls: string[] = []
  const pickerChunks: string[] = []
  page.on('request', (req) => {
    if (new URL(req.url()).pathname === '/api/lists') listCalls.push(req.url())
  })
  page.on('response', async (res) => {
    if (!res.url().endsWith('.js')) return
    const body = await res.text().catch(() => '')
    if (body.includes('Manage lists')) pickerChunks.push(res.url())
  })
  await page.goto('/browse')
  await expect(firstPicker(page)).toHaveAttribute('aria-haspopup', 'menu')
  await page.waitForLoadState('networkidle')
  expect(listCalls).toEqual([])
  expect(pickerChunks).toEqual([])

  await openPicker(page)
  await expect(page.getByRole('menuitemcheckbox', { name: 'Watchlist' })).toBeVisible()
  expect(pickerChunks.length).toBeGreaterThan(0)
  expect(listCalls.length).toBe(1)
  await page.keyboard.press('Escape')
  await expect(firstPicker(page)).toBeFocused()
})
