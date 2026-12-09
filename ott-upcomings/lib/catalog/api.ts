import type { ListResponse, TitleDetail } from '@/app/_preview/types'

export const catalogTag = 'catalog'

export class CatalogNotFound extends Error {}

// Marks reads as the server's own (see instrumentation.ts), so they skip the
// per-visitor rate limits that every render would otherwise share over loopback.
export function internalHeaders(): Record<string, string> {
  const token = process.env.CATALOG_INTERNAL_TOKEN
  return token ? { 'X-Catalog-Internal': token } : {}
}

async function readCatalog<T>(path: string): Promise<T> {
  try {
    const origin = `http://127.0.0.1:${process.env.PORT || '3000'}`
    const health = await fetch(`${origin}/api/health`, {
      cache: 'no-store',
      redirect: 'error',
      headers: internalHeaders(),
    })
    const revision = health.headers.get('x-catalog-revision')
    if (!health.ok || !revision) throw new Error('Missing catalog revision')
    const response = await fetch(`${origin}/api/releases${path}`, {
      headers: { 'X-Catalog-Revision': revision, ...internalHeaders() },
      next: { revalidate: 300, tags: [catalogTag] },
      redirect: 'error',
    })
    if (response.status === 404) throw new CatalogNotFound('Title not found.')
    if (response.ok) return (await response.json()) as T
  } catch (error) {
    if (error instanceof CatalogNotFound) throw error
  }
  throw new Error('The catalog is unavailable. Please try again.')
}

export function listReleases(params = new URLSearchParams()) {
  return readCatalog<ListResponse>(params.size ? `?${params}` : '')
}

export interface CalendarResponse {
  month: string
  days: { date: string; count: number }[]
  month_only_count: number
  last_updated: string | null
}

export function getCalendar(params: URLSearchParams) {
  return readCatalog<CalendarResponse>(`/calendar?${params}`)
}

export function getTitle(id: number) {
  return readCatalog<TitleDetail>(`/${id}`)
}
