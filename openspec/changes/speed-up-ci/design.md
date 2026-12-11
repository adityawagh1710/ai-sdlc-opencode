# Design

## Context

- **Required checks on `main`:**
  - from `ci.yml`: `lint`, `unit`, `perf`, `e2e`;
  - from `security.yml`: `audit`, `govulncheck`, two `codeql` checks, `gitleaks`, `dependency-review`.
  - `perf` and `e2e` are aggregator jobs over `perf-signed-out`/`perf-signed-in` and the three `e2e-shard` jobs. `docker` is not required.
- **Timings on `33c149a`**, about 4m19s wall clock:
  - e2e shard 1: 251 s
  - perf-signed-out: 229 s
  - unit: 207 s, of which the Go tests took 156 s
  - docker: 172 s
  - lint: 50 s
  - every security job: under 75 s
- **Go property tests:**
  - Four tests open a database inside `rapid.Check`, through each package's `openStore(t)` helper:
    - `catalogsync`: `TestApplyTwiceIsIdempotentProperty` and `TestReleaseTakesHighestPrecedenceProperty`
    - `mail`: `TestPropertyOutboxSendsAtMostOnce`
    - `reminders`: the model property test
  - The three slowest each take about 51 s under `-race` locally.
- **Measured under `-race`, 20 runs each (task 1.1):**
  - `db.Open` on a fresh file, which runs all 6 migrations: 301 ms;
  - writing a migrated template's bytes to a new file, then `db.Open` (migrations already applied): 48 ms.

## Goals / Non-Goals

**Goals:**
- Docs-only pull requests finish in about lint time, and no required check is left pending.
- The Go test suite gets faster without weakening any test.

**Non-Goals:**
- Shortening the 31 s resend-cooldown waits in the e2e suite. That would touch a security limit and is left for a later change.
- Splitting the Lighthouse jobs, caching Docker layers, or retrying perf flakes.
- Changing the security workflow or branch protection.

## Decisions

### D1. A `changes` job with job-level `if:`, not workflow `paths-ignore`

- **How it works:** a `changes` job lists the pull request's files and outputs `docs_only=true` only when every file is documentation. The heavy jobs then run with `needs: changes` and `if: ${{ !cancelled() && needs.changes.outputs.docs_only != 'true' }}`.
- **Why not `paths-ignore`:** it never starts the workflow at all, so the required `unit`, `perf` and `e2e` checks would stay pending and block the merge. A second docs workflow posting the same check names would be worse: on a mixed pull request both workflows run, and a stand-in success could satisfy a required check. A job skipped by `if:` reports success to branch protection, so the required checks still report.
- **Why not `dorny/paths-filter`:** a third-party action would need SHA pinning and review. The classifier is a few lines of code and can be tested like the rest of `scripts/`.

### D2. List the files as `HEAD^1..HEAD` on the merge commit

- A `pull_request` checkout is the merge commit, and its first parent is the base branch tip. So `git diff --name-only -z HEAD^1 HEAD` is exactly the pull request's change, and `fetch-depth: 2` is enough.
- The step runs only on `pull_request`. On a push the output is empty, so everything runs.
- The job runs on the runner's own Node and needs no `npm ci`, because the classifier uses only Node built-ins.

### D3. Fail safe by testing for `'true'`, never for `'false'`

- **Heavy jobs:** they check `docs_only != 'true'` together with `!cancelled()`. A failed `changes` job, a missing output or an empty list therefore all lead to a full run.
- **Aggregators:** `perf` and `e2e` pass in two cases:
  - every job they wait on succeeded;
  - `docs_only == 'true'` and every job they wait on was skipped.

  A cancelled or failed shard still fails them.
- **File names:** they reach Node only through a NUL-separated pipe. They are never interpolated into shell code or into a `${{ }}` expression, and the only output is `docs_only=true` or `docs_only=false`.

### D4. What counts as documentation

- **The rule:** a path is documentation when it is under `openspec/`, or is a `.md` file that is either outside `ott-upcomings/` or at `ott-upcomings/*.md` or `ott-upcomings/docs/**`. Every other path, including a `.md` file under `app/`, `internal/`, `public/` or `e2e/`, triggers a full run.
- **Why the app folder is restricted:** a future `go:embed`, import or static file could make a Markdown file there a build input.
- **What still checks the docs:** `ott-upcomings/docs/*.md` is still checked by Prettier in `lint`, which always runs.

### D5. One migrated template per test binary (`internal/db/dbtest`)

- **How it works:** `dbtest.Open(tb)` builds a template once per process, under `sync.Once`. It migrates a database in a temp directory, checkpoints the WAL into the main file, closes it, keeps the bytes in memory and removes the directory. Each call then writes those bytes to `tb.TempDir()` and calls `db.Open`. `db.Open` still runs `Migrate`, which finds every version applied and only opens the pools.
- **Why it is a separate package:** packages cannot import another package's `_test.go` helpers, and a non-test package under `internal/db` keeps one implementation. It has its own tests, so it does not lower Go coverage.
- **Which tests use it:** only the helpers that open an empty database at a fresh temp path switch to it. These stay on `db.Open`:
  - `internal/db` tests, which exercise migrations;
  - the maintenance backup test, which opens a snapshot path;
  - the account test that reopens a path;
  - the releases perf benchmark.
- **Why not a reset or fewer iterations:** truncating tables between iterations risks leaking state across iterations, for example through sequences, FTS shadow tables or `PRAGMA` state. Lowering `rapid` checks would weaken the tests, and the quality bar forbids it.

### D6. Deviation from the source spec's quality bar

The quality bar says it is "enforced in CI on every push and pull request". This change keeps every gate on every push and on every pull request that changes code. A docs-only pull request runs lint and the security checks but skips tests, perf and the Docker build, because it changes nothing they check. Pushes to `main` still run everything, so a misclassified pull request is still caught on merge.

## Risks / Trade-offs

- **Every code pull request waits about 10 s longer** for `changes` before the heavy jobs start. That is roughly 4% of the run, traded for about 4 minutes and about 20 runner-minutes saved per docs-only pull request.
- **A misclassified build input would skip its tests on the pull request.** D4 keeps the allow-list narrow, and the push to `main` runs everything.
- **The template copy is not byte-identical to a fresh migration:** `PRAGMA optimize` has run once more. Schema and `user_version` are identical, and a test checks both.
- **Leftover temp files:** each property-test iteration still registers a cleanup on the parent test, so up to about 100 small databases exist until that test ends. That was already true before this change.
