// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { ListInfo } from '@/lib/watchlist/types'
import { ListHeader } from './ListHeader'

const router = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }))
vi.mock('next/navigation', () => ({ useRouter: () => router }))

/** Answers each request with the next status; errors carry an API message. */
function mockApi(...statuses: number[]) {
  const calls: { method: string; url: string; body?: unknown }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ method: init?.method ?? 'GET', url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
      const status = statuses.shift() ?? 200
      if (status === 204) return new Response(null, { status })
      if (status >= 400)
        return Response.json(
          { error: { code: 'conflict', message: 'You already have a list with that name.' } },
          { status },
        )
      return Response.json({ list: {} }, { status })
    }),
  )
  return calls
}

const kids: ListInfo = { id: 7, name: 'Kids', is_default: false, item_count: 2, created_at: 't' }
const watchlist: ListInfo = { id: 1, name: 'Watchlist', is_default: true, item_count: 0, created_at: 't' }

const openMenu = () => fireEvent.keyDown(screen.getByRole('button', { name: 'List options' }), { key: 'Enter' })
const choose = (name: string) => {
  openMenu()
  fireEvent.click(screen.getByRole('menuitem', { name }))
}
const field = () => screen.getByRole('textbox', { name: 'List name' }) as HTMLInputElement

beforeEach(() => {
  router.push.mockReset()
  router.refresh.mockReset()
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test('shows the name as the heading with no rename field until asked', () => {
  render(<ListHeader list={kids} />)
  expect(screen.getByRole('heading', { level: 1, name: 'Kids' })).toBeTruthy()
  expect(screen.queryByRole('textbox')).toBeNull()
})

test('rename edits in place: Enter saves the trimmed name, updates the heading and refreshes', async () => {
  const calls = mockApi(200)
  render(<ListHeader list={kids} />)
  choose('Rename')
  expect(field().value).toBe('Kids')
  fireEvent.change(field(), { target: { value: '  Weekend ' } })
  await act(async () => fireEvent.keyDown(field(), { key: 'Enter' }))
  expect(calls[0]).toEqual({ method: 'PATCH', url: '/api/lists/7', body: { name: 'Weekend' } })
  expect(screen.getByRole('heading', { level: 1, name: 'Weekend' })).toBeTruthy()
  expect(router.refresh).toHaveBeenCalledOnce()
})

test('Escape and leaving the field cancel without a request', () => {
  const calls = mockApi()
  render(<ListHeader list={kids} />)
  choose('Rename')
  fireEvent.change(field(), { target: { value: 'Weekend' } })
  fireEvent.keyDown(field(), { key: 'Escape' })
  expect(screen.getByRole('heading', { level: 1, name: 'Kids' })).toBeTruthy()
  choose('Rename')
  fireEvent.change(field(), { target: { value: 'Weekend' } })
  fireEvent.blur(field())
  expect(screen.getByRole('heading', { level: 1, name: 'Kids' })).toBeTruthy()
  expect(calls).toHaveLength(0)
})

test('an unchanged or blank name closes the field without a request', async () => {
  const calls = mockApi()
  render(<ListHeader list={kids} />)
  choose('Rename')
  await act(async () => fireEvent.keyDown(field(), { key: 'Enter' }))
  choose('Rename')
  fireEvent.change(field(), { target: { value: '   ' } })
  await act(async () => fireEvent.keyDown(field(), { key: 'Enter' }))
  expect(screen.getByRole('heading', { level: 1, name: 'Kids' })).toBeTruthy()
  expect(calls).toHaveLength(0)
})

test('a refused name stays open with the message inline', async () => {
  mockApi(409)
  render(<ListHeader list={kids} />)
  choose('Rename')
  fireEvent.change(field(), { target: { value: 'Watchlist' } })
  await act(async () => fireEvent.keyDown(field(), { key: 'Enter' }))
  expect(screen.getByRole('alert').textContent).toMatch(/already have a list/)
  expect(field().getAttribute('aria-invalid')).toBe('true')
  fireEvent.blur(field())
  expect(field()).toBeTruthy()
  expect(router.refresh).not.toHaveBeenCalled()
})

test('the default list offers rename but no delete', () => {
  render(<ListHeader list={watchlist} />)
  openMenu()
  expect(screen.getByRole('menuitem', { name: 'Rename' })).toBeTruthy()
  expect(screen.queryByRole('menuitem', { name: 'Delete list' })).toBeNull()
})

test('delete asks first: cancel changes nothing, confirm deletes and goes to /lists', async () => {
  const calls = mockApi(204)
  render(<ListHeader list={kids} />)
  choose('Delete list')
  expect(screen.getByRole('dialog', { name: /Delete .Kids.\?/ }).textContent).toMatch(/2 titles are removed/)
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(calls).toHaveLength(0)
  choose('Delete list')
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Delete' })))
  expect(calls[0]).toEqual({ method: 'DELETE', url: '/api/lists/7', body: undefined })
  expect(router.push).toHaveBeenCalledWith('/lists')
})

test('a refused delete keeps the dialog open with the message', async () => {
  mockApi(500)
  render(<ListHeader list={{ ...kids, item_count: 1 }} />)
  choose('Delete list')
  expect(screen.getByRole('dialog').textContent).toMatch(/1 title is removed/)
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Delete' })))
  expect(screen.getByRole('alert').textContent).toMatch(/already have/)
  expect(router.push).not.toHaveBeenCalled()
})
