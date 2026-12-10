// Container entrypoint: checks the required secrets, prepares the data volume,
// then runs the standalone server. It exits non-zero on bad configuration so
// the container fails visibly instead of serving with broken Go routes. Only
// variable names are ever logged, never values (internal/config.Validate is
// the Go-side twin of these rules).
import { mkdirSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

export const MIN_SECRET_LENGTH = 32
export const REQUIRED_SECRETS = ['AUTH_SECRET', 'SYNC_TOKEN', 'JOBS_TOKEN']

/** Returns one problem per bad variable, naming variables only. */
export function configProblems(env) {
  const problems = []
  for (const name of REQUIRED_SECRETS) {
    const value = env[name] ?? ''
    if (value === '') problems.push(`${name} is missing`)
    else if (value.length < MIN_SECRET_LENGTH) problems.push(`${name} is shorter than ${MIN_SECRET_LENGTH} characters`)
  }
  for (let i = 0; i < REQUIRED_SECRETS.length; i++) {
    for (let j = i + 1; j < REQUIRED_SECRETS.length; j++) {
      const a = REQUIRED_SECRETS[i]
      const b = REQUIRED_SECRETS[j]
      if (env[a] && env[a] === env[b]) problems.push(`${a} and ${b} must differ`)
    }
  }
  return problems
}

function log(level, msg, extra = {}) {
  process.stdout.write(`${JSON.stringify({ time: new Date().toISOString(), level, msg, ...extra })}\n`)
}

async function main() {
  const problems = configProblems(process.env)
  if (problems.length > 0) {
    log('error', 'start: invalid configuration; see .env.example', { problems })
    process.exit(1)
  }
  const dataDir = dirname(process.env.DATABASE_PATH || '/app/data/releases.db')
  for (const dir of [dataDir, join(dataDir, 'cache'), join(dataDir, 'backups')]) {
    mkdirSync(dir, { recursive: true, mode: 0o700 })
  }
  // Validate in Go too, so a Go process started without this wrapper fails the same way.
  process.env.REQUIRE_CONFIG = '1'
  const server = join(dirname(fileURLToPath(import.meta.url)), '..', 'server.js')
  await import(server)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  await main()
}
