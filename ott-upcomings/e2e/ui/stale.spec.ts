import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { expect, test } from '@playwright/test'
import fakes from '../fakes/config.json' with { type: 'json' }
import { expectNoSeriousAxeViolations, uiClient } from './helpers'

const staleApp = `http://127.0.0.1:${fakes.stalePort}`

// Dates the stale app's last sync 48 hours back and bumps the data version, so
// the cached catalog reads (keyed by revision) pick the new time up at once.
function lastSyncHoursAgo(hours: number) {
  const db = new DatabaseSync(join(tmpdir(), `ott-e2e-stale-${fakes.stalePort}`, 'releases.db'))
  try {
    db.exec('PRAGMA busy_timeout = 5000')
    const at = new Date(Date.now() - hours * 3_600_000).toISOString().replace(/\.\d{3}Z$/, 'Z')
    db.prepare(
      "INSERT INTO meta (key, value) VALUES ('last_sync_at', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value",
    ).run(at)
    db.exec("UPDATE meta SET value = CAST(CAST(value AS INTEGER) + 1 AS TEXT) WHERE key = 'data_version'")
  } finally {
    db.close()
  }
}

test.use(uiClient)

test('a 48-hour-old sync reports stale health and shows a dismissible out-of-date notice', async ({
  page,
  request,
}) => {
  lastSyncHoursAgo(48)

  const health = await request.get(`${staleApp}/api/health`)
  expect(health.status()).toBe(200)
  expect(await health.json()).toEqual({ status: 'ok', sync: 'stale' })

  await page.goto(`${staleApp}/`)
  const notice = page.getByRole('status').filter({ hasText: 'Data may be out of date' })
  await expect(notice).toBeVisible()
  await expect(page.getByText(/Last updated 2 days ago/)).toBeVisible()
  await expectNoSeriousAxeViolations(page)

  await page.getByRole('button', { name: 'Dismiss out-of-date notice' }).click()
  await expect(notice).toHaveCount(0)
  // The dismissal is in-memory only: it returns on reload while the data is still stale.
  await page.reload()
  await expect(notice).toBeVisible()
})
