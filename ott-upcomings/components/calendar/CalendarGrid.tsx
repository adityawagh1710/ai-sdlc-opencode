'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState, useTransition, type KeyboardEvent } from 'react'
import { calendarHref, countTier, dayLabel, withMonth, type CalendarState, type HeatTier } from '@/lib/catalog/calendar'
import { addDays, addMonths, daysInMonth, monthGrid, monthOf, weekOf } from '@/lib/catalog/ist'

const WEEKDAYS: [string, string][] = [
  ['Mon', 'Monday'],
  ['Tue', 'Tuesday'],
  ['Wed', 'Wednesday'],
  ['Thu', 'Thursday'],
  ['Fri', 'Friday'],
  ['Sat', 'Saturday'],
  ['Sun', 'Sunday'],
]

const NO_HIGHLIGHTS: ReadonlySet<string> = new Set()

/** Background of each heat tier, from none to busiest; the tints are theme variables in globals.css. */
const TIER_BG: Record<HeatTier, string> = ['', 'bg-heat-1', 'bg-heat-2', 'bg-heat-3', 'bg-heat-4']

interface CellLook {
  tier: HeatTier
  inMonth: boolean
  isToday: boolean
  isSelected: boolean
}

/** A day cell's classes: tinted by tier, outlined when selected, ringed when today, dashed outside the month. */
function cellClasses({ tier, inMonth, isToday, isSelected }: CellLook): string {
  return [
    'relative grid h-20 w-full content-between justify-items-start rounded-lg border p-2 text-left transition-colors hover:border-foreground/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring lg:h-24',
    tier > 0 ? 'border-border' : 'border-border/50',
    TIER_BG[isSelected && tier === 0 ? 1 : tier],
    isSelected ? 'inset-ring-2 inset-ring-foreground' : '',
    inMonth || isSelected ? '' : 'border-dashed text-muted-foreground',
    isToday ? 'ring-2 ring-signal-ink' : '',
  ].join(' ')
}

// The day to focus after a keyboard move changes month: the grid remounts for
// the new month and takes it once on mount. Kept in memory, not in storage.
export const pendingFocus: { date: string | null } = { date: null }

function focusAfterMonthChange(date: string) {
  pendingFocus.date = date
}

interface CalendarGridProps {
  state: CalendarState
  /** Today in IST, "YYYY-MM-DD". */
  today: string
  /** Distinct titles per IST day, for the days that have any. */
  counts: Readonly<Record<string, number>>
  /** Days that contain a watchlisted title; each gets a marker and "includes your watchlist" in its label. */
  highlighted?: ReadonlySet<string>
  labelledBy: string
}

// sameDayIn returns the day with date's day-of-month in another month, clamped to its length.
function sameDayIn(date: string, month: string): string {
  const day = Math.min(Number(date.slice(8, 10)), daysInMonth(month))
  return `${month}-${String(day).padStart(2, '0')}`
}

/**
 * The month grid, following the ARIA grid pattern: one tab stop (roving
 * tabindex), arrows move by day and week, Home and End within the week, Page
 * Up and Page Down by month, and Enter or a click selects the day.
 */
export function CalendarGrid({ state, today, counts, highlighted = NO_HIGHLIGHTS, labelledBy }: CalendarGridProps) {
  const router = useRouter()
  const [, startTransition] = useTransition()
  const weeks = monthGrid(state.month)
  const fallback = state.day ?? (monthOf(today) === state.month ? today : `${state.month}-01`)
  const [focusDate, setFocusDate] = useState(fallback)
  const cells = useRef(new Map<string, HTMLButtonElement>())

  useEffect(() => {
    const pending = pendingFocus.date
    if (!pending) return
    pendingFocus.date = null
    cells.current.get(pending)?.focus()
  }, [])

  const go = (next: CalendarState) => startTransition(() => router.replace(calendarHref(next), { scroll: false }))

  // moveTo focuses date when it is shown; a day of another month that is not
  // shown, or any day reached by Page Up/Down, switches the grid to its month.
  const moveTo = (date: string, changesMonth = false) => {
    const cell = cells.current.get(date)
    if (cell && (!changesMonth || monthOf(date) === state.month)) {
      setFocusDate(date)
      cell.focus()
      return
    }
    focusAfterMonthChange(date)
    go(withMonth(state, monthOf(date), state.day && monthOf(state.day) === monthOf(date) ? state.day : null))
  }

  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>, date: string) => {
    const week = weekOf(date)
    const targets: Record<string, string | undefined> = {
      ArrowLeft: addDays(date, -1),
      ArrowRight: addDays(date, 1),
      ArrowUp: addDays(date, -7),
      ArrowDown: addDays(date, 7),
      Home: week[0],
      End: week[6],
      PageUp: sameDayIn(date, addMonths(monthOf(date), -1)),
      PageDown: sameDayIn(date, addMonths(monthOf(date), 1)),
    }
    const target = targets[e.key]
    if (!target) return
    e.preventDefault()
    moveTo(target, e.key === 'PageUp' || e.key === 'PageDown')
  }

  return (
    <div role="grid" aria-labelledby={labelledBy} className="grid gap-1">
      <div role="row" className="grid grid-cols-7 gap-1">
        {WEEKDAYS.map(([short, long]) => (
          <div
            key={short}
            role="columnheader"
            aria-label={long}
            className="py-1 text-center text-xs font-semibold uppercase tracking-wide text-muted-foreground"
          >
            {short}
          </div>
        ))}
      </div>
      {weeks.map((week) => (
        <div role="row" key={week[0]?.date} className="grid grid-cols-7 gap-1">
          {week.map(({ date, inMonth }) => {
            const count = counts[date] ?? 0
            const isToday = date === today
            const isSelected = date === state.day
            const isHighlighted = highlighted.has(date)
            const tier = countTier(count)
            return (
              <div role="gridcell" key={date} aria-selected={isSelected}>
                <button
                  type="button"
                  ref={(el) => {
                    if (el) cells.current.set(date, el)
                    else cells.current.delete(date)
                  }}
                  tabIndex={date === focusDate ? 0 : -1}
                  aria-label={dayLabel(date, count, { isToday, isHighlighted })}
                  aria-current={isToday ? 'date' : undefined}
                  data-date={date}
                  onClick={() => go(withMonth(state, monthOf(date), date))}
                  onKeyDown={(e) => onKeyDown(e, date)}
                  onFocus={() => setFocusDate(date)}
                  data-tier={tier}
                  className={cellClasses({ tier, inMonth, isToday, isSelected })}
                >
                  <span
                    aria-hidden="true"
                    className={`text-sm tabular-nums ${isToday ? 'font-black' : 'font-semibold'}`}
                  >
                    {Number(date.slice(8, 10))}
                  </span>{' '}
                  {count > 0 && (
                    <span
                      aria-hidden="true"
                      className="rounded-full bg-primary px-2 py-0.5 text-xs font-bold tabular-nums text-primary-foreground ring-1 ring-primary-foreground/30"
                    >
                      {count}
                    </span>
                  )}
                  {isHighlighted && (
                    <span aria-hidden="true" className="absolute top-2 right-2 size-2.5 rounded-full bg-current" />
                  )}
                </button>
              </div>
            )
          })}
        </div>
      ))}
    </div>
  )
}
