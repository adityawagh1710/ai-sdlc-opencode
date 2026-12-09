import { expect, test } from '@playwright/test'
import { call, uniqueEmail } from '../auth-client'
import { headers, messagesTo, waitForMessage } from '../mailpit'
import { curateFilm, istDay, nineAmIST, remindApp, runJob, signInAt, sync } from './remind-helpers'

const FILM = 'E2E Reminder Film'

// One user, one film: reminders go out as one digest with unsubscribe headers,
// a postponement sends a "Date changed" email, and after one-click unsubscribe
// nothing more is sent.
test('reminders: digest, date change, one-click unsubscribe, suppression', async () => {
  test.setTimeout(90_000)
  const email = uniqueEmail('remind')
  const token = await signInAt(remindApp, email)
  const day = istDay(3)
  curateFilm(FILM, day)
  await sync()

  const found = await call('GET', `/api/releases?q=${encodeURIComponent(FILM)}`, undefined, { base: remindApp })
  const id = ((await found.json()) as { items: { id: number; name: string }[] }).items.find((t) => t.name === FILM)?.id
  expect(id, 'the curated film was synced').toBeTruthy()
  const set = await call(
    'PUT',
    '/api/reminders',
    { title_id: id, offsets: ['1d', 'release_day'] },
    { cookie: token, base: remindApp },
  )
  expect(set.status).toBe(200)

  // The day before: one digest, with RFC 8058 headers.
  let since = new Date()
  const first = await runJob(nineAmIST(istDay(2)))
  expect(first).toMatchObject({ digests: 1, reminders: 1 })
  const digest = await waitForMessage(email, since)
  expect(digest.Text).toContain(FILM)
  const h = await headers(digest.ID)
  expect(h['List-Unsubscribe-Post']).toEqual(['List-Unsubscribe=One-Click'])
  const unsubscribeURL = /<([^>]+)>/.exec(h['List-Unsubscribe']?.[0] ?? '')?.[1] ?? ''
  expect(unsubscribeURL).toMatch(/\/api\/reminders\/unsubscribe\?t=/)

  // Postponed by five days: the sent reminder re-arms with a "Date changed" note.
  const later = istDay(8)
  curateFilm(FILM, later)
  await sync()
  // The next hourly run, right after the sync, reschedules; nothing is due yet.
  const recomputed = await runJob(new Date())
  expect(recomputed).toMatchObject({ digests: 0 })
  expect(recomputed.rescheduled).toBeGreaterThan(0)
  since = new Date()
  const moved = await runJob(nineAmIST(istDay(7)))
  expect(moved.digests).toBe(1)
  expect((await waitForMessage(email, since)).Text).toContain('Date changed')

  // One-click unsubscribe, as a mail client would send it.
  const unsub = await fetch(unsubscribeURL, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: 'List-Unsubscribe=One-Click',
  })
  expect(unsub.status).toBe(200)

  const before = (await messagesTo(email)).length
  const release = await runJob(nineAmIST(later))
  expect(release.suppressed).toBeGreaterThan(0)
  expect(release.digests).toBe(0)
  await new Promise((resolve) => setTimeout(resolve, 1000))
  expect((await messagesTo(email)).length).toBe(before)
})
