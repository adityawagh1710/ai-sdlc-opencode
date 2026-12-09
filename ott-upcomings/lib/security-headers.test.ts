import { expect, test } from 'vitest'
import { securityHeaders } from './security-headers'

test('development evaluation and HTTPS transport policy are independent', () => {
  expect(securityHeaders('abc', true, false).get('content-security-policy')).toContain("'unsafe-eval'")
  const headers = securityHeaders('abc', false, true)
  expect(headers.get('content-security-policy')).not.toContain("'unsafe-eval'")
  expect(headers.get('strict-transport-security')).toBe('max-age=31536000')
  expect(securityHeaders('abc', false, false).has('strict-transport-security')).toBe(false)
})

test('inline <style> elements are allowed only in development', () => {
  const styles = (dev: boolean) =>
    securityHeaders('abc', dev, false)
      .get('Content-Security-Policy')
      ?.split('; ')
      .find((d) => d.startsWith('style-src-elem'))
  expect(styles(false)).toBe("style-src-elem 'self' 'nonce-abc'")
  expect(styles(true)).toBe("style-src-elem 'self' 'unsafe-inline'")
})
