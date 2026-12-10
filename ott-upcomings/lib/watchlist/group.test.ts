import fc from 'fast-check'
import { describe, expect, test } from 'vitest'
import type { Release } from '@/app/_preview/types'
import { groupEntries } from './group'

const rel = (
  release_date: string | null,
  date_precision: Release['date_precision'] = 'day',
  status: Release['status'] = 'upcoming',
): Release => ({ platform: 'netflix', release_date, date_precision, status, source: 'seed' })
const entry = (id: number, ...releases: Release[]) => ({ title_id: id, title: { releases } })

// Thursday 10 Dec 2026, 11:30 IST.
const NOW = Date.parse('2026-12-10T06:00:00Z')
const ids = (xs: { title_id: number }[]) => xs.map((x) => x.title_id)

describe('groupEntries', () => {
  test('splits released from coming titles and orders each group', () => {
    const g = groupEntries(
      [
        entry(1, rel('2026-12-09T00:00:00Z', 'day', 'released')),
        entry(2, rel('2026-12-20T00:00:00Z')),
        entry(3, rel('2026-12-14T00:00:00Z')),
        entry(4, rel('2026-11-01T00:00:00Z', 'day', 'released')),
        entry(5, rel(null, 'tba')),
      ],
      NOW,
    )
    expect(ids(g.comingUp)).toEqual([3, 2, 5])
    expect(ids(g.outNow)).toEqual([1, 4])
    expect(g.next).toEqual({ entry: g.comingUp[0], when: 'in 4 days' })
  })

  test('a title out on one platform and coming to another is coming up', () => {
    const g = groupEntries([entry(1, rel('2026-12-01T00:00:00Z', 'day', 'released'), rel('2026-12-11T00:00:00Z'))], NOW)
    expect(ids(g.comingUp)).toEqual([1])
    expect(g.next?.when).toBe('tomorrow')
  })

  test('a day-precision date before today counts as out even if the status lags', () => {
    expect(ids(groupEntries([entry(1, rel('2026-12-08T00:00:00Z'))], NOW).outNow)).toEqual([1])
  })

  test('today, month precision and stale releases', () => {
    expect(groupEntries([entry(1, rel('2026-12-10T14:00:00Z'))], NOW).next?.when).toBe('today')
    expect(groupEntries([entry(1, rel('2027-01-01T00:00:00Z', 'month'))], NOW).next?.when).toBe('in January 2027')
    const stale = groupEntries([entry(1, rel('2026-12-12T00:00:00Z', 'day', 'stale'))], NOW)
    expect(ids(stale.comingUp)).toEqual([1])
    expect(stale.next).toBeNull()
  })

  test('all released: no coming group and no next release', () => {
    const g = groupEntries([entry(1, rel('2026-12-01T00:00:00Z', 'day', 'released'))], NOW)
    expect(g.comingUp).toEqual([])
    expect(g.next).toBeNull()
  })

  test('entries without a title are left out', () => {
    const g = groupEntries([{ title_id: 9, title: null }], NOW)
    expect(g.comingUp).toEqual([])
    expect(g.outNow).toEqual([])
  })

  test('property: every titled entry lands in exactly one group, each group sorted', () => {
    const day = fc.integer({ min: -30, max: 30 }).map((d) => new Date(NOW + d * 86_400_000).toISOString())
    const release = fc.record({
      platform: fc.constant('netflix'),
      release_date: fc.option(day, { nil: null }),
      date_precision: fc.constantFrom<Release['date_precision']>('day', 'month'),
      status: fc.constantFrom<Release['status']>('upcoming', 'stale'),
      source: fc.constant('seed'),
    })
    fc.assert(
      fc.property(fc.array(fc.array(release, { maxLength: 3 }), { maxLength: 12 }), (lists) => {
        const entries = lists.map((rs, i) => entry(i, ...rs))
        const g = groupEntries(entries, NOW)
        expect([...ids(g.comingUp), ...ids(g.outNow)].sort((a, b) => a - b)).toEqual(ids(entries))
        if (g.next) expect(g.next.entry).toBe(g.comingUp.find((e) => e === g.next?.entry))
      }),
    )
  })
})
