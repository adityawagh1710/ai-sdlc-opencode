// URL state for /calendar: the browse facet filters plus month, day and the
// day list's page. Untrusted params are parsed leniently, like browse: invalid
// or out-of-range values fall back to defaults and never throw.
import { MONTH_PATTERN, longDay, monthOf, monthsBetween } from './ist'
import {
  DEFAULT_STATE,
  isRealDay,
  parseBrowseParams,
  serializeBrowseState,
  valuesOf,
  type BrowseState,
  type RawParams,
} from './params'

export const MAX_CALENDAR_MONTHS = 24
export const DAY_PAGE_SIZE = 50

export interface CalendarState {
  platform: string[]
  genre: string[]
  language: string[]
  type: string[]
  month: string
  day: string | null
  page: number
}

type Facets = Pick<CalendarState, 'platform' | 'genre' | 'language' | 'type'>

function facetsOf(s: Facets): Facets {
  return { platform: s.platform, genre: s.genre, language: s.language, type: s.type }
}

function single(raw: RawParams, key: string): string | undefined {
  const vals = valuesOf(raw, key)
  return vals.length === 1 ? vals[0] : undefined
}

/** Whether a month is within the calendar's range of today's month. */
function inCalendarRange(month: string, today: string): boolean {
  return Math.abs(monthsBetween(monthOf(today), month)) <= MAX_CALENDAR_MONTHS
}

/** Parses calendar params; `today` is the current IST date ("YYYY-MM-DD"). */
export function parseCalendarParams(raw: RawParams, today: string): CalendarState {
  const browse = parseBrowseParams(raw)
  const current = monthOf(today)
  const m = single(raw, 'month')
  const month = m && MONTH_PATTERN.test(m) && inCalendarRange(m, today) ? m : current
  const d = single(raw, 'day')
  const day = d && /^\d{4}-\d{2}-\d{2}$/.test(d) && isRealDay(d) && monthOf(d) === month ? d : null
  return { ...facetsOf(browse), month, day, page: day ? browse.page : 1 }
}

/** The canonical query: keys sorted, facets in allow-list order, defaults omitted. */
export function serializeCalendarState(s: CalendarState): URLSearchParams {
  const out: [string, string][] = [...serializeBrowseState({ ...DEFAULT_STATE, ...facetsOf(s) })]
  out.push(['month', s.month])
  if (s.day) out.push(['day', s.day])
  if (s.day && s.page > 1) out.push(['page', String(s.page)])
  return new URLSearchParams(out.sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)))
}

export function calendarHref(s: CalendarState): string {
  return `/calendar?${serializeCalendarState(s).toString()}`
}

/** Moves to another month, keeping filters; the day is kept only when it is in that month. */
export function withMonth(s: CalendarState, month: string, day: string | null = null): CalendarState {
  return { ...s, month, day: day && monthOf(day) === month ? day : null, page: 1 }
}

/** Applies a filter edit made with the shared browse filter bar. */
export function withFilters(s: CalendarState, browse: BrowseState): CalendarState {
  return { ...s, ...facetsOf(browse), page: 1 }
}

/** The calendar's filters as a browse state, for the shared filter bar. */
export function asBrowseState(s: CalendarState): BrowseState {
  return { ...DEFAULT_STATE, ...facetsOf(s) }
}

/** Parameters for GET /api/releases/calendar. */
export function countsParams(s: CalendarState): URLSearchParams {
  const p = serializeBrowseState({ ...DEFAULT_STATE, ...facetsOf(s) })
  p.set('month', s.month)
  return p
}

/** The months a phone week strip needs counts for: each month its days touch, within the calendar's range. */
export function agendaMonths(days: readonly string[], today: string): string[] {
  return [...new Set(days.map(monthOf))].filter((m) => inCalendarRange(m, today))
}

/** Parameters for GET /api/releases listing the titles of an IST day window. */
export function windowParams(s: CalendarState, from: string, to: string, page = 1): URLSearchParams {
  const p = serializeBrowseState({ ...DEFAULT_STATE, ...facetsOf(s), from, to, page })
  p.set('page_size', String(DAY_PAGE_SIZE))
  return p
}

/** Lowest title count of each heat tier above 0: 1-2, 3-5, 6-11, 12 and more. */
const TIER_FLOORS = [1, 3, 6, 12] as const

/** A day's heat tier: 0 for no titles, up to 4 for the busiest. */
export type HeatTier = 0 | 1 | 2 | 3 | 4

/** The heat tier of a day with n titles, from fixed thresholds. */
export function countTier(n: number): HeatTier {
  return TIER_FLOORS.filter((floor) => n >= floor).length as HeatTier
}

interface DayLabelOptions {
  isToday?: boolean
  isHighlighted?: boolean
  /** Visible text shown before the day number, such as "Sat". */
  prefix?: string
}

/**
 * The accessible name of a calendar day. It starts with the text the day shows
 * (optional prefix, day number, count) so voice control matches what sighted
 * users see, then gives the full date.
 */
export function dayLabel(date: string, count: number, opts: DayLabelOptions = {}): string {
  const { isToday = false, isHighlighted = false, prefix = '' } = opts
  const day = `${prefix ? `${prefix} ` : ''}${Number(date.slice(8, 10))}`
  const parts = [day, count === 0 ? 'no releases' : `${count} ${count === 1 ? 'release' : 'releases'}`, longDay(date)]
  if (isToday) parts.push('today')
  if (isHighlighted) parts.push('includes your watchlist')
  return parts.join(', ')
}
