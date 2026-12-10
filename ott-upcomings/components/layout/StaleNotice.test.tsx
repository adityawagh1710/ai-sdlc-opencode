// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { isStale, STALE_AFTER_MS } from '@/lib/catalog/freshness'
import { LastUpdatedView } from './LastUpdated'

afterEach(cleanup)

const now = Date.parse('2026-12-09T06:30:00Z')
const ago = (ms: number) => new Date(now - ms).toISOString()

test('the 36-hour rule matches the server', () => {
  expect(isStale(ago(STALE_AFTER_MS), now)).toBe(false)
  expect(isStale(ago(STALE_AFTER_MS + 1000), now)).toBe(true)
})

test('a sync 48 hours old shows a notice that dismisses for this view only', () => {
  render(<LastUpdatedView lastUpdated={ago(48 * 3_600_000)} now={now} />)
  expect(screen.getByRole('status').textContent).toContain('Data may be out of date')
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss out-of-date notice' }))
  expect(screen.queryByRole('status')).toBeNull()
  expect(window.localStorage.length + window.sessionStorage.length).toBe(0)
})

test('a recent sync, or none yet, shows no notice', () => {
  render(<LastUpdatedView lastUpdated={ago(3_600_000)} now={now} />)
  expect(screen.queryByRole('status')).toBeNull()
  cleanup()
  // Never synced already reads "not synced yet"; the notice is for data that went stale.
  render(<LastUpdatedView lastUpdated={null} now={now} />)
  expect(screen.queryByRole('status')).toBeNull()
})
