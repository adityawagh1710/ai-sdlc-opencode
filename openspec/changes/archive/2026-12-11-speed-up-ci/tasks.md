# Tasks

Each task is test-first: write the test, confirm it fails on the current code, implement, confirm it passes. Run app commands from `ott-upcomings/`.

## 1. Measure

- [x] 1.1 Measure where the slow property tests spend their time (design Context). A throwaway benchmark under `-race` compared `db.Open` on a fresh file (301 ms) with opening a copy of a migrated template (48 ms). Record the local `-race` time of `internal/catalogsync`, `internal/mail` and `internal/reminders` before task 2.2: 140.7 s, 74.3 s and 55.4 s (`go test -race -count=1`).

## 2. Migrated database template (D5)

- [x] 2.1 Add `internal/db/dbtest` with `Open(tb testing.TB) *db.Store`. Tests:
  - two opened stores are independent (a row written to one is absent from the other);
  - each store's `user_version` equals the latest embedded migration, and its tables match those of a fresh `db.Open`;
  - the template is built once per process.

  Verify with `go test -race ./internal/db/...`.
- [x] 2.2 Switch the Go test helpers that open an empty database at a fresh temp path to `dbtest.Open`. Keep the `internal/db` migration tests, the maintenance backup snapshot, the account test that reopens a path, and the releases perf benchmark on `db.Open`. Run `npm run coverage:go`: every test passes, coverage stays at or above 80%, and the `-race` times of the packages recorded in 1.1 drop.

## 3. Docs-only classification (D2, D3, D4)

- [x] 3.1 Add `scripts/ci-changes.mjs` and `scripts/ci-changes.d.mts`, plus the classifier in the Vitest coverage includes. Tests in `scripts/ci-changes.test.ts`:
  - `openspec/` paths, the root `README.md`, `.agents/**/*.md`, `ott-upcomings/AGENTS.md` and `ott-upcomings/docs/*.md` are docs;
  - `app/notes.md`, `internal/x.md`, `.github/workflows/ci.yml` and `.agents/skills/.openspec-target` are not;
  - an empty list is not docs-only;
  - a fast-check property: any list containing one non-docs path is not docs-only;
  - the CLI reads NUL-separated names from stdin, including names with `$(...)`, quotes and newlines, and prints only `docs_only=true` or `docs_only=false`.

  Verify with `npx vitest run scripts/ci-changes.test.ts`.

## 4. Workflow wiring (D1, D3)

- [x] 4.1 Add `scripts/ci-workflow.test.ts`. It reads `/.github/workflows/ci.yml` and checks:
  - a `changes` job outputs `docs_only` from a step that runs only on `pull_request` with `fetch-depth: 2`;
  - `unit`, `perf-signed-out`, `perf-signed-in`, `e2e-shard` and `docker` each need `changes` and carry the fail-safe `if:`;
  - `lint` does not depend on `changes`;
  - `perf` and `e2e` need `changes` and accept a skip only together with `docs_only == 'true'`.

  Confirm the test fails, then change `ci.yml` until it passes.
- [x] 4.2 Run lint, format check, typecheck, the Vitest suite with coverage, and `npm run coverage:go` locally. Open the pull request. CI must be green with every job running, since the pull request changes code, and the `changes` job must output `docs_only=false`.
- [ ] 4.3 After the merge, on the archive pull request for this change (docs-only), confirm that the `changes` job outputs `docs_only=true`, that unit, e2e, perf and docker are skipped, and that every required check reports success.
