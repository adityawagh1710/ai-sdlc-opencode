import fc from 'fast-check'
import { expect, test } from 'vitest'
import {
  agendaMonths,
  asBrowseState,
  calendarHref,
  countTier,
  countsParams,
  parseCalendarParams,
  serializeCalendarState,
  windowParams,
  withFilters,
  withMonth,
} from './calendar'
import { DEFAULT_STATE } from './params'

const TODAY = '2026-12-09'
const parse = (qs: string) => parseCalendarParams(new URLSearchParams(qs), TODAY)

test('a shared link restores month, filters and day', () => {
  const s = parse('month=2026-12&platform=netflix&day=2026-12-19')
  expect(s).toEqual({
    platform: ['netflix'],
    genre: [],
    language: [],
    type: [],
    month: '2026-12',
    day: '2026-12-19',
    page: 1,
  })
  expect(calendarHref(s)).toBe('/calendar?day=2026-12-19&month=2026-12&platform=netflix')
})

test('defaults to the current IST month with no day', () => {
  expect(parse('')).toMatchObject({ month: '2026-12', day: null, page: 1 })
})

test('invalid or out-of-range values are ignored', () => {
  expect(parse('month=2026-13').month).toBe('2026-12')
  expect(parse('month=26-12').month).toBe('2026-12')
  expect(parse('month=2029-01').month).toBe('2026-12')
  expect(parse('month=2024-11').month).toBe('2026-12')
  expect(parse('month=2028-12').month).toBe('2028-12')
  expect(parse('month=2026-12&month=2027-01').month).toBe('2026-12')
  expect(parse('month=2026-12&day=2027-01-03').day).toBeNull()
  expect(parse('month=2026-02&day=2026-02-30').day).toBeNull()
  expect(parse('month=2026-12&platform=hulu&platform=zee5').platform).toEqual(['zee5'])
  expect(parse('month=2026-12&page=3').page).toBe(1) // paging needs a day
  expect(parse('month=2026-12&day=2026-12-19&page=3').page).toBe(3)
})

test('next month keeps filters and drops a day outside it', () => {
  const s = parse('month=2026-12&platform=zee5&day=2026-12-19')
  expect(calendarHref(withMonth(s, '2027-01'))).toBe('/calendar?month=2027-01&platform=zee5')
  expect(withMonth(s, '2027-01', '2027-01-04').day).toBe('2027-01-04')
})

test('filter edits from the shared bar keep month and day, and reset paging', () => {
  const s = parse('month=2026-12&day=2026-12-19&page=2')
  const next = withFilters(s, { ...asBrowseState(s), genre: ['drama'] })
  expect(next).toMatchObject({ genre: ['drama'], month: '2026-12', day: '2026-12-19', page: 1 })
  expect(asBrowseState(next)).toEqual({ ...DEFAULT_STATE, genre: ['drama'] })
})

test('API parameters', () => {
  const s = parse('month=2026-12&platform=netflix&type=movie&day=2026-12-19&page=2')
  expect(countsParams(s).toString()).toBe('platform=netflix&type=movie&month=2026-12')
  expect(windowParams(s, '2026-12-19', '2026-12-19', 2).toString()).toBe(
    'from=2026-12-19&page=2&platform=netflix&to=2026-12-19&type=movie&page_size=50',
  )
})

test('serialising a parsed state and parsing it again is stable', () => {
  const keys = ['month', 'day', 'page', 'platform', 'genre', 'type', 'language', 'junk']
  fc.assert(
    fc.property(
      fc.array(fc.tuple(fc.constantFrom(...keys), fc.string({ maxLength: 12 })), { maxLength: 8 }),
      (pairs) => {
        const once = parseCalendarParams(new URLSearchParams(pairs), TODAY)
        const twice = parseCalendarParams(serializeCalendarState(once), TODAY)
        expect(twice).toEqual(once)
      },
    ),
  )
})

test('count tiers have fixed boundaries: 0, 1-2, 3-5, 6-11, 12+', () => {
  const cases: [number, number][] = [
    [0, 0],
    [1, 1],
    [2, 1],
    [3, 2],
    [5, 2],
    [6, 3],
    [11, 3],
    [12, 4],
    [24, 4],
  ]
  for (const [count, tier] of cases) expect(countTier(count), `count ${count}`).toBe(tier)
})

test('a busier day never gets a lighter tier, and tiers stay within 0 to 4', () => {
  fc.assert(
    fc.property(fc.nat(10_000), fc.nat(10_000), (a, b) => {
      const [lo, hi] = a <= b ? [a, b] : [b, a]
      const [tLo, tHi] = [countTier(lo), countTier(hi)]
      return tLo <= tHi && tLo >= 0 && tHi <= 4
    }),
  )
})

test('the phone agenda takes counts for each month its week touches, within the allowed range', () => {
  const today = '2026-12-09'
  expect(agendaMonths(['2026-12-07', '2026-12-08', '2026-12-13'], today)).toEqual(['2026-12'])
  expect(agendaMonths(['2026-12-28', '2026-12-31', '2027-01-03'], today)).toEqual(['2026-12', '2027-01'])
  expect(agendaMonths(['2028-12-25', '2028-12-31', '2029-01-01'], today)).toEqual(['2028-12'])
})
