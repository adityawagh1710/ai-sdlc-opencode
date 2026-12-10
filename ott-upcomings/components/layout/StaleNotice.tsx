'use client'

import { useState } from 'react'

/**
 * "Data may be out of date", dismissible for this page view only: the dismissal
 * lives in React state, never in browser storage (web-security-policy allows
 * only the theme there), so it returns on reload while the data is still stale.
 */
export function StaleNotice() {
  const [dismissed, setDismissed] = useState(false)
  if (dismissed) return null
  return (
    <p role="status" className="flex items-center justify-end gap-1 text-xs font-medium text-signal-ink">
      Data may be out of date
      <button
        type="button"
        onClick={() => setDismissed(true)}
        aria-label="Dismiss out-of-date notice"
        className="rounded px-1 leading-none hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
      >
        ×
      </button>
    </p>
  )
}
