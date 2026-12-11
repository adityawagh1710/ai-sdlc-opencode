import fc from 'fast-check'
import { describe, expect, test } from 'vitest'
import type { Release } from '@/app/_preview/types'
import { bucketOf, earliestUpcoming, groupTitles, istDay, pickHeroes } from './group'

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

describe('pickHeroes', () => {
  const thisWeek = (day: number) => rel(`2026-12-${String(day).padStart(2, '0')}T00:00:00Z`)

  test('orders titles releasing this week by popularity, highest first', () => {
    const titles = [
      title(1, 10, thisWeek(10)),
      title(2, 50, thisWeek(11)),
      title(3, 30, thisWeek(12)),
      title(4, 99, rel('2026-12-25T00:00:00Z')),
    ]
    expect(pickHeroes(titles, NOW, 5).map((t) => t.id)).toEqual([2, 3, 1])
  })

  test('keeps only the five most popular of eight candidates', () => {
    const titles = [10, 80, 30, 70, 20, 60, 40, 50].map((pop, i) => title(i + 1, pop, thisWeek(10 + (i % 5))))
    expect(pickHeroes(titles, NOW, 5).map((t) => t.popularity)).toEqual([80, 70, 60, 50, 40])
  })

  test('ties break by lower id', () => {
    const titles = [title(7, 5, thisWeek(10)), title(3, 5, thisWeek(10)), title(5, 5, thisWeek(11))]
    expect(pickHeroes(titles, NOW, 5).map((t) => t.id)).toEqual([3, 5, 7])
  })

  test('month precision, TBA and later titles are not candidates', () => {
    const titles = [
      title(1, 99, rel('2026-12-01T00:00:00Z', 'month')),
      title(2, 98, rel(null, 'tba')),
      title(3, 97, rel('2026-12-16T10:00:00Z')),
    ]
    expect(pickHeroes(titles, NOW, 5)).toEqual([])
  })
})

/** The single-hero choice before the carousel: the most popular candidate, lower id on ties. */
function soleHero<T extends { id: number; popularity: number; releases: Release[] }>(titles: T[], now: number) {
  let hero: T | null = null
  for (const t of titles) {
    if (bucketOf(t, now) !== 'week') continue
    if (!hero || t.popularity > hero.popularity || (t.popularity === hero.popularity && t.id < hero.id)) hero = t
  }
  return hero
}

test('property: heroes are eligible, sorted, capped, and led by the single-hero choice', () => {
  const titleArb = fc.record({
    id: fc.integer({ min: 1, max: 40 }),
    popularity: fc.integer({ min: 0, max: 5 }),
    releases: fc.array(
      fc
        .record({
          release_date: fc.option(
            fc
              .integer({ min: Date.parse('2026-12-01'), max: Date.parse('2027-01-31') })
              .map((ms) => new Date(ms).toISOString()),
          ),
          date_precision: fc.constantFrom('day', 'month', 'tba') as fc.Arbitrary<Release['date_precision']>,
        })
        .map((r) => ({ ...rel(r.release_date, r.date_precision) })),
      { maxLength: 3 },
    ),
  })
  fc.assert(
    fc.property(
      fc.uniqueArray(titleArb, { selector: (t) => t.id, maxLength: 12 }),
      fc.integer({ min: 0, max: 6 }),
      (titles, limit) => {
        const heroes = pickHeroes(titles, NOW, limit)
        expect(heroes.length).toBeLessThanOrEqual(limit)
        expect(heroes.every((h) => bucketOf(h, NOW) === 'week')).toBe(true)
        for (let i = 1; i < heroes.length; i++) {
          const [a, b] = [heroes[i - 1], heroes[i]]
          expect(a && b && (a.popularity > b.popularity || (a.popularity === b.popularity && a.id < b.id))).toBe(true)
        }
        if (limit > 0) expect(heroes[0] ?? null).toBe(soleHero(titles, NOW))
      },
    ),
  )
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
