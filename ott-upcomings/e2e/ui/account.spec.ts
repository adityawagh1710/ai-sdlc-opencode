import { expect, test, type Page } from '@playwright/test'
import { APP, COOLDOWN_MS, uniqueEmail, uniqueIP } from '../auth-client'
import { expireCode, insertSession, insertUser, noticeVersionOf } from '../db'
import { codeIn, waitForMessage } from '../mailpit'
import notice from '../../internal/auth/privacy-notice.json' with { type: 'json' }
import { expectNoSeriousAxeViolations } from './helpers'
import { signInAs } from './session'

// Every test is its own client, so per-IP limits never couple them.
// On the context, so page.request calls get this test's client IP too.
test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ 'X-Forwarded-For': uniqueIP() })
})

/** Records every URL the page visits, to prove the email and code never appear in one. */
function trackURLs(page: Page): string[] {
  const urls: string[] = []
  page.on('framenavigated', (f) => {
    if (f === page.mainFrame()) urls.push(f.url())
  })
  page.on('request', (r) => urls.push(r.url()))
  return urls
}

async function requestCode(page: Page, email: string): Promise<string> {
  const since = new Date(Date.now() - 1000)
  await page.getByLabel('Email').fill(email)
  await page.getByRole('button', { name: 'Email me a code' }).click()
  await expect(page.getByRole('group', { name: '6-digit code' })).toBeVisible()
  return codeIn(await waitForMessage(email, since))
}

async function typeCode(page: Page, code: string) {
  await page.getByLabel('Digit 1 of 6').click()
  await page.keyboard.type(code)
}

async function pasteCode(page: Page, code: string) {
  await page.getByLabel('Digit 1 of 6').evaluate((el, text) => {
    const data = new DataTransfer()
    data.setData('text', text)
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  }, code)
}

test('full sign-up: email, name, consent, typed code, account page; notice version recorded', async ({ page }) => {
  const urls = trackURLs(page)
  const email = uniqueEmail('ui-signup')
  await page.goto('/signup')
  await expectNoSeriousAxeViolations(page)
  await page.getByLabel('Display name').fill('Asha')
  await page.getByRole('checkbox').check()
  const code = await requestCode(page, email)
  await expectNoSeriousAxeViolations(page)
  await expect(page.getByRole('button', { name: /Resend code in \d+s/ })).toBeDisabled()
  await typeCode(page, code)

  await expect(page).toHaveURL(/\/account$/)
  await expect(page.getByText(email)).toBeVisible()
  await expect(page.getByRole('banner').getByRole('link', { name: /Asha/ })).toBeVisible()
  await expectNoSeriousAxeViolations(page)
  expect(noticeVersionOf(email)).toBe(notice.version)

  const leaks = urls.filter((u) => u.includes(code) || decodeURIComponent(u).includes(email))
  expect(leaks).toEqual([])
})

test('sign-in with a pasted code; sign-out; the back button shows no account data', async ({ page }) => {
  const email = uniqueEmail('ui-paste')
  insertUser(email, 'Ravi')
  await page.goto('/signin')
  await expectNoSeriousAxeViolations(page)
  await pasteCode(page, await requestCode(page, email))
  await expect(page).toHaveURL(/\/account$/)
  await expect(page.getByText(email)).toBeVisible()

  await page.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('banner').getByRole('link', { name: 'Sign in' })).toBeVisible()
  await page.goBack()
  await expect(page).toHaveURL(/\/signin$/)
  await expect(page.getByText(email)).toHaveCount(0)
  await page.goto('/account')
  await expect(page).toHaveURL(/\/signin$/)
})

test('account page: rename, revoke another device, export, sign out everywhere', async ({ page }) => {
  const email = uniqueEmail('ui-account')
  insertUser(email)
  insertSession(email, 'Safari on iOS')
  await page.goto('/signin')
  await pasteCode(page, await requestCode(page, email))
  await expect(page).toHaveURL(/\/account$/)

  await page.getByLabel('Display name').fill('Meera')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Saved.')).toBeVisible()
  await expect(page.getByRole('banner').getByRole('link', { name: /Meera/ })).toBeVisible()

  await page.getByRole('button', { name: 'Sign out Safari on iOS' }).click()
  await expect(page.getByText('Safari on iOS')).toHaveCount(0)

  const exported = await page.request.get('/api/me/export')
  expect(exported.status()).toBe(200)
  expect((await exported.json()).profile.email).toBe(email)

  await page.getByRole('button', { name: 'Sign out everywhere' }).click()
  await expect(page).toHaveURL(/\/$/)
  await page.goto('/account')
  await expect(page).toHaveURL(/\/signin$/)
})

