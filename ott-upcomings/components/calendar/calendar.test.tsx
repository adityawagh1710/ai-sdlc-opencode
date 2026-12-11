// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import type { ListResponse, TitleSummary } from '@/app/_preview/types'
import { dayLabel, parseCalendarParams } from '@/lib/catalog/calendar'
import { CalendarGrid, pendingFocus } from './CalendarGrid'
import { CalendarFilters } from './CalendarFilters'
import { DayCard, MonthNav, SometimeThisMonth, WeekAgenda } from './CalendarParts'

const replace = vi.fn()
const router = { replace }
vi.mock('next/navigation', () => ({ useRouter: () => router }))

const TODAY = '2026-12-09'
const state = (qs: string) => parseCalendarParams(new URLSearchParams(qs), TODAY)
const counts = { '2026-12-10': 3, '2026-12-17': 1, '2026-12-19': 4 }

function renderGrid(qs = 'month=2026-12', highlighted?: ReadonlySet<string>) {
  return render(
    <>
      <h2 id="m">December 2026</h2>
      <CalendarGrid state={state(qs)} today={TODAY} counts={counts} labelledBy="m" highlighted={highlighted} />
    </>,
  )
}

const cell = (date: string) => {
  const el = document.querySelector<HTMLButtonElement>(`[data-date="${date}"]`)
  if (!el) throw new Error(`no cell ${date}`)
  return el
}

beforeEach(() => {
  replace.mockReset()
  pendingFocus.date = null
})
afterEach(cleanup)

describe('CalendarGrid', () => {
  test('is a labelled ARIA grid of Monday-first weeks with descriptive cell names', () => {
    renderGrid()
    expect(screen.getByRole('grid', { name: 'December 2026' })).toBeTruthy()
    const headers = screen.getAllByRole('columnheader')
    expect(headers.map((h) => h.textContent)).toEqual(['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'])
    expect(screen.getAllByRole('row')).toHaveLength(6) // header + 5 weeks
    expect(cell('2026-12-19').getAttribute('aria-label')).toBe('19, 4 releases, Saturday 19 December 2026')
    expect(cell('2026-12-17').getAttribute('aria-label')).toBe('17, 1 release, Thursday 17 December 2026')
    expect(cell('2026-12-09').getAttribute('aria-label')).toBe('9, no releases, Wednesday 9 December 2026, today')
    expect(cell('2026-12-09').getAttribute('aria-current')).toBe('date')
  })

  test('has one tab stop: today, or the selected day', () => {
    renderGrid()
    const stops = document.querySelectorAll('[role="grid"] button[tabindex="0"]')
    expect([...stops].map((b) => b.getAttribute('data-date'))).toEqual(['2026-12-09'])
    cleanup()
    renderGrid('month=2026-12&day=2026-12-19')
    expect(cell('2026-12-19').tabIndex).toBe(0)
    expect(cell('2026-12-19').closest('[role="gridcell"]')?.getAttribute('aria-selected')).toBe('true')
  })

  test('ArrowDown then Enter on 10 December selects 17 December', () => {
    renderGrid()
    cell('2026-12-10').focus()
    fireEvent.keyDown(cell('2026-12-10'), { key: 'ArrowDown' })
    expect(document.activeElement).toBe(cell('2026-12-17'))
    expect(cell('2026-12-17').tabIndex).toBe(0)
    fireEvent.click(cell('2026-12-17')) // Enter on a button activates it as a click
    expect(replace).toHaveBeenCalledWith('/calendar?day=2026-12-17&month=2026-12', { scroll: false })
  })

  test('arrows, Home and End move focus within the shown weeks', () => {
    renderGrid()
    const press = (from: string, key: string) => {
      cell(from).focus()
      fireEvent.keyDown(cell(from), { key })
      return document.activeElement?.getAttribute('data-date')
    }
    expect(press('2026-12-10', 'ArrowRight')).toBe('2026-12-11')
    expect(press('2026-12-10', 'ArrowLeft')).toBe('2026-12-09')
    expect(press('2026-12-10', 'ArrowUp')).toBe('2026-12-03')
    expect(press('2026-12-10', 'Home')).toBe('2026-12-07')
    expect(press('2026-12-10', 'End')).toBe('2026-12-13')
    expect(press('2026-12-01', 'ArrowLeft')).toBe('2026-11-30') // a shown day of November
    expect(replace).not.toHaveBeenCalled()
    fireEvent.keyDown(cell('2026-12-10'), { key: 'a' })
    expect(replace).not.toHaveBeenCalled()
  })

  test('Page Up and Page Down change month, keeping filters, and focus the same day there', () => {
    renderGrid('month=2026-12&platform=zee5&day=2026-12-19')
    fireEvent.keyDown(cell('2026-12-31'), { key: 'PageDown' })
    expect(replace).toHaveBeenCalledWith('/calendar?month=2027-01&platform=zee5', { scroll: false })
    expect(pendingFocus.date).toBe('2027-01-31')
    fireEvent.keyDown(cell('2026-12-31'), { key: 'PageUp' })
    expect(pendingFocus.date).toBe('2026-11-30') // clamped to November's length
    fireEvent.keyDown(cell('2027-01-03'), { key: 'ArrowDown' }) // past the last shown week
    expect(pendingFocus.date).toBe('2027-01-10')

    cleanup()
    pendingFocus.date = '2027-01-31'
    render(<CalendarGrid state={state('month=2027-01')} today={TODAY} counts={{}} labelledBy="m" />)
    expect(document.activeElement?.getAttribute('data-date')).toBe('2027-01-31')
    expect(pendingFocus.date).toBeNull()
  })

  test('watchlist highlights add a marker and a label', () => {
    renderGrid('month=2026-12', new Set(['2026-12-19']))
    expect(cell('2026-12-19').getAttribute('aria-label')).toBe(
      '19, 4 releases, Saturday 19 December 2026, includes your watchlist',
    )
    expect(document.querySelectorAll('[role="grid"] button span.rounded-full.size-2\\.5')).toHaveLength(1)
  })

  test('days are tinted by how busy they are, and keep their count and name', () => {
    render(
      <CalendarGrid
        state={state('month=2026-12')}
        today={TODAY}
        counts={{ '2026-12-04': 24, '2026-12-07': 1 }}
        labelledBy="m"
      />,
    )
    expect(cell('2026-12-04').dataset.tier).toBe('4')
    expect(cell('2026-12-04').className).toContain('bg-heat-4')
    expect(cell('2026-12-07').dataset.tier).toBe('1')
    expect(cell('2026-12-07').className).toContain('bg-heat-1')
    expect(cell('2026-12-19').dataset.tier).toBe('0')
    expect(cell('2026-12-19').className).not.toMatch(/\bbg-heat-/)
    expect(cell('2026-12-04').textContent).toContain('24')
    expect(cell('2026-12-04').getAttribute('aria-label')).toBe('4, 24 releases, Friday 4 December 2026')
    expect(cell('2026-12-07').getAttribute('aria-label')).toBe('7, 1 release, Monday 7 December 2026')
  })

  test('a selected day is outlined, not filled, even when it has no releases', () => {
    renderGrid('month=2026-12&day=2026-12-20')
    const selected = cell('2026-12-20')
    expect(selected.className).toContain('inset-ring-2')
    expect(selected.className).toContain('bg-heat-1')
    expect(selected.className).not.toMatch(/\bbg-(primary|foreground|heat-[234])\b/)
    expect(cell('2026-12-21').className).not.toContain('inset-ring-2')
  })

  test('day labels lead with the visible text, then the full date', () => {
    expect(dayLabel('2026-12-20', 0)).toBe('20, no releases, Sunday 20 December 2026')
    expect(dayLabel('2026-12-05', 2, { prefix: 'Sat', isToday: true })).toBe(
      'Sat 5, 2 releases, Saturday 5 December 2026, today',
    )
  })
})

