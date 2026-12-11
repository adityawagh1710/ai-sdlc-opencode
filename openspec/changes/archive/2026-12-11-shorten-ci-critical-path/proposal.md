# Proposal

## Why

Since speed-up-ci, code pull requests still take about 4m20s to 4m45s, and the time is set by two jobs:

- **e2e shard 1** (251 to 263 s): seven end-to-end tests sleep out the 30-second code-resend cooldown, about 11 sleeps of 31 s, roughly 340 s of waiting across the shards. Six of the seven don't test the cooldown. They need a second or third code for one address, to test session fixation, revoking sessions, sign-out everywhere, code replacement, repeat sign-up and the 20-failure cap.
- **perf-signed-out** (229 to 270 s): it runs Lighthouse 12 times (4 pages, 3 runs each) one after another, after the read-latency test, the build and the bundle check.

## What Changes

- **Test clock for code requests.** When the server runs with `NODE_ENV=test`, `POST /api/auth/request-code` and `POST /api/auth/signup` accept the existing `X-Test-Clock-Offset` header, from 0 to 3600 seconds forward. In any other mode the header is ignored and logged, as the reminders job already does. The real limits (one code per 30 s, 5 per hour, 10 per day, and 5 per hour per IP) don't change, and nothing changes in production.
- **The six API tests** that need several codes for one address shift the clock on the e2e app that already runs `NODE_ENV=test`, instead of sleeping. A new production-mode e2e test proves the main app ignores the header and still answers `429`.
- **The one UI test** that checks the real cooldown keeps its 31 s wait against the production-mode app.
- **Lighthouse split.** The signed-out Lighthouse job runs as two parallel legs of the `perf-signed-out` job (`/` with `/browse`, and `/title/1` with `/calendar`), with the same budgets, run count and median assertion. The read-latency test and the bundle check run in one leg only. The required `perf` check is unchanged and fails if either leg fails.
- **Expected effect:** code pull requests finish in about 3 minutes instead of 4m20s to 4m45s. Lighthouse costs about 1.5 more runner-minutes per run, because of the extra build.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `passwordless-auth`: adds a requirement for the test-mode clock on code requests, with its security limits.
- `ci-pipeline`: adds requirements that every signed-out Lighthouse page is measured exactly once across parallel legs, and that end-to-end tests don't sleep out the code cooldown except for the one test of the cooldown itself.

## Impact

- **Go:** `internal/api/accounts.go` (signup and request-code use a request-scoped clock) and the test clock helper in `internal/api/reminders_job.go`, which becomes shared and is renamed. Unit tests in `internal/api`.
- **End-to-end tests:**
  - `e2e/auth-client.ts` gains a clock-offset option;
  - `e2e/api/auth.spec.ts` and `e2e/api/sessions.spec.ts` target the test-mode app and drop their sleeps;
  - a new production-mode check that the header is ignored;
  - `scripts/e2e-server.mjs` documents the test-mode app's second use.
- **Workflow:**
  - `/.github/workflows/ci.yml`: `perf-signed-out` gains a two-leg matrix;
  - `package.json` scripts pass the leg's URLs to `lhci`;
  - `scripts/ci-workflow.test.ts` checks that the legs cover every URL in `lighthouserc.json` exactly once.
- **Security:** a new test-only knob on two auth endpoints. The design records how it is confined: `NODE_ENV=test` only, forward offsets of at most 1 hour, never in the Docker image, which hardcodes `NODE_ENV=production`, and proven ignored in production by an e2e test.
- **Depends on:** add-passwordless-accounts (the auth endpoints and limits), add-watchlist-and-reminders (the test clock header and the test-mode e2e app), speed-up-ci-e2e-and-perf (the perf job split and the `perf` aggregator), and speed-up-ci (the `ci-pipeline` spec and the workflow test).
- **External accounts or manual steps:** none. The required check names don't change.
