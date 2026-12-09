# Tasks

## 1. Shared Go package lister

- [x] 1.1 Add `scripts/go-packages.sh` (design decision 1): import paths by default, directories with `--dirs`, bracketed route folders skipped with a `go-packages: skipped ...` line on stderr, and a non-zero exit on any other `go list` error. Verify on the current tree that it prints the six `internal/` packages and the three valid route packages, reports `app/api/releases/[id]` as skipped, and exits non-zero when a temporary folder holds two different package names (remove the folder afterwards)
- [x] 1.2 Switch `vet:go` to `go vet $(bash scripts/go-packages.sh)` and `lint:go` to `golangci-lint run $(bash scripts/go-packages.sh --dirs)` in `package.json`. Verify `npm run vet:go` and `npm run lint:go` exit 0 and print the `[id]` skip line
- [x] 1.3 Document the package lister and the bracketed-folder rule in `docs/quality.md`, replacing the current note. Verify `npm run format:check` passes

## 2. Pinned govulncheck everywhere

- [x] 2.1 Add govulncheck as a Go tool dependency with `go get -tool golang.org/x/vuln/cmd/govulncheck@<latest release>`, plus `vuln:go` (`go tool govulncheck $(bash scripts/go-packages.sh)`) in `package.json` (design decision 3). Verify that `go.mod` has the `tool` line, `npm run vuln:go` exits 0, and `npm run coverage:go` still reports at least 80%
- [x] 2.2 In `/.github/workflows/security.yml`, replace the `go install ...@latest` step and the hand-written package list with `npm run vuln:go`, and make the CodeQL Go build run `go build $(bash scripts/go-packages.sh)`. Verify `grep -n "@latest\|app/api/" /.github/workflows/security.yml` finds no govulncheck install or hand-written route path
- [x] 2.3 Update `docs/quality.md`: `npm run vuln:go` replaces `govulncheck ./internal/...` in the local commands table, plus the note that a local Go 1.26 also reports standard-library issues CI's Go 1.27.5 doesn't. Verify `npm run format:check` passes and `npm run vuln:go` runs as documented

## 3. Go gate self-test

- [x] 3.1 Add `scripts/go-gates-selftest.sh` and `npm run selftest:go` (design decision 4). It works in a temporary detached worktree of `SELFTEST_REF` (default `HEAD`), requires a passing baseline, plants one canary per gate after a reset, sizes the coverage canary from the baseline statement count, asserts both a non-zero exit and the expected marker, prints a result table and cleans up on exit. Verify `npm run selftest:go` exits 0 with all five gates (gofmt, `vet:go`, `lint:go`, `coverage:go`, `vuln:go`) reported "failed as expected", and that `git status` and `git worktree list` in the real checkout are unchanged afterwards
- [x] 3.2 Prove the self-test catches a gate that no longer works. On a local scratch branch, commit `.golangci.yml` with `gosec` and `errcheck` removed, run `SELFTEST_REF=<scratch> npm run selftest:go`, and verify it exits non-zero naming `lint:go` with "marker not found". Then delete the scratch branch without pushing it
- [x] 3.3 Add `workflow_dispatch` to `security.yml`'s triggers and a `go-gates-selftest` job that runs only on `schedule` and `workflow_dispatch` and calls `npm run selftest:go` (design decision 5). Verify the job is skipped on the pull request's checks page and is not in the required status checks
- [x] 3.4 Document `npm run selftest:go` in `docs/quality.md`: what it checks, that CI runs it weekly and on demand, and that anyone changing Go scripts in `package.json`, `.golangci.yml`, `scripts/` or `/.github/workflows/` must run it locally. Verify `npm run format:check` passes

## 4. TypeScript coverage gate

- [x] 4.1 Remove `passWithNoTests`, add the `json-summary` reporter and `scripts/check-coverage-nonempty.mjs`, and chain the script into `test:coverage` (design decision 7). Verify that `npm run test:coverage` fails with "No test files found" while no test exists, and that with a test but a coverage `include` matching no files, the script fails with a 0-statements message (revert the temporary edits afterwards)
- [x] 4.2 Add `app/**/*.{ts,tsx}` to coverage `include`, excluding the Next.js entry files and `app/_preview/ReleasePreview.tsx` as listed in design decision 7. Verify that the coverage summary lists `app/_preview/types.ts` and no excluded file
- [x] 4.3 Add `app/_preview/types.test.ts` with unit tests for `platformInfo` (known and unknown slugs) and `formatRelease` (day, month, TBA, null date, and 2026-12-31T19:00:00Z formatting as 1 Jan 2027), plus a fast-check property that every `day`-precision instant formats to its IST calendar date. Verify `npm run test:coverage` passes with lines, branches, functions and statements all at least 80% and more than 0 statements, and that `npm run lint` and `npm run typecheck` pass
- [x] 4.4 Add `e2e/ui/preview.spec.ts` against the production build with seed data: `/` lists seeded titles, selecting a platform chip shows only that platform's releases, a card opens the detail panel and Escape closes it, and axe reports no WCAG 2 A/AA violations. Verify `npx playwright test e2e/ui` is green, and fix any defect it exposes in the preview rather than relaxing the test
- [x] 4.5 Document in `docs/quality.md` what TypeScript coverage counts and excludes (and why), the 0-statement check, and that excluded entry files and the preview are covered by `e2e/ui`. Verify `npm run format:check` passes

## 5. Integration

- [x] 5.1 Open a pull request and confirm the full CI pipeline is green: all 10 required checks pass (lint, unit, perf, e2e, audit, govulncheck, both CodeQL jobs, gitleaks, dependency-review), Go `internal/...` and TypeScript coverage are both at least 80% (the `unit` log shows more than 0 TypeScript statements measured), and the `govulncheck` job log shows the `[id]` skip line. Verify on the pull request checks page
- [x] 5.2 After merging, run `gh workflow run security.yml --ref main` and verify the `go-gates-selftest` job passes with all five gates "failed as expected"

## Workflow follow-up

- Add `harden-go-ci-gates` to the change order in `openspec/config.yaml`, between `add-releases-catalog-api` and `add-daily-release-sync`.
- Archive the change once task 5.2 has passed.
