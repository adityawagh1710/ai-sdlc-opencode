// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { getWatchlistState, hydrateWatchlist, resetWatchlist } from '@/lib/watchlist/store'
import { SaveToList } from './SaveToList'

const loaded = vi.hoisted(() => ({ count: 0 }))
vi.mock('./SaveToListMenu', async (load) => {
  loaded.count++
  return load()
})
const goToSignIn = vi.hoisted(() => vi.fn())
vi.mock('@/lib/return-path', async (load) => ({ ...(await load<object>()), goToSignIn }))
vi.mock('next/link', () => ({
  default: ({ href, children, ...rest }: { href: string; children: React.ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}))

const LISTS = [
  { id: 1, name: 'Watchlist', is_default: true, item_count: 0, created_at: 't', contains: false },
  { id: 2, name: 'Kids', is_default: false, item_count: 0, created_at: 't', contains: false },
]

/** Answers GET /api/lists with LISTS and each write with the next status in `writes`. */
function mockApi(...writes: number[]) {
  const calls: { method: string; url: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      calls.push({ method, url })
      if (method === 'GET') return Response.json({ lists: LISTS })
      const status = writes.shift() ?? 200
      return status === 200
        ? Response.json({ entry: {} })
        : Response.json({ error: { code: 'internal', message: 'Server error.' } }, { status })
    }),
  )
  return calls
}

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  hydrateWatchlist([], [])
  goToSignIn.mockReset()
})
afterEach(() => {
  cleanup()
  resetWatchlist()
  vi.unstubAllGlobals()
})

const trigger = () => screen.getByRole('button', { name: 'Save Panchayat to a list' })

/** Opens the picker by click or ArrowDown, waiting for the menu module inside act. */
async function openPicker(how: 'click' | 'ArrowDown' = 'click') {
  await act(async () => {
    if (how === 'click') fireEvent.click(trigger())
    else fireEvent.keyDown(trigger(), { key: 'ArrowDown' })
    await import('./SaveToListMenu')
  })
}
const kids = () => screen.findByRole('menuitemcheckbox', { name: 'Kids' }, { timeout: 5000 })

test('paints a plain trigger and loads the menu code only on first open', async () => {
  mockApi()
  const before = loaded.count
  render(<SaveToList titleId={7} titleName="Panchayat" />)
  expect(trigger().getAttribute('aria-haspopup')).toBe('menu')
  expect(loaded.count).toBe(before)
  expect(screen.queryByRole('menu')).toBeNull()
  await openPicker()
  expect(await kids()).toBeTruthy()
  expect(loaded.count).toBe(before + 1)
  expect(screen.getByRole('menuitemcheckbox', { name: 'Watchlist' }).getAttribute('aria-checked')).toBe('false')
  await waitFor(() => expect(document.activeElement?.getAttribute('role')).toBe('menuitemcheckbox'))
  expect(screen.getByRole('menuitem', { name: 'Manage lists' }).getAttribute('href')).toBe('/lists')
})

test('ticking saves with PUT and marks the title; unticking removes with DELETE', async () => {
  const calls = mockApi(200, 200)
  render(<SaveToList titleId={7} titleName="Panchayat" />)
  await openPicker('ArrowDown')
  await act(async () => fireEvent.click(await kids()))
  expect(calls.at(-1)).toEqual({ method: 'PUT', url: '/api/lists/2/items/7' })
  expect((await kids()).getAttribute('aria-checked')).toBe('true')
  await waitFor(() => expect(getWatchlistState().ids.has(7)).toBe(true))
  expect(getWatchlistState().defaultIds.has(7)).toBe(false)
  await act(async () => fireEvent.click(await kids()))
  expect(calls.at(-1)).toEqual({ method: 'DELETE', url: '/api/lists/2/items/7' })
  await waitFor(() => expect(getWatchlistState().ids.has(7)).toBe(false))
})

test('a refused save rolls the box back and shows the API message', async () => {
  mockApi(500)
  render(<SaveToList titleId={7} titleName="Panchayat" />)
  await openPicker()
  await act(async () => fireEvent.click(await kids()))
  await waitFor(() =>
    expect(screen.getByRole('menuitemcheckbox', { name: 'Kids' }).getAttribute('aria-checked')).toBe('false'),
  )
  expect(getWatchlistState().message).toMatch(/Couldn't update "Kids"/)
  expect(getWatchlistState().ids.has(7)).toBe(false)
})

test('keyboard: Space on a focused item toggles it; other keys on the trigger do nothing', async () => {
  const calls = mockApi(200)
  render(<SaveToList titleId={7} titleName="Panchayat" />)
  fireEvent.keyDown(trigger(), { key: 'a' })
  expect(screen.queryByRole('menu')).toBeNull()
  await openPicker('ArrowDown')
  const item = await kids()
  item.focus()
  await act(async () => fireEvent.keyDown(item, { key: ' ' }))
  await waitFor(() => expect(calls.at(-1)).toEqual({ method: 'PUT', url: '/api/lists/2/items/7' }))
})

test('a failed list load says so instead of showing an empty menu', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => Response.json({ error: { code: 'internal' } }, { status: 500 })),
  )
  render(<SaveToList titleId={7} titleName="Panchayat" />)
  await openPicker()
  expect(await screen.findByText("Couldn't load your lists.")).toBeTruthy()
})

test('signed out: pressing it goes to sign in without loading the menu', () => {
  hydrateWatchlist(null)
  const before = loaded.count
  render(<SaveToList titleId={7} titleName="Panchayat" />)
  fireEvent.click(trigger())
  expect(goToSignIn).toHaveBeenCalledOnce()
  expect(loaded.count).toBe(before)
})
