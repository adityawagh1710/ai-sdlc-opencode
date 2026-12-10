import facets from '../../internal/releases/facets.json'

// Browse state shared by the server and client components. It has no schema
// library: client bundles import this module, and only the server parses
// untrusted URL params (lib/catalog/params.ts).

export const FACETS = {
  platform: facets.platforms,
  genre: facets.genres,
  language: facets.languages,
  type: facets.types,
} as const
export const SORTS = facets.sorts
export const VIEWS = ['grid', 'list'] as const

export type FacetKey = keyof typeof FACETS
export type View = (typeof VIEWS)[number]

export interface BrowseState {
  platform: string[]
  genre: string[]
  language: string[]
  type: string[]
  q: string | null
  from: string | null
  to: string | null
  sort: string
  view: View
  page: number
}

export const DEFAULT_STATE: BrowseState = {
  platform: [],
  genre: [],
  language: [],
  type: [],
  q: null,
  from: null,
  to: null,
  sort: 'date_asc',
  view: 'grid',
  page: 1,
}

export const FACET_KEYS = Object.keys(FACETS) as FacetKey[]
const MAX_WINDOW_DAYS = 62
const DAY_MS = 86_400_000
const ISO_DAY = /^\d{4}-\d{2}-\d{2}$/

// isRealDay accepts only calendar dates that exist, e.g. rejects 2026-02-30.
export function isRealDay(s: string): boolean {
  const ms = Date.parse(`${s}T00:00:00Z`)
  return Number.isFinite(ms) && new Date(ms).toISOString().slice(0, 10) === s
}

// isValidWindow accepts two real YYYY-MM-DD days, in order, at most 62 days inclusive.
export function isValidWindow(from: string, to: string): boolean {
  if (!ISO_DAY.test(from) || !ISO_DAY.test(to) || !isRealDay(from) || !isRealDay(to)) return false
  const days = (Date.parse(to) - Date.parse(from)) / DAY_MS
  return days >= 0 && days + 1 <= MAX_WINDOW_DAYS
}

// canonicalState keeps only allow-listed facet values, in allow-list order,
// so a state built from user edits matches the one parsed from its URL.
export function canonicalState(state: BrowseState): BrowseState {
  const next = { ...state }
  for (const key of FACET_KEYS) {
    const chosen = new Set(state[key])
    next[key] = FACETS[key].filter((v) => chosen.has(v))
  }
  return next
}

// serializeBrowseState writes the canonical query: keys sorted, facet values
// in allow-list order, defaults omitted. Equal states give equal strings.
export function serializeBrowseState(state: BrowseState): URLSearchParams {
  const out: [string, string][] = []
  const canonical = canonicalState(state)
  for (const key of FACET_KEYS) for (const v of canonical[key]) out.push([key, v])
  if (state.q) out.push(['q', state.q])
  if (state.from && state.to) out.push(['from', state.from], ['to', state.to])
  if (state.sort !== DEFAULT_STATE.sort) out.push(['sort', state.sort])
  if (state.view !== DEFAULT_STATE.view) out.push(['view', state.view])
  if (state.page !== DEFAULT_STATE.page) out.push(['page', String(state.page)])
  return new URLSearchParams(out.sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)))
}

// toApiParams maps a browse state to /api/releases parameters (view is UI-only).
export function toApiParams(state: BrowseState): URLSearchParams {
  return serializeBrowseState({ ...state, view: DEFAULT_STATE.view })
}

export function browseHref(state: BrowseState): string {
  const qs = serializeBrowseState(state).toString()
  return qs ? `/browse?${qs}` : '/browse'
}
