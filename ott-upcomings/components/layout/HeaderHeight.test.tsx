// @vitest-environment jsdom
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { HeaderHeight, SITE_HEADER_ID } from './HeaderHeight'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  document.documentElement.style.removeProperty('--header-h')
  Reflect.deleteProperty(HTMLElement.prototype, 'offsetHeight')
})

/** Renders a header that measures `height` px when HeaderHeight first reads it. */
function renderHeader(height: number) {
  Object.defineProperty(HTMLElement.prototype, 'offsetHeight', { configurable: true, value: height })
  const view = render(
    <>
      <header id={SITE_HEADER_ID} />
      <HeaderHeight />
    </>,
  )
  return { view, header: document.getElementById(SITE_HEADER_ID) as HTMLElement }
}

test('publishes the header height, and republishes it only when a resize changes it', () => {
  let onResize: () => void = () => {}
  const disconnect = vi.fn()
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(cb: () => void) {
        onResize = cb
      }
      observe() {}
      disconnect = disconnect
    },
  )
  const { view, header } = renderHeader(180)
  expect(document.documentElement.style.getPropertyValue('--header-h')).toBe('180px')
  const write = vi.spyOn(document.documentElement.style, 'setProperty')
  onResize()
  expect(write).not.toHaveBeenCalled()
  Object.defineProperty(header, 'offsetHeight', { configurable: true, value: 64 })
  onResize()
  expect(document.documentElement.style.getPropertyValue('--header-h')).toBe('64px')
  view.unmount()
  expect(disconnect).toHaveBeenCalled()
})

test('without ResizeObserver it still publishes the height once', () => {
  vi.stubGlobal('ResizeObserver', undefined)
  renderHeader(96)
  expect(document.documentElement.style.getPropertyValue('--header-h')).toBe('96px')
})

test('without a header it publishes nothing', () => {
  render(<HeaderHeight />)
  expect(document.documentElement.style.getPropertyValue('--header-h')).toBe('')
})
