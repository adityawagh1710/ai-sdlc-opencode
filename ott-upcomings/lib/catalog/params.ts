import { z } from 'zod/mini'
import facets from '../../internal/releases/facets.json'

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

const MAX_PAGE = 10000
const MAX_WINDOW_DAYS = 62
const DAY_MS = 86_400_000
const FACET_KEYS = Object.keys(FACETS) as FacetKey[]

const oneOf = (xs: readonly string[]): z.ZodMiniType<string> => z.enum(xs as [string, ...string[]])
const search = z.string().check(
  z.trim(),
  z.refine((s) => s.isWellFormed() && [...s].length >= 2 && [...s].length <= 80),
)
const sort = oneOf(SORTS)
const view = z.enum(VIEWS)
const page = z.string().check(
  z.regex(/^[1-9]\d{0,4}$/),
  z.refine((s) => Number(s) <= MAX_PAGE),
)
const isoDay = z.string().check(z.regex(/^\d{4}-\d{2}-\d{2}$/), z.refine(isRealDay))
const facetSchemas: Record<FacetKey, z.ZodMiniType<string>> = {
  platform: oneOf(FACETS.platform),
  genre: oneOf(FACETS.genre),
  language: oneOf(FACETS.language),
  type: oneOf(FACETS.type),
}

export type RawParams = URLSearchParams | Record<string, string | string[] | undefined>

// isRealDay accepts only calendar dates that exist, e.g. rejects 2026-02-30.
export function isRealDay(s: string): boolean {
  const ms = Date.parse(`${s}T00:00:00Z`)
  return Number.isFinite(ms) && new Date(ms).toISOString().slice(0, 10) === s
}

export function valuesOf(raw: RawParams, key: string): string[] {
  if (raw instanceof URLSearchParams) return raw.getAll(key)
  if (!Object.hasOwn(raw, key)) return []
  const v = raw[key]
  if (typeof v === 'string') return [v]
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
}

// single returns the parsed value only when the key appears exactly once and
// passes its schema; anything else falls back to the default.
function single<T>(raw: RawParams, key: string, schema: z.ZodMiniType<T>): T | undefined {
  const vals = valuesOf(raw, key)
  if (vals.length !== 1) return undefined
  const r = schema.safeParse(vals[0])
  return r.success ? r.data : undefined
}

// parseBrowseParams turns untrusted URL params into a valid state. Invalid or
// unknown values are dropped individually; it never throws.
export function parseBrowseParams(raw: RawParams): BrowseState {
  const state: BrowseState = { ...DEFAULT_STATE }
  for (const key of FACET_KEYS) {
    const given = new Set(valuesOf(raw, key).filter((v) => facetSchemas[key].safeParse(v).success))
    state[key] = FACETS[key].filter((v) => given.has(v))
  }
  state.q = single(raw, 'q', search) ?? null
  state.sort = single(raw, 'sort', sort) ?? DEFAULT_STATE.sort
  state.view = single(raw, 'view', view) ?? DEFAULT_STATE.view
  state.page = Number(single(raw, 'page', page) ?? DEFAULT_STATE.page)
  const from = single(raw, 'from', isoDay)
  const to = single(raw, 'to', isoDay)
  if (from && to && validWindow(from, to)) {
    state.from = from
    state.to = to
  }
  return state
}

function validWindow(from: string, to: string) {
  const days = (Date.parse(to) - Date.parse(from)) / DAY_MS
  return days >= 0 && days + 1 <= MAX_WINDOW_DAYS
}

// serializeBrowseState writes the canonical query: keys sorted, facet values
// in allow-list order, defaults omitted. Equal states give equal strings.
export function serializeBrowseState(state: BrowseState): URLSearchParams {
  const out: [string, string][] = []
  for (const key of FACET_KEYS) for (const v of state[key]) out.push([key, v])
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
