import { ChevronLeft, ChevronRight } from 'lucide-react'
import Link from 'next/link'
import type { ListResponse, TitleSummary } from '@/app/_preview/types'
import { PlatformChip, PosterImage, seasonLabel } from '@/components/catalog/TitleCard'
import { Skeleton } from '@/components/ui/skeleton'
import { calendarHref, dayLabel, withMonth, type CalendarState } from '@/lib/catalog/calendar'
import { addMonths, istDate, longDay, monthOf, monthTitle, releaseTime, weekOf } from '@/lib/catalog/ist'
import { browseHref, DEFAULT_STATE } from '@/lib/catalog/params'

const pill =
  'inline-flex h-10 items-center gap-1 rounded-full border border-border px-3 text-sm font-medium hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring'

export const MONTH_HEADING_ID = 'calendar-month'

/** The day the mobile agenda shows the week of: the selected day, else today in this month, else the 1st. */
export function anchorDay(state: CalendarState, today: string): string {
  return state.day ?? (monthOf(today) === state.month ? today : `${state.month}-01`)
}

/** The month title with previous, today and next links; below 640 px the month links show only their arrows. */
export function MonthNav({ state, today }: { state: CalendarState; today: string }) {
  const current = monthOf(today)
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h2 id={MONTH_HEADING_ID} className="text-2xl font-bold tracking-tight" aria-live="polite">
        {monthTitle(state.month)}
      </h2>
      <nav aria-label="Months" className="flex items-center gap-2">
        <Link href={calendarHref(withMonth(state, addMonths(state.month, -1)))} className={pill} scroll={false}>
          <ChevronLeft aria-hidden="true" className="size-4" />
          <span className="max-sm:sr-only">Previous month</span>
        </Link>
        <Link
          href={calendarHref(withMonth(state, current, today))}
          className={pill}
          aria-current={state.month === current ? 'date' : undefined}
          scroll={false}
        >
          Today
        </Link>
        <Link href={calendarHref(withMonth(state, addMonths(state.month, 1)))} className={pill} scroll={false}>
          <span className="max-sm:sr-only">Next month</span>
          <ChevronRight aria-hidden="true" className="size-4" />
        </Link>
      </nav>
    </div>
  )
}

export function SometimeThisMonth({ state, count }: { state: CalendarState; count: number }) {
  if (count <= 0) return null
  const href = browseHref({
    ...DEFAULT_STATE,
    platform: state.platform,
    genre: state.genre,
    language: state.language,
    type: state.type,
  })
  return (
    <p className="text-sm">
      <Link href={href} className="font-medium text-signal-ink underline underline-offset-4">
        Sometime this month: {count} {count === 1 ? 'title' : 'titles'}
      </Link>
    </p>
  )
}

interface DayCardProps {
  title: TitleSummary
  /** The IST day being listed; release times are shown for releases on it. */
  day: string
  /** On the signed-in user's watchlist. */
  highlighted?: boolean
  priority?: boolean
}

/** A release's IST time, or nothing when only its date is known. */
function ReleaseTime({ iso }: { iso: string | null }) {
  const label = releaseTime(iso)
  return label && iso ? <time dateTime={iso}>{label}</time> : null
}

export function DayCard({ title, day, highlighted = false, priority = false }: DayCardProps) {
  const releases = title.releases.filter(
    (r) => r.date_precision === 'day' && r.release_date && istDate(Date.parse(r.release_date)) === day,
  )
  return (
    <article
      className={`grid grid-cols-[4rem_1fr] items-start gap-3 rounded-poster border p-3 ${
        highlighted ? 'border-signal-ink bg-muted/60' : 'border-border/60'
      }`}
    >
      <PosterImage src={title.poster_url} sizes="64px" priority={priority} />
      <div className="grid gap-2">
        <h3 className="font-semibold leading-tight">
          <Link
            href={`/title/${title.id}`}
            className="hover:underline focus-visible:outline-2 focus-visible:outline-ring"
          >
            {seasonLabel(title)}
          </Link>
        </h3>
        {highlighted && <p className="text-xs font-semibold text-signal-ink">On your watchlist</p>}
        <ul className="flex flex-wrap gap-x-4 gap-y-2 text-sm">
          {releases.map((r) => (
            <li key={r.platform} className="flex items-center gap-2">
              <PlatformChip platform={r.platform} />
              <ReleaseTime iso={r.release_date} />
            </li>
          ))}
        </ul>
      </div>
    </article>
  )
}

