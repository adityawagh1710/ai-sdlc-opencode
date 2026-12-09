import fc from 'fast-check'
import { expect, test } from 'vitest'
import { CODE_LENGTH, digitsFrom } from './otp'

test('pasted text yields its digits in order', () => {
  expect(digitsFrom('482913')).toBe('482913')
  expect(digitsFrom('Your code: 482 913.')).toBe('482913')
  expect(digitsFrom('12345678')).toBe('123456')
  expect(digitsFrom('abc')).toBe('')
  expect(digitsFrom('٤٨٢')).toBe('') // only ASCII digits fill the boxes
})

test('any pasted string yields at most 6 digits, in their original order', () => {
  fc.assert(
    fc.property(fc.string({ unit: 'binary' }), (s) => {
      const out = digitsFrom(s)
      expect(out.length).toBeLessThanOrEqual(CODE_LENGTH)
      expect(out).toMatch(/^[0-9]*$/)
      // out is a prefix of the digits of s, so the order is preserved.
      expect(
        [...s]
          .filter((c) => c >= '0' && c <= '9')
          .join('')
          .startsWith(out),
      ).toBe(true)
    }),
  )
})
