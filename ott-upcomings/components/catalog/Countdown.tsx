'use client'

import { useSyncExternalStore } from 'react'
import { getNow, subscribe } from '@/lib/ticker'

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

// formatRemaining shows days and hours, plus minutes when detailed. Under an
// hour on a card it reads "<1h"; at or past the instant it reads "Out now".
export function formatRemaining(ms: number, detailed = false): string {
  if (ms <= 0) return 'Out now'
  const d = Math.floor(ms / DAY)
  const h = Math.floor((ms % DAY) / HOUR)
  const m = Math.floor((ms % HOUR) / MINUTE)
  const parts = [d ? `${d}d` : '', d || h ? `${h}h` : '', detailed ? `${m}m` : ''].filter(Boolean)
  return parts.length ? parts.join(' ') : '<1h'
}

interface CountdownProps {
  target: string
  serverNow: number
  detailed?: boolean
}

// Countdown renders the server-computed remaining time first (so hydration
// matches), then follows the shared ticker.
export function Countdown({ target, serverNow, detailed = false }: CountdownProps) {
  const now = useSyncExternalStore(subscribe, getNow, () => serverNow)
  const remaining = Date.parse(target) - now
  const label = formatRemaining(remaining, detailed)
  return (
    <span role="timer" className="tabular-nums text-sm font-medium">
      {remaining > 0 ? `in ${label}` : label}
    </span>
  )
}
