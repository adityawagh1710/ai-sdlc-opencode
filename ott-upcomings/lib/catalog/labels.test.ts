import { describe, expect, test } from 'vitest'
import { languageLabel, LANGUAGE_NAMES } from './labels'
import { FACETS } from './state'

describe('languageLabel', () => {
  test('the static table covers exactly the language facets', () => {
    expect(Object.keys(LANGUAGE_NAMES).sort()).toEqual([...FACETS.language].sort())
  })

  test('the static table matches Intl.DisplayNames', () => {
    const names = new Intl.DisplayNames(['en'], { type: 'language' })
    for (const [code, name] of Object.entries(LANGUAGE_NAMES)) expect(name).toBe(names.of(code))
  })

  test('falls back to Intl.DisplayNames for codes outside the facets', () => {
    expect(languageLabel('nl')).toBe('Dutch')
    expect(languageLabel('ta')).toBe('Tamil')
  })
})
