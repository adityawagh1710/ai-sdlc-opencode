// @vitest-environment jsdom
import { runInNewContext } from 'node:vm'
import fc from 'fast-check'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

type ThemeModule = typeof import('./theme')

// Each test gets a fresh module, so the per-page-view choice never leaks.
async function load(): Promise<ThemeModule> {
  vi.resetModules()
  return import('./theme')
}

// A controllable stand-in for matchMedia('(prefers-color-scheme: light)').
function stubDevice(light: boolean) {
  const handlers = new Set<() => void>()
  const query = {
    get matches() {
      return light
    },
    addEventListener: (_: string, h: () => void) => handlers.add(h),
    removeEventListener: (_: string, h: () => void) => handlers.delete(h),
  }
  vi.stubGlobal('matchMedia', () => query)
  return {
    set(next: boolean) {
      light = next
      for (const h of handlers) h()
    },
    listeners: () => handlers.size,
  }
}

function blockStorage() {
  const deny = () => {
    throw new Error('denied')
  }
  vi.stubGlobal('localStorage', { getItem: deny, setItem: deny, removeItem: deny })
}

beforeEach(() => {
  localStorage.clear()
  document.documentElement.className = 'dark'
})
afterEach(() => vi.unstubAllGlobals())

describe('choice and resolved theme', () => {
  test('System is the default when nothing is saved', async () => {
    stubDevice(true)
    const t = await load()
    expect(t.readChoice()).toBe('system')
    expect(t.resolveTheme('system')).toBe('light')
  })

  test('Light and Dark are saved; System clears the saved value', async () => {
    stubDevice(false)
    const t = await load()
    t.setChoice('light')
    expect(localStorage.getItem(t.THEME_KEY)).toBe('light')
    expect(t.readResolved()).toBe('light')
    t.setChoice('dark')
    expect(localStorage.getItem(t.THEME_KEY)).toBe('dark')
    expect(t.readResolved()).toBe('dark')
    t.setChoice('system')
    expect(localStorage.getItem(t.THEME_KEY)).toBeNull()
    expect(t.readChoice()).toBe('system')
  })

  test('System paints the device appearance', async () => {
    stubDevice(true)
    const t = await load()
    t.setChoice('system')
    expect(t.readResolved()).toBe('light')
    expect(document.documentElement.className).toBe('light')
  })

  test('a saved choice is read back on a fresh page view', async () => {
    stubDevice(true)
    localStorage.setItem('theme', 'dark')
    const t = await load()
    expect(t.readChoice()).toBe('dark')
  })

  test('blocked storage still applies the pick for this page view, then follows the device', async () => {
    stubDevice(false)
    blockStorage()
    const t = await load()
    expect(t.readChoice()).toBe('system')
    t.setChoice('light')
    expect(t.readResolved()).toBe('light')
    expect(t.readChoice()).toBe('light')
    const next = await load()
    expect(next.readChoice()).toBe('system')
  })

  test('subscribers hear every change and can unsubscribe', async () => {
    stubDevice(false)
    const t = await load()
    const listener = vi.fn()
    const unsub = t.subscribeTheme(listener)
    t.setChoice('light')
    t.setChoice('system')
    expect(listener).toHaveBeenCalledTimes(2)
    unsub()
    t.setChoice('dark')
    expect(listener).toHaveBeenCalledTimes(2)
  })

  test('without matchMedia the device reads as dark', async () => {
    vi.stubGlobal('matchMedia', undefined)
    const t = await load()
    expect(t.deviceTheme()).toBe('dark')
    expect(t.watchDeviceTheme()).toBeTypeOf('function')
  })
})

describe('inline pre-paint script', () => {
  function runScript(script: string, saved: string | null | 'throws', deviceLight: boolean): string[] {
    const classes = new Set(['dark'])
    runInNewContext(script, {
      localStorage: {
        getItem: () => {
          if (saved === 'throws') throw new Error('denied')
          return saved
        },
      },
      matchMedia: () => ({ matches: deviceLight }),
      document: {
        documentElement: {
          classList: { replace: (a: string, b: string) => classes.delete(a) && classes.add(b) },
        },
      },
    })
    return [...classes]
  }

  test.each([
    ['light', true, 'light'],
    ['light', false, 'light'],
    ['dark', true, 'dark'],
    ['dark', false, 'dark'],
    [null, true, 'light'],
    [null, false, 'dark'],
    ['sepia', true, 'light'],
    ['sepia', false, 'dark'],
    ['throws', true, 'light'],
    ['throws', false, 'dark'],
  ] as const)('saved %s on a light=%s device paints %s', async (saved, deviceLight, expected) => {
    const { THEME_INIT_SCRIPT } = await load()
    expect(runScript(THEME_INIT_SCRIPT, saved, deviceLight)).toEqual([expected])
  })

  test('any saved value other than light or dark follows the device', async () => {
    const { THEME_INIT_SCRIPT } = await load()
    fc.assert(
      fc.property(
        fc.string().filter((s) => s !== 'light' && s !== 'dark'),
        fc.boolean(),
        (saved, deviceLight) => {
          expect(runScript(THEME_INIT_SCRIPT, saved, deviceLight)).toEqual([deviceLight ? 'light' : 'dark'])
        },
      ),
    )
  })

  test('the script never throws, even without matchMedia', async () => {
    const { THEME_INIT_SCRIPT } = await load()
    expect(() => runInNewContext(THEME_INIT_SCRIPT, { localStorage: { getItem: () => null } })).not.toThrow()
  })
})

describe('live device tracking', () => {
  test('a device change repaints and notifies under System', async () => {
    const device = stubDevice(false)
    const t = await load()
    const listener = vi.fn()
    t.subscribeTheme(listener)
    const stop = t.watchDeviceTheme()
    device.set(true)
    expect(t.readResolved()).toBe('light')
    expect(listener).toHaveBeenCalledOnce()
    stop()
    expect(device.listeners()).toBe(0)
  })

  test('starting to watch repaints a device change that landed before hydration', async () => {
    stubDevice(true)
    const t = await load()
    expect(document.documentElement.className).toBe('dark')
    const stop = t.watchDeviceTheme()
    expect(t.readResolved()).toBe('light')
    stop()
  })

  test('a device change is ignored under a saved Light or Dark choice', async () => {
    const device = stubDevice(false)
    const t = await load()
    t.setChoice('dark')
    const listener = vi.fn()
    t.subscribeTheme(listener)
    const stop = t.watchDeviceTheme()
    device.set(true)
    expect(t.readResolved()).toBe('dark')
    expect(listener).not.toHaveBeenCalled()
    stop()
  })
})
