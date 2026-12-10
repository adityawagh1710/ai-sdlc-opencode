// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { DEFAULT_STATE } from '@/lib/catalog/params'
import { FilterBar } from './browse/FilterBar'
import { SearchBox } from './layout/SearchBox'
import { ThemeMenu } from './layout/ThemeMenu'

const push = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push }) }))
vi.mock('next/link', () => ({
  default: ({ href, children, ...rest }: { href: string; children: React.ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}))

beforeEach(() => push.mockReset())
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  document.documentElement.className = 'dark'
})

describe('FilterBar', () => {
  test('toggling a platform pushes the canonical URL and resets paging', () => {
    render(<FilterBar state={{ ...DEFAULT_STATE, page: 3 }} />)
    fireEvent.click(screen.getByRole('button', { name: 'Netflix' }))
    expect(push).toHaveBeenLastCalledWith('/browse?platform=netflix', { scroll: false })
  })

  test('turning a platform off removes it', () => {
    render(<FilterBar state={{ ...DEFAULT_STATE, platform: ['netflix', 'zee5'] }} />)
    fireEvent.click(screen.getByRole('button', { name: 'Netflix' }))
    expect(push).toHaveBeenLastCalledWith('/browse?platform=zee5', { scroll: false })
  })

  test('selects, sort and view each commit one change', () => {
    render(<FilterBar state={{ ...DEFAULT_STATE, page: 2 }} />)
    fireEvent.change(screen.getByLabelText('Genre'), { target: { value: 'thriller' } })
    expect(push).toHaveBeenLastCalledWith('/browse?genre=thriller', { scroll: false })
    fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'ta' } })
    expect(push).toHaveBeenLastCalledWith('/browse?language=ta', { scroll: false })
    fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'series' } })
    expect(push).toHaveBeenLastCalledWith('/browse?type=series', { scroll: false })
    fireEvent.change(screen.getByLabelText('Sort'), { target: { value: 'title_asc' } })
    expect(push).toHaveBeenLastCalledWith('/browse?sort=title_asc', { scroll: false })
    fireEvent.click(screen.getByRole('button', { name: 'List view' }))
    expect(push).toHaveBeenLastCalledWith('/browse?page=2&view=list', { scroll: false })
  })

  test('clearing a select drops that facet', () => {
    render(<FilterBar state={{ ...DEFAULT_STATE, genre: ['war'] }} />)
    fireEvent.change(screen.getByLabelText('Genre'), { target: { value: '' } })
    expect(push).toHaveBeenLastCalledWith('/browse', { scroll: false })
  })

  test('the date range commits only a complete, valid window', () => {
    render(<FilterBar state={DEFAULT_STATE} />)
    const from = screen.getByLabelText('From')
    const to = screen.getByLabelText('To')
    fireEvent.change(from, { target: { value: '2026-12-01' } })
    expect(push).not.toHaveBeenCalled()
    fireEvent.change(to, { target: { value: '2026-11-01' } })
    expect(push).not.toHaveBeenCalled()
    expect(screen.getByRole('status').textContent).toMatch(/within 62 days/)
    fireEvent.change(to, { target: { value: '2026-12-20' } })
    expect(push).toHaveBeenLastCalledWith('/browse?from=2026-12-01&to=2026-12-20', { scroll: false })
  })

  test('emptying both dates clears the window', () => {
    render(<FilterBar state={{ ...DEFAULT_STATE, from: '2026-12-01', to: '2026-12-02' }} />)
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText('To'), { target: { value: '' } })
    expect(push).toHaveBeenLastCalledWith('/browse', { scroll: false })
  })
})

