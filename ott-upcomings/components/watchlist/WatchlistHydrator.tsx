'use client'

import { X } from 'lucide-react'
import { useEffect } from 'react'
import { dismissWatchlistMessage, hydrateWatchlist, useWatchlist } from '@/lib/watchlist/store'
import { SaveToListActivator } from './SaveToListActivator'

const TOAST_MS = 6000

interface Props {
  /** Default-list title ids, or null when signed out. */
  ids: readonly number[] | null
  /** Title ids on named lists. */
  otherIds?: readonly number[]
}

/** Fills the watchlist store once the ids arrive, and shows rollback messages as a toast. */
export function WatchlistHydrator({ ids, otherIds }: Props) {
  const { message } = useWatchlist()

  useEffect(() => {
    hydrateWatchlist(ids, otherIds)
  }, [ids, otherIds])

  useEffect(() => {
    if (!message) return
    const id = setTimeout(dismissWatchlistMessage, TOAST_MS)
    return () => clearTimeout(id)
  }, [message])

  return (
    <>
      <SaveToListActivator />
      <div role="status" aria-live="polite" className="fixed right-4 bottom-4 z-50 w-80 max-w-[calc(100vw-2rem)]">
        {message && (
          <div className="flex items-start gap-3 rounded-lg border border-border bg-popover p-4 text-sm text-popover-foreground shadow-lg">
            <p className="flex-1">{message}</p>
            <button
              type="button"
              onClick={dismissWatchlistMessage}
              className="rounded p-1 hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
            >
              <X aria-hidden="true" className="size-4" />
              <span className="sr-only">Dismiss</span>
            </button>
          </div>
        )}
      </div>
    </>
  )
}
