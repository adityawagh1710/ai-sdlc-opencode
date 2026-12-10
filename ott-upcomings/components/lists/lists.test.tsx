// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { ListInfo } from '@/lib/watchlist/types'
import { ListActions, RemoveFromList } from './ListActions'
import { NewListForm } from './NewListForm'

const router = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }))
vi.mock('next/navigation', () => ({ useRouter: () => router }))

/** Answers each request with the next status; 409 and 500 carry an API message. */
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

beforeEach(() => {
  router.push.mockReset()
  router.refresh.mockReset()
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test('New list posts the trimmed name, clears the field and refreshes', async () => {
  const calls = mockApi(201)
  render(<NewListForm />)
  const input = screen.getByRole('textbox', { name: 'New list name' })
  fireEvent.change(input, { target: { value: '  Kids ' } })
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Create' })))
  expect(calls[0]).toEqual({ method: 'POST', url: '/api/lists', body: { name: 'Kids' } })
  expect(router.refresh).toHaveBeenCalledOnce()
  expect((input as HTMLInputElement).value).toBe('')
})

test('New list shows the API message when the name is taken, and is disabled when blank', async () => {
  mockApi(409)
  render(<NewListForm />)
  expect(screen.getByRole('button', { name: 'Create' }).hasAttribute('disabled')).toBe(true)
  fireEvent.change(screen.getByRole('textbox', { name: 'New list name' }), { target: { value: 'kids' } })
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Create' })))
  expect(screen.getByRole('alert').textContent).toMatch(/already have a list/)
  expect(router.refresh).not.toHaveBeenCalled()
})

test('rename patches the list and refreshes', async () => {
  const calls = mockApi(200)
  render(<ListActions list={kids} />)
  fireEvent.change(screen.getByRole('textbox', { name: 'List name' }), { target: { value: 'Binge' } })
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Rename' })))
  expect(calls[0]).toEqual({ method: 'PATCH', url: '/api/lists/7', body: { name: 'Binge' } })
  expect(router.refresh).toHaveBeenCalledOnce()
})

test('the default list offers rename but no delete', () => {
  render(<ListActions list={watchlist} />)
  expect(screen.getByRole('button', { name: 'Rename' })).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Delete list' })).toBeNull()
})

test('delete asks first: cancel changes nothing, confirm deletes and goes to /lists', async () => {
  const calls = mockApi(204)
  render(<ListActions list={kids} />)
  fireEvent.click(screen.getByRole('button', { name: 'Delete list' }))
  expect(screen.getByRole('dialog', { name: /Delete .Kids.\?/ }).textContent).toMatch(/2 titles are removed/)
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(calls).toHaveLength(0)
  fireEvent.click(screen.getByRole('button', { name: 'Delete list' }))
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Delete' })))
  expect(calls[0]).toEqual({ method: 'DELETE', url: '/api/lists/7', body: undefined })
  expect(router.push).toHaveBeenCalledWith('/lists')
})

test('a refused delete keeps the dialog open with the message', async () => {
  mockApi(500)
  render(<ListActions list={kids} />)
  fireEvent.click(screen.getByRole('button', { name: 'Delete list' }))
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Delete' })))
  expect(screen.getByRole('alert').textContent).toMatch(/already have/)
  expect(router.push).not.toHaveBeenCalled()
})

test('remove from list deletes the entry and refreshes, or shows the message', async () => {
  const calls = mockApi(204, 500)
  render(<RemoveFromList listId={7} titleId={42} titleName="Pushpa 3" />)
  const button = screen.getByRole('button', { name: 'Remove Pushpa 3 from this list' })
  await act(async () => fireEvent.click(button))
  expect(calls[0]).toEqual({ method: 'DELETE', url: '/api/lists/7/items/42', body: undefined })
  expect(router.refresh).toHaveBeenCalledOnce()
  await act(async () => fireEvent.click(button))
  expect(screen.getByRole('alert')).toBeTruthy()
})
