# Tasks

Each task is test-first: write the test, confirm it fails on the current code, implement, confirm it passes. Run app commands from `ott-upcomings/`.

## 1. Test clock for code requests (D1, D2)

- [x] 1.1 Share the test clock helper. Move `jobClock`'s parsing into a helper that takes the request and the allowed range. The reminders job keeps ±400 days; the auth endpoints get 0 to 3600 s. Unit tests in `internal/api`:
  - test mode applies a valid offset;
  - production mode ignores it and logs;
  - `-31`, `3601`, `86400` and `abc` are ignored for auth;
  - the reminders range is unchanged.

  Verify with `go test -race ./internal/api`.
- [x] 1.2 Use the clock in `RequestCode` and `Signup` for the code limits only, through `auth.WithLimitClock` on the request context. The cached service, the code, its expiry and its email stay on the real clock. Unit tests with `NODE_ENV=test`:
  - a second request-code 1 s later with offset 31 gets `202`;
  - without the header it gets `429` with `Retry-After`;
  - offsets 0, 31, 62, 93, 124 and 155 for one address give five `202` and then a `429`;
  - with `NODE_ENV=production`, offset 31 still gets `429`;
  - a shifted request leaves the next unshifted request's clock real.

  Run `npm run coverage:go`.
- [x] 1.3 Make the `internal/api` package clock race-free. Replace the `now` variable with an atomic pointer read by `now()`, and add a `setNow(t, f)` test helper that restores the previous clock. Switch every test that assigns `now` to `setNow`. Verify with `go test -race -count=10 ./internal/api`: no data races.

## 2. End-to-end tests without cooldown sleeps (D3, D4)

- [x] 2.1 Check that reusing the reminders app is safe: read the reminders e2e tests and confirm that none counts users, emails or rows that auth tests would add. If one does, add a dedicated test-mode app to `scripts/e2e-server.mjs` instead, and record that in design D3. Then rename the app's comment and constant to the test-mode app for reminders and auth, and add `TEST_APP` and a `clockOffset` option to `call()` in `e2e/auth-client.ts`.
- [x] 2.2 Convert the six API tests in `e2e/api/auth.spec.ts` and `e2e/api/sessions.spec.ts` to `TEST_APP` with offsets of 31 s per extra code, and remove their sleeps and extended timeouts. Add the production-mode test: two request-codes 1 s apart with offset 31 on the main app give `429` `rate_limited`, and only one email arrives. Keep the UI resend test's real wait. Run the auth, sessions and account specs locally with `playwright.local.config.ts`; all must pass.

## 3. Lighthouse in two legs (D5)

- [x] 3.1 Extend `scripts/ci-workflow.test.ts`. It must check that:
  - `perf-signed-out` has a `leg` matrix of two entries;
  - the legs' URLs, as passed to `lhci`, equal the `url` list in `lighthouserc.json` exactly once each;
  - the read-latency and bundle steps run only in leg 1;
  - the `perf` aggregator is unchanged.

  Confirm the test fails, then change `ci.yml` and the `package.json` scripts until it passes.
- [x] 3.2 Run `lhci autorun` locally with one leg's `--collect.url` flags and confirm it collects exactly 6 runs (2 pages × 3) and asserts the same budgets. If the flags append to the config's URLs instead of replacing them, switch to a per-leg config that extends `lighthouserc.json`, and update D5.

## 4. Verify

- [ ] 4.1 Run lint, format check, typecheck, the Vitest suite with coverage, `npm run coverage:go`, and `actionlint`. Open the pull request. CI must be green, with both Lighthouse legs and every e2e shard passing.
- [ ] 4.2 Compare that run's job times with #44's: e2e shards, `perf-signed-out` legs and wall clock. Record the numbers and any shard imbalance in the pull request.
