import { renderToStaticMarkup as render } from 'react-dom/server'
import { afterEach, expect, test, vi } from 'vitest'
import { readReducedMotion, subscribeReducedMotion, usePrefersReducedMotion } from './usePrefersReducedMotion'

afterEach(() => vi.unstubAllGlobals())

function stubMatchMedia(matches: boolean) {
  const mql = Object.assign(new EventTarget(), { matches })
  vi.stubGlobal('matchMedia', (q: string) => (q === '(prefers-reduced-motion: reduce)' ? mql : null))
  return mql
}

test('reads the OS setting when matchMedia exists', () => {
  expect(readReducedMotion()).toBe(false)
  stubMatchMedia(true)
  expect(readReducedMotion()).toBe(true)
})

test('subscribes to changes and unsubscribes cleanly', () => {
  const mql = stubMatchMedia(false)
  const onChange = vi.fn()
  const unsub = subscribeReducedMotion(onChange)
  mql.dispatchEvent(new Event('change'))
  unsub()
  mql.dispatchEvent(new Event('change'))
  expect(onChange).toHaveBeenCalledTimes(1)
})

test('subscribe is a no-op without matchMedia', () => {
  expect(() => subscribeReducedMotion(vi.fn())()).not.toThrow()
})

test('server render uses the hydration-safe default', () => {
  stubMatchMedia(true)
  function Probe() {
    return <span>{String(usePrefersReducedMotion())}</span>
  }
  expect(render(<Probe />)).toBe('<span>false</span>')
})
