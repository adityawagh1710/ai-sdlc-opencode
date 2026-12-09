// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { AccountView } from './AccountView'

const replace = vi.fn()
const push = vi.fn()
const refresh = vi.fn()
const router = { replace, refresh, push }
vi.mock('next/navigation', () => ({ useRouter: () => router }))

const user = {
  email: 'asha@example.com',
  display_name: 'Asha',
  status: 'active' as const,
  created_at: '2026-12-01T00:00:00Z',
}
const sessions = [
  {
    id: 1,
    created_at: '2026-12-01T00:00:00Z',
    last_seen_at: '2026-12-09T10:00:00Z',
    device_label: 'Firefox on Linux',
    current: true,
  },
  {
    id: 2,
    created_at: '2026-12-02T00:00:00Z',
    last_seen_at: '2026-12-08T10:00:00Z',
    device_label: 'Safari on iOS',
    current: false,
  },
]

function mockFetch(...statuses: number[]) {
  const calls: { method?: string; url: string; body?: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ method: init?.method, url, body: init?.body ? String(init.body) : undefined })
      const status = statuses.shift() ?? 200
      return new Response(status === 204 ? null : JSON.stringify({ user, error: { code: 'invalid_display_name' } }), {
        status,
      })
    }),
  )
  return calls
}

async function renderConfirmed(...statuses: number[]) {
  const calls = mockFetch(200, ...statuses)
  await act(async () => {
    render(<AccountView user={user} sessions={sessions} />)
  })
  return calls
}

beforeEach(() => {
  replace.mockReset()
  push.mockReset()
  refresh.mockReset()
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test('shows nothing until the session is confirmed, and redirects when it is gone', async () => {
  mockFetch(401)
  await act(async () => {
    render(<AccountView user={user} sessions={sessions} />)
  })
  expect(screen.queryByText('asha@example.com')).toBeNull()
  expect(replace).toHaveBeenCalledWith('/signin')
})

test('re-checks the session when the page is restored from the back-forward cache', async () => {
  const calls = await renderConfirmed(401)
  await act(async () => {
    window.dispatchEvent(Object.assign(new Event('pageshow'), { persisted: true }))
  })
  expect(calls).toHaveLength(2)
  expect(screen.queryByText('asha@example.com')).toBeNull()
  expect(replace).toHaveBeenCalledWith('/signin')
})

test('saves the display name and shows errors', async () => {
  const calls = await renderConfirmed(200, 400)
  fireEvent.change(screen.getByLabelText('Display name'), { target: { value: 'Asha K' } })
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save' })))
  expect(calls[1]).toMatchObject({ method: 'PATCH', url: '/api/me', body: '{"display_name":"Asha K"}' })
  expect(screen.getByText('Saved.')).toBeTruthy()
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save' })))
  expect(screen.getByRole('alert').textContent).toMatch(/40 characters/)
})

test('revokes another device but not the current one', async () => {
  const calls = await renderConfirmed(204)
  expect(screen.queryByRole('button', { name: 'Sign out Firefox on Linux' })).toBeNull()
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Sign out Safari on iOS' })))
  expect(calls[1]).toMatchObject({ method: 'DELETE', url: '/api/sessions/2' })
  expect(screen.queryByText('Safari on iOS')).toBeNull()
})

test('a failed revoke shows an error', async () => {
  await renderConfirmed(500)
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Sign out Safari on iOS' })))
  expect(screen.getByRole('alert')).toBeTruthy()
})

test.each([
  ['Sign out', '/api/auth/logout'],
  ['Sign out everywhere', '/api/auth/logout-all'],
])('%s ends the session and refreshes', async (name, url) => {
  const calls = await renderConfirmed(204)
  await act(async () => fireEvent.click(screen.getByRole('button', { name })))
  expect(calls[1]).toMatchObject({ method: 'POST', url })
  expect(push).toHaveBeenCalledWith('/')
  expect(refresh).toHaveBeenCalled()
  expect(screen.queryByText('asha@example.com')).toBeNull()
})

test('a failed sign-out keeps the page and shows an error', async () => {
  await renderConfirmed(500)
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Sign out' })))
  expect(screen.getByRole('alert')).toBeTruthy()
  expect(push).not.toHaveBeenCalled()
})

test('delete needs the typed email, then deletes and leaves', async () => {
  const calls = await renderConfirmed(500, 204)
  expect(screen.getByRole('link', { name: /Download your data/ }).getAttribute('href')).toBe('/api/me/export')
  fireEvent.click(screen.getByRole('button', { name: 'Delete account' }))
  const confirm = () => screen.getByRole('button', { name: 'Delete permanently' }) as HTMLButtonElement
  expect(confirm().disabled).toBe(true)
  fireEvent.change(screen.getByLabelText('Your email'), { target: { value: 'other@example.com' } })
  expect(confirm().disabled).toBe(true)
  fireEvent.change(screen.getByLabelText('Your email'), { target: { value: ' Asha@Example.com ' } })
  expect(confirm().disabled).toBe(false)
  await act(async () => fireEvent.click(confirm()))
  expect(screen.getByRole('alert')).toBeTruthy()
  await act(async () => fireEvent.click(confirm()))
  expect(calls.at(-1)).toMatchObject({ method: 'DELETE', url: '/api/me' })
  expect(push).toHaveBeenCalledWith('/')
})
