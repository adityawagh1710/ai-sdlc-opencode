import { z } from 'zod/mini'
import {
  DEFAULT_STATE,
  FACET_KEYS,
  FACETS,
  isRealDay,
  isValidWindow,
  SORTS,
  VIEWS,
  type BrowseState,
  type FacetKey,
} from './state'

// Parsing of untrusted URL params, for the server. Client components import
// ./state instead, so the schema library stays out of their bundles.
export * from './state'

const MAX_PAGE = 10000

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
  if (from && to && isValidWindow(from, to)) {
    state.from = from
    state.to = to
  }
  return state
}
