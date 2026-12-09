import { runInNewContext } from 'node:vm'
import { renderToStaticMarkup as render } from 'react-dom/server'
import { afterEach, expect, test, vi } from 'vitest'
import { Attribution, TMDB_NOTICE } from '../catalog/Attribution'
import { LastUpdated, LastUpdatedView } from './LastUpdated'
import { ThemeToggle } from './ThemeToggle'
import { applyTheme, readTheme, subscribeTheme, THEME_INIT_SCRIPT, THEME_KEY } from '@/lib/theme'

const api = vi.hoisted(() => ({ listReleases: vi.fn() }))
vi.mock('@/lib/catalog/api', () => api)

afterEach(() => vi.unstubAllGlobals())

test.each([
  ['light', 'light'],
  ['dark', 'dark'],
  [null, 'dark'],
])('inline theme script with saved %s gives %s before paint', (saved, expected) => {
  const classes = new Set(['dark'])
  const classList = {
    replace: (a: string, b: string) => classes.delete(a) && classes.add(b),
  }
  runInNewContext(THEME_INIT_SCRIPT, {
    localStorage: { getItem: (k: string) => (k === THEME_KEY ? saved : null) },
    document: { documentElement: { classList } },
  })
  expect([...classes]).toEqual([expected])
})

test('inline theme script survives blocked storage', () => {
  expect(() =>
    runInNewContext(THEME_INIT_SCRIPT, {
      localStorage: {
        getItem: () => {
          throw new Error('denied')
        },
      },
    }),
  ).not.toThrow()
})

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

test('theme toggle server-renders for the default dark theme', () => {
  expect(render(<ThemeToggle />)).toContain('aria-label="Switch to light theme"')
})

test('applyTheme swaps the root class, persists and notifies', () => {
  const classes = new Set(['dark'])
  const store = new Map<string, string>()
  vi.stubGlobal('document', {
    documentElement: {
      classList: {
        contains: (c: string) => classes.has(c),
        add: (c: string) => classes.add(c),
        remove: (...cs: string[]) => cs.forEach((c) => classes.delete(c)),
      },
    },
  })
  vi.stubGlobal('localStorage', { setItem: (k: string, v: string) => store.set(k, v) })
  const listener = vi.fn()
  const unsub = subscribeTheme(listener)
  applyTheme('light')
  expect(readTheme()).toBe('light')
  expect(store.get(THEME_KEY)).toBe('light')
  expect(listener).toHaveBeenCalledOnce()
  unsub()

  vi.stubGlobal('localStorage', {
    setItem: () => {
      throw new Error('quota')
    },
  })
  applyTheme('dark')
  expect(readTheme()).toBe('dark')
})
