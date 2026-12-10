# Design

## Context

See `proposal.md` (Why) for the motivation. Current state:
- Next.js Go routes live in folders such as `app/api/releases/[id]`. The brackets make the folder an invalid Go import path, so `go list ./...`, `go vet ./...`, `govulncheck ./...` and golangci-lint on `./app/...` all fail on it before checking anything. `next build` compiles these folders instead.
- To work around that, three places each filter `go list` themselves with `{{if not .Error}}`: `vet:go`, `lint:go` (which prints directories) and the CodeQL Go build step. govulncheck in `/.github/workflows/security.yml` uses a hand-written list instead.
- The `{{if not .Error}}` filter drops a package for **any** `go list` error, not only for a bracketed path. A Go syntax error doesn't set `.Error` (checked 2026-12-09), so vet and lint still see such files. But other load errors could make a package silently drop out of every gate.
- CI installs govulncheck as `golang.org/x/vuln/cmd/govulncheck@latest`, so it's unpinned and Dependabot can't track it.
- On 2026-12-09, a local canary in a throwaway worktree confirmed that gofmt, `go vet`, golangci-lint (gosec G401/G501, errcheck), the 80% coverage gate (which dropped to 65.0%) and govulncheck (GO-2022-1059 via `golang.org/x/text` v0.3.7) each fail on bad code. No automated check repeats this.

## Goals / Non-Goals

**Goals:**
- Every Go gate checks the same package set, defined in one place, and a new route folder is picked up without editing any workflow.
- A package is skipped only for the known bracketed-route case, and every skip is printed.
- Contributors can re-run the Go gate self-test, and CI runs it automatically, so a gate that stops failing on bad code is noticed.
- govulncheck runs at the same pinned version locally and in CI.

