# Proposal

## Why

Every pull request runs the whole CI pipeline, about 4m20s of wall clock, even when it changes only OpenSpec or Markdown files. These docs-only PRs are common, because every change ends with an archive PR. They burn about 20 runner-minutes and can still fail on a Lighthouse flake: the polish-calendar-ui task tick did. The Go unit job is also the second-longest job, at about 3.5 min. Four property tests there each open and migrate a fresh SQLite database on every one of about 100 iterations. That makes each of them take about 50 s under `-race`.

## What Changes

- A new `changes` job classifies each pull request's diff. A pull request that touches only documentation skips the unit, e2e, perf and docker jobs. `lint` and the security workflow still run.
- The required checks `unit`, `perf` and `e2e` still report on docs-only pull requests. They pass when the skip came from the classification, and fail as before when a job fails or is cancelled.
- Pushes to `main` always run everything. If the classification is missing or fails, the PR runs everything too.
- A new Go test helper, `internal/db/dbtest`, migrates one template database per test binary. Each test, and each property-test iteration, then opens its own copy of that template instead of migrating from scratch. The test helpers in `internal/...` that open an empty database switch to it.
- No assertion, `rapid` iteration count or coverage threshold changes.

## Capabilities

### New Capabilities

- `ci-pipeline`: which CI jobs run for which changes, how the required checks report when jobs are skipped, and the shared migrated-database test fixture that keeps the Go suite fast.

### Modified Capabilities

None. No product behaviour changes.

## Impact

- **Workflow:** `/.github/workflows/ci.yml` gains a `changes` job. The `unit`, `perf-signed-out`, `perf-signed-in`, `e2e-shard` and `docker` jobs gain a `needs` and an `if:`, and the `perf` and `e2e` aggregators accept a classified skip. `/.github/workflows/security.yml` is unchanged.
- **New code:**
  - `scripts/ci-changes.mjs` (the classifier, Node built-ins only) with `scripts/ci-changes.d.mts` and `scripts/ci-changes.test.ts`;
  - `scripts/ci-workflow.test.ts` (checks the workflow wiring);
  - `internal/db/dbtest/` with its own tests.
- **Changed code:**
  - `vitest.config.ts` adds the classifier to the coverage includes;
  - the Go test helpers that call `db.Open` on a fresh temp path.
- **Cost:** code pull requests wait about 10 s longer, because the heavy jobs start after `changes`.
- **Depends on:** add-releases-catalog-api, which set up CI and the quality bar; add-docker-deployment, for the `docker` job; and the required-check set on `main` as configured today.
- **External accounts or manual steps:** none. Branch protection stays as it is: the required check names do not change.
