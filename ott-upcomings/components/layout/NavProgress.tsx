'use client'

import { useLinkStatus } from 'next/link'

/**
 * Renders a thin top-of-viewport progress hairline while its enclosing
 * Next.js `<Link>` navigation is pending. Animations use `transform` and
 * `opacity` only and wait 120 ms so instant navigations never flicker.
 */
export function NavProgress() {
  const { pending } = useLinkStatus()
  if (!pending) return null
  return (
    <span
      data-slot="nav-progress"
      aria-hidden="true"
      className="nav-progress-bar pointer-events-none fixed inset-x-0 top-0 z-50 h-0.5 bg-primary"
    />
  )
}
