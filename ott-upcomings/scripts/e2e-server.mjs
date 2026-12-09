// Starts everything Playwright needs from one production build (run `npm run
// build` first; the e2e script does), each app with its own temporary database:
//   - fake TMDB and Watchmode servers on loopback (e2e/fakes);
//   - sync app A (fake keys, NODE_ENV=test so the loopback base-URL overrides apply);
//   - sync app B (no API keys: syncs the curated dataset only);
//   - the main app on E2E_PORT with the fictional dev seed and sync disabled.
// Every key is set explicitly, because next start would otherwise read a
// developer's real keys from .env.
import { spawn } from 'node:child_process'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import fakes from '../e2e/fakes/config.json' with { type: 'json' }

const port = process.env.E2E_PORT ?? '3300'
const children = []

function start(cmd, args, env) {
  const child = spawn(cmd, args, { stdio: 'inherit', env: { ...process.env, ...env } })
  children.push(child)
  child.on('exit', (code) => {
    for (const c of children) if (c !== child) c.kill('SIGTERM')
    process.exit(code ?? 0)
  })
  return child
}

function app(appPort, env, overrides) {
  const dir = mkdtempSync(join(tmpdir(), 'ott-e2e-'))
  if (overrides) writeFileSync(join(dir, 'overrides.json'), JSON.stringify(overrides))
  return start('npx', ['next', 'start', '-p', String(appPort)], {
    NODE_ENV: 'production',
    DATABASE_PATH: join(dir, 'releases.db'),
    OVERRIDES_PATH: join(dir, 'overrides.json'),
    // Next forwards a client-sent X-Forwarded-For unchanged; tests use it to
    // simulate distinct clients for per-IP rate limiting.
    TRUSTED_PROXIES: '127.0.0.1,::1',
    SEED_DEV_DATA: '0',
    SYNC_TOKEN: '',
    TMDB_READ_TOKEN: '',
    WATCHMODE_API_KEY: '',
    TMDB_BASE_URL: '',
    WATCHMODE_BASE_URL: '',
    ...env,
  })
}

async function waitFor(url) {
  for (let i = 0; i < 240; i++) {
    try {
      const res = await fetch(url)
      if (res.status < 500) return
    } catch {
      // not up yet
    }
    await new Promise((resolve) => setTimeout(resolve, 500))
  }
  throw new Error(`e2e-server: ${url} did not start`)
}

start('node', ['--experimental-strip-types', '--no-warnings', 'e2e/fakes/server.ts'], {})
// A fictional curated entry dated relative to today, so the ours source always
// contributes a release inside the sync window, whatever the shipped dataset holds.
const curatedDate = new Date(Date.now() + 20 * 86_400_000).toISOString().slice(0, 10)
const curated = [
  {
    name: 'E2E Fake Curated Film',
    type: 'movie',
    platform: 'zee5',
    release_date: curatedDate,
    languages: ['hi'],
    genres: ['drama'],
    reference_url: 'https://www.zee5.com/e2e-fake',
    curated_at: curatedDate,
  },
]
app(
  fakes.syncPort,
  {
    NODE_ENV: 'test',
    SYNC_TOKEN: fakes.syncToken,
    TMDB_READ_TOKEN: fakes.tmdbToken,
    WATCHMODE_API_KEY: fakes.watchmodeKey,
    TMDB_BASE_URL: `http://127.0.0.1:${fakes.tmdbPort}`,
    WATCHMODE_BASE_URL: `http://127.0.0.1:${fakes.watchmodePort}`,
  },
  curated,
)
app(fakes.noKeysPort, { SYNC_TOKEN: fakes.syncToken })
await Promise.all([fakes.syncPort, fakes.noKeysPort].map((p) => waitFor(`http://127.0.0.1:${p}/api/health`)))
// The main app starts last: Playwright waits for its health check.
app(port, { SEED_DEV_DATA: '1' })

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => {
    for (const c of children) c.kill(signal)
  })
}
