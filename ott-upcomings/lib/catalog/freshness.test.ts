import { expect, test } from 'vitest'
import { formatIstStamp, formatRelativeTime } from './freshness'

const NOW = Date.parse('2026-12-09T06:30:00Z') // 12:00 IST

test.each([
  ['2026-12-09T06:29:30Z', 'just now'],
  ['2026-12-09T06:40:00Z', 'just now'],
  ['2026-12-09T06:25:00Z', '5 minutes ago'],
  ['2026-12-08T20:33:00Z', '9 hours ago'],
  ['2026-12-08T06:00:00Z', 'yesterday'],
  ['2026-11-25T06:30:00Z', '2 weeks ago'],
  ['2026-09-01T06:30:00Z', '3 months ago'],
  ['2024-12-01T06:30:00Z', '2 years ago'],
])('%s is %s', (iso, text) => {
  expect(formatRelativeTime(iso, NOW)).toBe(text)
})

test('IST stamp shows the IST wall clock', () => {
  // 02:03 IST on 9 Dec 2026.
  expect(formatIstStamp('2026-12-08T20:33:00Z')).toMatch(/9 Dec 2026.*02:03 IST$/)
})
