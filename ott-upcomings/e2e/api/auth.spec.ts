import { expect, test } from '@playwright/test'

import fakes from '../fakes/config.json' with { type: 'json' }
import { call, codeAt, getCode, sessionFrom, TEST_APP, uniqueEmail, uniqueIP } from '../auth-client'
import { message, messagesTo, waitForMessage } from '../mailpit'

// Endpoint scenarios of specs/passwordless-auth. Rules that need a clock
// (expiry, 10-per-day bombing, the 20-failure lock ending after 24 h) or database inspection
// (codes stored only as HMACs) are proven by the Go unit tests in internal/auth.

test.describe.configure({ mode: 'parallel' })

const codeSent = { status: 'code_sent' }

test('mixed case and spaces are normalised', async () => {
  const email = uniqueEmail('mixed')
  const since = new Date(Date.now() - 1000)
  const res = await call('POST', '/api/auth/signup', { email: `  ${email.toUpperCase()} `, consent: true })
  expect(res.status).toBe(202)
  const mail = await waitForMessage(email, since)
  expect(mail.To[0]?.Address).toBe(email)
})

test('malformed and over-long addresses get 400 invalid_email', async () => {
  for (const email of ['asha@@example', `${'a'.repeat(300)}@example.com`]) {
    const res = await call('POST', '/api/auth/request-code', { email })
    expect(res.status).toBe(400)
    expect((await res.json()).error.code).toBe('invalid_email')
  }
})

test('a new user signs up: 202, and a code email arrives', async () => {
  const email = uniqueEmail('new')
  const since = new Date(Date.now() - 1000)
  const res = await call('POST', '/api/auth/signup', { email, display_name: 'Asha', consent: true })
  expect(res.status).toBe(202)
  expect(await res.json()).toEqual(codeSent)
  await waitForMessage(email, since)
})

test('signing up again with an existing email answers identically and sends a sign-in code', async () => {
  const email = uniqueEmail('again')
  const first = await call('POST', '/api/auth/signup', { email, consent: true }, codeAt(0))
  await expect.poll(async () => (await messagesTo(email)).length).toBe(1)
  const second = await call('POST', '/api/auth/signup', { email, display_name: 'Changed', consent: true }, codeAt(1))
  expect(second.status).toBe(first.status)
  expect(await second.json()).toEqual(codeSent)
  await expect.poll(async () => (await messagesTo(email)).length).toBe(2)
})

test('signup without consent or with a bad display name is rejected', async () => {
  const email = uniqueEmail('reject')
  for (const [body, code] of [
    [{ email }, 'consent_required'],
    [{ email, consent: false }, 'consent_required'],
    [{ email, consent: true, display_name: 'a'.repeat(41) }, 'invalid_display_name'],
    [{ email, consent: true, display_name: 'see https://evil.test' }, 'invalid_display_name'],
    [{ email, consent: true, display_name: '<b>x</b>' }, 'invalid_display_name'],
  ] as const) {
    const res = await call('POST', '/api/auth/signup', body)
    expect(res.status).toBe(400)
    expect((await res.json()).error.code).toBe(code)
  }
  expect(await messagesTo(email)).toHaveLength(0)
})

test('request-code for an unknown email answers the same 202 and sends nothing', async () => {
  const email = uniqueEmail('unknown')
  const res = await call('POST', '/api/auth/request-code', { email })
  expect(res.status).toBe(202)
  expect(await res.json()).toEqual(codeSent)
  await new Promise((resolve) => setTimeout(resolve, 1500))
  expect(await messagesTo(email)).toHaveLength(0)
})

test('the correct code signs in once; the code cannot be reused', async () => {
  const email = uniqueEmail('correct')
  const code = await getCode(email, true)
  const ok = await call('POST', '/api/auth/verify-code', { email, code })
  expect(ok.status).toBe(200)
  const body = await ok.json()
  expect(body.user).toMatchObject({ email, status: 'active' })
  expect(sessionFrom(ok)).toMatch(/^[A-Za-z0-9_-]{43}$/)
  const again = await call('POST', '/api/auth/verify-code', { email, code })
  expect(again.status).toBe(400)
  expect((await again.json()).error.code).toBe('invalid_code')
})

test('a new code replaces the old one', async () => {
  const email = uniqueEmail('replace')
  const first = await getCode(email, true, uniqueIP(), codeAt(0))
  const second = await getCode(email, false, uniqueIP(), codeAt(1))
  test.skip(first === second, 'the two random codes coincided (1 in a million)')
  const old = await call('POST', '/api/auth/verify-code', { email, code: first }, { base: TEST_APP })
  expect(old.status).toBe(400)
  expect((await call('POST', '/api/auth/verify-code', { email, code: second }, { base: TEST_APP })).status).toBe(200)
})

