// IST calendar helpers. IST is a fixed UTC+05:30 with no daylight saving.
// Days are "YYYY-MM-DD" and months "YYYY-MM" strings; the calendar math works
// on UTC midnights of those dates, so it never depends on the browser's zone.

const DAY_MS = 86_400_000
const WEEK_DAYS = 7

const IST_DATE = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Kolkata',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
})

const LONG_DAY = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'UTC',
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  year: 'numeric',
})

const IST_TIME = new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Kolkata', hour: '2-digit', minute: '2-digit' })

const MONTH_TITLE = new Intl.DateTimeFormat('en-GB', { timeZone: 'UTC', month: 'long', year: 'numeric' })

export const MONTH_PATTERN = /^\d{4}-(0[1-9]|1[0-2])$/

/** The IST calendar date of an instant. */
export function istDate(ms: number): string {
  return IST_DATE.format(ms)
}

/** "05:30 IST" */
export function istTime(ms: number): string {
  return `${IST_TIME.format(ms)} IST`
}

/** A release's IST time label, or null when it is unknown: a missing or bad instant, or 00:00 IST (date only). */
export function releaseTime(iso: string | null): string | null {
  const ms = iso ? Date.parse(iso) : Number.NaN
  if (Number.isNaN(ms)) return null
  const label = istTime(ms)
  return label === '00:00 IST' ? null : label
}

function utcMidnight(day: string): number {
  return Date.parse(`${day}T00:00:00Z`)
}

function pad(n: number): string {
  return String(n).padStart(2, '0')
}

export function monthOf(day: string): string {
  return day.slice(0, 7)
}

export function addDays(day: string, n: number): string {
  return new Date(utcMidnight(day) + n * DAY_MS).toISOString().slice(0, 10)
}

function monthIndex(month: string): number {
  return Number(month.slice(0, 4)) * 12 + Number(month.slice(5, 7)) - 1
}

export function addMonths(month: string, n: number): string {
  const i = monthIndex(month) + n
  return `${Math.floor(i / 12)}-${pad((i % 12) + 1)}`
}

/** Months from a to b (b - a). */
export function monthsBetween(a: string, b: string): number {
  return monthIndex(b) - monthIndex(a)
}

export function daysInMonth(month: string): number {
  return new Date(Date.UTC(Number(month.slice(0, 4)), Number(month.slice(5, 7)), 0)).getUTCDate()
}

export function lastDay(month: string): string {
  return `${month}-${pad(daysInMonth(month))}`
}

/** Day of the week with Monday as 0. */
export function weekday(day: string): number {
  return (new Date(utcMidnight(day)).getUTCDay() + 6) % WEEK_DAYS
}

/** The seven days, Monday to Sunday, of the week containing day. */
export function weekOf(day: string): string[] {
  const monday = addDays(day, -weekday(day))
  return Array.from({ length: WEEK_DAYS }, (_, i) => addDays(monday, i))
}

export interface GridDay {
  date: string
  inMonth: boolean
}

/** The month's weeks, Monday first, with leading and trailing days from adjacent months. */
export function monthGrid(month: string): GridDay[][] {
  const weeks: GridDay[][] = []
  let monday = weekOf(`${month}-01`)[0] ?? `${month}-01`
  const end = lastDay(month)
  while (monday <= end) {
    weeks.push(weekOf(monday).map((date) => ({ date, inMonth: monthOf(date) === month })))
    monday = addDays(monday, WEEK_DAYS)
  }
  return weeks
}

/** "Friday 19 December 2026" */
export function longDay(day: string): string {
  return LONG_DAY.format(utcMidnight(day)).replace(',', '')
}

/** "December 2026" */
export function monthTitle(month: string): string {
  return MONTH_TITLE.format(utcMidnight(`${month}-01`))
}
