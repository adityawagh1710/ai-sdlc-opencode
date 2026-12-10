import { describe, expect, test } from 'vitest'
import { parseBrowseParams } from './params'
import { browseHref, canonicalState, DEFAULT_STATE, FACETS, isValidWindow, serializeBrowseState } from './state'

describe('isValidWindow', () => {
  test('accepts an ordered window of real days up to 62 days', () => {
    expect(isValidWindow('2026-12-01', '2026-12-01')).toBe(true)
    expect(isValidWindow('2026-12-01', '2027-01-31')).toBe(true)
  })

  test('rejects reversed, too long, unreal or malformed days', () => {
    expect(isValidWindow('2026-12-10', '2026-12-09')).toBe(false)
    expect(isValidWindow('2026-12-01', '2027-02-01')).toBe(false)
    expect(isValidWindow('2026-02-30', '2026-03-01')).toBe(false)
    expect(isValidWindow('2026-12-1', '2026-12-02')).toBe(false)
    expect(isValidWindow('', '2026-12-02')).toBe(false)
  })

  test('agrees with the server parser on every case', () => {
    const cases: [string, string][] = [
      ['2026-12-01', '2026-12-31'],
      ['2026-12-31', '2026-12-01'],
      ['2026-01-01', '2026-03-04'],
      ['2026-02-29', '2026-03-01'],
      ['2026-1-01', '2026-01-02'],
    ]
    for (const [from, to] of cases) {
      const parsed = parseBrowseParams(new URLSearchParams({ from, to }))
      expect(isValidWindow(from, to)).toBe(parsed.from === from && parsed.to === to)
    }
  })
})

describe('canonicalState', () => {
  test('orders facets by the allow-list and drops unknown values', () => {
    const [first = '', second = ''] = FACETS.platform
    const state = canonicalState({ ...DEFAULT_STATE, platform: [second, 'not-a-platform', first] })
    expect(state.platform).toEqual([first, second])
  })

  test('matches the state parsed back from its URL', () => {
    const [first = '', second = ''] = FACETS.genre
    const edited = canonicalState({ ...DEFAULT_STATE, genre: [second, first] })
    const parsed = parseBrowseParams(serializeBrowseState(edited))
    expect(parsed).toEqual(edited)
    expect(browseHref(edited)).toBe(`/browse?genre=${first}&genre=${second}`)
  })

  test('returns a new object and leaves the input unchanged', () => {
    const input = { ...DEFAULT_STATE, platform: [...FACETS.platform].reverse() }
    const before = [...input.platform]
    const out = canonicalState(input)
    expect(out).not.toBe(input)
    expect(input.platform).toEqual(before)
  })
})
