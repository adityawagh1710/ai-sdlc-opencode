// Splits a list's entries into the list page's "Coming up" and "Out now"
// groups, and names the next release for the summary line.
import { formatRelease, type Release, type TitleSummary } from '@/app/_preview/types'
import { istDay } from '@/lib/catalog/group'

interface HasTitle {
  title: Pick<TitleSummary, 'releases'> | null
}

export interface NextUp<T> {
  entry: T
  /** "today", "tomorrow", "in 4 days" or "in January 2027". */
  when: string
}

export interface GroupedEntries<T> {
  comingUp: T[]
  outNow: T[]
  next: NextUp<T> | null
}

const isReleased = (r: Release, today: number) =>
  r.status === 'released' ||
  (r.date_precision === 'day' && r.release_date !== null && istDay(Date.parse(r.release_date)) < today)

/** The soonest dated release still to come, of any precision, or null. */
function nextRelease(releases: readonly Release[], today: number): Release | null {
  let best: Release | null = null
  for (const r of releases) {
    if (r.status === 'stale' || !r.release_date || isReleased(r, today)) continue
    if (!best || Date.parse(r.release_date) < Date.parse(best.release_date as string)) best = r
  }
  return best
}

/** The latest release already out, as an instant, or null. */
function lastReleased(releases: readonly Release[], today: number): number | null {
  let best: number | null = null
  for (const r of releases) {
    if (r.status === 'stale' || !r.release_date || !isReleased(r, today)) continue
    best = Math.max(best ?? -Infinity, Date.parse(r.release_date))
  }
  return best
}

function whenLabel(r: Release, today: number): string {
  if (r.date_precision !== 'day') return `in ${formatRelease(r)}`
  const days = istDay(Date.parse(r.release_date as string)) - today
  if (days <= 0) return 'today'
  return days === 1 ? 'tomorrow' : `in ${days} days`
}

/** Orders by key ascending with nulls last; sort is stable, so ties keep their input order. */
function byKey<T>(items: T[], key: (t: T) => number | null, descending = false): T[] {
  const dir = descending ? -1 : 1
  return items
    .map((item) => ({ item, k: key(item) }))
    .sort((a, b) => (a.k === null ? (b.k === null ? 0 : 1) : b.k === null ? -1 : (a.k - b.k) * dir))
    .map(({ item }) => item)
}

/**
 * "Coming up" holds titles with a release still to come (or no release yet),
 * soonest first and undated last; "Out now" holds titles whose every release
 * is out, most recent first. Entries without a title are left out.
 */
export function groupEntries<T extends HasTitle>(entries: readonly T[], now: number): GroupedEntries<T> {
  const today = istDay(now)
  const coming: T[] = []
  const out: T[] = []
  for (const e of entries) {
    if (!e.title) continue
    const live = e.title.releases.filter((r) => r.status !== 'stale')
    if (live.length > 0 && live.every((r) => isReleased(r, today))) out.push(e)
    else coming.push(e)
  }
  const nextOf = (e: T) => nextRelease(e.title?.releases ?? [], today)
  const comingUp = byKey(coming, (e) => {
    const r = nextOf(e)
    return r ? Date.parse(r.release_date as string) : null
  })
  const outNow = byKey(out, (e) => lastReleased(e.title?.releases ?? [], today), true)
  const first = comingUp.find((e) => nextOf(e) !== null)
  const firstRelease = first ? nextOf(first) : null
  return {
    comingUp,
    outNow,
    next: first && firstRelease ? { entry: first, when: whenLabel(firstRelease, today) } : null,
  }
}
