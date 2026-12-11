import type { Metadata } from 'next'
import { connection } from 'next/server'
import { Suspense, type ReactNode } from 'react'
import { CalendarFilters } from '@/components/calendar/CalendarFilters'
import { CalendarGrid } from '@/components/calendar/CalendarGrid'
import {
  anchorDay,
  DayList,
  GridSkeleton,
  ListSkeleton,
  MONTH_HEADING_ID,
  MonthNav,
  SometimeThisMonth,
  WeekAgenda,
} from '@/components/calendar/CalendarParts'
import { getCalendar, listReleases } from '@/lib/catalog/api'
import {
  agendaMonths,
  countsParams,
  parseCalendarParams,
  windowParams,
  type CalendarState,
} from '@/lib/catalog/calendar'
import { istDate, lastDay, weekOf } from '@/lib/catalog/ist'
import { watchlistWindow } from '@/lib/watchlist/server'
import { NO_WATCHLIST, type WatchlistWindow } from '@/lib/watchlist/window'

export const metadata: Metadata = { title: 'Release calendar' }

/** From 1280 px, the selected day's list sits beside the grid in a fixed-width column. */
const WITH_DAY_LIST = 'xl:grid-cols-[minmax(0,1fr)_26rem] xl:items-start'

/** The grid stays under the header while a long day list scrolls, when the window is tall enough to hold it. */
const STICKY_GRID = 'xl:[@media(min-height:50rem)]:sticky xl:top-[calc(var(--header-h)+1rem)]'

/** The query for one selected day's titles, at the page in the URL. */
function dayParams(state: CalendarState, day: string): URLSearchParams {
  return windowParams(state, day, day, state.page)
}

async function loadCounts(state: CalendarState): Promise<Record<string, number>> {
  const res = await getCalendar(countsParams(state))
  return Object.fromEntries(res.days.map((d) => [d.date, d.count]))
}

interface HighlightsProps {
  from: string
  to: string
  render: (w: WatchlistWindow) => ReactNode
}

// Highlights renders its view again once the signed-in user's watchlist arrives.
async function Highlights({ from, to, render }: HighlightsProps) {
  return render(await watchlistWindow(from, to))
}

/**
 * withHighlights shows the catalog view at once, unhighlighted, and swaps in
 * the highlighted version in its own Suspense region: catalog content never
 * waits for watchlist data.
 */
function withHighlights(from: string, to: string, render: (w: WatchlistWindow) => ReactNode) {
  return (
    <Suspense fallback={render(NO_WATCHLIST)}>
      <Highlights from={from} to={to} render={render} />
    </Suspense>
  )
}

function WatchlistLegend() {
  return (
    <p className="flex items-center gap-2 text-xs text-muted-foreground">
      <span aria-hidden="true" className="size-2.5 rounded-full bg-foreground" />
      Days with a dot include titles on your watchlist.
    </p>
  )
}

async function MonthView({ state, today }: { state: CalendarState; today: string }) {
  const res = await getCalendar(countsParams(state))
  const counts = Object.fromEntries(res.days.map((d) => [d.date, d.count]))
  return (
    <div className="grid gap-3">
      <div className="hidden sm:grid sm:gap-2">
        {withHighlights(`${state.month}-01`, lastDay(state.month), (w) => (
          <>
            <CalendarGrid
              state={state}
              today={today}
              counts={counts}
              highlighted={w.days}
              labelledBy={MONTH_HEADING_ID}
            />
            {w.days.size > 0 && <WatchlistLegend />}
          </>
        ))}
      </div>
      <SometimeThisMonth state={state} count={res.month_only_count} />
    </div>
  )
}

/** Day counts for every month the week touches, so the strip is right across a month boundary. */
async function loadWeekCounts(
  state: CalendarState,
  days: readonly string[],
  today: string,
): Promise<Record<string, number>> {
  const months = await Promise.all(agendaMonths(days, today).map((month) => loadCounts({ ...state, month })))
  return Object.fromEntries(months.flatMap((m) => Object.entries(m)))
}

async function AgendaView({ state, today }: { state: CalendarState; today: string }) {
  const days = weekOf(anchorDay(state, today))
  const from = days[0] ?? today
  const to = days[6] ?? today
  const shown = state.day ? dayParams(state, state.day) : windowParams(state, from, to)
  const [counts, list] = await Promise.all([loadWeekCounts(state, days, today), listReleases(shown)])
  return withHighlights(from, to, (w) => (
    <WeekAgenda
      state={state}
      today={today}
      counts={counts}
      list={list}
      highlightedDays={w.days}
      highlightedTitles={w.titles}
    />
  ))
}

async function DayView({ state, day }: { state: CalendarState; day: string }) {
  const list = await listReleases(dayParams(state, day))
  return withHighlights(day, day, (w) => <DayList state={state} day={day} list={list} highlighted={w.titles} />)
}

// todayIST reads the clock per request; connection() opts the page out of prerendering first.
async function todayIST(): Promise<string> {
  await connection()
  return istDate(Date.now())
}

export default async function CalendarPage({ searchParams }: PageProps<'/calendar'>) {
  const today = await todayIST()
  const state = parseCalendarParams(await searchParams, today)
  const filtersKey = countsParams(state).toString()
  return (
    <main className="mx-auto grid max-w-screen-2xl gap-6 px-gutter py-6">
      <h1 className="text-3xl font-black tracking-tight">Release calendar</h1>
      <CalendarFilters state={state} />
      <MonthNav state={state} today={today} />
      <div className={`grid gap-6 ${state.day ? WITH_DAY_LIST : ''}`}>
        <div className={state.day ? STICKY_GRID : undefined}>
          <Suspense key={filtersKey} fallback={<GridSkeleton />}>
            <MonthView state={state} today={today} />
          </Suspense>
        </div>
        {state.day && (
          <div className="hidden sm:block">
            <Suspense key={`${filtersKey}|${state.day}|${state.page}`} fallback={<ListSkeleton />}>
              <DayView state={state} day={state.day} />
            </Suspense>
          </div>
        )}
      </div>
      <div className="sm:hidden">
        <Suspense key={`${filtersKey}|${anchorDay(state, today)}`} fallback={<ListSkeleton />}>
          <AgendaView state={state} today={today} />
        </Suspense>
      </div>
    </main>
  )
}