describe('SometimeThisMonth', () => {
  test('links to browse with only the calendar platform, genre, language and type filters', () => {
    render(
      <SometimeThisMonth state={state('month=2026-12&day=2026-12-10&page=2&platform=netflix&type=movie')} count={3} />,
    )
    const link = screen.getByRole('link', { name: 'Sometime this month: 3 titles' })
    const url = new URL(link.getAttribute('href') ?? '', 'http://localhost')
    expect(url.pathname).toBe('/browse')
    expect([...url.searchParams.entries()]).toEqual([
      ['platform', 'netflix'],
      ['type', 'movie'],
    ])
  })

  test('renders nothing when no title has a month-only date', () => {
    const { container } = render(<SometimeThisMonth state={state('month=2026-12&platform=netflix')} count={0} />)
    expect(container.innerHTML).toBe('')
  })
})

describe('DayCard', () => {
  const title = (releaseDate: string): TitleSummary => ({
    id: 7,
    name: 'Pushpa 3',
    type: 'movie',
    season: null,
    languages: ['te'],
    genres: ['action'],
    poster_url: null,
    popularity: 1,
    metadata_source: 'tmdb',
    releases: [
      { platform: 'netflix', release_date: releaseDate, date_precision: 'day', status: 'upcoming', source: 'tmdb' },
    ],
  })

  test('a date-only release (00:00 IST) shows its platform and no time', () => {
    render(<DayCard title={title('2026-12-18T18:30:00Z')} day="2026-12-19" />)
    expect(screen.getByText('Netflix')).toBeTruthy()
    expect(document.querySelector('time')).toBeNull()
    expect(document.body.textContent).not.toContain('IST')
  })

  test('a release with a known time shows it', () => {
    render(<DayCard title={title('2026-12-19T06:30:00Z')} day="2026-12-19" />)
    expect(screen.getByText('Netflix')).toBeTruthy()
    expect(document.querySelector('time')?.textContent).toBe('12:00 IST')
  })
})

