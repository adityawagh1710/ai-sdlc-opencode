// Server-side reads of the signed-in user, for server components only. They
// call the Go API over loopback with the visitor's session cookie and the
// internal token, and are never cached.
import { cookies } from 'next/headers'
import { internalHeaders } from '@/lib/catalog/api'
import type { Profile } from './client'

export const SESSION_COOKIE = '__Host-ott_session'

export interface SessionInfo {
  id: number
  created_at: string
  last_seen_at: string
  device_label: string
  current: boolean
}

/** Thrown by read when the API answers 404, so pages can render their not-found view. */
export class NotFoundError extends Error {}

/** GET path as the visitor; null on 401, NotFoundError on 404. */
export async function read<T>(path: string, token: string): Promise<T | null> {
  const origin = `http://127.0.0.1:${process.env.PORT || '3000'}`
  const res = await fetch(`${origin}${path}`, {
    headers: { Cookie: `${SESSION_COOKIE}=${token}`, ...internalHeaders() },
    cache: 'no-store',
    redirect: 'error',
  })
  if (res.status === 401) return null
  if (res.status === 404) throw new NotFoundError(`Not found: ${path}`)
  if (!res.ok) throw new Error('The account service is unavailable. Please try again.')
  return (await res.json()) as T
}

export async function sessionToken(): Promise<string | undefined> {
  return (await cookies()).get(SESSION_COOKIE)?.value
}

/** The signed-in user, or null. Without a session cookie no request is made. */
export async function currentUser(): Promise<Profile | null> {
  const token = await sessionToken()
  if (!token) return null
  return (await read<{ user: Profile }>('/api/me', token))?.user ?? null
}

/** The account page's data, or null when signed out. */
export async function accountData(): Promise<{ user: Profile; sessions: SessionInfo[] } | null> {
  const token = await sessionToken()
  if (!token) return null
  const [me, list] = await Promise.all([
    read<{ user: Profile }>('/api/me', token),
    read<{ sessions: SessionInfo[] }>('/api/sessions', token),
  ])
  return me && list ? { user: me.user, sessions: list.sessions } : null
}
