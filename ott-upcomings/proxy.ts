import { NextResponse, type NextRequest } from 'next/server'
import { securityHeaders } from './lib/security-headers'

export function proxy(request: NextRequest) {
  const nonce = Buffer.from(crypto.randomUUID()).toString('base64')
  const headers = securityHeaders(
    nonce,
    process.env.NODE_ENV === 'development',
    !!process.env.APP_URL?.startsWith('https://'),
  )
  const forwarded = new Headers(request.headers)
  forwarded.set('x-nonce', nonce)
  // Set here, never taken from the client: signed-out watchlist links return to this page.
  forwarded.set('x-return-path', `${request.nextUrl.pathname}${request.nextUrl.search}`)
  const policy = headers.get('Content-Security-Policy')
  if (!policy) throw new Error('Missing content security policy')
  forwarded.set('Content-Security-Policy', policy)
  const response = NextResponse.next({ request: { headers: forwarded } })
  headers.forEach((value, key) => response.headers.set(key, value))
  return response
}
