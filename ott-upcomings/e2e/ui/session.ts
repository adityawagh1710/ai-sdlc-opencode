// Signs a browser page in through the real sign-in screen: an account is
// created directly in the database, the code arrives through Mailpit and is pasted.
import { expect, type Page } from '@playwright/test'
import { uniqueEmail } from '../auth-client'
import { insertUser } from '../db'
import { codeIn, waitForMessage } from '../mailpit'

export async function signInAs(page: Page, tag: string, displayName: string | null = null): Promise<string> {
  const email = uniqueEmail(tag)
  insertUser(email, displayName)
  await page.goto('/signin')
  const since = new Date(Date.now() - 1000)
  await page.getByLabel('Email').fill(email)
  await page.getByRole('button', { name: 'Email me a code' }).click()
  await expect(page.getByRole('group', { name: '6-digit code' })).toBeVisible()
  const code = codeIn(await waitForMessage(email, since))
  await page.getByLabel('Digit 1 of 6').evaluate((el, text) => {
    const data = new DataTransfer()
    data.setData('text', text)
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  }, code)
  await expect(page).toHaveURL(/\/account$/)
  return email
}
