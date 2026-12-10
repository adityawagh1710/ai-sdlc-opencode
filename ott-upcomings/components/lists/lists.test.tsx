// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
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
