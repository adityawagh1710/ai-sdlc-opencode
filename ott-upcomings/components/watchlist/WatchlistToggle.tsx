import { cookies, headers } from 'next/headers'
import { SESSION_COOKIE } from '@/lib/auth/server'
import { signInHref } from '@/lib/return-path'
import { cn } from 'cn'
import { BOOKMARK_SYMBOL_ID, LIST_PLUS_SYMBOL_ID } from './BookmarkSprite'
import { watchlistButtonClass } from './button-style'
import { SaveToList } from './SaveToList'
import { WatchlistButton, type WatchlistButtonProps } from './WatchlistButton'

/** Request header the proxy sets to the page's path and query, for sign-in return links. */
export const RETURN_PATH_HEADER = 'x-return-path'

/**
 * The watchlist control for a title, with its "Save to list..." control beside
 * it. Signed-out visitors get plain links to sign in that come back to this
 * page, with no client JavaScript, so catalog pages stay light; with a session
 * cookie they are the interactive button and the lazily loaded list picker.
 */
export async function WatchlistToggle(props: WatchlistButtonProps) {
  const { titleId, titleName, variant = 'icon', className } = props
  if ((await cookies()).has(SESSION_COOKIE))
    return (
      <div className={cn('flex gap-2', className)}>
        <WatchlistButton {...props} className={undefined} />
        <SaveToList titleId={titleId} titleName={titleName} />
      </div>
    )
  const label = `Add ${titleName} to watchlist`
  const listLabel = `Save ${titleName} to a list`
  const href = signInHref((await headers()).get(RETURN_PATH_HEADER) ?? '/')
  return (
    <div className={cn('flex gap-2', className)}>
      <a
        href={href}
        aria-label={variant === 'icon' ? label : undefined}
        title={variant === 'icon' ? label : undefined}
        data-watchlist-button={titleId}
        data-state="signed-out"
        className={watchlistButtonClass(variant, false)}
      >
        <svg aria-hidden="true" className="size-5">
          <use href={`#${BOOKMARK_SYMBOL_ID}`} />
        </svg>
        {variant === 'full' && <span>Add to watchlist</span>}
      </a>
      <a
        href={href}
        aria-label={listLabel}
        title={listLabel}
        data-save-to-list={titleId}
        className={watchlistButtonClass('icon', false)}
      >
        <svg aria-hidden="true" className="size-5">
          <use href={`#${LIST_PLUS_SYMBOL_ID}`} />
        </svg>
      </a>
    </div>
  )
}
