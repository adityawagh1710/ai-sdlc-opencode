const MAX_RETURN_LENGTH = 512
const FALLBACK = '/account'

/**
 * A same-site path to return to after sign-in, or /account. Only plain
 * absolute paths pass: no scheme, no protocol-relative `//`, no backslashes
 * or control characters that browsers might normalise into another host.
 */
export function safeReturnPath(raw: string | string[] | null | undefined): string {
  const value = Array.isArray(raw) ? raw[0] : raw
  if (!value || value.length > MAX_RETURN_LENGTH) return FALLBACK
  if (!value.startsWith('/') || value.startsWith('//') || /[\\\u0000-\u001f\u007f]/.test(value)) return FALLBACK
  try {
    const url = new URL(value, 'http://return.invalid')
    if (url.origin !== 'http://return.invalid') return FALLBACK
    // Dot segments can normalise to `//host`, which browsers read as another host.
    const decoded = decodeURIComponent(url.pathname)
    if (url.pathname.startsWith('//') || decoded.startsWith('//') || decoded.includes('\\')) return FALLBACK
    return `${url.pathname}${url.search}${url.hash}`
  } catch {
    return FALLBACK
  }
}

/** Sends the browser to sign in, coming back to the current page afterwards. */
export function goToSignIn(): void {
  window.location.assign(signInHref(`${window.location.pathname}${window.location.search}`))
}

/** The sign-in URL that comes back to `path` afterwards. */
export function signInHref(path: string): string {
  return `/signin?next=${encodeURIComponent(safeReturnPath(path))}`
}
