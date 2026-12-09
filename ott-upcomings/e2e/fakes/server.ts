// Starts the fake TMDB and Watchmode servers on loopback for end-to-end tests:
//   node --experimental-strip-types e2e/fakes/server.ts
import { createServer } from 'node:http'

import config from './config.json' with { type: 'json' }
import { tmdbHandler, type FakeState } from './tmdb.ts'
import { watchmodeHandler } from './watchmode.ts'

const state: FakeState = { delayMs: 0 }
const servers = [
  createServer(tmdbHandler(config.tmdbToken, state)).listen(config.tmdbPort, '127.0.0.1'),
  createServer(watchmodeHandler(config.watchmodeKey)).listen(config.watchmodePort, '127.0.0.1'),
]
console.log(`fakes: TMDB on ${config.tmdbPort}, Watchmode on ${config.watchmodePort}`)

for (const signal of ['SIGINT', 'SIGTERM'] as const) {
  process.on(signal, () => {
    for (const s of servers) s.close()
    process.exit(0)
  })
}
