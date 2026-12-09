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
- [ ] 3.3 Add `workflow_dispatch` to `security.yml`'s triggers and a `go-gates-selftest` job that runs only on `schedule` and `workflow_dispatch` and calls `npm run selftest:go` (design decision 5). Verify the job is skipped on the pull request's checks page and is not in the required status checks
- [x] 3.4 Document `npm run selftest:go` in `docs/quality.md`: what it checks, that CI runs it weekly and on demand, and that anyone changing Go scripts in `package.json`, `.golangci.yml`, `scripts/` or `/.github/workflows/` must run it locally. Verify `npm run format:check` passes

## 4. Integration

- [ ] 4.1 Open a pull request and confirm the full CI pipeline is green: all 10 required checks pass (lint, unit, perf, e2e, audit, govulncheck, both CodeQL jobs, gitleaks, dependency-review), Go `internal/...` and TypeScript coverage are both at least 80%, and the `govulncheck` job log shows the `[id]` skip line. Verify on the pull request checks page
- [ ] 4.2 After merging, run `gh workflow run security.yml --ref main` and verify the `go-gates-selftest` job passes with all five gates "failed as expected"

## Workflow follow-up

- Add `harden-go-ci-gates` to the change order in `openspec/config.yaml`, between `add-releases-catalog-api` and `add-daily-release-sync`.
- Archive the change once task 4.2 has passed.
