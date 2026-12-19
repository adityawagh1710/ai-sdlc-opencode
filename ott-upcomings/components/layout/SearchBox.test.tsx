import fc from 'fast-check'
import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test, vi } from 'vitest'
import { moveActive, SearchBox, suggestionLabel } from './SearchBox'

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }))

test('server render is a labelled, collapsed combobox inside a GET search form', () => {
  const html = render(<SearchBox />)
  const form = /<form[^>]*>/.exec(html)?.[0] ?? ''
  for (const attr of ['role="search"', 'action="/browse"', 'method="get"']) expect(form).toContain(attr)
  expect(html).toContain('role="combobox"')
  expect(html).toContain('aria-expanded="false"')
  expect(html).toContain('aria-busy="false"')
  expect(html).toContain('pr-9')
  expect(html).toContain('name="q"')
  expect(html).toMatch(/<label[^>]*>Search titles<\/label>/)
  expect(html).toMatch(/role="listbox"[^>]*hidden=""/)
})

test('moveActive cycles from the input through every option and back', () => {
  expect([1, 2, 3, 4].reduce((acc) => [...acc, moveActive(acc.at(-1) ?? -1, 1, 3)], [-1])).toEqual([-1, 0, 1, 2, -1])
  expect(moveActive(-1, -1, 3)).toBe(2)
  expect(moveActive(0, -1, 3)).toBe(-1)
  expect(moveActive(5, 1, 0)).toBe(-1)
  fc.assert(
    fc.property(
      fc.integer({ min: 1, max: 8 }),
      fc.integer({ min: -1, max: 7 }),
      fc.constantFrom(1, -1),
      (n, i, step) => {
        const start = Math.min(i, n - 1)
        const next = moveActive(start, step as 1 | -1, n)
        expect(next).toBeGreaterThanOrEqual(-1)
        expect(next).toBeLessThan(n)
        expect(moveActive(next, step === 1 ? -1 : 1, n)).toBe(start)
      },
    ),
  )
})

test('suggestion labels include the season', () => {
  expect(suggestionLabel({ id: 1, name: 'Code Saffron', season: 3, type: 'series' })).toBe('Code Saffron · Season 3')
  expect(suggestionLabel({ id: 2, name: 'Sky Ladder', season: null, type: 'movie' })).toBe('Sky Ladder')
})

test('the search URL matches the canonical browse URL', async () => {
  const { browseHref, DEFAULT_STATE } = await import('@/lib/catalog/params')
  for (const q of ['code', 'a b&c', 'पंचायत']) {
    expect(`/browse?${new URLSearchParams({ q })}`).toBe(browseHref({ ...DEFAULT_STATE, q }))
  }
})
