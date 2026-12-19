// @vitest-environment jsdom
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { NavProgress } from './NavProgress'

const linkStatus = vi.hoisted(() => ({ pending: false }))
vi.mock('next/link', () => ({ useLinkStatus: () => linkStatus }))

afterEach(() => {
  cleanup()
  linkStatus.pending = false
})

test('NavProgress renders nothing when idle and a top bar when pending', () => {
  linkStatus.pending = false
  const idle = render(<NavProgress />)
  expect(idle.container.querySelector('[data-slot="nav-progress"]')).toBeNull()

  linkStatus.pending = true
  const busy = render(<NavProgress />)
  const bar = busy.container.querySelector('[data-slot="nav-progress"]')
  expect(bar).not.toBeNull()
  expect(bar?.getAttribute('aria-hidden')).toBe('true')
  expect(bar?.className).toContain('nav-progress-bar')
})
