import fc from 'fast-check'
import { describe, expect, test } from 'vitest'
import type { Release } from '@/app/_preview/types'
import { bucketOf, earliestUpcoming, groupTitles, istDay, pickHero } from './group'

const rel = (release_date: string | null, date_precision: Release['date_precision'] = 'day'): Release => ({
  platform: 'netflix',
  release_date,
  date_precision,
  status: 'upcoming',
  source: 'seed',
})
const title = (id: number, popularity: number, ...releases: Release[]) => ({ id, popularity, releases })

// Wednesday 9 Dec 2026, 12:00 IST.
const NOW = Date.parse('2026-12-09T06:30:00Z')

describe('bucketOf', () => {
  test.each([
    ['today', '2026-12-09T10:00:00Z', 'week'],
    ['six days ahead', '2026-12-15T10:00:00Z', 'week'],
    ['seven days ahead, same month', '2026-12-16T10:00:00Z', 'month'],
    ['last IST day of the month', '2026-12-31T18:00:00Z', 'month'],
    ['first IST day of next month', '2026-12-31T18:45:00Z', 'later'],
    ['next year', '2027-03-01T00:00:00Z', 'later'],
  ])('%s', (_, date, bucket) => {
    expect(bucketOf(title(1, 1, rel(date)), NOW)).toBe(bucket)
  })

  test('month precision and TBA go to later', () => {
    expect(bucketOf(title(1, 1, rel('2026-11-30T18:30:00Z', 'month')), NOW)).toBe('later')
    expect(bucketOf(title(1, 1, rel(null, 'tba')), NOW)).toBe('later')
  })

  test('uses the earliest upcoming exact release and skips past ones', () => {
    const t = title(1, 1, rel('2026-12-01T00:00:00Z'), rel('2027-01-10T00:00:00Z'), rel('2026-12-12T00:00:00Z'))
    expect(earliestUpcoming(t.releases, NOW)).toBe(Date.parse('2026-12-12T00:00:00Z'))
    expect(bucketOf(t, NOW)).toBe('week')
  })

  test('IST bucketing at midnight: 18:45 UTC Sunday is Monday IST', () => {
    const sunday = Date.parse('2026-12-13T18:45:00Z')
    expect(istDay(sunday)).toBe(istDay(Date.parse('2026-12-14T12:00:00Z')))
    const nowMonday = Date.parse('2026-12-14T00:00:00Z')
    expect(bucketOf(title(1, 1, rel('2026-12-13T18:45:00Z')), nowMonday)).toBe('week')
  })

  test('an unparseable date is ignored', () => {
    expect(earliestUpcoming([rel('not a date')], NOW)).toBeNull()
  })
})

describe('pickHero', () => {
  test('picks the most popular title releasing this week', () => {
    const titles = [
      title(1, 10, rel('2026-12-10T00:00:00Z')),
      title(2, 50, rel('2026-12-11T00:00:00Z')),
      title(3, 30, rel('2026-12-12T00:00:00Z')),
      title(4, 99, rel('2026-12-25T00:00:00Z')),
    ]
    expect(pickHero(titles, NOW)?.id).toBe(2)
  })

  test('ties break by lower id', () => {
    const titles = [title(7, 5, rel('2026-12-10T00:00:00Z')), title(3, 5, rel('2026-12-10T00:00:00Z'))]
    expect(pickHero(titles, NOW)?.id).toBe(3)
  })

  test('no hero without an exact release this week', () => {
    expect(pickHero([title(1, 99, rel('2026-12-01T00:00:00Z', 'month'))], NOW)).toBeNull()
  })
})

test('property: every title lands in exactly one bucket', () => {
  const instant = fc.integer({ min: Date.parse('2000-01-01'), max: Date.parse('2100-01-01') })
  const release = fc.record({
    release_date: fc.option(instant.map((ms) => new Date(ms).toISOString())),
    date_precision: fc.constantFrom('day', 'month', 'tba') as fc.Arbitrary<Release['date_precision']>,
  })
  fc.assert(
    fc.property(fc.array(fc.array(release, { maxLength: 4 }), { maxLength: 20 }), instant, (lists, now) => {
      const titles = lists.map((rs, i) => title(i, 1, ...rs.map((r) => rel(r.release_date, r.date_precision))))
      const groups = groupTitles(titles, now)
      const placed = [...groups.week, ...groups.month, ...groups.later]
      expect(placed).toHaveLength(titles.length)
      expect(new Set(placed).size).toBe(titles.length)
      for (const t of groups.week) {
        const at = earliestUpcoming(t.releases, now) ?? Number.POSITIVE_INFINITY
        expect(istDay(at) - istDay(now)).toBeLessThan(7)
      }
    }),
  )
})
