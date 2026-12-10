// Browser calls to the account API. Every failure maps to a short, generic
// message: the UI never reveals whether an address has an account.

export type ApiResult<T = undefined> = { ok: true; data: T } | { ok: false; error: string; retryAfter?: number }

export interface Profile {
  email: string
  display_name: string | null
  status: 'pending' | 'active'
  created_at: string
}

const MESSAGES: Record<string, string> = {
  invalid_email: 'Enter a valid email address.',
  invalid_display_name: 'Display names are up to 40 characters, without links or < >.',
  consent_required: 'Please accept the privacy notice to continue.',
  invalid_code: "That code didn't work. Check it or request a new one.",
  rate_limited: 'Too many attempts. Please wait a moment and try again.',
  unauthenticated: 'Please sign in again.',
  limit_reached: "You've reached the limit. Remove one to add another.",
  not_found: 'That title is no longer in the catalog.',
  conflict: 'You already have a list with that name.',
}
const FALLBACK = 'Something went wrong. Please try again.'

export async function api<T = undefined>(method: string, path: string, body?: unknown): Promise<ApiResult<T>> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: 'same-origin',
      cache: 'no-store',
    })
  } catch {
    return { ok: false, error: FALLBACK }
  }
  if (res.ok) {
    const data = res.status === 204 ? undefined : ((await res.json()) as T)
    return { ok: true, data: data as T }
  }
  let code = ''
  try {
    code = ((await res.json()) as { error?: { code?: string } }).error?.code ?? ''
  } catch {
    // non-JSON error body
  }
  const retry = Number(res.headers.get('Retry-After'))
  return { ok: false, error: MESSAGES[code] ?? FALLBACK, ...(retry > 0 ? { retryAfter: retry } : {}) }
}
