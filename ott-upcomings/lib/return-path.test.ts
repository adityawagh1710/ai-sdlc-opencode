import fc from 'fast-check'
import { describe, expect, it, vi } from 'vitest'
import { goToSignIn, safeReturnPath, signInHref } from './return-path'

describe('safeReturnPath', () => {
  it('keeps same-site paths with query and hash', () => {
    expect(safeReturnPath('/title/42')).toBe('/title/42')
    expect(safeReturnPath('/browse?platform=netflix#top')).toBe('/browse?platform=netflix#top')
    expect(safeReturnPath(['/title/7', '/x'])).toBe('/title/7')
  })

  it.each([
    undefined,
    null,
    '',
    'title/42',
    '//evil.example/x',
    '/\\evil.example',
    'https://evil.example',
    'javascript:alert(1)',
    '/\tfoo',
    '/.//evil.example',
    '/..//evil.example',
    '/%2F%2Fevil.example',
    '/\t/evil.example',
    '/%5Cevil.example',
    `/${'a'.repeat(600)}`,
  ])('falls back to /account for %j', (raw) => {
    expect(safeReturnPath(raw)).toBe('/account')
  })

  it('never returns anything but a single-slash path', () => {
    fc.assert(
      fc.property(fc.string(), (raw) => {
        const out = safeReturnPath(raw)
        expect(out.startsWith('/')).toBe(true)
        expect(out.startsWith('//')).toBe(false)
      }),
    )
  })

  it('builds the sign-in link', () => {
    expect(signInHref('/title/42')).toBe('/signin?next=%2Ftitle%2F42')
  })
})

it('goToSignIn sends the browser to sign in and back to the current page', () => {
  const assign = vi.fn()
  vi.stubGlobal('window', { location: { pathname: '/title/3', search: '?x=1', assign } })
  goToSignIn()
  expect(assign).toHaveBeenCalledWith('/signin?next=%2Ftitle%2F3%3Fx%3D1')
  vi.unstubAllGlobals()
})
