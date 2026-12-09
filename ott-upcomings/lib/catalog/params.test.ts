import fc from 'fast-check'
import { describe, expect, test } from 'vitest'
import {
  browseHref,
  DEFAULT_STATE,
  FACETS,
  parseBrowseParams,
  serializeBrowseState,
  SORTS,
  toApiParams,
  type BrowseState,
} from './params'

const parse = (qs: string) => parseBrowseParams(new URLSearchParams(qs))

describe('parseBrowseParams', () => {
  test('shared link restores the view', () => {
    expect(parse('platform=netflix&genre=thriller&sort=popularity&view=list')).toEqual({
      ...DEFAULT_STATE,
      platform: ['netflix'],
      genre: ['thriller'],
      sort: 'popularity',
      view: 'list',
    })
  })

  test('unknown or invalid params are dropped without error', () => {
    expect(parse('platform=fake&page=-3&foo=<script>')).toEqual(DEFAULT_STATE)
  })

  test('keeps valid facet values, drops invalid ones, dedupes and orders by allow-list', () => {
    const s = parse('platform=zee5&platform=bogus&platform=netflix&platform=zee5&language=hi&type=film')
    expect(s.platform).toEqual(['netflix', 'zee5'])
    expect(s.language).toEqual(['hi'])
    expect(s.type).toEqual([])
  })

  test('search is trimmed and length-checked', () => {
    expect(parse('q=%20%20panch%20').q).toBe('panch')
    expect(parse('q=a').q).toBeNull()
    expect(parse(`q=${'x'.repeat(81)}`).q).toBeNull()
    expect(parse('q=ab&q=cd').q).toBeNull()
  })

  test('page must be a plain positive integer up to 10000', () => {
    expect(parse('page=3').page).toBe(3)
    for (const bad of ['0', '01', '1.5', '1e2', '10001', '', 'abc']) expect(parse(`page=${bad}`).page).toBe(1)
  })

  test('date window needs both ends, real dates, order and at most 62 days', () => {
    expect(parse('from=2026-12-01&to=2026-12-31')).toMatchObject({ from: '2026-12-01', to: '2026-12-31' })
    for (const qs of [
      'from=2026-12-01',
      'from=2026-12-31&to=2026-12-01',
      'from=2026-02-30&to=2026-03-01',
      'from=2026-12-01&to=2027-02-01',
      'from=20261201&to=20261231',
    ]) {
      expect(parse(qs)).toMatchObject({ from: null, to: null })
    }
  })

  test('accepts a Next searchParams record', () => {
    expect(parseBrowseParams({ platform: ['netflix', 'aha'], sort: 'title_asc', view: undefined })).toMatchObject({
      platform: ['netflix', 'aha'],
      sort: 'title_asc',
      view: 'grid',
    })
    expect(parseBrowseParams({ sort: ['popularity', 'title_asc'] }).sort).toBe('date_asc')
  })

  test('ignores inherited keys on a record', () => {
    expect(parseBrowseParams(JSON.parse('{"__proto__":{"sort":"popularity"}}'))).toEqual(DEFAULT_STATE)
  })
})

describe('serializeBrowseState', () => {
  test('omits defaults and sorts keys', () => {
    expect(serializeBrowseState(DEFAULT_STATE).toString()).toBe('')
    expect(browseHref(DEFAULT_STATE)).toBe('/browse')
    const s: BrowseState = { ...DEFAULT_STATE, type: ['movie'], platform: ['netflix'], page: 2, view: 'list' }
    expect(serializeBrowseState(s).toString()).toBe('page=2&platform=netflix&type=movie&view=list')
  })

  test('toApiParams drops the UI-only view', () => {
    expect(toApiParams({ ...DEFAULT_STATE, view: 'list', q: 'monsoon' }).toString()).toBe('q=monsoon')
  })
})

const subset = (xs: readonly string[]) => fc.subarray([...xs]).map((picked) => xs.filter((x) => picked.includes(x)))
const day = fc
  .integer({ min: Date.parse('2020-01-01'), max: Date.parse('2035-01-01') })
  .map((ms) => new Date(ms).toISOString().slice(0, 10))
const validState: fc.Arbitrary<BrowseState> = fc.record({
  platform: subset(FACETS.platform),
  genre: subset(FACETS.genre),
  language: subset(FACETS.language),
  type: subset(FACETS.type),
  q: fc.option(
    fc
      .string({ minLength: 2, maxLength: 80, unit: 'grapheme' })
      .map((s) => s.trim())
      .filter((s) => [...s].length >= 2 && [...s].length <= 80),
  ),
  from: fc.constant(null),
  to: fc.constant(null),
  sort: fc.constantFrom(...SORTS),
  view: fc.constantFrom('grid' as const, 'list' as const),
  page: fc.integer({ min: 1, max: 10000 }),
})
const withWindow = fc.tuple(validState, day, fc.integer({ min: 0, max: 61 })).map(([s, from, span]) => ({
  ...s,
  from,
  to: new Date(Date.parse(from) + span * 86_400_000).toISOString().slice(0, 10),
}))

test('property: parse(serialize(state)) round-trips', () => {
  fc.assert(
    fc.property(fc.oneof(validState, withWindow), (state) => {
      expect(parseBrowseParams(serializeBrowseState(state))).toEqual(state)
    }),
  )
})

test('property: parse never throws and always yields a canonical state', () => {
  fc.assert(
    fc.property(fc.string(), (raw) => {
      const state = parseBrowseParams(new URLSearchParams(raw))
      expect(parseBrowseParams(serializeBrowseState(state))).toEqual(state)
    }),
  )
  fc.assert(
    fc.property(fc.dictionary(fc.string(), fc.oneof(fc.string(), fc.array(fc.string()))), (record) => {
      expect(() => parseBrowseParams(record)).not.toThrow()
    }),
  )
})
