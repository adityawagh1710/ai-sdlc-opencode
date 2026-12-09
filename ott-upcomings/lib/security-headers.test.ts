import { expect, test } from 'vitest'
import { securityHeaders } from './security-headers'

test('development evaluation and HTTPS transport policy are independent', () => {
  expect(securityHeaders('abc', true, false).get('content-security-policy')).toContain("'unsafe-eval'")
  const headers = securityHeaders('abc', false, true)
  expect(headers.get('content-security-policy')).not.toContain("'unsafe-eval'")
  expect(headers.get('strict-transport-security')).toBe('max-age=31536000')
  expect(securityHeaders('abc', false, false).has('strict-transport-security')).toBe(false)
})