test('the fifth wrong attempt invalidates the code', async () => {
  const email = uniqueEmail('fifth')
  const code = await getCode(email, true)
  const wrongCode = String((Number(code) + 1) % 1_000_000).padStart(6, '0')
  for (let i = 0; i < 5; i++) {
    const res = await call('POST', '/api/auth/verify-code', { email, code: wrongCode })
    expect(res.status).toBe(400)
  }
  const res = await call('POST', '/api/auth/verify-code', { email, code })
  expect(res.status).toBe(400)
  expect((await res.json()).error.code).toBe('invalid_code')
})

test('after 20 failures, more guesses and a correct code all get the generic 400 invalid_code', async () => {
  const email = uniqueEmail('locked')
  for (let i = 0; i < 4; i++) {
    const code = await getCode(email, i === 0, uniqueIP(), codeAt(i))
    const wrongCode = String((Number(code) + 1) % 1_000_000).padStart(6, '0')
    for (let j = 0; j < 5; j++) {
      expect((await call('POST', '/api/auth/verify-code', { email, code: wrongCode }, { base: TEST_APP })).status).toBe(
        400,
      )
    }
  }
  const fresh = await getCode(email, false, uniqueIP(), codeAt(4))
  for (const code of ['000000', fresh]) {
    const res = await call('POST', '/api/auth/verify-code', { email, code }, { base: TEST_APP })
    expect(res.status).toBe(400)
    expect(await res.json()).toEqual({ error: { code: 'invalid_code', message: expect.any(String) } })
  }
})

test('every verification failure looks the same', async () => {
  const email = uniqueEmail('generic')
  await getCode(email, true)
  const bodies = await Promise.all(
    [
      { email, code: '000000' },
      { email: uniqueEmail('nobody'), code: '123456' },
      { email, code: 'abc' },
    ].map(async (b) => {
      const res = await call('POST', '/api/auth/verify-code', b)
      return `${res.status} ${await res.text()}`
    }),
  )
  expect(new Set(bodies).size).toBe(1)
  expect(bodies[0]).toContain('invalid_code')
})

test('resending too soon gets 429 with Retry-After of about 20 s and no email', async () => {
  const email = uniqueEmail('soon')
  const ip = uniqueIP()
  await getCode(email, true, ip)
  await new Promise((resolve) => setTimeout(resolve, 10_000))
  const res = await call('POST', '/api/auth/request-code', { email }, { ip: uniqueIP() })
  expect(res.status).toBe(429)
  expect((await res.json()).error.code).toBe('rate_limited')
  const retry = Number(res.headers.get('Retry-After'))
  expect(retry).toBeGreaterThanOrEqual(18)
  expect(retry).toBeLessThanOrEqual(21)
  expect(await messagesTo(email)).toHaveLength(1)
})

test('the production-mode app ignores the test clock: a shifted resend is 429 and sends nothing', async () => {
  const email = uniqueEmail('prodclock')
  const ip = uniqueIP()
  await getCode(email, true, ip)
  await new Promise((resolve) => setTimeout(resolve, 1000))
  const res = await call('POST', '/api/auth/request-code', { email }, { ip, clockOffset: 31 })
  expect(res.status).toBe(429)
  expect((await res.json()).error.code).toBe('rate_limited')
  expect(res.headers.get('Retry-After')).toBeTruthy()
  expect(await messagesTo(email)).toHaveLength(1)
})

test('the code email has the code, a text part, and no link to the app', async () => {
  const email = uniqueEmail('content')
  const since = new Date(Date.now() - 1000)
  await call('POST', '/api/auth/signup', { email, display_name: 'Asha', consent: true })
  const mail = await message((await waitForMessage(email, since)).ID)
  expect(mail.Subject).toBe('Your OTT Tracker sign-in code')
  expect(mail.Text).toMatch(/\b\d{6}\b/)
  expect(mail.Text).toContain('10 minutes')
  expect(`${mail.Text}${mail.HTML}`).not.toMatch(/https?:\/\//i)
})

test('auth routes answer 503 auth_disabled when the server has no AUTH_SECRET', async () => {
  // The empty-catalog app runs without AUTH_SECRET (scripts/e2e-server.mjs).
  const app = `http://127.0.0.1:${fakes.emptyPort}`
  const res = await fetch(`${app}/api/auth/request-code`, {
    method: 'POST',
    headers: { Origin: app, 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: uniqueEmail('cfg') }),
  })
  expect(res.status).toBe(503)
  expect((await res.json()).error.code).toBe('auth_disabled')
})
