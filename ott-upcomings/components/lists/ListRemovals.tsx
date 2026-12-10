'use client'

import { X } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { createContext, useContext, type ReactNode } from 'react'
import { useDeferredRemovals, type DeferredRemovals } from './useDeferredRemovals'

const RemovalsContext = createContext<DeferredRemovals | null>(null)

export function useRemovals(): DeferredRemovals {
  const ctx = useContext(RemovalsContext)
  if (!ctx) throw new Error('useRemovals must be used inside RemovalsProvider')
  return ctx
}

const toastClass =
  'flex items-center gap-3 rounded-lg border border-border bg-popover p-3 text-sm text-popover-foreground shadow-lg'

/** Holds a list page's deferred removals and shows their Undo and error toasts. */
export function RemovalsProvider({ listId, children }: { listId: number; children: ReactNode }) {
  const router = useRouter()
  const removals = useDeferredRemovals(listId, router.refresh)
  const { pending, error, undo, dismissError } = removals
  return (
    <RemovalsContext.Provider value={removals}>
      {children}
      <div
        role="status"
        aria-live="polite"
        className="fixed bottom-4 left-1/2 z-50 grid w-80 max-w-[calc(100vw-2rem)] -translate-x-1/2 gap-2"
      >
        {pending.map((p) => (
          <div key={p.titleId} className={toastClass}>
            <p className="min-w-0 flex-1 truncate">Removed {p.name}</p>
            <button
              type="button"
              onClick={() => undo(p.titleId)}
              className="rounded px-2 py-1 font-semibold text-signal-ink hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
            >
              Undo
            </button>
          </div>
        ))}
        {error && (
          <div role="alert" className={toastClass}>
            <p className="flex-1">{error}</p>
            <button
              type="button"
              onClick={dismissError}
              className="rounded p-1 hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
            >
              <X aria-hidden="true" className="size-4" />
              <span className="sr-only">Dismiss</span>
            </button>
          </div>
        )}
      </div>
    </RemovalsContext.Provider>
  )
}

/** A list item that disappears while its title is being removed. */
export function RemovableItem({ titleId, children }: { titleId: number; children: ReactNode }) {
  return useRemovals().hidden.has(titleId) ? null : <li className="grid content-start">{children}</li>
}

/** A titled group that disappears once every title in it is being removed. */
export function RemovableSection({ ids, children }: { ids: readonly number[]; children: ReactNode }) {
  const { hidden } = useRemovals()
  return ids.every((id) => hidden.has(id)) ? null : <>{children}</>
}

interface SummaryProps {
  /** Every title id on the list. */
  ids: readonly number[]
  next: { titleId: number; name: string; when: string } | null
}

/** "N titles · next: <title> <when>", counting titles being removed as gone. */
export function ListSummary({ ids, next }: SummaryProps) {
  const { hidden } = useRemovals()
  const count = ids.filter((id) => !hidden.has(id)).length
  return (
    <p className="text-sm text-muted-foreground">
      {count} {count === 1 ? 'title' : 'titles'}
      {next && !hidden.has(next.titleId) && (
        <>
          {' · next: '}
          <span className="font-medium text-foreground">{next.name}</span> {next.when}
        </>
      )}
    </p>
  )
}
