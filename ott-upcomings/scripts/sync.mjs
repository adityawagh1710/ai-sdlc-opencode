// Triggers one release sync on the running app: POST /api/admin/sync.
//   npm run sync            full sync
//   npm run sync:if-stale   only if no sync succeeded in the last 20 hours (hourly scheduler)
// Reads APP_URL and SYNC_TOKEN from the environment or ott-upcomings/.env.
// Exit codes: 0 success, partial or skipped; 1 failed run or HTTP error; 2 misconfigured.
import { existsSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const envFile = join(dirname(fileURLToPath(import.meta.url)), '..', '.env')
if (existsSync(envFile)) {
  process.loadEnvFile(envFile) // existing environment variables win
}

const appUrl = (process.env.APP_URL || 'http://localhost:3000').replace(/\/+$/, '')
const token = process.env.SYNC_TOKEN ?? ''
const mode = process.argv.includes('--if-stale') ? 'if_stale' : 'full'

if (token.length < 32) {
  console.error('sync: SYNC_TOKEN is missing or shorter than 32 characters (see .env.example).')
  process.exit(2)
}

let res
try {
  res = await fetch(`${appUrl}/api/admin/sync`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({ mode }),
    signal: AbortSignal.timeout(310_000),
  })
} catch (err) {
  console.error(`sync: could not reach ${appUrl}: ${err.cause?.code ?? err.name}`)
  process.exit(1)
}

const body = await res.json().catch(() => ({}))
if (!res.ok) {
  const retry = res.headers.get('retry-after')
  console.error(
    `sync: HTTP ${res.status} ${body.error?.code ?? ''} ${body.error?.message ?? ''}${retry ? ` (retry after ${retry}s)` : ''}`.trim(),
  )
  process.exit(1)
}

const sources = Object.entries(body.sources ?? {})
  .map(([name, s]) => `${name}=${s.status}${s.releases ? `(${s.releases})` : ''}`)
  .join(' ')
console.log(
  `sync: run ${body.run_id} ${body.status} in ${body.duration_ms ?? 0} ms; ` +
    `inserted ${body.rows_inserted ?? 0}, updated ${body.rows_updated ?? 0}, staled ${body.rows_staled ?? 0}` +
    (sources ? `; ${sources}` : ''),
)
if (body.error) {
  console.log(`sync: ${body.error}`)
}
process.exit(body.status === 'failed' ? 1 : 0)