/** Two columns under the grid; one in the 1280 px side panel. */
const LIST = 'grid gap-3 sm:grid-cols-2 xl:grid-cols-1'

interface DayListProps {
  state: CalendarState
  day: string
  list: ListResponse
  /** Watchlisted title ids, highlighted in the list. */
  highlighted?: ReadonlySet<number>
}

export function DayList({ state, day, list, highlighted }: DayListProps) {
  const pages = Math.max(1, Math.ceil(list.total / list.page_size))
  return (
    <section aria-labelledby="calendar-day" className="grid gap-4">
      <h2 id="calendar-day" className="text-xl font-semibold">
        {longDay(day)}
      </h2>
      {list.items.length === 0 ? (
        <p className="text-sm text-muted-foreground">No releases on this day</p>
      ) : (
        <>
          <p className="text-sm text-muted-foreground" aria-live="polite">
            {list.total} {list.total === 1 ? 'title' : 'titles'}
          </p>
          <ul className={LIST}>
            {list.items.map((t, i) => (
              <li key={t.id}>
                <DayCard title={t} day={day} highlighted={highlighted?.has(t.id)} priority={i < 2} />
              </li>
            ))}
          </ul>
        </>
      )}
      {pages > 1 && (
        <nav aria-label="Day pagination" className="flex items-center justify-center gap-4">
          {list.page > 1 && (
            <Link href={calendarHref({ ...state, page: list.page - 1 })} className={pill} rel="prev" scroll={false}>
              Previous
            </Link>
          )}
          <span className="text-sm text-muted-foreground" aria-current="page">
            Page {list.page} of {pages}
          </span>
          {list.page < pages && (
            <Link href={calendarHref({ ...state, page: list.page + 1 })} className={pill} rel="next" scroll={false}>
              Next
            </Link>
          )}
        </nav>
      )}
    </section>
  )
}

interface WeekAgendaProps {
  state: CalendarState
  today: string
  /** Per-day counts for every month the week touches. */
  counts: Readonly<Record<string, number>>
  /** The selected day's titles when a day is selected, else the week's. */
  list: ListResponse
  highlightedDays?: ReadonlySet<string>
  highlightedTitles?: ReadonlySet<number>
}

/** Groups titles by the IST days of their day-precision releases, keeping only the given days. */
function titlesByDay(days: readonly string[], items: readonly TitleSummary[]): Map<string, TitleSummary[]> {
  const byDay = new Map<string, TitleSummary[]>(days.map((d) => [d, []]))
  for (const t of items) {
    const on = new Set(
      t.releases
        .filter((r) => r.date_precision === 'day' && r.release_date)
        .map((r) => istDate(Date.parse(r.release_date ?? ''))),
    )
    for (const d of on) byDay.get(d)?.push(t)
  }
  return byDay
}

interface WeekStripProps {
  state: CalendarState
  today: string
  anchor: string
  counts: Readonly<Record<string, number>>
  highlightedDays?: ReadonlySet<string>
}

/** Seven day links with their counts; it sticks under the header so the week stays in reach while the list scrolls. */
function WeekStrip({ state, today, anchor, counts, highlightedDays }: WeekStripProps) {
  return (
    <ol
      aria-label="Week"
      className="sticky top-[var(--header-h,4rem)] z-20 -mx-gutter grid grid-cols-7 gap-1 border-b border-border/60 bg-background/90 px-gutter py-2 backdrop-blur"
    >
      {weekOf(anchor).map((d) => {
        const n = counts[d] ?? 0
        const hl = highlightedDays?.has(d) ?? false
        const label = dayLabel(d, n, { isToday: d === today, isHighlighted: hl, prefix: longDay(d).slice(0, 3) })
        return (
          <li key={d}>
            <Link
              href={calendarHref(withMonth(state, monthOf(d), d))}
              replace
              scroll={false}
              aria-label={label}
              aria-current={d === anchor ? 'date' : undefined}
              className={`grid h-16 place-items-center rounded-lg border text-sm focus-visible:outline-2 focus-visible:outline-ring ${
                d === anchor ? 'border-transparent bg-primary text-primary-foreground' : 'border-border'
              } ${d === today && d !== anchor ? 'ring-2 ring-signal-ink' : ''}`}
            >
              <span aria-hidden="true" className="text-[0.65rem] uppercase">
                {longDay(d).slice(0, 3)}
              </span>{' '}
              <span aria-hidden="true" className="font-semibold tabular-nums">
                {Number(d.slice(8, 10))}
              </span>{' '}
              <span aria-hidden="true" className="text-[0.65rem] tabular-nums">
                {n > 0 ? n : ''}
                {hl ? ' •' : ''}
              </span>
            </Link>
          </li>
        )
      })}
    </ol>
  )
}

