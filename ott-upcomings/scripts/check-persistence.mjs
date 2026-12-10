// Checks that data survives container re-creation and that overrides on the
// volume apply without a rebuild (specs/local-deployment "Persistent data"):
//   node scripts/check-persistence.mjs [docker compose options, e.g. -p ott]
// Reads SYNC_TOKEN from ENV_FILE (default .env), APP_PORT and MAILPIT_PORT from the environment.
// Steps: sign up via Mailpit, recreate the stack with --build, sign in again with
// the old session, then write /app/data/overrides.json and sync.
import { execFileSync } from 'node:child_process'
import { existsSync } from 'node:fs'

const envFile = process.env.ENV_FILE ?? '.env'
if (existsSync(envFile)) process.loadEnvFile(envFile)
const composeArgs = process.argv.slice(2)
const app = `http://127.0.0.1:${process.env.APP_PORT ?? '3000'}`
const appOrigin = `http://localhost:${process.env.APP_PORT ?? '3000'}`
const mailpit = `http://127.0.0.1:${process.env.MAILPIT_PORT ?? '8025'}`
const email = `persist-${Date.now()}@example.com`
const overrideName = `Persistence Check ${Date.now()}`

const compose = (...args) =>
  execFileSync('docker', ['compose', ...composeArgs, ...args], { stdio: ['ignore', 'ignore', 'inherit'] })
const log = (msg) => console.log(`check-persistence: ${msg}`)
function fail(msg) {
  console.error(`check-persistence: FAIL ${msg}`)
  process.exit(1)
}

async function post(path, body, headers = {}) {
  return fetch(`${app}${path}`, {
    method: 'POST',
    headers: { Origin: appOrigin, 'Content-Type': 'application/json', ...headers },
    body: JSON.stringify(body),
  })
}

async function waitHealthy() {
  for (let i = 0; i < 90; i++) {
    try {
      if ((await fetch(`${app}/api/health`)).ok) return
    } catch {
      // still starting
    }
    await new Promise((r) => setTimeout(r, 1000))
  }
  fail('app did not become healthy')
}

async function codeFor(to) {
  for (let i = 0; i < 30; i++) {
    const res = await fetch(`${mailpit}/api/v1/search?query=${encodeURIComponent(`to:"${to}"`)}`)
    const { messages = [] } = await res.json()
    if (messages[0]) {
      const msg = await (await fetch(`${mailpit}/api/v1/message/${messages[0].ID}`)).json()
      const code = /\b(\d{6})\b/.exec(msg.Text ?? '')?.[1]
      if (code) return code
    }
    await new Promise((r) => setTimeout(r, 500))
  }
  fail(`no sign-in code arrived for ${to}`)
}

async function me(token) {
  return fetch(`${app}/api/me`, { headers: { Cookie: `__Host-ott_session=${token}` } })
}

await waitHealthy()
if ((await post('/api/auth/signup', { email, consent: true })).status !== 202) fail('signup')
const verify = await post('/api/auth/verify-code', { email, code: await codeFor(email) })
const token = /__Host-ott_session=([^;]+)/.exec(verify.headers.get('set-cookie') ?? '')?.[1]
if (verify.status !== 200 || !token) fail(`verify: ${verify.status}`)
log('account created')

const session = { Cookie: `__Host-ott_session=${token}` }
async function put(path, body) {
  return fetch(`${app}${path}`, {
    method: 'PUT',
    headers: { Origin: appOrigin, 'Content-Type': 'application/json', ...session },
    body: JSON.stringify(body),
  })
}
const listed = await (await fetch(`${app}/api/releases`)).json()
const titleId = listed.items?.[0]?.id
if (!titleId) fail('no catalog title to add to the watchlist')
if ((await put('/api/watchlist', { title_id: titleId })).status !== 200) fail('watchlist add')
const created = await fetch(`${app}/api/lists`, {
  method: 'POST',
  headers: { Origin: appOrigin, 'Content-Type': 'application/json', ...session },
  body: JSON.stringify({ name: 'Weekend' }),
})
const listId = created.status === 201 ? (await created.json()).list?.id : undefined
if (!listId) fail(`list create: ${created.status}`)
if ((await put(`/api/lists/${listId}/items/${titleId}`)).status !== 200) fail('list item add')
const remind = await put('/api/reminders', { title_id: titleId, offsets: ['1d'] })
if (remind.status !== 200) fail(`reminder set: ${remind.status}`)
log(`watchlist, a named list and a reminder set for title ${titleId}`)

compose('down')
compose('up', '-d', '--build')
await waitHealthy()
const after = await me(token)
if (after.status !== 200 || (await after.json()).user?.email !== email) fail(`account after recreate: ${after.status}`)
const ids = (await (await fetch(`${app}/api/watchlist?ids_only=1`, { headers: session })).json()).title_ids ?? []
if (!ids.includes(titleId)) fail('watchlist entry lost on recreate')
const lists = (await (await fetch(`${app}/api/lists?title_id=${titleId}`, { headers: session })).json()).lists ?? []
if (!lists.some((l) => l.id === listId && l.name === 'Weekend' && l.contains)) fail('named list lost on recreate')
const kept = (await (await fetch(`${app}/api/reminders`, { headers: session })).json()).reminders ?? []
if (!kept.some((r) => r.title_id === titleId)) fail('reminder lost on recreate')
log('account, session, watchlist, named lists and reminders survived down and up --build')

const overrides = JSON.stringify([
  {
    name: overrideName,
    type: 'movie',
    platform: 'zee5',
    release_date: new Date(Date.now() + 10 * 86_400_000).toISOString().slice(0, 10),
    languages: ['hi'],
    genres: ['drama'],
    reference_url: 'https://www.zee5.com/persistence-check',
    curated_at: new Date().toISOString().slice(0, 10),
  },
])
execFileSync('docker', ['compose', ...composeArgs, 'exec', '-T', 'app', 'sh', '-c', 'cat > /app/data/overrides.json'], {
  input: overrides,
})
// The scheduler's start-up sync may have just run: wait out its Retry-After.
async function syncNow() {
  for (let i = 0; i < 5; i++) {
    const res = await fetch(`${app}/api/admin/sync`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${process.env.SYNC_TOKEN}`, 'Content-Type': 'application/json' },
      body: JSON.stringify({ mode: 'full' }),
    })
    if (res.status !== 429 && res.status !== 409) return res
    const wait = Math.min(Number(res.headers.get('Retry-After')) || 10, 120)
    log(`sync answered ${res.status}, retrying in ${wait}s`)
    await new Promise((r) => setTimeout(r, wait * 1000))
  }
  fail('sync stayed rate limited')
}
const sync = await syncNow()
if (!sync?.ok) fail(`sync: ${sync?.status}`)
const found = await (await fetch(`${app}/api/releases?q=${encodeURIComponent('Persistence Check')}`)).json()
if (!found.items?.some((t) => t.name === overrideName)) fail('override not applied after sync')
log('override on the volume applied by a sync, without a rebuild')
