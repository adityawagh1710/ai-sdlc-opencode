import { cookies } from 'next/headers'
import { SESSION_COOKIE } from '@/lib/auth/server'
import { watchlistIds, type WatchlistIds } from '@/lib/watchlist/server'
import { WatchlistHydrator } from './WatchlistHydrator'

/**
 * Loads the signed-in user's watchlist ids into the client store. The layout
 * renders it in its own Suspense boundary beside the page, never around it,
 * so catalog content is never held back by watchlist data. Without a session
 * cookie it renders nothing: signed-out pages carry no watchlist client code.
 */
export async function WatchlistProvider() {
  if (!(await cookies()).has(SESSION_COOKIE)) return null
  let ids: WatchlistIds | null = null
  try {
    ids = await watchlistIds()
  } catch {
    // Account service down: behave as signed out rather than break the page.
  }
  return <WatchlistHydrator ids={ids?.defaultIds ?? null} otherIds={ids?.otherIds} />
}
