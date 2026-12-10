import { createHash, timingSafeEqual } from 'node:crypto'
import { revalidateTag } from 'next/cache'
import { catalogTag } from '@/lib/catalog/api'
import { createTokenBucket } from '@/lib/token-bucket'

const MAX_BODY_BYTES = 16 << 10
const NO_STORE = { 'Cache-Control': 'no-store' }

const digest = (text: string) => createHash('sha256').update(text).digest()

// Missing or wrong tokens share one bucket, like the Go admin job gate, so they never limit the sync's own calls.
const badTokens = createTokenBucket({ perMinute: 10, burst: 5 })

function fail(status: number, code: string, message: string, headers: Record<string, string> = {}) {
  return Response.json({ error: { code, message } }, { status, headers: { ...NO_STORE, ...headers } })
}

/**
 * POST /api/internal/revalidate: drops the cached catalog after a sync changed
 * it. Needs the sync token; never cached; bodies are refused, not read.
 */
export function POST(request: Request) {
  if (Number(request.headers.get('Content-Length') ?? 0) > MAX_BODY_BYTES) {
    return fail(413, 'payload_too_large', 'The request body is too large.')
  }
  const token = process.env.SYNC_TOKEN
  if (!token || token.length < 32) {
    return fail(503, 'sync_disabled', 'Sync is disabled.')
  }
  const header = request.headers.get('Authorization') ?? ''
  if (!timingSafeEqual(digest(header), digest(`Bearer ${token}`))) {
    const { allowed, retryAfterSeconds } = badTokens.take()
    return allowed
      ? fail(401, 'unauthorized', 'A valid bearer token is required.')
      : fail(429, 'rate_limited', 'Too many requests. Try again later.', { 'Retry-After': String(retryAfterSeconds) })
  }
  revalidateTag(catalogTag, { expire: 0 })
  return new Response(null, { status: 204, headers: NO_STORE })
}
