import { cn } from 'cn'

/** Shared look of the watchlist control, also used by the signed-out link. */
export function watchlistButtonClass(variant: 'icon' | 'full', watched: boolean): string {
  return cn(
    'inline-flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-full border border-border bg-background/80 text-sm font-semibold hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
    variant === 'full' && 'px-5',
    watched && 'border-signal-ink text-signal-ink',
  )
}
