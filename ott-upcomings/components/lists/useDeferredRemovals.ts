'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '@/lib/auth/client'

/** How long the Undo toast stays before a removal is sent. */
export const UNDO_MS = 5000

export interface PendingRemoval {
  titleId: number
  name: string
}

export interface DeferredRemovals {
  /** Titles to keep off screen: waiting to be sent, or sent. */
  hidden: ReadonlySet<number>
  /** Removals still inside their Undo window, oldest first. */
  pending: readonly PendingRemoval[]
  /** The last failed removal's message, or null. */
  error: string | null
  remove: (titleId: number, name: string) => void
  undo: (titleId: number) => void
  dismissError: () => void
}

const itemPath = (listId: number, titleId: number) => `/api/lists/${listId}/items/${titleId}`

/**
 * Removes titles from a list after an Undo window. The DELETE is only sent
 * when the window ends, so Undo needs no request and keeps the entry as it
 * was. Removals still waiting when the page is hidden or the list unmounts
 * are sent with keepalive so they survive navigation. A refused removal
 * brings the title back and sets an error. onCommitted runs after each
 * successful removal.
 */
export function useDeferredRemovals(listId: number, onCommitted: () => void): DeferredRemovals {
  const [hidden, setHidden] = useState<ReadonlySet<number>>(new Set())
  const [pending, setPending] = useState<readonly PendingRemoval[]>([])
  const [error, setError] = useState<string | null>(null)
  const timers = useRef(new Map<number, ReturnType<typeof setTimeout>>())
  const committed = useRef(onCommitted)
  useEffect(() => {
    committed.current = onCommitted
  }, [onCommitted])

  const show = useCallback((titleId: number) => {
    setHidden((prev) => new Set([...prev].filter((id) => id !== titleId)))
  }, [])

  const settle = useCallback((titleId: number) => {
    clearTimeout(timers.current.get(titleId))
    timers.current.delete(titleId)
    setPending((prev) => prev.filter((p) => p.titleId !== titleId))
  }, [])

  const commit = useCallback(
    async (titleId: number, name: string) => {
      settle(titleId)
      const res = await api('DELETE', itemPath(listId, titleId))
      if (res.ok) return committed.current()
      show(titleId)
      setError(`Couldn't remove ${name}. ${res.error}`)
    },
    [listId, settle, show],
  )

  const remove = useCallback(
    (titleId: number, name: string) => {
      if (timers.current.has(titleId)) return
      setError(null)
      setHidden((prev) => new Set(prev).add(titleId))
      setPending((prev) => [...prev, { titleId, name }])
      timers.current.set(
        titleId,
        setTimeout(() => void commit(titleId, name), UNDO_MS),
      )
    },
    [commit],
  )

  const undo = useCallback(
    (titleId: number) => {
      if (!timers.current.has(titleId)) return
      settle(titleId)
      show(titleId)
    },
    [settle, show],
  )

  useEffect(() => {
    const live = timers.current
    const flush = () => {
      for (const [titleId, timer] of live) {
        clearTimeout(timer)
        void fetch(itemPath(listId, titleId), { method: 'DELETE', credentials: 'same-origin', keepalive: true }).catch(
          () => undefined,
        )
      }
      live.clear()
    }
    window.addEventListener('pagehide', flush)
    return () => {
      window.removeEventListener('pagehide', flush)
      flush()
    }
  }, [listId])

  return { hidden, pending, error, remove, undo, dismissError: useCallback(() => setError(null), []) }
}
