'use client'

import { Bookmark, BookmarkCheck } from 'lucide-react'
import { lazy, Suspense } from 'react'
import { goToSignIn } from '@/lib/return-path'
import { toggleWatchlist, useIsWatched, useWatchlist } from '@/lib/watchlist/store'
import { cn } from 'cn'
import { watchlistButtonClass } from './button-style'

export interface WatchlistButtonProps {
  titleId: number
  titleName: string
  /** Platform to remember with the entry (the detail page passes the one in view). */
  preferredPlatform?: string
  /** 'icon' on cards; 'full' with a text label on the hero and detail page. */
  variant?: 'icon' | 'full'
  className?: string
}

/**
 * Adds a title to, or removes it from, the default list at once; the store
 * rolls back and shows a toast if the API refuses. It looks filled while the
 * title is on any list. Signed-out visitors go to sign in and come back here.
 */
export function WatchlistButton({
  titleId,
  titleName,
  preferredPlatform,
  variant = 'icon',
  className,
}: WatchlistButtonProps) {
  const { status, ids } = useWatchlist()
  const watched = useIsWatched(titleId)
  const onDefault = ids.has(titleId)

  const onClick = async () => {
    const result = await toggleWatchlist(titleId, preferredPlatform)
    if (result === 'signed-out') goToSignIn()
  }

  const label = onDefault ? `Remove ${titleName} from watchlist` : `Add ${titleName} to watchlist`
  const Icon = watched ? BookmarkCheck : Bookmark
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={status === 'ready' ? onDefault : undefined}
      aria-label={variant === 'icon' ? label : undefined}
      title={variant === 'icon' ? label : undefined}
      data-watchlist-button={titleId}
      data-state={status}
      className={cn(watchlistButtonClass(variant, watched), className)}
    >
      <Icon aria-hidden="true" className="size-5" />
      {variant === 'full' && <span>{onDefault ? 'On your watchlist' : 'Add to watchlist'}</span>}
    </button>
  )
}

const SaveToList = lazy(() => import('./SaveToList').then((m) => ({ default: m.SaveToList })))

/**
 * Space for the "Save to list" control, which loads only once the store knows
 * the visitor is signed in, so its code never joins a page's first-load JS.
 */
export function SaveToListSlot({ titleId, titleName }: Pick<WatchlistButtonProps, 'titleId' | 'titleName'>) {
  const { status } = useWatchlist()
  const placeholder = <span aria-hidden="true" className={cn(watchlistButtonClass('icon', false), 'invisible')} />
  if (status !== 'ready') return placeholder
  return (
    <Suspense fallback={placeholder}>
      <SaveToList titleId={titleId} titleName={titleName} />
    </Suspense>
  )
}
