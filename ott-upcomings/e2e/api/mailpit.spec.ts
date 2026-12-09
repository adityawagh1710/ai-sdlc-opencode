import { expect, test } from '@playwright/test'

import { MAILPIT_URL, codeIn, waitForMessage } from '../mailpit'

// Placeholder until the auth flows exist: proves the e2e Mailpit is up and its API readable.
test('a message sent through Mailpit can be read back from its API', async ({ request }) => {
  const to = `placeholder-${Date.now()}@example.com`
  const since = new Date(Date.now() - 1000)
  const sent = await request.post(`${MAILPIT_URL}/api/v1/send`, {
    data: {
      From: { Email: 'no-reply@localhost' },
      To: [{ Email: to }],
      Subject: 'Your OTT Tracker sign-in code',
      Text: 'Your code is 482913. It expires in 10 minutes.',
    },
  })
  expect(sent.ok()).toBe(true)

  const mail = await waitForMessage(to, since)
  expect(mail.Subject).toBe('Your OTT Tracker sign-in code')
  expect(mail.To[0]?.Address).toBe(to)
  expect(codeIn(mail)).toBe('482913')
})
