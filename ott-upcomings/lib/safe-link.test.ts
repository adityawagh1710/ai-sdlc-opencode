import fc from 'fast-check'
import { expect, test } from 'vitest'
import curated from '../internal/linkhosts/link-hosts.json'
import { safeLink } from './safe-link'

test('every accepted reference is HTTPS on a curated host', () => {
  fc.assert(
    fc.property(
      fc.oneof(
        fc.string(),
        fc.webUrl(),
        fc.tuple(fc.constantFrom(...curated.hosts), fc.string()).map(([host, path]) => `https://${host}/${path}`),
      ),
      (raw) => {
        const result = safeLink(raw, 'reference')
        if (!result) return
        const url = new URL(result)
        expect(url.protocol).toBe('https:')
        expect(curated.hosts).toContain(url.hostname)
        expect(url.username + url.password + url.port).toBe('')
      },
    ),
  )
})

test('accepts real trailer URLs and rejects explicit ports and credentials', () => {
  expect(safeLink('https://youtu.be/clip', 'trailer')).toBe('https://youtu.be/clip')
  expect(safeLink('https://youtu.be:443/clip', 'trailer')).toBeNull()
  expect(safeLink('https://user@youtu.be/clip', 'trailer')).toBeNull()
})
