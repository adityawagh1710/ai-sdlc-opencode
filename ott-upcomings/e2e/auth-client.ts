// A minimal API client for the account endpoints. It manages the session
// cookie explicitly (no shared cookie jar), sends the app's Origin like a
// browser would, and gives each test its own client IP via X-Forwarded-For
// (trusted by the e2e apps), so per-IP limits don't couple tests.
import { randomUUID } from 'node:crypto'

import fakes from './fakes/config.json' with { type: 'json' }
import { codeIn, messagesTo, waitForNewMessage } from './mailpit'

export const APP = `http://127.0.0.1:${process.env.E2E_PORT ?? '3300'}`
/** The test-mode app (NODE_ENV=test) for reminders and auth: it honours X-Test-Clock-Offset. */
export const TEST_APP = `http://127.0.0.1:${fakes.remindPort}`

let ipCounter = 0
export function uniqueIP(): string {
  ipCounter += 1
  return `198.18.${Math.floor(Math.random() * 250)}.${(ipCounter % 250) + 1}`
}

export function uniqueEmail(tag = 'user'): string {
  return `${tag}-${randomUUID().slice(0, 12)}@example.com`
}

export interface CallOptions {
  /** Another e2e app's origin; the main app by default. */
  base?: string
  cookie?: string
  origin?: string | null
  ip?: string
  contentType?: string
  rawBody?: string
  /** Seconds sent as X-Test-Clock-Offset; only a test-mode app honours it. */
  clockOffset?: number
}

/** Where a code request goes: the app and the test-clock offset. */
export type CodeTarget = Pick<CallOptions, 'base' | 'clockOffset'>

export async function call(method: string, path: string, body?: unknown, opts: CallOptions = {}): Promise<Response> {
  const headers: Record<string, string> = { 'X-Forwarded-For': opts.ip ?? uniqueIP() }
  const base = opts.base ?? APP
  if (opts.origin !== null) headers.Origin = opts.origin ?? base
  if (opts.cookie) headers.Cookie = `__Host-ott_session=${opts.cookie}`
  if (opts.clockOffset !== undefined) headers['X-Test-Clock-Offset'] = String(opts.clockOffset)
  const payload = opts.rawBody ?? (body === undefined ? undefined : JSON.stringify(body))
  if (payload !== undefined) headers['Content-Type'] = opts.contentType ?? 'application/json'
  return fetch(`${base}${path}`, { method, headers, body: payload, redirect: 'manual' })
}

/** The session token from a response's Set-Cookie, or "" if it clears the cookie. */
export function sessionFrom(res: Response): string {
  const set = res.headers.getSetCookie().find((c) => c.startsWith('__Host-ott_session='))
  const value = set?.split(';')[0]?.split('=')[1] ?? ''
  return decodeURIComponent(value)
}

/** Requests a code (sign-up when `signup`) at `target` and returns it from the first email that was not already in the inbox. */
export async function getCode(
  email: string,
  signup = false,
  ip = uniqueIP(),
  target: CodeTarget = {},
): Promise<string> {
  const known = new Set((await messagesTo(email)).map((m) => m.ID))
  const res = signup
    ? await call('POST', '/api/auth/signup', { email, consent: true }, { ...target, ip })
    : await call('POST', '/api/auth/request-code', { email }, { ...target, ip })
  if (res.status !== 202) throw new Error(`code request: ${res.status} ${await res.text()}`)
  return codeIn(await waitForNewMessage(email, known))
}

/** Signs up (or in) at `target` and returns the session token. */
export async function signIn(
  email: string,
  signup = true,
  oldCookie?: string,
  target: CodeTarget = {},
): Promise<string> {
  const code = await getCode(email, signup, uniqueIP(), target)
  const res = await call('POST', '/api/auth/verify-code', { email, code }, { base: target.base, cookie: oldCookie })
  if (res.status !== 200) throw new Error(`verify: ${res.status} ${await res.text()}`)
  return sessionFrom(res)
}

/** Per-address resend cooldown (30 s) plus a margin; the UI resend test waits it out. */
export const COOLDOWN_MS = 31_000

/** The test-clock offset for the `n`th extra code to one address (0 for the first) on TEST_APP. */
export function codeAt(n: number): CodeTarget {
  return { base: TEST_APP, clockOffset: n * (COOLDOWN_MS / 1000) }
}
