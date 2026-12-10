import { renderToStaticMarkup as render } from 'react-dom/server'
import { afterEach, expect, test, vi } from 'vitest'
import { Attribution, TMDB_NOTICE } from '../catalog/Attribution'
import { LastUpdated, LastUpdatedView } from './LastUpdated'
import { ThemeMenu } from './ThemeMenu'

const api = vi.hoisted(() => ({ listReleases: vi.fn() }))
vi.mock('@/lib/catalog/api', () => api)

afterEach(() => vi.unstubAllGlobals())

test('LastUpdated renders freshness, and nothing on catalog failure', async () => {
  api.listReleases.mockResolvedValueOnce({ last_updated: '2026-12-08T20:33:00Z' })
  expect(render(await LastUpdated())).toContain('Last updated')
  api.listReleases.mockRejectedValueOnce(new Error('down'))
  expect(await LastUpdated()).toBeNull()
})

test('attribution credits TMDB and JustWatch, and Watchmode only when enabled', () => {
  const off = render(<Attribution watchmode={false} />)
  expect(off).toContain(TMDB_NOTICE)
  expect(off).toContain('JustWatch')
  expect(off).not.toContain('Watchmode')
  expect(off).toContain('rel="noopener noreferrer"')
  expect(render(<Attribution watchmode />)).toContain('Watchmode')
})

test('last updated shows relative time with the IST stamp as tooltip', () => {
  const html = render(<LastUpdatedView lastUpdated="2026-12-08T20:33:00Z" now={Date.parse('2026-12-09T06:30:00Z')} />)
  expect(html).toContain('Last updated')
  expect(html).toContain('9 hours ago')
  expect(html).toMatch(/title="[^"]*02:03 IST"/)
  expect(render(<LastUpdatedView lastUpdated={null} now={0} />)).toContain('not synced yet')
})

test('theme menu server-renders a labelled trigger for the default System choice', () => {
  const html = render(<ThemeMenu />)
  expect(html).toContain('aria-label="Theme"')
  expect(html).toContain('title="Theme: System"')
  expect(html).toContain('aria-haspopup="menu"')
})
