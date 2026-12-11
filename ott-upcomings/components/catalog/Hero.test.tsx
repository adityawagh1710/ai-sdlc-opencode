import { vi } from 'vitest'
import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import type { TitleSummary } from '@/app/_preview/types'
import { Hero } from './Hero'

// WatchlistToggle is an async server component; these client renders use the interactive button it wraps.
vi.mock('@/components/watchlist/WatchlistToggle', async () => ({
  WatchlistToggle: (await import('@/components/watchlist/WatchlistButton')).WatchlistButton,
}))

const NOW = Date.parse('2026-12-09T06:30:00Z')
const BACKDROP = (id: number) => `https://image.tmdb.org/t/p/w1280/backdrop-${id}.jpg`
const title = (id: number, backdrop = true): TitleSummary => ({
  id,
  name: `Title ${id}`,
  type: 'movie',
  season: null,
  languages: ['hi'],
  genres: ['drama'],
  poster_url: `https://image.tmdb.org/t/p/w500/poster-${id}.jpg`,
  backdrop_url: backdrop ? BACKDROP(id) : null,
  popularity: 10 - id,
  metadata_source: 'tmdb',
  releases: [
    {
      platform: 'netflix',
      release_date: '2026-12-11T00:00:00Z',
      date_precision: 'day',
      status: 'upcoming',
      source: 'tmdb',
    },
  ],
})
const imgs = (html: string) => html.match(/<img [^>]*>/g) ?? []
const highPriority = (html: string) => imgs(html).filter((img) => img.includes('fetchPriority="high"'))

test('no titles renders no hero', () => {
  expect(render(<Hero titles={[]} now={NOW} />)).toBe('')
})

test('one title is a single banner without carousel controls, its backdrop the priority image', () => {
  const html = render(<Hero titles={[title(1)]} now={NOW} />)
  expect(html).toContain('aria-label="Most anticipated this week"')
  expect(html).not.toContain('aria-roledescription')
  expect(html).not.toMatch(/Next slide|Previous slide|slideshow/)
  const [priority, ...others] = highPriority(html)
  expect(others).toHaveLength(0)
  expect(priority).toContain(encodeURIComponent(BACKDROP(1)))
})

test('without a backdrop the poster is the priority image and the panel stays plain', () => {
  const html = render(<Hero titles={[title(1, false)]} now={NOW} />)
  const [priority, ...others] = highPriority(html)
  expect(others).toHaveLength(0)
  expect(priority).toContain(encodeURIComponent('poster-1.jpg'))
  expect(html).not.toContain('bg-gradient-to-t')
})

test('several titles become slides; only slide 1 has images, later slides keep poster-sized placeholders', () => {
  const html = render(<Hero titles={[title(1), title(2), title(3, false)]} now={NOW} />)
  expect(html).toContain('aria-roledescription="carousel"')
  for (const label of ['1 of 3', '2 of 3', '3 of 3']) expect(html).toContain(`aria-label="${label}"`)
  const [priority, ...others] = highPriority(html)
  expect(others).toHaveLength(0)
  expect(priority).toContain(encodeURIComponent(BACKDROP(1)))
  expect(imgs(html).filter((img) => /(backdrop|poster)-[23]/.test(img))).toHaveLength(0)
  expect(html.match(/aspect-\[2\/3\]/g)).toHaveLength(3)
  expect(html.match(/line-clamp-2/g)).toHaveLength(3)
})

test('carousel slides mark their backdrops for zoom', () => {
  const backdrops = imgs(render(<Hero titles={[title(1), title(2), title(3)]} now={NOW} />)).filter((img) =>
    img.includes('backdrop-'),
  )
  expect(backdrops.length).toBeGreaterThan(0)
  expect(backdrops.every((img) => img.includes('data-hero-zoom'))).toBe(true)
})

test('a single-title banner does not zoom its backdrop', () => {
  const [backdrop] = imgs(render(<Hero titles={[title(1)]} now={NOW} />)).filter((img) => img.includes('backdrop-'))
  expect(backdrop).toBeDefined()
  expect(backdrop).not.toContain('data-hero-zoom')
})
