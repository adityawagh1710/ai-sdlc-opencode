import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import { HeroBackdrop } from './HeroBackdrop'

const SRC = 'https://image.tmdb.org/t/p/w1280/backdrop.jpg'
const imgs = (html: string) => html.match(/<img [^>]*>/g) ?? []

test('renders nothing without a backdrop, leaving the plain panel', () => {
  expect(render(<HeroBackdrop src={null} priority />)).toBe('')
})

test('a priority backdrop is one decorative high-priority image under a gradient', () => {
  const html = render(<HeroBackdrop src={SRC} priority />)
  const [img, ...rest] = imgs(html)
  expect(rest).toHaveLength(0)
  expect(img).toContain('alt=""')
  expect(img).toContain('fetchPriority="high"')
  expect(html).toContain('bg-gradient-to-t')
})

test('a backdrop without priority loads lazily', () => {
  const [img] = imgs(render(<HeroBackdrop src={SRC} priority={false} />))
  expect(img).toContain('loading="lazy"')
  expect(img).not.toContain('fetchPriority="high"')
})

test('a backdrop is not marked for zoom unless asked', () => {
  const [img] = imgs(render(<HeroBackdrop src={SRC} priority />))
  expect(img).not.toContain('data-hero-zoom')
})

test('a zoom backdrop marks its image for the carousel zoom', () => {
  const [img] = imgs(render(<HeroBackdrop src={SRC} priority zoom />))
  expect(img).toContain('data-hero-zoom')
})
