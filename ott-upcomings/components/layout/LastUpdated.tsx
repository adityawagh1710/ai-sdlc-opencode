import { listReleases } from '@/lib/catalog/api'
import { formatIstStamp, formatRelativeTime, isStale } from '@/lib/catalog/freshness'
import { StaleNotice } from './StaleNotice'

export function LastUpdatedView({ lastUpdated, now }: { lastUpdated: string | null; now: number }) {
  if (!lastUpdated) return <p className="text-xs text-muted-foreground">Last updated: not synced yet</p>
  const stamp = formatIstStamp(lastUpdated)
  const ago = formatRelativeTime(lastUpdated, now)
  return (
    <>
      <p className="text-xs text-muted-foreground">
        Last updated{' '}
        <time dateTime={lastUpdated} title={stamp} aria-label={`${ago}, ${stamp}`}>
          {ago}
        </time>
      </p>
      {isStale(lastUpdated, now) && <StaleNotice />}
    </>
  )
}

type Freshness = { ok: true; lastUpdated: string | null; now: number } | { ok: false }

async function readFreshness(): Promise<Freshness> {
  try {
    const { last_updated } = await listReleases(new URLSearchParams({ page_size: '1' }))
    return { ok: true, lastUpdated: last_updated, now: Date.now() }
  } catch {
    return { ok: false }
  }
}

// LastUpdated reads freshness from the cached catalog list; a catalog outage
// hides it rather than breaking the header.
export async function LastUpdated() {
  const f = await readFreshness()
  return f.ok ? <LastUpdatedView lastUpdated={f.lastUpdated} now={f.now} /> : null
}
