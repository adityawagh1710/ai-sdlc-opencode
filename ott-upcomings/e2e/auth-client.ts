// A minimal API client for the account endpoints. It manages the session
// cookie explicitly (no shared cookie jar), sends the app's Origin like a
// browser would, and gives each test its own client IP via X-Forwarded-For
// (trusted by the e2e apps), so per-IP limits don't couple tests.
import { randomUUID } from 'node:crypto'

import { codeIn, waitForMessage } from './mailpit'

export const APP = `http://127.0.0.1:${process.env.E2E_PORT ?? '3300'}`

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
}

export async function call(method: string, path: string, body?: unknown, opts: CallOptions = {}): Promise<Response> {
  const headers: Record<string, string> = { 'X-Forwarded-For': opts.ip ?? uniqueIP() }
  const base = opts.base ?? APP
  if (opts.origin !== null) headers.Origin = opts.origin ?? base
  if (opts.cookie) headers.Cookie = `__Host-ott_session=${opts.cookie}`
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

/** Requests a code (sign-up when `signup`), reads it from Mailpit and returns it. */
export async function getCode(email: string, signup = false, ip = uniqueIP()): Promise<string> {
  const since = new Date(Date.now() - 1000)
  const res = signup
    ? await call('POST', '/api/auth/signup', { email, consent: true }, { ip })
    : await call('POST', '/api/auth/request-code', { email }, { ip })
  if (res.status !== 202) throw new Error(`code request: ${res.status} ${await res.text()}`)
  return codeIn(await waitForMessage(email, since))
}

/** Signs up (or in) and returns the session token. */
export async function signIn(email: string, signup = true, oldCookie?: string): Promise<string> {
  const code = await getCode(email, signup)
  const res = await call('POST', '/api/auth/verify-code', { email, code }, { cookie: oldCookie })
  if (res.status !== 200) throw new Error(`verify: ${res.status} ${await res.text()}`)
  return sessionFrom(res)
}

/** Per-address resend cooldown (30 s) plus a margin; tests that need a second code wait it out. */
export const COOLDOWN_MS = 31_000

export function waitOutCooldown(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, COOLDOWN_MS))
}
