import { watchlistIds } from '@/lib/watchlist/server'
import { WatchlistHydrator } from './WatchlistHydrator'

/**
 * Loads the signed-in user's watchlist ids into the client store. The layout
 * renders it in its own Suspense boundary beside the page, never around it,
 * so catalog content is never held back by watchlist data.
 */
export async function WatchlistProvider() {
  let ids: number[] | null = null
  try {
    ids = await watchlistIds()
  } catch {
    // Account service down: behave as signed out rather than break the page.
  }
  return <WatchlistHydrator ids={ids} />
}
