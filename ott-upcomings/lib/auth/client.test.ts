import { afterEach, expect, test, vi } from 'vitest'
import { api } from './client'

afterEach(() => vi.unstubAllGlobals())

const respond = (status: number, body?: string, headers?: Record<string, string>) =>
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => new Response(body ?? null, { status, headers })),
  )

test('success returns the JSON body, and 204 returns no data', async () => {
  respond(200, '{"user":{"email":"a@example.com"}}')
  expect(await api('GET', '/api/me')).toEqual({ ok: true, data: { user: { email: 'a@example.com' } } })
  respond(204)
  expect(await api('POST', '/api/auth/logout')).toEqual({ ok: true, data: undefined })
})

test('errors map to generic messages, with Retry-After when given', async () => {
  respond(429, '{"error":{"code":"rate_limited"}}', { 'Retry-After': '20' })
  expect(await api('POST', '/x', {})).toEqual({ ok: false, error: expect.stringMatching(/Too many/), retryAfter: 20 })
  respond(418, '{"error":{"code":"teapot"}}')
  expect(await api('POST', '/x', {})).toEqual({ ok: false, error: 'Something went wrong. Please try again.' })
  respond(502, '<html>bad gateway</html>')
  expect((await api('GET', '/x')).ok).toBe(false)
})

test('a network failure is a generic error', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => Promise.reject(new TypeError('offline'))),
  )
  expect(await api('GET', '/x')).toEqual({ ok: false, error: 'Something went wrong. Please try again.' })
})
