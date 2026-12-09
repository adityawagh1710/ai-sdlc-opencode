# Proposal

## Why

A local canary run on 2026-12-09 showed that the Go gates fail correctly on bad code: gofmt, `go vet`, golangci-lint (gosec, errcheck), the 80% coverage gate and govulncheck. It also found that each gate picks its Go packages in its own way.
- `vet:go`, `lint:go` and the CodeQL Go build filter `go list` output.
- govulncheck in `/.github/workflows/security.yml` uses a hand-written list (`./internal/... ./app/api/releases ./app/api/health ./app/api/releases/suggest`).

Later changes add about ten Go routes, for example `app/api/watchlist/route.go`, `app/api/me/route.go` and `app/api/sessions/[id]/route.go`. Each one would silently skip the vulnerability scan until someone edits that list. Nothing re-checks that the Go gates still fail on bad code once the TypeScript canary (PR #4) is gone, and govulncheck is installed as `@latest`. Fixing this now, before `add-daily-release-sync` adds the first new routes, keeps every later change covered automatically.

While verifying this change on PR #5 (2026-12-09), the TypeScript coverage gate turned out to have the same problem: it passes without checking anything. The CI log shows `No test files found, exiting with code 0` and `Statements: Unknown% (0/0)`.
- There are no `*.test.ts(x)` files, and `passWithNoTests` is on.
- Coverage only counts `lib/`, `components/` and `scripts/`, which have no TypeScript, so the `app/` code is never measured.

The "TypeScript coverage >= 80%" claims in `add-releases-catalog-api` (task 8.2) and in every later change are hollow until this is fixed. The `/` preview page also has no end-to-end or accessibility test.

## What Changes

- Add one script that prints the Go packages the gates check. It lists every package with a valid import path under `internal/` and `app/`, and names any bracketed route folders it skips, such as `[id]`.
- Make `vet:go`, `lint:go`, govulncheck (local and CI) and the CodeQL Go build all use that script, and remove the hand-written govulncheck list.
- Add `npm run vuln:go` so govulncheck runs locally the same way as in CI. A plain `govulncheck ./...` fails on bracketed folders before scanning anything.
- Pin govulncheck to a fixed version in CI instead of `@latest`.
- Add a Go gate self-test. It plants canary code in a temporary copy of the repo and checks that each gate fails for the expected reason:

  | Gate | Canary |
  | --- | --- |
  | gofmt | an unformatted file |
  | `go vet` | a printf type mismatch |
  | golangci-lint | gosec weak crypto and an errcheck finding |
  | Coverage gate | untested statements that pull coverage below 80% |
  | govulncheck | a call into a known-vulnerable `golang.org/x/text` version |

  It runs locally on demand, and in CI weekly and on manual dispatch. It never touches the real working tree.
- Document the shared package list, `vuln:go` and the self-test in `docs/quality.md`.
- Make the TypeScript coverage gate real:
  - remove `passWithNoTests`, so having no test files fails;
  - fail when coverage measures 0 statements;
  - count `app/**` TypeScript, except Next.js entry files and the temporary preview component, which end-to-end tests cover instead;
  - add unit and fast-check property tests for the preview's date and platform helpers (`app/_preview/types.ts`).
- Add a Playwright end-to-end test with an axe accessibility check for the `/` preview page, so the code left out of unit coverage is still tested.

## Capabilities

### New Capabilities
- None. This change covers CI tooling only and doesn't change system behavior, so it opts out of specs (`skip_specs: true`).

### Modified Capabilities
- None.

## Impact

- **Files:**
  - new `scripts/go-packages.sh` and `scripts/go-gates-selftest.sh`;
  - `package.json` (`vet:go`, `lint:go`, new `vuln:go` and `selftest:go` scripts);
  - `/.github/workflows/security.yml` (govulncheck and CodeQL Go build steps, plus a self-test job on `schedule` and `workflow_dispatch`);
  - `docs/quality.md`;
  - `vitest.config.ts`, `package.json` (`test:coverage`), a new `scripts/check-coverage-nonempty.mjs`, a new `app/_preview/types.test.ts` and a new `e2e/ui/preview.spec.ts`.
- **No change** to APIs, the database or user-facing behavior. Application code changes only if the new tests or the axe check expose a defect in the preview page.
- The change keeps its name, `harden-go-ci-gates`, although it now also covers the TypeScript coverage gate.
- **Required status checks** on `main` stay the same. The self-test job is not required, because it runs only on schedule and on demand.
- **Depends on:** `add-releases-catalog-api`, which set up the CI workflows and scripts. It should land before `add-daily-release-sync`, the first change to add new Go routes.
- **Needs from the user:** nothing. No new accounts or keys. The self-test downloads an old `golang.org/x/text` into a temporary module cache and never commits it.
