import { readFileSync } from 'node:fs'
import { expect, test } from 'vitest'

test('theme palettes, platform chips and layout tokens stay consistent', () => {
  const css = readFileSync(new URL('./globals.css', import.meta.url), 'utf8')
  expect(css.match(/^\s*--[\w-]+: [^;]+;/gm)?.map((line) => line.trim())).toMatchSnapshot()
})

test('platform chip colours are always emitted, since chips read them from inline styles', () => {
  const css = readFileSync(new URL('./globals.css', import.meta.url), 'utf8')
  expect(css).toMatch(/@theme static \{[^}]*--color-platform-netflix/)
})
