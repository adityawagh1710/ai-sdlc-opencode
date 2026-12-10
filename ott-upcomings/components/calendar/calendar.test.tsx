// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { dayLabel, parseCalendarParams } from '@/lib/catalog/calendar'
import { CalendarGrid, pendingFocus } from './CalendarGrid'
import { SometimeThisMonth } from './CalendarParts'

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
