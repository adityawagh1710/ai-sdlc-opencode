// The signed-in user's watchlist ids, shared by every WatchlistButton and by
// any view that highlights followed titles (the calendar, say). `ids` is the
// default list, which the bookmark toggles; `otherIds` holds titles on named
// lists. It is an external store, so filling it never re-renders or delays
// catalog content.
import { useSyncExternalStore } from 'react'
import { api } from '@/lib/auth/client'

export type WatchlistStatus = 'unknown' | 'signed-out' | 'ready'

export interface WatchlistState {
  status: WatchlistStatus
  ids: ReadonlySet<number>
  /** Titles on at least one named (non-default) list. */
  otherIds: ReadonlySet<number>
  /** The last failure, shown once as a toast. */
  message: string | null
}

export type ToggleResult = 'added' | 'removed' | 'signed-out' | 'failed' | 'busy'

const INITIAL: WatchlistState = { status: 'unknown', ids: new Set(), otherIds: new Set(), message: null }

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

/**
 * Fills the store from the server: default-list ids and named-list ids, or null
 * when signed out. Titles with a toggle still in flight keep their optimistic
 * state, and a pending rollback message survives the refresh.
 */
export function hydrateWatchlist(ids: readonly number[] | null, otherIds: readonly number[] = []): void {
  if (ids === null) {
    setState({ ...INITIAL, status: 'signed-out' })
    return
  }
  let next: ReadonlySet<number> = new Set(ids)
  for (const id of pending) next = withId(next, id, state.ids.has(id))
  setState({ status: 'ready', ids: next, otherIds: new Set(otherIds), message: state.message })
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

/** Whether one title is on any list; re-renders only that subscriber on change. */
export function useIsWatched(id: number): boolean {
  return useSyncExternalStore(
    subscribe,
    () => state.ids.has(id) || state.otherIds.has(id),
    () => false,
  )
}

/**
 * Records one title's list membership after the list picker changed it, or
 * shows the picker's failure message; ignored until the store is ready.
 */
export function setTitleLists(id: number, onDefault: boolean, onOther: boolean, message: string | null = null): void {
  if (state.status === 'ready')
    setState({
      ...state,
      ids: withId(state.ids, id, onDefault),
      otherIds: withId(state.otherIds, id, onOther),
      message,
    })
}
