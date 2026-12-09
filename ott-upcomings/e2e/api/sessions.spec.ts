import { expect, test } from '@playwright/test'

import { call, COOLDOWN_MS, getCode, sessionFrom, signIn, uniqueEmail, waitOutCooldown } from '../auth-client'

// Scenarios of specs/user-sessions. Idle and absolute expiry need a clock and
// are proven by the Go unit tests (internal/auth/sessions_test.go); the
// sign-out UI scenario is covered by the account UI tests.

test.describe.configure({ mode: 'parallel' })

interface SessionInfo {
  id: number
  device_label: string
  current: boolean
}

async function sessions(cookie: string): Promise<SessionInfo[]> {
  const res = await call('GET', '/api/sessions', undefined, { cookie })
  expect(res.status).toBe(200)
  return (await res.json()).sessions
}

async function isSignedIn(cookie: string): Promise<boolean> {
  const res = await call('GET', '/api/sessions', undefined, { cookie })
  if (res.status === 401) expect((await res.json()).error.code).toBe('unauthenticated')
  return res.status === 200
}

test('sign-in sets a __Host- cookie with the required attributes', async () => {
  const email = uniqueEmail('cookie')
  const code = await getCode(email, true)
  const res = await call('POST', '/api/auth/verify-code', { email, code })
  const cookie = res.headers.getSetCookie().find((c) => c.startsWith('__Host-ott_session=')) ?? ''
  expect(cookie).toMatch(/; Path=\//)
  expect(cookie).toMatch(/; HttpOnly/)
  expect(cookie).toMatch(/; Secure/)
  expect(cookie).toMatch(/; SameSite=Lax/)
  expect(cookie).not.toMatch(/Domain=/i)
})

test('signing in again replaces the browser’s existing session (fixation)', async () => {
  test.setTimeout(30_000 + COOLDOWN_MS)
  const email = uniqueEmail('fixation')
  const old = await signIn(email)
  await waitOutCooldown() // a second code for the same address
  const fresh = await signIn(email, false, old)
  expect(fresh).not.toBe(old)
  expect(await isSignedIn(old)).toBe(false)
  expect(await isSignedIn(fresh)).toBe(true)
})

test('a user lists sessions and revokes another device; the current one stays', async () => {
  test.setTimeout(30_000 + COOLDOWN_MS)
  const email = uniqueEmail('devices')
  const laptop = await signIn(email)
  await waitOutCooldown()
  const phone = await signIn(email, false)
  const list = await sessions(phone)
  expect(list).toHaveLength(2)
  expect(list.filter((s) => s.current)).toHaveLength(1)
  const laptopId = list.find((s) => !s.current)?.id
  const res = await call('DELETE', `/api/sessions/${laptopId}`, undefined, { cookie: phone })
  expect(res.status).toBe(204)
  expect(await isSignedIn(laptop)).toBe(false)
  expect(await isSignedIn(phone)).toBe(true)
})

test('another user’s session id is 404 not_found and nothing changes', async () => {
  const [a, b] = await Promise.all([signIn(uniqueEmail('owner')), signIn(uniqueEmail('intruder'))])
  const aId = (await sessions(a))[0]?.id
  const res = await call('DELETE', `/api/sessions/${aId}`, undefined, { cookie: b })
  expect(res.status).toBe(404)
  expect((await res.json()).error.code).toBe('not_found')
  expect(await isSignedIn(a)).toBe(true)
})

test('sign out ends the current session and clears the cookie', async () => {
  const token = await signIn(uniqueEmail('logout'))
  const res = await call('POST', '/api/auth/logout', undefined, { cookie: token })
  expect(res.status).toBe(204)
  expect(sessionFrom(res)).toBe('')
  expect(res.headers.getSetCookie().join()).toMatch(/__Host-ott_session=;.*Max-Age=0/)
  expect(await isSignedIn(token)).toBe(false)
})

test('sign out everywhere ends all three sessions and clears the cookie', async () => {
  test.setTimeout(30_000 + 2 * COOLDOWN_MS)
  const email = uniqueEmail('everywhere')
  const tokens: string[] = []
  for (let i = 0; i < 3; i++) {
    if (i > 0) await waitOutCooldown()
    tokens.push(await signIn(email, i === 0))
  }
  const res = await call('POST', '/api/auth/logout-all', undefined, { cookie: tokens[2] })
  expect(res.status).toBe(204)
  expect(res.headers.getSetCookie().join()).toMatch(/Max-Age=0/)
  for (const t of tokens) expect(await isSignedIn(t)).toBe(false)
})

test('a cross-site form post to logout-all is 403 and the sessions remain', async () => {
  const token = await signIn(uniqueEmail('csrf'))
  const res = await call('POST', '/api/auth/logout-all', undefined, {
    cookie: token,
    origin: 'https://evil.example',
    rawBody: 'a=1',
    contentType: 'application/x-www-form-urlencoded',
  })
  expect(res.status).toBe(403)
  expect((await res.json()).error.code).toBe('forbidden_origin')
  expect(await isSignedIn(token)).toBe(true)
})

test('a state-changing request without Origin is 403', async () => {
  const token = await signIn(uniqueEmail('no-origin'))
  const res = await call('POST', '/api/auth/logout-all', undefined, { cookie: token, origin: null })
  expect(res.status).toBe(403)
  expect(await isSignedIn(token)).toBe(true)
})

test('a same-origin non-JSON body is 415', async () => {
  const res = await call('POST', '/api/auth/request-code', undefined, {
    rawBody: 'email=a@example.com',
    contentType: 'application/x-www-form-urlencoded',
  })
  expect(res.status).toBe(415)
  expect((await res.json()).error.code).toBe('unsupported_media_type')
})

test('authenticated responses are private', async () => {
  const token = await signIn(uniqueEmail('private'))
  const res = await call('GET', '/api/sessions', undefined, { cookie: token })
  expect(res.headers.get('cache-control')).toBe('no-store')
  expect(res.headers.get('vary')).toContain('Cookie')
  expect(res.headers.get('etag')).toBeNull()
})
