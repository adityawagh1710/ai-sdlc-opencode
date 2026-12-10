import { vi } from 'vitest'
import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import { CardSkeleton, PlatformChip, PosterImage, ReleaseDate, TitleCard } from './TitleCard'
import type { Release, TitleSummary } from '../../app/_preview/types'

// WatchlistToggle is an async server component; these client renders use the interactive button it wraps.
vi.mock('@/components/watchlist/WatchlistToggle', async () => ({
  WatchlistToggle: (await import('@/components/watchlist/WatchlistButton')).WatchlistButton,
}))

const release: Release = {
  platform: 'netflix',
  release_date: '2026-12-31T19:00:00Z',
  date_precision: 'day',
  status: 'upcoming',
  source: 'ours',
}
const title: TitleSummary = {
  id: 17,
  name: 'Sample',
  type: 'series',
  season: 2,
  poster_url: null,
  releases: [release],
  genres: [],
  languages: [],
  metadata_source: 'ours',
  popularity: 0,
}

test('card links to its title and includes the season, platform and IST date', () => {
  const html = render(<TitleCard title={title} />)
  for (const text of ['/title/17', 'Sample', 'Season 2', 'Netflix', '1 Jan 2027']) expect(html).toContain(text)
})
test('missing poster uses local artwork in the same 2:3 box', () => {
  const html = render(<PosterImage src={null} />)
  expect(html).toContain('poster-fallback.svg')
  expect(html).toContain('aspect-[2/3]')
})
test('dates preserve precision and platform chips fall back to a neutral colour', () => {
  expect(render(<ReleaseDate release={{ ...release, date_precision: 'month' }} />)).toContain('January 2027')
  expect(render(<ReleaseDate release={{ ...release, date_precision: 'tba', release_date: null }} />)).toContain(
    'Date TBA',
  )
  expect(render(<PlatformChip platform="unknown" />)).toContain('--color-platform-others')
})
test('skeletons reserve hero and poster geometry', () => {
  expect(render(<CardSkeleton hero />)).toContain('aspect-video')
  expect(render(<CardSkeleton />)).toContain('aspect-[2/3]')
})
test('actions add one corner slot and leave the rest of the card unchanged', () => {
  const plain = render(<TitleCard title={title} />)
  const withActions = render(<TitleCard title={title} actions={<b>x</b>} />)
  expect(plain).not.toContain('top-2 left-2')
  expect(withActions.replace('<div class="absolute top-2 left-2 flex gap-2"><b>x</b></div>', '')).toBe(plain)
})
