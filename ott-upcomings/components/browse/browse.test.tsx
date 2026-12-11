import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test, vi } from 'vitest'
import type { ListResponse, TitleSummary } from '@/app/_preview/types'
import { genreLabel, languageLabel, platformLabel } from '@/lib/catalog/labels'
import { DEFAULT_STATE } from '@/lib/catalog/params'
import { BrowseSkeleton, BrowseView } from './BrowseView'
import { FilterBar, hasFilters, withChange } from './FilterBar'

// WatchlistToggle is an async server component; these client renders use the interactive button it wraps.
vi.mock('@/components/watchlist/WatchlistToggle', async () => ({
  WatchlistToggle: (await import('@/components/watchlist/WatchlistButton')).WatchlistButton,
}))

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }))

const NOW = Date.parse('2026-12-09T06:30:00Z')
const item = (id: number, name: string): TitleSummary => ({
  id,
  name,
  type: 'movie',
  season: null,
  languages: ['hi'],
  genres: ['drama'],
  poster_url: null,
  backdrop_url: null,
  popularity: 1,
  metadata_source: 'seed',
  releases: [
    {
      platform: 'netflix',
      release_date: '2026-12-12T00:00:00Z',
      date_precision: 'day',
      status: 'upcoming',
      source: 'seed',
    },
  ],
})
const catalog = (items: TitleSummary[], total = items.length, page = 1): ListResponse => ({
  items,
  total,
  page,
  page_size: 24,
  last_updated: null,
})
const view = (c: ListResponse, state = DEFAULT_STATE) => render(<BrowseView catalog={c} state={state} now={NOW} />)

test('grid view lists cards with a result count', () => {
  const html = view(catalog([item(1, 'Alpha'), item(2, 'Beta')]))
  expect(html).toContain('2 titles')
  expect(html).toContain('href="/title/1"')
  expect(html).toContain('grid-cols-2')
  expect(html).not.toContain('Pagination')
})

test('list view renders compact rows and the search term', () => {
  const html = view(catalog([item(1, 'Alpha')]), { ...DEFAULT_STATE, view: 'list', q: 'alp' })
  expect(html).toContain('1 title for &quot;alp&quot;')
  expect(html).toContain('grid-cols-[4rem_1fr]')
})

test('pagination links keep the filters and move one page', () => {
  const state = { ...DEFAULT_STATE, platform: ['netflix'], page: 2 }
  const html = view(catalog([item(1, 'Alpha')], 60, 2), state)
  expect(html).toContain('Page 2 of 3')
  expect(html).toContain('href="/browse?platform=netflix"')
  expect(html).toContain('href="/browse?page=3&amp;platform=netflix"')
})

test('no results shows the empty state with Clear filters back to /browse', () => {
  const html = view(catalog([]), { ...DEFAULT_STATE, genre: ['war'] })
  expect(html).toContain('No titles match')
  expect(html).toMatch(/href="\/browse"[^>]*>Clear filters/)
})

test('skeleton follows the chosen view', () => {
  expect(render(<BrowseSkeleton />)).toContain('grid-cols-2')
  expect(render(<BrowseSkeleton view="list" />)).toContain('grid gap-3')
})

test('filter bar reflects the URL state', () => {
  const state = {
    ...DEFAULT_STATE,
    platform: ['netflix'],
    genre: ['thriller'],
    sort: 'popularity',
    view: 'list' as const,
  }
  const html = render(<FilterBar state={state} />)
  expect(html).toMatch(/aria-pressed="true"[^>]*>Netflix/)
  expect(html).toMatch(/aria-pressed="false"[^>]*>Zee5/)
  expect(html).toMatch(/<option value="thriller" selected="">Thriller/)
  expect(html).toMatch(/<option value="popularity" selected="">/)
  expect(html).toMatch(/aria-pressed="true" aria-label="List view"/)
  expect(html).toContain('Clear filters')
  expect(render(<FilterBar state={DEFAULT_STATE} />)).not.toContain('Clear filters')
})

test('the browse filter bar stays under the header as the page scrolls', () => {
  expect(render(<FilterBar state={DEFAULT_STATE} />)).toMatch(/aria-label="Filters"[^>]*class="sticky top-/)
})

test('filter helpers reset paging and detect active filters', () => {
  expect(withChange({ ...DEFAULT_STATE, page: 4 }, { sort: 'popularity' }).page).toBe(1)
  expect(withChange({ ...DEFAULT_STATE, page: 4 }, { page: 5 }).page).toBe(5)
  expect(hasFilters({ ...DEFAULT_STATE, sort: 'popularity', view: 'list', page: 3 })).toBe(false)
  expect(hasFilters({ ...DEFAULT_STATE, q: 'monsoon' })).toBe(true)
})

test('labels are human friendly', () => {
  expect(platformLabel('prime-video')).toBe('Prime Video')
  expect(platformLabel('others')).toBe('Others')
  expect(genreLabel('sci-fi')).toBe('Sci-fi')
  expect(genreLabel('drama')).toBe('Drama')
  expect(languageLabel('ta')).toBe('Tamil')
})

test('only the first row of posters loads eagerly, in grid and list views', () => {
  const items = Array.from({ length: 6 }, (_, i) => item(i + 1, `Title ${i + 1}`))
  for (const v of ['grid', 'list'] as const) {
    const html = view(catalog(items), { ...DEFAULT_STATE, view: v })
    expect(html.match(/<img[^>]*fetchPriority="high"/gi) ?? []).toHaveLength(4)
    expect(html.match(/loading="lazy"/g) ?? []).toHaveLength(2)
  }
})

test('genre and language selects show All when the URL holds several values', () => {
  const state = { ...DEFAULT_STATE, genre: ['drama', 'thriller'], language: ['hi', 'ta'] }
  const html = render(<FilterBar state={state} />)
  expect(html).not.toMatch(/<option value="drama" selected="">/)
  expect(html).not.toMatch(/<option value="hi" selected="">/)
  expect(html.match(/<option value="" selected="">All/g)?.length).toBeGreaterThanOrEqual(2)
})
