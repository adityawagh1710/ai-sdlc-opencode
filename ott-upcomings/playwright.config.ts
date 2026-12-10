import { defineConfig } from '@playwright/test'

const port = process.env.E2E_PORT ?? '3300'
const mailSmtp = process.env.E2E_MAILPIT_SMTP_PORT ?? '1125'
const mailHttp = process.env.E2E_MAILPIT_HTTP_PORT ?? '8125'

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    trace: 'retain-on-failure',
  },
  webServer: [
    {
      // Local mail catcher for sign-in codes (docs/auth.md).
      command: 'node scripts/mailpit.mjs',
      url: `http://127.0.0.1:${mailHttp}/api/v1/info`,
      // Ports apart from the dev inbox (1025/8025), so test mail never lands there.
      env: { MAILPIT_SMTP_PORT: mailSmtp, MAILPIT_HTTP_PORT: mailHttp },
      timeout: 120_000,
      // SIGTERM lets scripts/mailpit.mjs remove its Docker container; the default SIGKILL would leak it.
      gracefulShutdown: { signal: 'SIGTERM', timeout: 10_000 },
      reuseExistingServer: !process.env.CI,
    },
    {
      command: 'npm run -s build && node scripts/e2e-server.mjs',
      url: `http://127.0.0.1:${port}/api/health`,
      timeout: 300_000,
      reuseExistingServer: !process.env.CI,
      env: { E2E_PORT: port, E2E_MAILPIT_SMTP_PORT: mailSmtp },
    },
  ],
})
