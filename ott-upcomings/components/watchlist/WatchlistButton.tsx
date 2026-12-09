'use client'

import { Bookmark, BookmarkCheck } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { signInHref } from '@/lib/return-path'
import { toggleWatchlist, useIsWatched, useWatchlist } from '@/lib/watchlist/store'
import { cn } from 'cn'

interface WatchlistButtonProps {
  titleId: number
  titleName: string
  /** Platform to remember with the entry (the detail page passes the one in view). */
  preferredPlatform?: string
  /** 'icon' on cards; 'full' with a text label on the hero and detail page. */
  variant?: 'icon' | 'full'
  className?: string
}

/**
 * Adds or removes a title at once; the store rolls back and shows a toast if
 * the API refuses. Signed-out visitors go to sign in and come back here.
 */
export function WatchlistButton({
  titleId,
  titleName,
  preferredPlatform,
  variant = 'icon',
  className,
}: WatchlistButtonProps) {
  const router = useRouter()
  const { status } = useWatchlist()
  const watched = useIsWatched(titleId)

  const onClick = async () => {
    const result = await toggleWatchlist(titleId, preferredPlatform)
    if (result === 'signed-out') router.push(signInHref(`${window.location.pathname}${window.location.search}`))
  }

  const label = watched ? `Remove ${titleName} from watchlist` : `Add ${titleName} to watchlist`
  const Icon = watched ? BookmarkCheck : Bookmark
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={status === 'ready' ? watched : undefined}
      aria-label={variant === 'icon' ? label : undefined}
      title={variant === 'icon' ? label : undefined}
      data-watchlist-button={titleId}
      data-state={status}
      className={cn(
        'inline-flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-full border border-border bg-background/80 text-sm font-semibold hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
        variant === 'full' && 'px-5',
        watched && 'border-signal-ink text-signal-ink',
        className,
      )}
    >
      <Icon aria-hidden="true" className="size-5" />
      {variant === 'full' && <span>{watched ? 'On your watchlist' : 'Add to watchlist'}</span>}
    </button>
  )
}
