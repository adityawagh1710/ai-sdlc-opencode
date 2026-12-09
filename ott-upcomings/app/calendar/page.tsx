import type { Metadata } from 'next'
import { connection } from 'next/server'
import { Suspense } from 'react'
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
import { countsParams, parseCalendarParams, windowParams, type CalendarState } from '@/lib/catalog/calendar'
import { istDate, weekOf } from '@/lib/catalog/ist'

export const metadata: Metadata = { title: 'Release calendar' }

async function loadCounts(state: CalendarState): Promise<Record<string, number>> {
  const res = await getCalendar(countsParams(state))
  return Object.fromEntries(res.days.map((d) => [d.date, d.count]))
}

async function MonthView({ state, today }: { state: CalendarState; today: string }) {
  const res = await getCalendar(countsParams(state))
  const counts = Object.fromEntries(res.days.map((d) => [d.date, d.count]))
  return (
    <div className="grid gap-3">
      <div className="hidden sm:block">
        <CalendarGrid state={state} today={today} counts={counts} labelledBy={MONTH_HEADING_ID} />
      </div>
      <SometimeThisMonth state={state} count={res.month_only_count} />
    </div>
  )
}

async function AgendaView({ state, today }: { state: CalendarState; today: string }) {
  const days = weekOf(anchorDay(state, today))
  const [counts, week] = await Promise.all([
    loadCounts(state),
    listReleases(windowParams(state, days[0] ?? today, days[6] ?? today)),
  ])
  return <WeekAgenda state={state} today={today} counts={counts} week={week} />
}

async function DayView({ state, day }: { state: CalendarState; day: string }) {
  const list = await listReleases(windowParams(state, day, day, state.page))
  return <DayList state={state} day={day} list={list} />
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
      <Suspense key={filtersKey} fallback={<GridSkeleton />}>
        <MonthView state={state} today={today} />
      </Suspense>
      <div className="sm:hidden">
        <Suspense key={`${filtersKey}|${anchorDay(state, today)}`} fallback={<ListSkeleton />}>
          <AgendaView state={state} today={today} />
        </Suspense>
      </div>
      {state.day && (
        <div className="hidden sm:block">
          <Suspense key={`${filtersKey}|${state.day}|${state.page}`} fallback={<ListSkeleton />}>
            <DayView state={state} day={state.day} />
          </Suspense>
        </div>
      )}
    </main>
  )
}
