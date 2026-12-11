// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { ADVANCE_MS, HeroCarousel } from './HeroCarousel'

const LABELS = ['Alpha', 'Beta', 'Gamma']
let observed: IntersectionObserverCallback | null = null
let reduced = false

beforeEach(() => {
  vi.useFakeTimers()
  reduced = false
  observed = null
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(cb: IntersectionObserverCallback) {
        observed = cb
      }
      observe() {}
      disconnect() {}
    },
  )
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: reduced && query.includes('reduce'),
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }))
  Element.prototype.scrollTo = vi.fn()
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })
})

function mount() {
  render(
    <HeroCarousel labels={LABELS}>
      {LABELS.map((l) => (
        <div key={l} data-testid="slide">
          <a href={`#${l}`}>{l}</a>
        </div>
      ))}
    </HeroCarousel>,
  )
}

const current = () =>
  screen.getAllByRole('button', { name: /^Show slide/ }).findIndex((b) => b.getAttribute('aria-current') === 'true') + 1
const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms))
const track = () => screen.getAllByTestId('slide')[0]?.parentElement as HTMLElement

test('advances every 7 seconds and wraps to the first slide', () => {
  mount()
  expect(current()).toBe(1)
  wait(ADVANCE_MS - 1)
  expect(current()).toBe(1)
  wait(1)
  expect(current()).toBe(2)
  wait(ADVANCE_MS)
  expect(current()).toBe(3)
  wait(ADVANCE_MS)
  expect(current()).toBe(1)
  expect(Element.prototype.scrollTo).toHaveBeenCalled()
})

test('pauses while a mouse hovers it', () => {
  mount()
  fireEvent.pointerEnter(track().parentElement as HTMLElement, { pointerType: 'mouse' })
  wait(ADVANCE_MS * 3)
  expect(current()).toBe(1)
  fireEvent.pointerLeave(track().parentElement as HTMLElement, { pointerType: 'mouse' })
  wait(ADVANCE_MS)
  expect(current()).toBe(2)
})

test('pauses while focus is inside and announces changes politely', () => {
  mount()
  expect(track().getAttribute('aria-live')).toBe('off')
  fireEvent.focus(screen.getByRole('link', { name: 'Alpha' }))
  expect(track().getAttribute('aria-live')).toBe('polite')
  wait(ADVANCE_MS * 3)
  expect(current()).toBe(1)
  fireEvent.blur(screen.getByRole('link', { name: 'Alpha' }), { relatedTarget: document.body })
  wait(ADVANCE_MS)
  expect(current()).toBe(2)
})

test('pauses while the page is hidden', () => {
  mount()
  Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true })
  act(() => {
    document.dispatchEvent(new Event('visibilitychange'))
  })
  wait(ADVANCE_MS * 3)
  expect(current()).toBe(1)
})

test('a control stops rotation until play is pressed', () => {
  mount()
  fireEvent.click(screen.getByRole('button', { name: 'Previous slide' }))
  expect(current()).toBe(3)
  expect(screen.getByRole('button', { name: 'Play slideshow' })).toBeTruthy()
  wait(ADVANCE_MS * 3)
  expect(current()).toBe(3)
  fireEvent.click(screen.getByRole('button', { name: 'Play slideshow' }))
  wait(ADVANCE_MS)
  expect(current()).toBe(1)
})

test('next and slide buttons change the slide and mark it current', () => {
  mount()
  fireEvent.click(screen.getByRole('button', { name: 'Next slide' }))
  expect(current()).toBe(2)
  fireEvent.click(screen.getByRole('button', { name: 'Show slide 3: Gamma' }))
  expect(current()).toBe(3)
})

test('a swipe stops rotation, and the visible slide follows the scroll', () => {
  mount()
  fireEvent.pointerDown(track())
  act(() => {
    const target = screen.getAllByTestId('slide')[2] as Element
    observed?.(
      [{ target, isIntersecting: true, intersectionRatio: 1 } as IntersectionObserverEntry],
      {} as IntersectionObserver,
    )
  })
  expect(current()).toBe(3)
  wait(ADVANCE_MS * 2)
  expect(current()).toBe(3)
  expect(screen.getByRole('button', { name: 'Play slideshow' })).toBeTruthy()
})

test('slides out of view are inert', () => {
  mount()
  const slides = screen.getAllByTestId('slide')
  expect(slides.map((s) => s.hasAttribute('inert'))).toEqual([false, true, true])
  fireEvent.click(screen.getByRole('button', { name: 'Next slide' }))
  expect(slides.map((s) => s.hasAttribute('inert'))).toEqual([true, false, true])
})

test('with reduced motion it never advances on its own, but the controls still work', () => {
  reduced = true
  mount()
  expect(screen.getByRole('button', { name: 'Play slideshow' })).toBeTruthy()
  wait(ADVANCE_MS * 3)
  expect(current()).toBe(1)
  fireEvent.click(screen.getByRole('button', { name: 'Next slide' }))
  expect(current()).toBe(2)
  expect(Element.prototype.scrollTo).toHaveBeenLastCalledWith(expect.objectContaining({ behavior: 'auto' }))
})