test('deleting the account needs the typed email and removes it', async ({ page }) => {
  const email = uniqueEmail('ui-delete')
  insertUser(email)
  await page.goto('/signin')
  await pasteCode(page, await requestCode(page, email))
  await expect(page).toHaveURL(/\/account$/)
  await page.getByRole('button', { name: 'Delete account' }).click()
  await expectNoSeriousAxeViolations(page)
  const confirm = page.getByRole('button', { name: 'Delete permanently' })
  await expect(confirm).toBeDisabled()
  await page.getByLabel('Your email').fill(email)
  await confirm.click()
  await expect(page).toHaveURL(/\/$/)
  expect(noticeVersionOf(email)).toBeUndefined()
})

test('an expired code is refused with the generic error', async ({ page }) => {
  const email = uniqueEmail('ui-expired')
  insertUser(email)
  await page.goto('/signin')
  const code = await requestCode(page, email)
  expireCode(email)
  await typeCode(page, code)
  await expect(page.getByRole('alert').filter({ hasText: /didn't work/ })).toBeVisible()
  await expect(page).toHaveURL(/\/signin$/)
})

test('a used code cannot sign in again, and resend waits out the cooldown', async ({ page }) => {
  test.setTimeout(COOLDOWN_MS + 60_000)
  const email = uniqueEmail('ui-reuse')
  insertUser(email)
  await page.goto('/signin')
  const code = await requestCode(page, email)
  const resend = page.getByRole('button', { name: /Resend code/ })
  await expect(resend).toBeDisabled()
  await typeCode(page, code)
  await expect(page).toHaveURL(/\/account$/)
  await page.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(page).toHaveURL(/\/$/)

  await page.waitForTimeout(COOLDOWN_MS)
  await page.goto('/signin')
  await requestCode(page, email)
  await typeCode(page, code)
  await expect(page.getByRole('alert').filter({ hasText: /didn't work/ })).toBeVisible()
})

test('the privacy notice shows its version and is accessible', async ({ page }) => {
  await page.goto('/privacy')
  await expect(page.getByTestId('notice-version')).toHaveText(notice.version)
  await expect(page.getByRole('heading', { name: 'Your rights' })).toBeVisible()
  await expect(page.getByText('Backups: kept for at most 7 days.')).toBeVisible()
  await expectNoSeriousAxeViolations(page)
})

test('Remove on the account page takes a title off a named list too', async ({ page }) => {
  await signInAs(page, 'acct-remove')
  const catalog = await page.request.get('/api/releases?page_size=1')
  const [title] = ((await catalog.json()) as { items: { id: number }[] }).items
  if (!title) throw new Error('the seeded catalog is empty')
  const created = await page.request.post('/api/lists', { data: { name: 'Kids' }, headers: { Origin: APP } })
  expect(created.status()).toBe(201)
  const kids = ((await created.json()) as { list: { id: number } }).list.id
  const added = await page.request.put(`/api/lists/${kids}/items/${title.id}`, { headers: { Origin: APP } })
  expect(added.status()).toBe(200)

  await page.goto(`/lists/${kids}`)
  await expect(page.locator(`a[href="/title/${title.id}"]`).first()).toBeVisible()
  await page.goto('/account')
  const section = page.locator('#watchlist')
  const entry = section.getByRole('listitem').filter({ has: page.locator(`a[href="/title/${title.id}"]`) })
  await entry.getByRole('button', { name: /^Remove/ }).click()
  await expect(page.getByText('Removed from all your lists.')).toBeVisible()

  await page.reload()
  await expect(section.locator(`a[href="/title/${title.id}"]`)).toHaveCount(0)
  await page.goto(`/lists/${kids}`)
  await expect(page.locator(`a[href="/title/${title.id}"]`)).toHaveCount(0)
})
