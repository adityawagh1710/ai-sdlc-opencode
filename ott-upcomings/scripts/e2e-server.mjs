// Starts the production build for Playwright with a fresh temporary database
// and the fictional dev seed. Run `npm run build` first (the e2e script does).
import { spawn } from 'node:child_process'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const dir = mkdtempSync(join(tmpdir(), 'ott-e2e-'))
const port = process.env.E2E_PORT ?? '3300'

const child = spawn('npx', ['next', 'start', '-p', port], {
  stdio: 'inherit',
  env: {
    ...process.env,
    NODE_ENV: 'production',
    DATABASE_PATH: join(dir, 'releases.db'),
    SEED_DEV_DATA: '1',
    // Next forwards a client-sent X-Forwarded-For unchanged; tests use it to
    // simulate distinct clients for per-IP rate limiting.
    TRUSTED_PROXIES: '127.0.0.1,::1',
  },
})

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => child.kill(signal))
}
child.on('exit', (code) => process.exit(code ?? 0))
