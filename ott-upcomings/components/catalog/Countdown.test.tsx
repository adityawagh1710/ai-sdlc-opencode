import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import { Countdown, formatRemaining } from './Countdown'

const H = 3_600_000

test.each([
  [3 * 24 * H + 4 * H + 30 * 60_000, false, '3d 4h'],
  [3 * 24 * H + 4 * H + 30 * 60_000, true, '3d 4h 30m'],
  [2 * 24 * H, false, '2d 0h'],
  [5 * H + 59_000, false, '5h'],
  [5 * H + 120_000, true, '5h 2m'],
  [10 * 60_000, false, '<1h'],
  [10 * 60_000, true, '10m'],
  [0, false, 'Out now'],
  [-H, true, 'Out now'],
])('formatRemaining(%i, %s) = %s', (ms, detailed, out) => {
  expect(formatRemaining(ms, detailed)).toBe(out)
})

test('server render uses the server clock so hydration matches', () => {
  const html = render(<Countdown target="2026-12-12T00:00:00Z" serverNow={Date.parse('2026-12-09T20:00:00Z')} />)
  expect(html).toContain('role="timer"')
  expect(html).toContain('in 2d 4h')
})

test('past target reads Out now', () => {
  const html = render(
    <Countdown target="2026-12-01T00:00:00Z" serverNow={Date.parse('2026-12-09T00:00:00Z')} detailed />,
  )
  expect(html).toContain('Out now')
  expect(html).not.toContain('in ')
})
