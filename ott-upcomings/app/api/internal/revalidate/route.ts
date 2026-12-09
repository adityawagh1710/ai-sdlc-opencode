import { createHash, timingSafeEqual } from 'node:crypto'
import { revalidateTag } from 'next/cache'
import { catalogTag } from '@/lib/catalog/api'

const digest = (text: string) => createHash('sha256').update(text).digest()

export function POST(request: Request) {
  const token = process.env.SYNC_TOKEN
  if (!token || token.length < 32) {
    return Response.json({ error: { code: 'sync_disabled', message: 'Sync is disabled.' } }, { status: 503 })
  }
  const header = request.headers.get('Authorization') ?? ''
  if (!timingSafeEqual(digest(header), digest(`Bearer ${token}`))) {
    return Response.json(
      { error: { code: 'unauthorized', message: 'A valid bearer token is required.' } },
      { status: 401 },
    )
  }
  revalidateTag(catalogTag, { expire: 0 })
  return new Response(null, { status: 204 })
}