describe('SearchBox', () => {
  const items = [
    { id: 11, name: 'Paper Kites', season: 2, type: 'series' },
    { id: 20, name: 'Paper Moon Detective', season: null, type: 'movie' },
  ]

  async function typeAndWait(value: string) {
    const box = screen.getByRole('combobox', { name: 'Search titles' })
    fireEvent.change(box, { target: { value } })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(250)
    })
    return box
  }

  beforeEach(() => {
    vi.useFakeTimers()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(JSON.stringify({ items }))),
    )
  })

  test('shows suggestions after a pause and ArrowDown twice + Enter opens the second', async () => {
    render(<SearchBox />)
    const box = await typeAndWait('paper')
    expect(screen.getAllByRole('option')).toHaveLength(2)
    expect(box.getAttribute('aria-expanded')).toBe('true')
    fireEvent.keyDown(box, { key: 'ArrowDown' })
    fireEvent.keyDown(box, { key: 'ArrowDown' })
    expect(box.getAttribute('aria-activedescendant')).toBe(screen.getAllByRole('option')[1]?.id)
    fireEvent.keyDown(box, { key: 'ArrowUp' })
    fireEvent.keyDown(box, { key: 'ArrowDown' })
    fireEvent.submit(box.closest('form') as HTMLFormElement)
    expect(push).toHaveBeenLastCalledWith('/title/20')
  })

  test('Enter without a highlight searches browse; Escape and blur close', async () => {
    render(<SearchBox />)
    const box = await typeAndWait('paper ')
    fireEvent.keyDown(box, { key: 'Escape' })
    expect(box.getAttribute('aria-expanded')).toBe('false')
    fireEvent.focus(box)
    expect(box.getAttribute('aria-expanded')).toBe('true')
    fireEvent.blur(box)
    expect(box.getAttribute('aria-expanded')).toBe('false')
    fireEvent.submit(box.closest('form') as HTMLFormElement)
    expect(push).toHaveBeenLastCalledWith('/browse?q=paper')
  })

  test('clicking an option opens it; arrows do nothing without options', async () => {
    render(<SearchBox />)
    const box = screen.getByRole('combobox', { name: 'Search titles' })
    fireEvent.keyDown(box, { key: 'ArrowDown' })
    expect(box.getAttribute('aria-activedescendant')).toBeNull()
    fireEvent.submit(box.closest('form') as HTMLFormElement)
    expect(push).not.toHaveBeenCalled()
    await typeAndWait('paper')
    fireEvent.mouseDown(screen.getByRole('option', { name: /Paper Kites/ }))
    expect(push).toHaveBeenLastCalledWith('/title/11')
  })
})

describe('ThemeMenu', () => {
  beforeEach(() => {
    // jsdom lacks the layout APIs Radix's floating content measures with.
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    )
    localStorage.clear()
  })

  function openMenu() {
    fireEvent.keyDown(screen.getByRole('button', { name: 'Theme' }), { key: 'Enter' })
    return screen.getAllByRole('menuitemradio')
  }

  test('offers Light, Dark and System, with System checked by default', () => {
    render(<ThemeMenu />)
    const items = openMenu()
    expect(items.map((i) => i.textContent)).toEqual(['Light', 'Dark', 'System'])
    expect(screen.getByRole('menuitemradio', { name: 'System' }).getAttribute('aria-checked')).toBe('true')
  })

  test('picking Light saves it, paints light and checks it', () => {
    render(<ThemeMenu />)
    openMenu()
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Light' }))
    expect(document.documentElement.classList.contains('light')).toBe(true)
    expect(localStorage.getItem('theme')).toBe('light')
    expect(screen.getByRole('button', { name: 'Theme' }).getAttribute('title')).toBe('Theme: Light')
    openMenu()
    expect(screen.getByRole('menuitemradio', { name: 'Light' }).getAttribute('aria-checked')).toBe('true')
  })

  test('picking System clears the saved choice', () => {
    localStorage.setItem('theme', 'dark')
    render(<ThemeMenu />)
    openMenu()
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'System' }))
    expect(localStorage.getItem('theme')).toBeNull()
    expect(screen.getByRole('button', { name: 'Theme' }).getAttribute('title')).toBe('Theme: System')
  })
})
