import { vi } from 'vitest'
import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import type { Release, TitleDetail } from '@/app/_preview/types'
import { alsoReportedBy, SourceLabel } from './SourceLabel'
import { showsCountdown, TitleDetailView } from './TitleDetailView'

// WatchlistToggle is an async server component; these client renders use the interactive button it wraps.
vi.mock('@/components/watchlist/WatchlistToggle', async () => ({
  WatchlistToggle: (await import('@/components/watchlist/WatchlistButton')).WatchlistButton,
}))

const NOW = Date.parse('2026-12-09T06:30:00Z')
const rel = (over: Partial<Release>): Release => ({
  platform: 'netflix',
  release_date: '2026-12-18T18:30:00Z',
  date_precision: 'day',
  status: 'upcoming',
  source: 'tmdb',
  sources: ['tmdb'],
  reference_url: null,
  ...over,
})
const detail = (over: Partial<TitleDetail> = {}): TitleDetail => ({
  id: 7,
  name: 'Velvet <b>Heist</b>',
  type: 'movie',
  season: null,
  languages: ['hi', 'ta'],
  genres: ['crime'],
  poster_url: null,
  backdrop_url: null,
  popularity: 1,
  metadata_source: 'tmdb',
  synopsis: '<img src=x onerror=alert(1)>',
  cast: ['A. Actor'],
  trailer_url: 'https://www.youtube.com/watch?v=abc',
  releases: [rel({}), rel({ platform: 'prime-video', release_date: '2026-12-31T18:30:00Z', date_precision: 'month' })],
  ...over,
})

test('title on two platforms: exact date with countdown, month without', () => {
  const html = render(<TitleDetailView title={detail()} now={NOW} />)
  expect(html).toContain('19 Dec 2026')
  expect(html).toContain('January 2027')
  expect(html.match(/role="timer"/g)).toHaveLength(1)
  expect(html).toContain('Hindi')
  expect(html).toContain('Crime')
})

test('outside text renders as literal text', () => {
  const html = render(<TitleDetailView title={detail()} now={NOW} />)
  expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;')
  expect(html).toContain('Velvet &lt;b&gt;Heist&lt;/b&gt;')
  expect(html).not.toContain('<img src=x')
})

test('trailer opens safely in a new tab, and is absent when unsafe', () => {
  const html = render(<TitleDetailView title={detail()} now={NOW} />)
  expect(html).toMatch(/href="https:\/\/www.youtube.com\/watch\?v=abc" [^>]*target="_blank" rel="noopener noreferrer"/)
  for (const bad of ['javascript:alert(1)', 'https://unknown.example/t', null]) {
    expect(render(<TitleDetailView title={detail({ trailer_url: bad })} now={NOW} />)).not.toContain('Watch trailer')
  }
})

test('released and stale releases are labelled, without countdown', () => {
  const r = [
    rel({ status: 'released', release_date: '2026-12-01T00:00:00Z' }),
    rel({ platform: 'zee5', status: 'stale' }),
  ]
  const html = render(<TitleDetailView title={detail({ releases: r, synopsis: '', cast: [] })} now={NOW} />)
  expect(html).toContain('Out now')
  expect(html).toContain('No longer listed by any source')
  expect(html).not.toContain('role="timer"')
  expect(html).not.toContain('Synopsis')
  expect(html).not.toContain('Cast')
})

test('showsCountdown needs an exact, upcoming, future date', () => {
  expect(showsCountdown(rel({}), NOW)).toBe(true)
  expect(showsCountdown(rel({ release_date: '2026-12-09T06:00:00Z' }), NOW)).toBe(false)
  expect(showsCountdown(rel({ date_precision: 'tba', release_date: null }), NOW)).toBe(false)
})

test('curated release shows Curated by us with a safe reference link', () => {
  const html = render(
    <SourceLabel release={rel({ source: 'ours', sources: ['ours'], reference_url: 'https://www.netflix.com/in/x' })} />,
  )
  expect(html).toContain('Curated by us')
  expect(html).toMatch(/href="https:\/\/www.netflix.com\/in\/x" [^>]*target="_blank" rel="noopener noreferrer"/)
  const offList = render(<SourceLabel release={rel({ source: 'ours', reference_url: 'https://evil.example/x' })} />)
  expect(offList).toContain('Curated by us')
  expect(offList).not.toContain('href=')
})

test('multiple sources: winner first, others as Also reported by', () => {
  const r = rel({ source: 'tmdb', sources: ['tmdb', 'watchmode'] })
  expect(alsoReportedBy(r)).toEqual(['Watchmode'])
  const html = render(<SourceLabel release={r} />)
  expect(html).toContain('TMDB')
  expect(html).toContain('Also reported by Watchmode')
  expect(html).not.toContain('Reference')
  expect(alsoReportedBy({ source: 'seed' })).toEqual([])
})

test('a title without a backdrop shows no hero, and its poster is the priority image', () => {
  const imgs = (html: string) => html.match(/<img [^>]*>/g) ?? []
  const without = imgs(render(<TitleDetailView title={detail()} now={NOW} />))
  expect(without).toHaveLength(1)
  expect(without[0]).toContain('poster-fallback')
  expect(without[0]).toContain('fetchPriority="high"')

  const backdrop = 'https://image.tmdb.org/t/p/w1280/backdrop.jpg'
  const withHero = imgs(render(<TitleDetailView title={detail({ backdrop_url: backdrop })} now={NOW} />))
  expect(withHero).toHaveLength(2)
  expect(withHero.find((img) => img.includes('poster-fallback'))).not.toContain('fetchPriority="high"')
})
