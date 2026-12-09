import type { Release, TitleSummary } from '@/app/_preview/types'

export type Bucket = 'week' | 'month' | 'later'

export const BUCKET_TITLES: Record<Bucket, string> = {
  week: 'Releasing this week',
  month: 'Coming this month',
  later: 'Later',
}

const IST_OFFSET_MS = 5.5 * 3_600_000
const DAY_MS = 86_400_000
const WEEK_DAYS = 7

export function istDay(ms: number): number {
  return Math.floor((ms + IST_OFFSET_MS) / DAY_MS)
}

function istMonth(ms: number): number {
  const d = new Date(ms + IST_OFFSET_MS)
  return d.getUTCFullYear() * 12 + d.getUTCMonth()
}

// earliestUpcoming returns the instant of the title's first day-precision
// release on or after today (IST), or null when it has none.
export function earliestUpcoming(releases: readonly Release[], now: number): number | null {
  const today = istDay(now)
  let best: number | null = null
  for (const r of releases) {
    if (r.date_precision !== 'day' || !r.release_date) continue
    const ms = Date.parse(r.release_date)
    if (!Number.isFinite(ms) || istDay(ms) < today) continue
    if (best === null || ms < best) best = ms
  }
  return best
}

// bucketOf places a title by its earliest upcoming exact release: within the
// next 7 IST days is "week", later in the current IST month is "month", and
// everything else (including month-precision and TBA only) is "later".
export function bucketOf(title: Pick<TitleSummary, 'releases'>, now: number): Bucket {
  const at = earliestUpcoming(title.releases, now)
  if (at === null) return 'later'
  if (istDay(at) - istDay(now) < WEEK_DAYS) return 'week'
  return istMonth(at) === istMonth(now) ? 'month' : 'later'
}

export function groupTitles<T extends Pick<TitleSummary, 'releases'>>(
  titles: readonly T[],
  now: number,
): Record<Bucket, T[]> {
  const out: Record<Bucket, T[]> = { week: [], month: [], later: [] }
  for (const t of titles) out[bucketOf(t, now)].push(t)
  return out
}

// pickHero returns the most popular title releasing (exact date) in the next
// 7 IST days, breaking ties by lower id, or null when there is none.
export function pickHero<T extends Pick<TitleSummary, 'id' | 'popularity' | 'releases'>>(
  titles: readonly T[],
  now: number,
): T | null {
  let hero: T | null = null
  for (const t of titles) {
    if (bucketOf(t, now) !== 'week') continue
    if (!hero || t.popularity > hero.popularity || (t.popularity === hero.popularity && t.id < hero.id)) hero = t
  }
  return hero
}
