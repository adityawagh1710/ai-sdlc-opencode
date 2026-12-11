// Starts everything Playwright needs from one production build (run `npm run
// build` first; the e2e script does), each app with its own temporary database:
//   - fake TMDB and Watchmode servers on loopback (e2e/fakes);
//   - sync app A (fake keys, NODE_ENV=test so the loopback base-URL overrides apply);
//   - sync app B (no API keys: syncs the curated dataset only);
//   - the main app on E2E_PORT with the fictional dev seed and sync disabled.
// Every key is set explicitly, because next start would otherwise read a
// developer's real keys from .env.
import { spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import fakes from '../e2e/fakes/config.json' with { type: 'json' }

const port = process.env.E2E_PORT ?? '3300'
const children = []
// One random auth secret per run; sign-in codes go to the e2e Mailpit (scripts/mailpit.mjs).
const authSecret = randomBytes(32).toString('hex')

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
    PORT: String(appPort),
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
    APP_URL: `http://127.0.0.1:${appPort}`,
    AUTH_SECRET: authSecret,
    AUTH_SECRET_PREVIOUS: '',
    JOBS_TOKEN: '',
    EMAIL_FROM: 'OTT Tracker <no-reply@localhost>',
    SMTP_URL: `smtp://127.0.0.1:${process.env.E2E_MAILPIT_SMTP_PORT ?? '1125'}`,
    EMAIL_API_KEY: '',
    ...env,
  })
}

async function waitFor(url, isUp = (status) => status < 500) {
  for (let i = 0; i < 240; i++) {
    try {
      const res = await fetch(url)
      if (isUp(res.status)) return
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
// UI provenance app: fake sources plus one curated override linked to the fake
// TMDB film, so that release is "Curated by us" and also reported by TMDB.
// Only e2e/ui/detail.spec.ts syncs it, so the sync spec's budget is untouched.
const premiereDate = new Date(Date.now() + 6 * 86_400_000).toISOString().slice(0, 10)
app(
  fakes.uiSyncPort,
  {
    NODE_ENV: 'test',
    SYNC_TOKEN: fakes.syncToken,
    TMDB_READ_TOKEN: fakes.tmdbToken,
    WATCHMODE_API_KEY: fakes.watchmodeKey,
    TMDB_BASE_URL: `http://127.0.0.1:${fakes.tmdbPort}`,
    WATCHMODE_BASE_URL: `http://127.0.0.1:${fakes.watchmodePort}`,
  },
  [
    {
      name: 'E2E Fake Netflix Premiere',
      type: 'movie',
      tmdb_id: 900001,
      tmdb_type: 'movie',
      platform: 'netflix',
      release_date: premiereDate,
      languages: ['hi'],
      genres: ['drama'],
      reference_url: 'https://www.netflix.com/in/e2e-premiere',
      curated_at: premiereDate,
    },
  ],
)
app(fakes.noKeysPort, { SYNC_TOKEN: fakes.syncToken })
// Test-mode app for reminders and auth (NODE_ENV=test): the reminders job and
// the code requests honour the test clock, and its curated overrides live at a
// known path so a test can postpone a release.
const remindDir = join(tmpdir(), `ott-e2e-remind-${fakes.remindPort}`)
rmSync(remindDir, { recursive: true, force: true })
mkdirSync(remindDir)
writeFileSync(join(remindDir, 'overrides.json'), '[]')
app(fakes.remindPort, {
  NODE_ENV: 'test',
  SYNC_TOKEN: fakes.syncToken,
  JOBS_TOKEN: fakes.jobsToken,
  DATABASE_PATH: join(remindDir, 'releases.db'),
  OVERRIDES_PATH: join(remindDir, 'overrides.json'),
})
// Catalog-down app for error states: its database directory does not exist, so
// every catalog read fails and health answers 503 (the process stays up).
app(fakes.brokenPort, { DATABASE_PATH: join(tmpdir(), 'ott-e2e-missing-dir', 'nested', 'releases.db') })
// Empty-catalog app (no seed, never synced) for empty states and the no-hero home.
// It also runs without AUTH_SECRET, so the auth routes' 503 can be tested.
app(fakes.emptyPort, { AUTH_SECRET: '' })
// Stale-catalog app: seeded, at a known database path so e2e/ui/stale.spec.ts
// can date its last sync 48 hours back without touching the shared main app.
const staleDir = join(tmpdir(), `ott-e2e-stale-${fakes.stalePort}`)
rmSync(staleDir, { recursive: true, force: true })
mkdirSync(staleDir)
app(fakes.stalePort, { SEED_DEV_DATA: '1', DATABASE_PATH: join(staleDir, 'releases.db') })
// Carousel imagery app: seeded, at a known database path so e2e/ui/home-carousel.spec.ts
// can give its titles TMDB-style poster and backdrop URLs without touching the main app.
const carouselDir = join(tmpdir(), `ott-e2e-carousel-${fakes.carouselPort}`)
rmSync(carouselDir, { recursive: true, force: true })
mkdirSync(carouselDir)
app(fakes.carouselPort, { SEED_DEV_DATA: '1', DATABASE_PATH: join(carouselDir, 'releases.db') })
await Promise.all([
  ...[
    fakes.syncPort,
    fakes.uiSyncPort,
    fakes.noKeysPort,
    fakes.emptyPort,
    fakes.stalePort,
    fakes.remindPort,
    fakes.carouselPort,
  ].map((p) => waitFor(`http://127.0.0.1:${p}/api/health`)),
  waitFor(`http://127.0.0.1:${fakes.brokenPort}/api/health`, (status) => status === 503),
])
// The main app starts last: Playwright waits for its health check.
// The main app's database lives at a known path so UI tests can expire a code.
const mainDir = join(tmpdir(), `ott-e2e-main-${port}`)
rmSync(mainDir, { recursive: true, force: true })
mkdirSync(mainDir)
app(port, { SEED_DEV_DATA: '1', JOBS_TOKEN: fakes.jobsToken, DATABASE_PATH: join(mainDir, 'releases.db') })

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => {
    for (const c of children) c.kill(signal)
  })
}
