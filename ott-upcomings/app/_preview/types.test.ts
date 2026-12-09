import fc from 'fast-check'
import { describe, expect, test } from 'vitest'

import { formatRelease, platformInfo, type Release } from './types'

function release(overrides: Partial<Release>): Release {
  return {
    platform: 'netflix',
    release_date: '2026-12-31T19:00:00Z',
    date_precision: 'day',
    status: 'upcoming',
    source: 'seed',
    ...overrides,
  }
}

describe('platformInfo', () => {
  test('returns the label and colour of a known platform', () => {
    expect(platformInfo('prime-video')).toEqual({ slug: 'prime-video', label: 'Prime Video', color: 'bg-sky-700' })
  })

  test('falls back to the slug with a neutral colour for an unknown platform', () => {
    expect(platformInfo('others')).toEqual({ slug: 'others', label: 'others', color: 'bg-zinc-700' })
  })
})

describe('formatRelease', () => {
  test('formats a day-precision release on its IST calendar day', () => {
    // 19:00Z on 31 Dec is 00:30 IST on 1 Jan.
    expect(formatRelease(release({ release_date: '2026-12-31T19:00:00Z' }))).toBe('1 Jan 2027')
    expect(formatRelease(release({ release_date: '2026-12-31T18:29:59Z' }))).toBe('31 Dec 2026')
  })

  test('formats a month-precision release as its IST month', () => {
    // Month precision stores 00:00 IST on the 1st, which is 18:30Z the day before.
    expect(formatRelease(release({ release_date: '2026-11-30T18:30:00Z', date_precision: 'month' }))).toBe(
      'December 2026',
    )
  })

  test('shows TBA for tba precision or a missing date', () => {
    expect(formatRelease(release({ release_date: null, date_precision: 'tba' }))).toBe('Date TBA')
    expect(formatRelease(release({ release_date: null, date_precision: 'day' }))).toBe('Date TBA')
  })

  test('property: a day-precision release always formats to its IST calendar date', () => {
    const istOffsetMs = (5 * 60 + 30) * 60 * 1000
    // Independent oracle: shift by the fixed IST offset and format in UTC.
    const oracle = new Intl.DateTimeFormat('en-IN', {
      timeZone: 'UTC',
      day: 'numeric',
      month: 'short',
      year: 'numeric',
    })
    fc.assert(
      fc.property(
        fc.date({ min: new Date('2000-01-01T00:00:00Z'), max: new Date('2100-12-31T23:59:59Z'), noInvalidDate: true }),
        (d) => {
          const formatted = formatRelease(release({ release_date: d.toISOString() }))
          expect(formatted).toBe(oracle.format(new Date(d.getTime() + istOffsetMs)))
        },
      ),
    )
  })
})
