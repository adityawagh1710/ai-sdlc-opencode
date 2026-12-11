# Design

## Context

- **Timings on the speed-up-ci pull request (#44):**
  - perf-signed-out: 270 s, with Lighthouse taking 142 s for 12 runs in series
  - e2e shard 1: 263 s
  - docker: 157 s
  - perf-signed-in: 128 s
  - unit: 120 s
  - wall clock: about 4m45s
- **Cooldown sleeps in the e2e suite** (`COOLDOWN_MS = 31_000`):

  | Test | Sleeps |
  |---|---|
  | `auth.spec.ts`, signing up again | 1 |
  | `auth.spec.ts`, a new code replaces the old one | 1 |
  | `auth.spec.ts`, after 20 failures | 4 |
  | `sessions.spec.ts`, fixation | 1 |
  | `sessions.spec.ts`, revoking another device | 1 |
  | `sessions.spec.ts`, sign out everywhere | 2 |
  | `account.spec.ts`, the UI resend test | 1 |

  The first six need extra codes for one address. Only the UI test checks the cooldown itself.
- **The e2e server** (`scripts/e2e-server.mjs`) starts the main app with `NODE_ENV=production`. It also starts test-mode apps (`NODE_ENV=test`) for the sync fakes and for the reminders job. The reminders app has the same `AUTH_SECRET`, SMTP sink and trusted proxies as the main app. The test helper `call()` already takes a `base` URL.
- **An existing precedent:** `X-Test-Clock-Offset` on the reminders job (`internal/api/reminders_job.go`, release-reminders "Test clock for the reminders job"). It is honoured only with `NODE_ENV=test`, ignored and logged otherwise, and ignored when invalid.
- **The auth service is cached:** `internal/api/accounts.go` caches one `auth.Service` across requests, with `Now` reading the package clock.
- **Docker** (`Dockerfile`) hardcodes `NODE_ENV=production`. `npm run dev` runs in development mode. Only the e2e server and unit tests use `NODE_ENV=test`.

## Goals / Non-Goals

**Goals:**
- Remove about 310 s of cooldown sleeps from the e2e suite without weakening the code limits or the tests' subjects.
- Halve the signed-out Lighthouse time on the critical path, with every page still measured against the same budgets.
- Bring code pull requests to about 3 minutes of wall clock.

**Non-Goals:**
- Changing any production rate limit, cooldown or code lifetime.
- Changing Lighthouse budgets, run counts or the signed-in job.
- Rebalancing the e2e shards by duration, or caching Docker layers.

## Decisions

### D1. Reuse the test clock header and its `NODE_ENV=test` gate, with a narrower range

- **What:** `request-code` and `signup` honour `X-Test-Clock-Offset` under the same gate as the reminders job, and the clock helper becomes shared. The auth endpoints accept only forward offsets from 0 to 3600 s. The reminders job keeps its ±400 days.
- **Why one header:** a single header with a single gate is easier to audit than a new knob.
- **Why 1 hour forward:** the tests need at most 155 s, and the cap keeps the daily limit intact even if test mode leaked. With offsets of at most 1 h, events stay inside the 24 h window, so at most 10 codes per address per day can be sent whatever offsets a client picks. The hourly limits could be stretched to at most 10 per hour, by sending 5 at offset 0 and 5 at offset 3600.
- **Why not a shorter cooldown setting (for example `AUTH_CODE_COOLDOWN_SECONDS`):** it would be a second test-only knob, it would have to be set on a whole server, and it would still need the same gate.

### D2. Shift only the rate-limit clock, through the request context

- Signup and request-code wrap the request context with `auth.WithLimitClock(ctx, t)`. `codeFlow` reads it only for `AllowCodeRequest`, which checks the code limits and records their events at the shifted time.
- The code, its expiry and its outbox email keep the service clock. If they were shifted, the email would be queued in the future and the real-time delivery worker would hold it back by the offset, so the tests would wait just as long.
- The cached service is never copied or changed. A per-request copy was rejected: `auth.Service` holds a `sync.Once` and the delivery worker, so a copy could start a second worker.
- `internal/api`'s package clock becomes an atomic pointer set by a `setNow` test helper. The delivery worker reads it from its own goroutine, so tests that swap the clock directly race with a worker still running from the previous test.

### D3. Run the six API tests against the existing test-mode reminders app

- **What:** the tests call `call(..., { base: TEST_APP, clockOffset })`, where `TEST_APP` is the reminders app's URL, renamed in `e2e-server.mjs` as the test-mode app for reminders and auth.
- **Why not the main app in test mode:** that would run the whole UI suite outside production mode.
- **Why not a new app:** it would cost another `next start` process and startup time.
- **Isolation:** each test uses a unique address and IP, so shifted events only affect that test. The reminders tests only look at users with watchlists, and auth-test users have none. Task 2.1 checks this; if it turns out wrong, a dedicated test-mode app replaces the reuse.

### D4. Keep one real-cooldown test and add a production-mode check

- The UI resend test keeps its 31 s wait against the production-mode main app, so the real limit stays proven end to end.
- A new API test sends request-code twice, 1 s apart, to the production-mode main app with `X-Test-Clock-Offset: 31`. It expects `429` `rate_limited` and no second email.

### D5. Lighthouse as a two-leg matrix of `perf-signed-out`

- **What:** `perf-signed-out` gains `strategy.matrix.leg` with leg 1 (`/` and `/browse`) and leg 2 (`/title/1` and `/calendar`). Each leg builds the app and runs `lhci autorun` with `--collect.url` for its pages. Run count, settings and assertions still come from `lighthouserc.json`.
- **Which leg runs the other checks:** the read-latency test and the home bundle budget run only in leg 1 (`if: matrix.leg == 1`). Failure artifacts are named per leg.
- **Why the check names stay the same:** the matrix keeps the job id `perf-signed-out`, so the `perf` aggregator and its docs-only skip are unchanged. `needs.perf-signed-out.result` is `success` only if every leg succeeded.
- **The workflow test checks the coverage:** the legs' URLs must equal the `url` list in `lighthouserc.json`, each exactly once, so a page added to the config but to no leg fails the test.
- **Why not two config files:** they would duplicate the budgets.
- **Why not four legs:** two more builds' worth of runner-minutes, for about 35 s.
- **Untested CLI behaviour:** that `--collect.url` replaces rather than appends to the config list is assumed until task 3.2 checks it. That task counts six runs per leg.

### D6. Deviation from the source spec: e2e against a production build

The quality bar asks for end-to-end tests against a production build. The six API tests in D3 still run against the same `next build` output, served by `next start`, but in test mode. The sync and reminders e2e tests already work this way. D4's two tests keep the production-mode server covered for the cooldown itself.

## Risks / Trade-offs

- **A server accidentally run with `NODE_ENV=test`** would let clients skip the 30 s cooldown, and stretch the hourly limits to at most 10 per hour per address. The daily limit of 10 still holds. Mitigations:
  - the Docker image forces `NODE_ENV=production`;
  - the header is logged when it is ignored;
  - the production e2e test fails if the gate breaks.
- **Future-dated events and outbox rows** on the test-mode app could delay an email if delivery failed within the same request, because later requests run on the real clock. Each test waits for its email through Mailpit, so a delay would show up as a test timeout, not a silent pass.
- **Lighthouse cost:** the second leg repeats `npm ci` and the build, about 75 runner-seconds per run.
- **Shard balance:** Playwright shards by test count, not duration, so removing the sleeps may leave the shards uneven. Task 4.2 measures it and leaves rebalancing to a later change.
