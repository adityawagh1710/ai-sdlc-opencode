import { cookies, headers } from 'next/headers'
import { SESSION_COOKIE } from '@/lib/auth/server'
import { signInHref } from '@/lib/return-path'
import { cn } from 'cn'
import { BOOKMARK_SYMBOL_ID } from './BookmarkSprite'
import { watchlistButtonClass } from './button-style'
import { WatchlistButton, type WatchlistButtonProps } from './WatchlistButton'

/** Request header the proxy sets to the page's path and query, for sign-in return links. */
export const RETURN_PATH_HEADER = 'x-return-path'

/**
 * The watchlist control for a title. Signed-out visitors get a plain link to
 * sign in that comes back to this page, with no client JavaScript, so catalog
 * pages stay light; with a session cookie it is the interactive button.
 */
export async function WatchlistToggle(props: WatchlistButtonProps) {
  if ((await cookies()).has(SESSION_COOKIE)) return <WatchlistButton {...props} />
  const { titleId, titleName, variant = 'icon', className } = props
  const label = `Add ${titleName} to watchlist`
  const back = (await headers()).get(RETURN_PATH_HEADER) ?? '/'
  return (
    <a
      href={signInHref(back)}
      aria-label={variant === 'icon' ? label : undefined}
      title={variant === 'icon' ? label : undefined}
      data-watchlist-button={titleId}
      data-state="signed-out"
      className={cn(watchlistButtonClass(variant, false), className)}
    >
      <svg aria-hidden="true" className="size-5">
        <use href={`#${BOOKMARK_SYMBOL_ID}`} />
      </svg>
      {variant === 'full' && <span>Add to watchlist</span>}
    </a>
  )
}