**Non-Goals:**
- Changing which linters or rules run, or any coverage or perf threshold.
- A self-test for the `perf` budget or for CodeQL findings. Planting slow code or a reliable CodeQL alert is brittle; perf is already covered by its own budget test.
- Changing ESLint, Prettier, `tsc` or gitleaks. The earlier canary (PR #4) showed they fail on bad code. Only the TypeScript coverage gate changes (decision 7).
- A self-test for the TypeScript gates like the Go one. The coverage gate gets its own guards in decision 7 instead.
- Aligning the local Go toolchain with CI's. `openspec/config.yaml` allows Go 1.26 as a fallback; `docs/quality.md` only notes that govulncheck then also reports standard-library issues that CI's Go 1.27.5 doesn't have.
- Running static checks on the bracketed route files themselves. They stay one-line forwards into `internal/api`, which every gate checks (see Risks).

## Decisions

1. **One package lister: `scripts/go-packages.sh`.** It runs `go list -e` over `./internal/... ./app/...` and prints one import path per line by default, or one directory per line with `--dirs`, for golangci-lint.
   - It skips a package only when its error is `malformed import path` **and** its path contains `[`. Each skip is reported on stderr as `go-packages: skipped <dir> (bracketed route folder, compiled by next build)`.
   - Any other `go list` error makes the script exit non-zero, so the gate that called it fails instead of quietly checking less.
   - There's no Go logic here, so no `internal/` package owns it. It's a build script beside `scripts/go-coverage.sh`.
   - *Alternative:* keep the inline `go list` templates and fix each one. Rejected because four copies of the same filter drift, which is exactly how govulncheck ended up with a hand-written list.
   - *Alternative:* rename route folders to avoid brackets. Rejected because Next.js requires `[id]` for dynamic segments.

2. **All Go gates use the lister.**
   - `vet:go` runs `go vet $(bash scripts/go-packages.sh)`.
   - `lint:go` runs `golangci-lint run $(bash scripts/go-packages.sh --dirs)`.
   - The new `vuln:go` runs `go tool govulncheck $(bash scripts/go-packages.sh)`.
   - The CodeQL Go build runs `go build $(bash scripts/go-packages.sh)`.

   CI calls the npm scripts (`npm run vuln:go`) rather than repeating the commands, the same way `lint:go` is already called. `scripts/go-coverage.sh` stays on `./internal/...` on purpose: route packages can't be unit-tested and are excluded from coverage (catalog design decision 13).

3. **Pin govulncheck as a Go tool dependency.** Add it with `go get -tool golang.org/x/vuln/cmd/govulncheck@<version>`, which uses the Go 1.24+ `tool` directive and `go.mod` already targets 1.26. Run it with `go tool govulncheck`.
   - The version then sits in `go.mod`/`go.sum`, Dependabot's existing `gomod` entry updates it, and local runs and CI use the same build.
   - Tool dependencies aren't linked into the app, and govulncheck's source scan only follows code the app actually calls, so they don't add findings.
   - *Alternative:* `go install ...@vX.Y.Z` in the workflow. Rejected because Dependabot can't see or bump a version written inside a `run:` line.
   - **Found during apply:**
     - Pinning `govulncheck@v1.10.0` raised the shared requirement `golang.org/x/sys` from v0.49.0 to v0.50.0 through minimal version selection. The app links `x/sys`, so this is a real, minor runtime upgrade; the Go tests and e2e suite cover it.
     - `go mod tidy` fails on the `[id]` folder, as before this change, so dependency edits use `go get` only.
     - With a local Go 1.26.1, `vuln:go` exits 3 because of 8 standard-library advisories (`net/http`, `encoding/asn1`, `crypto/x509`). With CI's Go 1.27.5 it reports none and exits 0.

4. **Self-test: `scripts/go-gates-selftest.sh`, exposed as `npm run selftest:go`.**
   - **Isolation:** it creates a detached `git worktree` of `HEAD` in a `mktemp -d` directory and removes it on exit (`trap`). The real working tree, `go.mod` and branch are never touched; only the shared module cache gains a download.
   - **Baseline first:** it runs each gate on the clean copy and requires it to pass. A gate that already fails proves nothing about the canary.
   - **One canary per gate:** before each canary, the copy is reset with `git checkout -- . && git clean -fdq`. Each canary is planted alone, so an earlier failing step (for example gofmt in the `lint` job) can't hide a later gate.
   - **Expected reason, not just a non-zero exit:** each check asserts the exit code is non-zero **and** the output contains a marker:

     | Gate | Canary | Required marker |
     | --- | --- | --- |
     | gofmt | an unformatted file | the canary's path in `gofmt -l` |
     | `vet:go` | `fmt.Sprintf("%d", "x")` | `wrong type` |
     | `lint:go` | `crypto/md5` use and an unchecked `os.Remove` | `G401` and `errcheck` |
     | `coverage:go` | untested statements | `below 80%` |
     | `vuln:go` | `golang.org/x/text@v0.3.7` plus `language.ParseAcceptLanguage` | `GO-2022-1059` |

     govulncheck's misleading `malformed import path` failure is the reason a bare exit code isn't enough.
   - **Coverage canary size:** it reads the total statement count `T` from the baseline coverage profile and generates `T` untested statements. That halves coverage whatever the codebase size, so the canary keeps working as code grows.
   - **Output:** a pass/fail table, and a non-zero exit if any gate didn't fail as expected.
   - *Alternative:* permanent canary files behind a build tag. Rejected because gates that exclude build tags wouldn't see them, and the files would be one config slip away from shipping.

5. **CI wiring for the self-test.** Add `workflow_dispatch` to `security.yml`'s triggers and a `go-gates-selftest` job that runs only for `schedule` (the existing Monday 09:00 IST run) and `workflow_dispatch`. It's not a required status check, because it doesn't run on pull requests.
   - *Alternative:* run it on every pull request. Rejected for now: it repeats the race-enabled Go tests twice (baseline and canary) and adds several minutes to every PR for a check that only matters when gate config changes. Contributors who change `package.json` Go scripts, `.golangci.yml`, `scripts/` or the workflows run `npm run selftest:go` locally; `docs/quality.md` says so.

6. **Source spec gap.** The source spec and the catalog design (decision 14) list govulncheck, gosec and the coverage gate but don't say how they handle bracketed route folders or how a gate's failure path is verified. This change fills that gap. No requirement changes, so there's no spec delta (`skip_specs: true`).

7. **A TypeScript coverage gate that can't pass on nothing.** Added during apply (found on PR #5): the gate reported `Unknown% (0/0)` and passed.
   - **No test files fails:** remove `passWithNoTests` from `vitest.config.ts`.
   - **Zero measured statements fails:** add the `json-summary` coverage reporter and `scripts/check-coverage-nonempty.mjs`, which reads `coverage/coverage-summary.json` and exits non-zero when `total.statements.total` is 0. `test:coverage` becomes `vitest run --coverage && node scripts/check-coverage-nonempty.mjs`. Vitest's own thresholds treat 0/0 as passing, which is why the separate check is needed. It's `.mjs`, outside the `scripts/**/*.{ts,mts}` coverage pattern, so it doesn't measure itself.
   - **What counts:** coverage `include` adds `app/**/*.{ts,tsx}`. It excludes:
     - Next.js entry files (`app/**/{layout,page,loading,error,not-found}.tsx`) and `route.ts` handlers, which run inside the framework and are covered by Playwright against the production build;
     - `app/_preview/ReleasePreview.tsx`, the temporary client component that `add-tracker-web-ui` replaces. Unit-testing it would need jsdom and Testing Library for code due to be deleted, so it's covered end to end instead.

     Anything else under `app/`, including future components, counts, and new excluded files need an explicit decision.
   - **Tests now:** `app/_preview/types.test.ts` unit-tests `platformInfo` and `formatRelease`. It includes the IST day boundary (18:30Z) and month/TBA precision, plus a fast-check property that a `day`-precision release always formats to its IST calendar date. These run in Vitest's default Node environment.
   - **End-to-end backing for the exclusions:** `e2e/ui/preview.spec.ts` runs against the production build with seed data. It checks that `/` lists seeded titles, that a platform filter narrows them, that the detail panel opens and closes with Escape, and that axe finds no WCAG A/AA violations.
   - **Found during apply:**
     - axe reported 14 `color-contrast` violations on the preview. White text on the `sky-600`, `amber-600`, `orange-600` and `yellow-600` platform chips had contrast of 2.93 to 4.02, and `text-zinc-500` metadata text had 3.67 to 4.12; AA needs 4.5. They were fixed in the preview: the chips moved to the `-700` shades in `app/_preview/types.ts`, and the text moved to `text-zinc-400`. The axe rules weren't relaxed.
     - Playwright 1.65 can't download its browsers on Ubuntu 20.04, the developer machine's OS. Local UI e2e runs used the installed Google Chrome through a temporary config with `channel: 'chrome'`, kept outside the repo; CI uses Playwright's Chromium on `ubuntu-latest`. The repo config stays unchanged.
   - *Alternative:* add jsdom and Testing Library and unit-test `ReleasePreview.tsx`. Rejected because it adds two dependencies and about 300 lines of tests for a component due to be deleted. `add-tracker-web-ui` will set up component testing for the real UI.
   - *Alternative:* keep `passWithNoTests` and rely only on the zero-statement check. Rejected because the two failures differ ("no tests at all" against "tests that measure nothing"), and each deserves its own message.
   - The change keeps its name. Renaming an OpenSpec change mid-apply would break links from PR #5, and the TypeScript work is a small, related part of it.

## Risks / Trade-offs

- [Bracketed route files get no vet, lint or vulnerability scan] → They stay one-line forwards into `internal/api` (catalog design decision 1), which every gate checks, and `next build` type-checks them. Code review keeps them that thin.
- [The lister failing on an unexpected `go list` error could block CI] → That's intended: a loud failure beats a gate quietly checking less. The error message names the package and the error.
- [The govulncheck canary depends on GO-2022-1059 staying in the vulnerability database] → Withdrawn advisories are rare. If it disappears, the self-test fails with "marker not found", not a false pass, and the canary is switched to another fixed historical advisory.
- [The self-test downloads an old `golang.org/x/text` into the shared module cache] → It's read-only and never added to the real `go.mod`. CI runners are throwaway.
- [Tool dependencies add entries to `go.sum` and Dependabot PRs] → An accepted cost for a pinned, reviewable govulncheck version.
- [Counting `app/**` makes the 80% TypeScript threshold bite as soon as `add-tracker-web-ui` adds components] → That's intended. It's the gate working, and that change must land component tests with its code.
- [The axe check may find existing accessibility defects in the preview page] → Fix them in the preview, which is small and temporary. Don't relax the axe rules.
- [A scheduled-only self-test finds a broken gate up to a week late] → `workflow_dispatch` allows an on-demand run, and the docs ask for a local run whenever gate config changes.

## Migration Plan

- Land in one pull request. The required status checks keep their names, so branch protection doesn't change.
- Verify on that pull request that every required check is green, then trigger the `go-gates-selftest` job once with `workflow_dispatch` and confirm it passes.
- **Rollback:** revert the pull request. The previous inline filters and hand-written govulncheck list come back unchanged.
