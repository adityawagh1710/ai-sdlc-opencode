// The signed-in user's watchlist within a date window, as the calendar uses it.

export interface WatchlistWindowResponse {
  titles: { title_id: number; days: string[] }[]
}

export interface WatchlistWindow {
  /** IST days (YYYY-MM-DD) with at least one watchlisted release. */
  days: ReadonlySet<string>
  /** Watchlisted title ids with a release in the window. */
  titles: ReadonlySet<number>
}

export const NO_WATCHLIST: WatchlistWindow = { days: new Set(), titles: new Set() }

/** Turns the API's per-title days into day and title sets. */
export function toWatchlistWindow(res: WatchlistWindowResponse): WatchlistWindow {
  const days = new Set<string>()
  const titles = new Set<number>()
  for (const t of res.titles) {
    titles.add(t.title_id)
    for (const d of t.days) days.add(d)
  }
  return { days, titles }
}
