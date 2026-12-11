// Finds calendar test data in the seeded e2e catalog. Seed dates are relative
// to the server's clock, so tests look days up instead of hard-coding them.
import { expect, type APIRequestContext } from '@playwright/test'

export interface CalendarBody {
  month: string
  days: { date: string; count: number }[]
  month_only_count: number
  last_updated: string | null
}

interface ListBody {
  items: {
    id: number
    name: string
    releases: { platform: string; release_date: string | null; date_precision: string }[]
  }[]
  total: number
}

export const istToday = (): string => new Date(Date.now() + 330 * 60_000).toISOString().slice(0, 10)

export function addMonths(month: string, n: number): string {
  const i = Number(month.slice(0, 4)) * 12 + Number(month.slice(5, 7)) - 1 + n
  return `${Math.floor(i / 12)}-${String((i % 12) + 1).padStart(2, '0')}`
}

/** The day n days after a "YYYY-MM-DD" day. */
export const addDays = (day: string, n: number): string =>
  new Date(Date.parse(`${day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10)

/** The Monday of a day's week. */
export const mondayOf = (day: string): string => addDays(day, -((new Date(`${day}T00:00:00Z`).getUTCDay() + 6) % 7))

const istDateOf = (iso: string) => new Date(Date.parse(iso) + 330 * 60_000).toISOString().slice(0, 10)

export async function monthCounts(request: APIRequestContext, query: string): Promise<CalendarBody> {
  const res = await request.get(`/api/releases/calendar?${query}`)
  expect(res.status(), await res.text()).toBe(200)
  return (await res.json()) as CalendarBody
}

export async function dayList(request: APIRequestContext, day: string, extra = ''): Promise<ListBody> {
  const res = await request.get(`/api/releases?from=${day}&to=${day}&page_size=50${extra}`)
  expect(res.status(), await res.text()).toBe(200)
  return (await res.json()) as ListBody
}

export interface BusyDay {
  month: string
  day: string
  count: number
  /** A platform with a release on that day, and a title releasing there on it. */
  platform: string
  title: string
}

/** The first day with releases, from the current IST month onwards. */
export async function busyDay(request: APIRequestContext): Promise<BusyDay> {
  const current = istToday().slice(0, 7)
  for (let n = 0; n < 4; n++) {
    const month = addMonths(current, n)
    const body = await monthCounts(request, `month=${month}`)
    const first = body.days[0]
    if (!first) continue
    const list = await dayList(request, first.date)
    for (const t of list.items) {
      const r = t.releases.find(
        (x) => x.date_precision === 'day' && x.release_date && istDateOf(x.release_date) === first.date,
      )
      if (r) return { month, day: first.date, count: first.count, platform: r.platform, title: t.name }
    }
  }
  throw new Error('the e2e seed has no day-precision releases in the next four months')
}

/** A day of the month with no releases. */
export async function quietDay(request: APIRequestContext, month: string): Promise<string> {
  const busy = new Set((await monthCounts(request, `month=${month}`)).days.map((d) => d.date))
  for (let d = 1; d <= 28; d++) {
    const day = `${month}-${String(d).padStart(2, '0')}`
    if (!busy.has(day)) return day
  }
  throw new Error(`every day of ${month} has releases`)
}
