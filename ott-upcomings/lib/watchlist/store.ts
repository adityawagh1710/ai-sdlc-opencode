// The signed-in user's watchlist ids, shared by every WatchlistButton and by
// any view that highlights followed titles (the calendar, say). It is an
// external store, so filling it never re-renders or delays catalog content.
import { useSyncExternalStore } from 'react'
import { api } from '@/lib/auth/client'

export type WatchlistStatus = 'unknown' | 'signed-out' | 'ready'

export interface WatchlistState {
  status: WatchlistStatus
  ids: ReadonlySet<number>
  /** The last failure, shown once as a toast. */
  message: string | null
}

export type ToggleResult = 'added' | 'removed' | 'signed-out' | 'failed' | 'busy'

const INITIAL: WatchlistState = { status: 'unknown', ids: new Set(), message: null }

let state = INITIAL
const listeners = new Set<() => void>()
const pending = new Set<number>()

function setState(next: WatchlistState) {
  state = next
  for (const l of listeners) l()
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

function withId(ids: ReadonlySet<number>, id: number, on: boolean): ReadonlySet<number> {
  const next = new Set(ids)
  if (on) next.add(id)
  else next.delete(id)
  return next
}

/** Fills the store from the server: the ids, or null when signed out. */
export function hydrateWatchlist(ids: readonly number[] | null): void {
  setState(ids === null ? { ...INITIAL, status: 'signed-out' } : { status: 'ready', ids: new Set(ids), message: null })
}

/** Back to the unknown state; for tests. */
export function resetWatchlist(): void {
  pending.clear()
  setState(INITIAL)
}

export function dismissWatchlistMessage(): void {
  if (state.message !== null) setState({ ...state, message: null })
}

/**
 * Adds or removes a title at once, then confirms with the API. On failure the
 * change is rolled back and a message is set. Signed-out users get 'signed-out'
 * so the caller can send them to sign in.
 */
export async function toggleWatchlist(id: number, preferredPlatform?: string): Promise<ToggleResult> {
  if (state.status === 'signed-out') return 'signed-out'
  if (state.status !== 'ready' || pending.has(id)) return 'busy'
  const adding = !state.ids.has(id)
  pending.add(id)
  setState({ ...state, ids: withId(state.ids, id, adding), message: null })
  const res = adding
    ? await api('PUT', '/api/watchlist', {
        title_id: id,
        ...(preferredPlatform ? { preferred_platform: preferredPlatform } : {}),
      })
    : await api('DELETE', `/api/watchlist?title_id=${id}`)
  pending.delete(id)
  if (res.ok) return adding ? 'added' : 'removed'
  setState({
    ...state,
    ids: withId(state.ids, id, !adding),
    message: adding
      ? `Couldn't add to your watchlist. ${res.error}`
      : `Couldn't remove from your watchlist. ${res.error}`,
  })
  return 'failed'
}

export function getWatchlistState(): WatchlistState {
  return state
}

function serverSnapshot(): WatchlistState {
  return INITIAL
}

/** The watchlist state, re-rendering on change. */
export function useWatchlist(): WatchlistState {
  return useSyncExternalStore(subscribe, getWatchlistState, serverSnapshot)
}

/** Whether one title is followed; re-renders only that subscriber on change. */
export function useIsWatched(id: number): boolean {
  return useSyncExternalStore(
    subscribe,
    () => state.ids.has(id),
    () => false,
  )
}
