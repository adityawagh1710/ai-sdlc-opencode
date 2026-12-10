# Proposal

## Why

Every code PR waits about 6 minutes for CI. The two slowest jobs set that time:
- **`perf`, 6:12:** one uncached `next build`, then signed-out Lighthouse (4 URLs × 3 runs, 2:58) and signed-in Lighthouse (1:20), one after the other.
- **`e2e`, 5:24:** one uncached `next build`, then 171 Playwright tests on 2 workers (4:23).

Both jobs have parallelism and caching headroom that don't touch any quality gate.

## What Changes

- **Split `perf`** into two parallel jobs: signed-out Lighthouse and signed-in Lighthouse. The Go read-latency test and the first-load JS bundle check stay in the signed-out job.
- **Shard `e2e` 3 ways** with Playwright `--shard=i/3`. Each shard runs on its own runner, with its own production server, SQLite file and Mailpit.
- **Cache builds and browsers:**
  - Restore `.next/cache` in every job that runs `next build`, keyed on the lockfile and source files.
  - Cache Playwright's Chromium download, keyed on the installed Playwright version.
- **Keep the required checks:** branch protection requires checks named `perf` and `e2e`. Small summary jobs with those names pass only when all their split jobs pass, so the protection settings don't change.
- **Unchanged:**
  - the Lighthouse budgets, median of 3, the URLs, and the signed-in run;
  - the 200 KB first-load budget;
  - Playwright retries (1 in CI), and every test still runs;
  - the coverage gates and every other job.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. This is CI tooling only, so the change sets `skip_specs: true`. No product behaviour or spec requirement changes.

## Impact

- **Depends on:** no earlier change. It builds on the current `ci.yml`: Node 26, Go 1.27.5, and the required-checks list `lint`, `unit`, `perf`, `e2e`, `audit`, `govulncheck`, CodeQL, `gitleaks` and `dependency-review`.
- **Files:**
  - `.github/workflows/ci.yml`: new jobs, a shard matrix, cache steps and summary jobs.
  - `ott-upcomings/playwright.config.ts`: per-shard report naming, if needed.
- **Expected result:** CI wall time on a code PR goes from about 6:12 to about 4:30-5:00. The signed-out Lighthouse job becomes the critical path.
- **Cost:** runner minutes rise slightly. Each of the 5 split jobs runs its own `npm ci` and `next build`, and the cache offsets part of that. The repo is public, so Actions minutes are free.
- **Risk:** sharding may expose tests that quietly depend on another test's data. Those are real bugs, fixed in the test, not hidden with retries.
- **External accounts, API keys or manual steps:** none. Branch protection stays the same.