/** One day of the agenda: its heading and title cards. */
function AgendaDay({
  day,
  titles,
  highlighted,
}: {
  day: string
  titles: TitleSummary[]
  highlighted?: ReadonlySet<number>
}) {
  return (
    <section aria-labelledby={`agenda-${day}`} className="grid gap-2">
      <h3 id={`agenda-${day}`} className="text-base font-semibold">
        {longDay(day)}
      </h3>
      <ul className="grid gap-2">
        {titles.map((t) => (
          <li key={t.id}>
            <DayCard title={t} day={day} highlighted={highlighted?.has(t.id)} />
          </li>
        ))}
      </ul>
    </section>
  )
}

/** Previous and next links for a selected day's titles, when they span more than one page. */
function AgendaPages({ state, list }: { state: CalendarState; list: ListResponse }) {
  const pages = Math.max(1, Math.ceil(list.total / list.page_size))
  if (pages <= 1) return null
  return (
    <nav aria-label="Day pagination" className="flex items-center justify-center gap-4">
      {list.page > 1 && (
        <Link href={calendarHref({ ...state, page: list.page - 1 })} className={pill} rel="prev" scroll={false}>
          Previous
        </Link>
      )}
      <span className="text-sm text-muted-foreground" aria-current="page">
        Page {list.page} of {pages}
      </span>
      {list.page < pages && (
        <Link href={calendarHref({ ...state, page: list.page + 1 })} className={pill} rel="next" scroll={false}>
          Next
        </Link>
      )}
    </nav>
  )
}

/** The phone layout: a sticky week strip, then the selected day's titles, or with no day selected the week's by day. */
export function WeekAgenda({ state, today, counts, list, highlightedDays, highlightedTitles }: WeekAgendaProps) {
  const anchor = anchorDay(state, today)
  const days = state.day ? [state.day] : weekOf(anchor)
  const byDay = titlesByDay(days, list.items)
  const withTitles = days.filter((d) => (byDay.get(d)?.length ?? 0) > 0)
  const week = weekOf(anchor)
  return (
    <section aria-label="Week agenda" className="grid gap-4">
      <WeekStrip state={state} today={today} anchor={anchor} counts={counts} highlightedDays={highlightedDays} />
      {withTitles.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {state.day ? 'No releases on this day' : 'No releases this week'}
        </p>
      )}
      {withTitles.map((d) => (
        <AgendaDay key={d} day={d} titles={byDay.get(d) ?? []} highlighted={highlightedTitles} />
      ))}
      {state.day ? (
        <AgendaPages state={state} list={list} />
      ) : (
        list.total > list.items.length && (
          <Link
            href={browseHref({
              ...DEFAULT_STATE,
              platform: state.platform,
              genre: state.genre,
              language: state.language,
              type: state.type,
              from: week[0] ?? null,
              to: week[6] ?? null,
            })}
            className="text-sm font-medium text-signal-ink underline underline-offset-4"
          >
            See all {list.total} titles this week
          </Link>
        )
      )}
    </section>
  )
}

export function GridSkeleton() {
  return (
    <div aria-hidden="true" className="hidden gap-1 sm:grid sm:grid-cols-7">
      {Array.from({ length: 35 }, (_, i) => (
        <Skeleton key={i} className="h-20 rounded-lg motion-reduce:animate-none lg:h-24" />
      ))}
    </div>
  )
}

export function ListSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div aria-hidden="true" className="grid gap-3">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-24 rounded-poster motion-reduce:animate-none" />
      ))}
    </div>
  )
}
