import fc from 'fast-check'
import { expect, test } from 'vitest'
import {
  addDays,
  addMonths,
  daysInMonth,
  istDate,
  istTime,
  lastDay,
  longDay,
  monthGrid,
  monthOf,
  monthsBetween,
  monthTitle,
  releaseTime,
  weekday,
  weekOf,
} from './ist'

const months = fc
  .tuple(fc.integer({ min: 1990, max: 2100 }), fc.integer({ min: 1, max: 12 }))
  .map(([y, m]) => `${y}-${String(m).padStart(2, '0')}`)

test('instants map to their IST date, including the midnight boundary', () => {
  expect(istDate(Date.parse('2026-11-30T18:29:59Z'))).toBe('2026-11-30')
  expect(istDate(Date.parse('2026-11-30T18:30:00Z'))).toBe('2026-12-01')
  expect(istDate(Date.parse('2026-11-30T19:00:00Z'))).toBe('2026-12-01')
})

test('IST date conversion matches a reference +05:30 offset for any instant', () => {
  fc.assert(
    fc.property(fc.integer({ min: Date.UTC(1990, 0, 1), max: Date.UTC(2100, 0, 1) }), (ms) => {
      expect(istDate(ms)).toBe(new Date(ms + 330 * 60_000).toISOString().slice(0, 10))
    }),
  )
})

test('day and month arithmetic', () => {
  expect(addDays('2026-12-31', 1)).toBe('2027-01-01')
  expect(addDays('2026-03-01', -1)).toBe('2026-02-28')
  expect(addMonths('2026-12', 1)).toBe('2027-01')
  expect(addMonths('2026-01', -1)).toBe('2025-12')
  expect(addMonths('2026-12', -24)).toBe('2024-12')
  expect(monthsBetween('2026-12', '2028-12')).toBe(24)
  expect(daysInMonth('2028-02')).toBe(29)
  expect(lastDay('2026-02')).toBe('2026-02-28')
  expect(monthOf('2026-12-19')).toBe('2026-12')
  expect(weekday('2026-12-14')).toBe(0) // Monday
  expect(weekday('2026-12-20')).toBe(6) // Sunday
  expect(weekOf('2026-12-17')).toEqual([
    '2026-12-14',
    '2026-12-15',
    '2026-12-16',
    '2026-12-17',
    '2026-12-18',
    '2026-12-19',
    '2026-12-20',
  ])
  expect(longDay('2026-12-19')).toBe('Saturday 19 December 2026')
  expect(istTime(Date.parse('2026-12-11T00:00:00Z'))).toBe('05:30 IST')
  expect(monthTitle('2026-12')).toBe('December 2026')
})

test('December 2026 starts on a Tuesday, with one leading November day', () => {
  const grid = monthGrid('2026-12')
  expect(grid).toHaveLength(5)
  expect(grid[0]?.[0]).toEqual({ date: '2026-11-30', inMonth: false })
  expect(grid[0]?.[1]).toEqual({ date: '2026-12-01', inMonth: true })
  expect(grid.at(-1)?.at(-1)).toEqual({ date: '2027-01-03', inMonth: false })
})

test('every month grid has 4 to 6 full Monday-first weeks and covers the month exactly once', () => {
  fc.assert(
    fc.property(months, (month) => {
      const grid = monthGrid(month)
      expect(grid.length).toBeGreaterThanOrEqual(4)
      expect(grid.length).toBeLessThanOrEqual(6)
      const all = grid.flat()
      for (const week of grid) {
        expect(week).toHaveLength(7)
        expect(weekday(week[0]?.date ?? '')).toBe(0)
      }
      for (let i = 1; i < all.length; i++) expect(all[i]?.date).toBe(addDays(all[i - 1]?.date ?? '', 1))
      const inMonth = all.filter((d) => d.inMonth).map((d) => d.date)
      expect(inMonth).toHaveLength(daysInMonth(month))
      expect(new Set(inMonth).size).toBe(inMonth.length)
      expect(inMonth[0]).toBe(`${month}-01`)
      expect(inMonth.at(-1)).toBe(lastDay(month))
      expect(all.every((d) => d.inMonth === (monthOf(d.date) === month))).toBe(true)
    }),
  )
})

test('a release at 00:00 IST has no known time; any other time is shown', () => {
  expect(releaseTime('2026-12-18T18:30:00Z')).toBeNull()
  expect(releaseTime('2026-12-19T06:30:00Z')).toBe('12:00 IST')
  expect(releaseTime(null)).toBeNull()
  expect(releaseTime('not a date')).toBeNull()
})

test('releaseTime is null exactly when the IST clock reads 00:00', () => {
  const base = Date.parse('2000-01-01T18:30:00Z')
  const nearMidnight = fc
    .tuple(fc.integer({ min: 0, max: 36_500 }), fc.integer({ min: -120_000, max: 120_000 }))
    .map(([day, offset]) => base + day * 86_400_000 + offset)
  const anyTime = fc.integer({ min: Date.parse('2000-01-01T00:00:00Z'), max: Date.parse('2100-01-01T00:00:00Z') })
  const instants = fc.oneof(nearMidnight, anyTime)
  fc.assert(
    fc.property(instants, (ms) => {
      const atIstMidnight = istTime(ms) === '00:00 IST'
      return (releaseTime(new Date(ms).toISOString()) === null) === atIstMidnight
    }),
  )
})
