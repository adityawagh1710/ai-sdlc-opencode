import { expect, test } from '@playwright/test'

test('optimizer rejects images outside the TMDB allow-list', async ({ request }) => {
  const response = await request.get('/_next/image', {
    params: { url: 'https://invalid.example/poster.png', w: 640, q: 75 },
  })
  expect(response.status()).toBe(400)
})

test('HTML has fresh script nonces and local security headers', async ({ request }) => {
  const nonces = new Set<string>()
  for (let i = 0; i < 2; i++) {
    const response = await request.get('/')
    expect(response.status()).toBe(200)
    const headers = response.headers()
    expect(headers).toMatchObject({
      'x-content-type-options': 'nosniff',
      'referrer-policy': 'strict-origin-when-cross-origin',
      'x-frame-options': 'DENY',
      'cross-origin-opener-policy': 'same-origin',
      'permissions-policy': 'camera=(), microphone=(), geolocation=(), payment=()',
    })
    expect(headers['x-powered-by']).toBeUndefined()
    expect(headers['strict-transport-security']).toBeUndefined()
    const policy = headers['content-security-policy'] ?? ''
    expect(policy).not.toContain("'unsafe-eval'")
    const nonce = /'nonce-([^']+)'/.exec(policy)?.[1]
    expect(nonce).toBeTruthy()
    const scripts = (await response.text()).match(/<script\b[^>]*>/g) ?? []
    expect(scripts.length).toBeGreaterThan(0)
    for (const script of scripts) expect(script).toContain(`nonce="${nonce}"`)
    nonces.add(nonce ?? '')
  }
  expect(nonces.size).toBe(2)
})
