const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 365 * 86_400],
  ['month', 30 * 86_400],
  ['week', 7 * 86_400],
  ['day', 86_400],
  ['hour', 3_600],
  ['minute', 60],
]

const relative = new Intl.RelativeTimeFormat('en-IN', { numeric: 'auto' })
const istStamp = new Intl.DateTimeFormat('en-IN', {
  timeZone: 'Asia/Kolkata',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
})

// formatRelativeTime renders a past instant as "5 hours ago", "yesterday" or
// "just now" (under a minute, or clock skew putting it in the future).
export function formatRelativeTime(iso: string, now: number): string {
  const seconds = Math.round((Date.parse(iso) - now) / 1000)
  if (seconds > -60) return 'just now'
  for (const [unit, size] of UNITS) {
    if (-seconds >= size) return relative.format(Math.trunc(seconds / size), unit)
  }
  return 'just now'
}

export function formatIstStamp(iso: string): string {
  return `${istStamp.format(new Date(iso))} IST`
}

/** Matches the server's 36-hour rule (internal/db.StaleAfter) behind /api/health's sync field. */
export const STALE_AFTER_MS = 36 * 3_600_000

/** True when the last sync is more than 36 hours before `now`. */
export function isStale(iso: string, now: number): boolean {
  return now - Date.parse(iso) > STALE_AFTER_MS
}
