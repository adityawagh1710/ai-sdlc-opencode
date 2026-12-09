import { afterEach, expect, test, vi } from 'vitest'
import { register } from './instrumentation'

afterEach(() => vi.unstubAllEnvs())

test('generates a 256-bit hex internal token on the Node.js server', () => {
  vi.stubEnv('NEXT_RUNTIME', 'nodejs')
  vi.stubEnv('CATALOG_INTERNAL_TOKEN', '')
  register()
  const first = process.env.CATALOG_INTERNAL_TOKEN
  expect(first).toMatch(/^[0-9a-f]{64}$/)
  vi.stubEnv('CATALOG_INTERNAL_TOKEN', '')
  register()
  expect(process.env.CATALOG_INTERNAL_TOKEN).not.toBe(first)
})

test('keeps an operator-provided token', () => {
  vi.stubEnv('NEXT_RUNTIME', 'nodejs')
  vi.stubEnv('CATALOG_INTERNAL_TOKEN', 'x'.repeat(40))
  register()
  expect(process.env.CATALOG_INTERNAL_TOKEN).toBe('x'.repeat(40))
})

test('does nothing in the edge runtime', () => {
  vi.stubEnv('NEXT_RUNTIME', 'edge')
  vi.stubEnv('CATALOG_INTERNAL_TOKEN', '')
  register()
  expect(process.env.CATALOG_INTERNAL_TOKEN).toBe('')
})
