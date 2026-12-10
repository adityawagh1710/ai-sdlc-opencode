// @vitest-environment jsdom
import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { hydrateWatchlist, resetWatchlist } from '@/lib/watchlist/store'
import { BOOKMARK_SYMBOL_ID, BookmarkSprite, LIST_PLUS_SYMBOL_ID } from './BookmarkSprite'
import { WatchlistToggle } from './WatchlistToggle'

const jar = { session: false, path: '/browse?platform=netflix' as string | null }
vi.mock('next/headers', () => ({
  cookies: async () => ({ has: (name: string) => jar.session && name === '__Host-ott_session' }),
  headers: async () => ({ get: (name: string) => (name === 'x-return-path' ? jar.path : null) }),
}))

afterEach(() => {
  cleanup()
  resetWatchlist()
  jar.session = false
  jar.path = '/browse?platform=netflix'
})

test('signed out: a plain sign-in link that returns to this page', async () => {
  render(await WatchlistToggle({ titleId: 7, titleName: 'Panchayat' }))
  const link = screen.getByRole('link', { name: 'Add Panchayat to watchlist' })
  expect(link.getAttribute('href')).toBe('/signin?next=%2Fbrowse%3Fplatform%3Dnetflix')
  expect(link.dataset.state).toBe('signed-out')
  expect(link.dataset.watchlistButton).toBe('7')
})

test('signed out: the icon points at the one bookmark symbol the layout defines', async () => {
  const { container } = render(
    <>
      <BookmarkSprite />
      {await WatchlistToggle({ titleId: 7, titleName: 'Panchayat' })}
    </>,
  )
  const bookmark = screen.getByRole('link', { name: 'Add Panchayat to watchlist' })
  const list = screen.getByRole('link', { name: 'Save Panchayat to a list' })
  expect(bookmark.querySelector('use')?.getAttribute('href')).toBe(`#${BOOKMARK_SYMBOL_ID}`)
  expect(list.querySelector('use')?.getAttribute('href')).toBe(`#${LIST_PLUS_SYMBOL_ID}`)
  expect(container.querySelectorAll(`symbol#${BOOKMARK_SYMBOL_ID} path`)).toHaveLength(1)
  expect(container.querySelectorAll(`symbol#${LIST_PLUS_SYMBOL_ID} path`)).toHaveLength(1)
  expect(bookmark.querySelector('path')).toBeNull()
  expect(list.querySelector('path')).toBeNull()
})

test('signed out: "Save to list" is also a sign-in link back to this page', async () => {
  render(await WatchlistToggle({ titleId: 7, titleName: 'Panchayat', className: 'absolute' }))
  const link = screen.getByRole('link', { name: 'Save Panchayat to a list' })
  expect(link.getAttribute('href')).toBe('/signin?next=%2Fbrowse%3Fplatform%3Dnetflix')
  expect(link.dataset.saveToList).toBe('7')
  expect(link.parentElement?.className).toContain('absolute')
})

test('signed out, full variant: the text label names the action; no path falls back to home', async () => {
  jar.path = null
  render(await WatchlistToggle({ titleId: 7, titleName: 'Panchayat', variant: 'full' }))
  const link = screen.getByRole('link', { name: 'Add to watchlist' })
  expect(link.getAttribute('href')).toBe('/signin?next=%2F')
})

test('with a session cookie: the interactive button', async () => {
  jar.session = true
  render(await WatchlistToggle({ titleId: 7, titleName: 'Panchayat' }))
  expect(screen.getByRole('button', { name: 'Add Panchayat to watchlist' })).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Save Panchayat to a list' })).toBeNull()
  expect(screen.queryByRole('link')).toBeNull()
  act(() => hydrateWatchlist([]))
  expect(await screen.findByRole('button', { name: 'Save Panchayat to a list' })).toBeTruthy()
})
