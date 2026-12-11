// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import fc from 'fast-check'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { ADVANCE_MS, DeferUntilMoved, HeroCarousel, segmentState } from './HeroCarousel'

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
      {LABELS.map((l, i) => (
        <div key={l} data-testid="slide">
          <a href={`#${l}`}>{l}</a>
          <DeferUntilMoved defer={i > 0} fallback={<span data-testid="placeholder" />}>
            <i data-testid="image" />
          </DeferUntilMoved>
        </div>
      ))}
    </HeroCarousel>,
  )
}

const images = () => screen.queryAllByTestId('image').length
const placeholders = () => screen.queryAllByTestId('placeholder').length

const current = () =>
  screen.getAllByRole('button', { name: /^Show slide/ }).findIndex((b) => b.getAttribute('aria-current') === 'true') + 1
const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms))
const track = () => screen.getAllByTestId('slide')[0]?.parentElement as HTMLElement
const root = () => track().parentElement as HTMLElement
const segments = () =>
  screen
    .getAllByRole('button', { name: /^Show slide/ })
    .map((b) => b.querySelector('[data-segment]')?.getAttribute('data-segment'))

test('advances every 2 seconds and wraps to the first slide', () => {
  expect(ADVANCE_MS).toBe(2000)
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

test('later slides hold placeholders instead of images until the carousel first moves on its own', () => {
  mount()
  expect([images(), placeholders()]).toEqual([1, 2])
  wait(ADVANCE_MS - 1)
  expect(images()).toBe(1)
  wait(1)
  expect([images(), placeholders()]).toEqual([3, 0])
})

test("a control or a swipe reveals the later slides' images", () => {
  mount()
  fireEvent.click(screen.getByRole('button', { name: 'Next slide' }))
  expect(images()).toBe(3)
  cleanup()
  mount()
  fireEvent.pointerDown(track())
  expect(images()).toBe(3)
})

test('outside a carousel deferred content always renders', () => {
  render(
    <DeferUntilMoved defer fallback={<span data-testid="placeholder" />}>
      <i data-testid="image" />
    </DeferUntilMoved>,
  )
  expect([images(), placeholders()]).toEqual([1, 0])
})

test('reports running, paused and stopped rotation for the CSS', () => {
  mount()
  expect(root().dataset.rotation).toBe('running')
  fireEvent.pointerEnter(root(), { pointerType: 'mouse' })
  expect(root().dataset.rotation).toBe('paused')
  fireEvent.pointerLeave(root(), { pointerType: 'mouse' })
  expect(root().dataset.rotation).toBe('running')
  fireEvent.focus(screen.getByRole('link', { name: 'Alpha' }))
  expect(root().dataset.rotation).toBe('paused')
  fireEvent.blur(screen.getByRole('link', { name: 'Alpha' }), { relatedTarget: document.body })
  Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true })
  act(() => {
    document.dispatchEvent(new Event('visibilitychange'))
  })
  expect(root().dataset.rotation).toBe('paused')
  Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })
  act(() => {
    document.dispatchEvent(new Event('visibilitychange'))
  })
  fireEvent.click(screen.getByRole('button', { name: 'Next slide' }))
  expect(root().dataset.rotation).toBe('stopped')
})

test('starts stopped under reduced motion', () => {
  reduced = true
  mount()
  expect(root().dataset.rotation).toBe('stopped')
})

test('flips the animation cycle when rotation resumes, not when the slide changes', () => {
  mount()
  expect(root().dataset.cycle).toBe('a')
  wait(ADVANCE_MS)
  expect([current(), root().dataset.cycle]).toEqual([2, 'a'])
  fireEvent.pointerEnter(root(), { pointerType: 'mouse' })
  expect(root().dataset.cycle).toBe('a')
  fireEvent.pointerLeave(root(), { pointerType: 'mouse' })
  expect(root().dataset.cycle).toBe('b')
  fireEvent.click(screen.getByRole('button', { name: 'Pause slideshow' }))
  expect(root().dataset.cycle).toBe('b')
  fireEvent.click(screen.getByRole('button', { name: 'Play slideshow' }))
  expect(root().dataset.cycle).toBe('a')
})

test('segments mark earlier slides done, the current one, and later ones next, resetting on wrap', () => {
  mount()
  expect(segments()).toEqual(['current', 'next', 'next'])
  wait(ADVANCE_MS)
  expect(segments()).toEqual(['done', 'current', 'next'])
  wait(ADVANCE_MS)
  expect(segments()).toEqual(['done', 'done', 'current'])
  wait(ADVANCE_MS)
  expect(segments()).toEqual(['current', 'next', 'next'])
})

test('exposes the advance interval to CSS', () => {
  mount()
  expect(root().style.getPropertyValue('--hero-advance')).toBe(`${ADVANCE_MS}ms`)
})

test('exactly one segment is current, with every earlier one done and every later one next', () => {
  fc.assert(
    fc.property(
      fc
        .integer({ min: 2, max: 5 })
        .chain((count) => fc.tuple(fc.constant(count), fc.integer({ min: 0, max: count - 1 }))),
      ([count, active]) => {
        const states = Array.from({ length: count }, (_, i) => segmentState(i, active))
        expect(states.filter((s) => s === 'current')).toHaveLength(1)
        expect(states.slice(0, active).every((s) => s === 'done')).toBe(true)
        expect(states.slice(active + 1).every((s) => s === 'next')).toBe(true)
      },
    ),
  )
})
