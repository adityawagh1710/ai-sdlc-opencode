import { afterEach, beforeEach, expect, test, vi } from 'vitest'

type Ticker = typeof import('./ticker')

class FakeDocument extends EventTarget {
  visibilityState: 'visible' | 'hidden' = 'visible'
  setHidden(hidden: boolean) {
    this.visibilityState = hidden ? 'hidden' : 'visible'
    this.dispatchEvent(new Event('visibilitychange'))
  }
}

let doc: FakeDocument
let ticker: Ticker

beforeEach(async () => {
  vi.useFakeTimers({ now: Date.parse('2026-12-09T00:00:00Z') })
  doc = new FakeDocument()
  vi.stubGlobal('document', doc)
  vi.resetModules()
  ticker = await import('./ticker')
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

test('many subscribers share a single interval', () => {
  const spy = vi.spyOn(globalThis, 'setInterval')
  const calls = Array.from({ length: 50 }, () => vi.fn())
  const unsubs = calls.map((l) => ticker.subscribe(l))
  expect(spy).toHaveBeenCalledTimes(1)
  expect(vi.getTimerCount()).toBe(1)

  vi.advanceTimersByTime(3 * ticker.TICK_MS)
  for (const l of calls) expect(l).toHaveBeenCalledTimes(3)
  expect(ticker.getNow()).toBe(Date.parse('2026-12-09T00:00:03Z'))

  unsubs.forEach((u) => u())
  expect(ticker.isRunning()).toBe(false)
  expect(vi.getTimerCount()).toBe(0)
})

test('pauses while the tab is hidden and catches up when visible', () => {
  const listener = vi.fn()
  const unsub = ticker.subscribe(listener)
  doc.setHidden(true)
  expect(ticker.isRunning()).toBe(false)
  vi.advanceTimersByTime(10 * ticker.TICK_MS)
  expect(listener).not.toHaveBeenCalled()

  doc.setHidden(false)
  expect(listener).toHaveBeenCalledTimes(1)
  expect(ticker.getNow()).toBe(Date.parse('2026-12-09T00:00:10Z'))
  expect(ticker.isRunning()).toBe(true)
  unsub()
})

test('does not start when subscribed from a hidden tab', () => {
  doc.visibilityState = 'hidden'
  const unsub = ticker.subscribe(vi.fn())
  expect(ticker.isRunning()).toBe(false)
  unsub()
})

test('batches notifications into an animation frame when available', () => {
  const frames: FrameRequestCallback[] = []
  vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => frames.push(cb))
  const listener = vi.fn()
  const unsub = ticker.subscribe(listener)
  vi.advanceTimersByTime(ticker.TICK_MS)
  expect(listener).not.toHaveBeenCalled()
  frames.forEach((f) => f(0))
  expect(listener).toHaveBeenCalledTimes(1)
  unsub()
})

test('works without a document (server)', () => {
  vi.stubGlobal('document', undefined)
  const unsub = ticker.subscribe(vi.fn())
  expect(ticker.isRunning()).toBe(true)
  unsub()
  expect(ticker.isRunning()).toBe(false)
})
