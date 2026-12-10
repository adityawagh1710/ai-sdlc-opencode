# Tasks

## 1. Split perf

- [x] 1.1 Replace the `perf` job in `.github/workflows/ci.yml` with `perf-signed-out` (Go read-latency test, build, `perf:bundle`, `perf:lighthouse`) and `perf-signed-in` (build, `perf:lighthouse:signed-in`). Each uploads its Lighthouse reports under its own name. Add a `perf` summary job (`needs` both, `if: always()`) that fails unless both results are `success`. Verify with `actionlint` and by checking that budgets, URLs and `numberOfRuns` are unchanged in `lighthouserc*.json`

## 2. Shard e2e

- [x] 2.1 Turn `e2e` into an `e2e-shard` matrix job (`shard: [1, 2, 3]`, `fail-fast: false`) running `npx playwright test --shard=${{ matrix.shard }}/3`, with per-shard failure reports. Add an `e2e` summary job that fails unless every shard result is `success`. Verify with `actionlint`, and locally run `npx playwright test --list --shard=i/3` for i = 1..3 to confirm the three lists cover all tests exactly once
- [x] 2.2 Run each shard on its own to surface tests that depend on order. On `main` the e2e Mailpit ports are fixed at 1125/8125, which are reserved locally, so each shard runs on its own runner in this change's PR CI instead. Verify that all three shards pass there; fix any order-dependent test in the test itself

## 3. Caching

- [x] 3.1 Add `actions/cache`, pinned by SHA, for `ott-upcomings/.next/cache` in every job that runs `next build`, with the lockfile and source-hash key and lockfile restore key from design D3. Add the Playwright browser cache keyed on the `@playwright/test` version, with `install-deps` on a hit and `install --with-deps` on a miss. Verify with `actionlint`

## 4. Measure and confirm

- [x] 4.1 On the pull request, record the wall time and the per-job times for `perf-signed-out`, `perf-signed-in` and each `e2e` shard. Compare them with the baseline (`perf` 6:12, `e2e` 5:24, wall about 6:12), on one cold-cache run and one warm-cache run. Verify that the warm run's wall time is below 5:00
  - Cold-cache run (329a7de): wall 4:23; perf-signed-out 4:16, perf-signed-in 2:32; e2e shards 4:02, 3:09, 2:42; all checks green
  - Warm-cache run (5e6fe4c, `.next` and Playwright caches restored): wall 4:12; perf-signed-out 3:46, perf-signed-in 2:40; e2e shards 4:03, 3:20, 2:38; all checks green
- [x] 4.2 Confirm the full CI pipeline is green for this change, on the pull request checks page: the required checks `lint`, `unit`, `perf`, `e2e`, `audit`, `govulncheck`, CodeQL, `gitleaks` and `dependency-review` all pass, plus `docker`, and TypeScript and Go coverage are both at least 80%

## Workflow follow-up

- Archive `speed-up-ci-e2e-and-perf` after its PR merges. It has no spec deltas (`skip_specs: true`).
