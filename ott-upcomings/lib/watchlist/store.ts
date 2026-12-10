// The signed-in user's watchlist ids, shared by every WatchlistButton and by
// any view that highlights followed titles (the calendar, say). `ids` is every
// title on any list; `defaultIds` and `otherIds` split it by the default list
// and the named lists. It is an external store, so filling it never re-renders
// or delays catalog content.
import { useSyncExternalStore } from 'react'
import { api } from '@/lib/auth/client'

export type WatchlistStatus = 'unknown' | 'signed-out' | 'ready'

export interface WatchlistState {
  status: WatchlistStatus
  /** Titles on any of the user's lists: these show the filled state. */
  ids: ReadonlySet<number>
  /** Titles on the default list, which the bookmark adds to and removes from. */
  defaultIds: ReadonlySet<number>
  /** Titles on at least one named (non-default) list. */
  otherIds: ReadonlySet<number>
  /** The last failure, shown once as a toast. */
  message: string | null
}

export type ToggleResult = 'added' | 'removed' | 'signed-out' | 'failed' | 'busy'

const INITIAL: WatchlistState = {
  status: 'unknown',
  ids: new Set(),
  defaultIds: new Set(),
  otherIds: new Set(),
  message: null,
}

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

function union(a: ReadonlySet<number>, b: ReadonlySet<number>): ReadonlySet<number> {
  return new Set([...a, ...b])
}

/** State with the given list memberships and `ids` recomputed from them. */
function withLists(
  base: WatchlistState,
  defaultIds: ReadonlySet<number>,
  otherIds: ReadonlySet<number>,
): WatchlistState {
  return { ...base, defaultIds, otherIds, ids: union(defaultIds, otherIds) }
}

/**
 * Fills the store from the server: null when signed out, else the default
 * list's ids and the ids on named lists (none when omitted).
 */
export function hydrateWatchlist(defaultIds: readonly number[] | null, otherIds: readonly number[] = []): void {
  setState(
    defaultIds === null
      ? { ...INITIAL, status: 'signed-out' }
      : withLists({ ...INITIAL, status: 'ready' }, new Set(defaultIds), new Set(otherIds)),
  )
}

/** Records one title's list membership after the list picker changed it. */
export function setTitleLists(id: number, onDefault: boolean, onOther: boolean): void {
  if (state.status !== 'ready') return
  setState(withLists(state, withId(state.defaultIds, id, onDefault), withId(state.otherIds, id, onOther)))
}

/** Shows a failure message as a toast. */
export function showWatchlistMessage(message: string): void {
  setState({ ...state, message })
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
 * Adds the title to, or removes it from, the default list at once, then
 * confirms with the API. On failure the change is rolled back and a message is
 * set. Signed-out users get 'signed-out' so the caller can send them to sign in.
 */
export async function toggleWatchlist(id: number, preferredPlatform?: string): Promise<ToggleResult> {
  if (state.status === 'signed-out') return 'signed-out'
  if (state.status !== 'ready' || pending.has(id)) return 'busy'
  const adding = !state.defaultIds.has(id)
  pending.add(id)
  setState({ ...withLists(state, withId(state.defaultIds, id, adding), state.otherIds), message: null })
  const res = adding
    ? await api('PUT', '/api/watchlist', {
        title_id: id,
        ...(preferredPlatform ? { preferred_platform: preferredPlatform } : {}),
      })
    : await api('DELETE', `/api/watchlist?title_id=${id}`)
  pending.delete(id)
  if (res.ok) return adding ? 'added' : 'removed'
  setState({
    ...withLists(state, withId(state.defaultIds, id, !adding), state.otherIds),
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

/** Whether one title is on the default list; re-renders only that subscriber on change. */
export function useIsOnDefault(id: number): boolean {
  return useSyncExternalStore(
    subscribe,
    () => state.defaultIds.has(id),
    () => false,
  )
}

/** Whether one title is on any list; re-renders only that subscriber on change. */
export function useIsWatched(id: number): boolean {
  return useSyncExternalStore(
    subscribe,
    () => state.ids.has(id),
    () => false,
  )
}
