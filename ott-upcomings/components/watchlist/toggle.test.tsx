// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { WatchlistToggle } from './WatchlistToggle'

const jar = { session: false, path: '/browse?platform=netflix' as string | null }
vi.mock('next/headers', () => ({
  cookies: async () => ({ has: (name: string) => jar.session && name === '__Host-ott_session' }),
  headers: async () => ({ get: (name: string) => (name === 'x-return-path' ? jar.path : null) }),
}))

afterEach(() => {
  cleanup()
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
  expect(screen.queryByRole('link')).toBeNull()
})
