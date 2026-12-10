import { cn } from 'cn'

/**
 * Shared look of the watchlist control, also used by the signed-out link. The
 * base look is the `watchlist-control` class in globals.css, so the up to two
 * dozen controls on a catalog page don't each repeat a long utility list.
 */
export function watchlistButtonClass(variant: 'icon' | 'full', watched: boolean): string {
  return cn('watchlist-control', variant === 'full' && 'px-5', watched && 'border-signal-ink text-signal-ink')
}