describe('CalendarFilters', () => {
  test('on a phone the filters fold behind a button that counts the active ones', () => {
    render(<CalendarFilters state={state('month=2026-12&platform=netflix&genre=drama')} />)
    const toggle = screen.getByRole('button', { name: 'Filters (2)' })
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    const panel = document.getElementById(toggle.getAttribute('aria-controls') ?? '')
    expect(panel?.className).toMatch(/(^| )hidden( |$)/)
    expect(panel?.className).toContain('sm:block')
    fireEvent.click(toggle)
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
    expect(panel?.className).not.toMatch(/(^| )hidden( |$)/)
    expect(panel?.querySelector('section[aria-label="Filters"]')?.className).not.toContain('sticky')
  })

  test('with no filters the button just says Filters', () => {
    render(<CalendarFilters state={state('month=2026-12')} />)
    expect(screen.getByRole('button', { name: 'Filters' })).toBeTruthy()
  })
})

describe('MonthNav', () => {
  test('month links keep their names, with the words visually hidden on phones', () => {
    render(<MonthNav state={state('month=2026-12&platform=zee5')} today={TODAY} />)
    for (const name of ['Previous month', 'Next month']) {
      const link = screen.getByRole('link', { name })
      expect(link.querySelector('svg')).toBeTruthy()
      expect(link.querySelector('span')?.className).toContain('max-sm:sr-only')
    }
    expect(screen.getByRole('link', { name: 'Next month' }).getAttribute('href')).toBe(
      '/calendar?month=2027-01&platform=zee5',
    )
  })
})

describe('WeekAgenda', () => {
  const on = (id: number, name: string, iso: string): TitleSummary => ({
    id,
    name,
    type: 'movie',
    season: null,
    languages: ['hi'],
    genres: ['drama'],
    poster_url: null,
    popularity: 1,
    metadata_source: 'tmdb',
    releases: [{ platform: 'zee5', release_date: iso, date_precision: 'day', status: 'upcoming', source: 'tmdb' }],
  })
  const list = (items: TitleSummary[], total = items.length): ListResponse => ({
    items,
    total,
    page: 1,
    page_size: 50,
    last_updated: null,
  })
  const thu = on(1, 'Thursday Film', '2026-12-02T18:30:00Z')
  const fri = on(2, 'Friday Film', '2026-12-03T18:30:00Z')
  const weekCounts = { '2026-11-30': 2, '2026-12-03': 1, '2026-12-04': 1 }

  test('with no day selected, it lists the week by day', () => {
    render(<WeekAgenda state={state('month=2026-12')} today="2026-12-01" counts={weekCounts} list={list([thu, fri])} />)
    expect(screen.getByRole('heading', { name: 'Thursday 3 December 2026' })).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Friday 4 December 2026' })).toBeTruthy()
  })

  test('with a day selected, it lists only that day', () => {
    render(
      <WeekAgenda
        state={state('month=2026-12&day=2026-12-04')}
        today="2026-12-01"
        counts={weekCounts}
        list={list([fri])}
      />,
    )
    expect(screen.getByRole('heading', { name: 'Friday 4 December 2026' })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'Thursday 3 December 2026' })).toBeNull()
    expect(screen.getByRole('link', { name: 'Friday Film' })).toBeTruthy()
  })

  test('a selected day with no titles says so, and a long day pages', () => {
    render(
      <WeekAgenda
        state={state('month=2026-12&day=2026-12-05')}
        today="2026-12-01"
        counts={weekCounts}
        list={list([])}
      />,
    )
    expect(screen.getByText('No releases on this day')).toBeTruthy()
    cleanup()
    render(
      <WeekAgenda
        state={state('month=2026-12&day=2026-12-04')}
        today="2026-12-01"
        counts={weekCounts}
        list={list([fri], 120)}
      />,
    )
    expect(screen.getByRole('navigation', { name: 'Day pagination' })).toBeTruthy()
    expect(screen.getByText('Page 1 of 3')).toBeTruthy()
  })

  test('strip counts come from the counts it is given, including days of the next or previous month', () => {
    render(<WeekAgenda state={state('month=2026-12')} today="2026-12-01" counts={weekCounts} list={list([])} />)
    const strip = screen.getByRole('list', { name: 'Week' })
    expect(strip.querySelector('a[aria-label^="Mon 30, 2 releases"]')).toBeTruthy()
  })
})
