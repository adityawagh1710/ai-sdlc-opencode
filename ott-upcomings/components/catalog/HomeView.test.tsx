import { vi } from 'vitest'
import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import type { Release, TitleSummary } from '@/app/_preview/types'
import { HomeSkeleton, HomeView } from './HomeView'

// WatchlistToggle is an async server component; these client renders use the interactive button it wraps.
vi.mock('@/components/watchlist/WatchlistToggle', async () => ({
  WatchlistToggle: (await import('@/components/watchlist/WatchlistButton')).WatchlistButton,
}))

// Wednesday 9 Dec 2026, 12:00 IST.
const NOW = Date.parse('2026-12-09T06:30:00Z')

const rel = (release_date: string | null, date_precision: Release['date_precision'] = 'day'): Release => ({
  platform: 'netflix',
  release_date,
  date_precision,
  status: 'upcoming',
  source: 'seed',
})
const title = (id: number, name: string, popularity: number, ...releases: Release[]): TitleSummary => ({
  id,
  name,
  type: 'movie',
  season: null,
  languages: ['hi'],
  genres: ['drama'],
  poster_url: null,
  backdrop_url: null,
  popularity,
  metadata_source: 'seed',
  releases,
})
const view = (titles: TitleSummary[]) => render(<HomeView titles={titles} now={NOW} />)
const headings = (html: string) => [...html.matchAll(/<h2[^>]*>(.*?)<\/h2>/g)].map((m) => m[1]?.replace(/<[^>]+>/g, ''))

test('the hero carousel holds the titles releasing this week by popularity, followed by the rows in order', () => {
  const html = view([
    title(1, 'Low', 10, rel('2026-12-10T00:00:00Z')),
    title(2, 'Top', 50, rel('2026-12-11T00:00:00Z')),
    title(3, 'Mid', 30, rel('2026-12-12T00:00:00Z')),
    title(4, 'Mid Month', 90, rel('2026-12-24T00:00:00Z')),
    title(5, 'Someday', 99, rel(null, 'tba')),
  ])
  expect(headings(html)).toEqual(['Top', 'Mid', 'Low', 'Releasing this week', 'Coming this month', 'Later'])
  expect(html).toContain('aria-roledescription="carousel"')
  expect(html).toContain('role="timer"')
})

test('without a release this week there is no hero and the first non-empty row leads', () => {
  const html = view([
    title(1, 'January', 80, rel('2027-01-05T00:00:00Z')),
    title(2, 'Month only', 70, rel('2026-11-30T18:30:00Z', 'month')),
  ])
  expect(html).not.toContain('Most anticipated')
  expect(headings(html)).toEqual(['Later'])
})

test('an empty catalog shows the empty state with a way to browse', () => {
  const html = view([])
  expect(html).toContain('No upcoming releases yet')
  expect(html).toContain('href="/browse"')
})

test('the skeleton reserves a full-width hero shaped like a slide, its controls, and two rows', () => {
  const html = render(<HomeSkeleton />)
  expect(html).toContain('rounded-[1.5rem]')
  expect(html).toContain('sm:grid-cols-[minmax(0,240px)_1fr]')
  expect(html).toContain('data-skeleton="hero-controls"')
  expect(html.match(/aspect-\[2\/3\]/g)?.length).toBe(13)
})
