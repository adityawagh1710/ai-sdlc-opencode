# Design

## Context

- **`ci.yml` jobs:** `lint`, `unit`, `perf`, `e2e` and `docker` run in parallel, with `concurrency: cancel-in-progress` on.
- **`perf` does, in order:** npm ci, the Go read-latency budget test, `next build`, `perf:bundle`, `perf:lighthouse` (4 URLs × 3 runs, simulated mobile, median), then `perf:lighthouse:signed-in`. Lighthouse reports upload as artifacts.
- **`e2e`:** Playwright (`fullyParallel`, retries 1 in CI, 2 workers on the 4-vCPU public runner).
  - Its `webServer` runs `npm run build && node scripts/e2e-server.mjs`, which starts the main app plus the stale and remind apps on ports from `e2e/fakes/config.json`.
  - It also starts Mailpit.
- **Caching today:** none for `.next/cache` or the Playwright browsers. Only npm and Go module caches through `setup-node` and `setup-go`.
- **Branch protection** requires the check names `perf` and `e2e`.

## Goals / Non-Goals

**Goals:**
- Cut code-PR wall time by running the slow parts in parallel, and by caching build and browser downloads.
- Keep every gate, budget, run count and required-check name.

**Non-Goals:**
- Skipping jobs for docs-only changes (option A); deferred.
- More workers on one runner (option E), which is riskier with one SQLite writer per server.
- Fewer Lighthouse runs, or running Lighthouse URLs in parallel, which would make timings noisier.

## Decisions

### D1. `perf` becomes `perf-signed-out` and `perf-signed-in`, plus a `perf` summary job

- **`perf-signed-out`** runs the Go read-latency test, the build, `perf:bundle` and `perf:lighthouse`.
- **`perf-signed-in`** runs the build and `perf:lighthouse:signed-in`.
- **Artifacts:** both upload their Lighthouse reports under distinct names.
- **The `perf` summary job** (`needs: [perf-signed-out, perf-signed-in]`, `if: always()`) fails unless both results are `success`. It keeps the required check name.
- **Alternative considered:** build once in a job and share `.next` as an artifact. Rejected for now: uploading and downloading the standalone output costs about as much as a cached rebuild, and it adds a serial step before both jobs.

### D2. `e2e` runs as a 3-way shard matrix, plus an `e2e` summary job

- **Matrix:** `strategy.matrix.shard: [1, 2, 3]` with `fail-fast: false` runs `npx playwright test --shard=${{ matrix.shard }}/3`.
- **Isolation:** each shard is a separate runner with its own servers, SQLite files and Mailpit, so the fixed ports in `e2e/fakes/config.json` never collide and no state is shared.
- **Failure reports:** uploaded per shard (`playwright-report-${{ matrix.shard }}`).
- **The `e2e` summary job** works the same way as D1.
- **Why 3 shards:** 171 tests at about 4:23 split to roughly 1:30 of tests plus about 1:10 of setup and build per shard. A 4th shard would save little more, because setup dominates.

### D3. Cache `.next/cache` and Playwright browsers

- **Build cache:** `actions/cache`, pinned by commit SHA like the other actions, for `ott-upcomings/.next/cache`.
  - Key: `nextjs-${{ runner.os }}-${{ hashFiles('ott-upcomings/package-lock.json') }}-${{ hashFiles('ott-upcomings/**/*.{ts,tsx,js,mjs,css,go}') }}`.
  - Restore key: `nextjs-${{ runner.os }}-${{ hashFiles('ott-upcomings/package-lock.json') }}-`.
  - Used by every job that builds.
- **Browser cache:** `~/.cache/ms-playwright`, keyed on the resolved `@playwright/test` version from the lockfile.
  - On a cache hit, the job runs `npx playwright install-deps chromium` for the system libraries only.
  - On a miss, it runs `install --with-deps`.
- **Cache-poisoning risk:** caches are written by trusted `push` and same-repo `pull_request` runs, and `.next/cache` holds no secrets. Forked PRs can't save to the base branch's cache scope.

### D4. Measure before claiming

The change counts as done only when a PR run's wall time and per-job times are recorded next to the 6:12 / 5:24 baseline, and every check is green.

## Risks / Trade-offs

- **[Risk] Sharding exposes tests that depend on order.** → Fix the test, and keep retries at 1. Each shard's report is uploaded on failure so it can be reproduced with `--shard`.
- **[Risk] A summary job could pass while a split job was skipped or cancelled.** → The summary checks `needs.*.result == 'success'` explicitly, not merely "not failure".
- **[Risk] A stale `.next/cache` produces a wrong build.** → Next validates its cache by content, and the key includes source hashes. The worst case is a slower, uncached build.
- **[Trade-off] More runner minutes** (5 builds instead of 2). → Free on a public repo, and the cache reduces each build.

## Migration Plan

1. Land the change on a PR, where the new jobs run alongside the summary jobs named `perf` and `e2e`. Branch protection stays the same.
2. Compare the wall time with the baseline.
3. Roll back by reverting the PR. There are no data or settings changes.
