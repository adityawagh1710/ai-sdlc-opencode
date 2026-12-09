# Quality gates

Every push to `main` and every pull request runs the gates below in GitHub Actions. A pull request can only merge into `main` when all required checks pass. Run app commands from `ott-upcomings/`.

## Local commands

| Command                        | What it checks                                                                                   |
| ------------------------------ | ------------------------------------------------------------------------------------------------ |
| `npm run lint`                 | ESLint (next, typescript-eslint strict, jsx-a11y), no warnings allowed                           |
| `npm run format:check`         | Prettier formatting (`npm run format` fixes it)                                                  |
| `npm run typecheck`            | `next typegen` (route types such as `PageProps`), then `tsc --noEmit`                            |
| `gofmt -l internal app`        | Go formatting; must print nothing (`gofmt -w internal app` fixes it)                             |
| `npm run vet:go`               | `go vet` on every package with a valid import path                                               |
| `npm run lint:go`              | golangci-lint (govet, staticcheck, errcheck, gosec, revive, gofmt and more, see `.golangci.yml`) |
| `npm run test:coverage`        | Vitest unit and fast-check property tests, 80% coverage gate that fails on 0 measured statements |
| `npm run coverage:go`          | `go test -race` on `internal/...` with rapid property tests, 80% statement coverage gate         |
| `npm run perf:go`              | Read-latency budget on a generated 10,000-title catalog                                          |
| `npm run perf:bundle`          | Home first-load JS <= 200 KB gzipped; run after `npm run build`                                  |
| `npm run perf:lighthouse`      | Lighthouse CI on `/`, `/browse` and a detail page; run after `npm run build`                     |
| `npm run e2e`                  | Playwright against a production build (`next build` + `next start`) with seed data               |
| `npm audit --audit-level=high` | Known vulnerabilities in npm dependencies                                                        |
| `npm run vuln:go`              | govulncheck (pinned in `go.mod` as a Go tool) on Go code paths that are actually called          |

`vuln:go` also scans the Go standard library of the Go you run it with. CI uses Go 1.27.5; on the Go 1.26 fallback it also reports standard-library advisories that CI doesn't see. Fix those by upgrading the local Go, not by ignoring them. Don't run a plain `govulncheck ./...`: it fails on bracketed route folders before scanning anything.

### Which Go packages are checked

`scripts/go-packages.sh` lists the Go packages for every Go gate: `vet:go`, `lint:go`, govulncheck and the CodeQL Go build. It prints import paths, or directories with `--dirs`, for every package under `internal/` and `app/`, so new route folders are picked up automatically.

- Bracketed route folders such as `app/api/releases/[id]` are not valid Go import paths. The script skips them and prints `go-packages: skipped ...` on stderr; `next build` compiles them. Keep these route files to one-line forwards into `internal/api`, because no Go gate analyses them.
- Any other `go list` error makes the script, and therefore the gate, fail. Never filter packages in a gate yourself.

## CI gates

### `ci` workflow (`/.github/workflows/ci.yml`)

| Job    | Gate                                                                                                                                                                                                                                                           |
| ------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `lint` | ESLint, Prettier, `tsc`, gofmt, `go vet`, golangci-lint                                                                                                                                                                                                        |
| `unit` | TypeScript coverage >= 80% (lines, branches, functions, statements) and Go `internal/...` coverage >= 80%                                                                                                                                                      |
| `perf` | Go p95 < 50 ms for list and search, < 20 ms for suggestions (2x headroom, one retry); home first-load JS <= 200 KB gzipped; Lighthouse mobile median of 3: LCP < 2.5 s, CLS < 0.1, TBT < 200 ms. See [UI architecture](ui-architecture.md#performance-budgets) |
| `e2e`  | Playwright API and UI tests (with axe) against the production build; the report and traces are uploaded on failure                                                                                                                                             |

### `security` workflow (`/.github/workflows/security.yml`)

Also runs weekly on Monday at 09:00 IST, and on demand with `gh workflow run security.yml`.

| Job                                                           | Gate                                                                     |
| ------------------------------------------------------------- | ------------------------------------------------------------------------ |
| `audit`                                                       | `npm audit --audit-level=high`                                           |
| `govulncheck`                                                 | Called Go vulnerabilities (`npm run vuln:go`)                            |
| `go-gates-selftest`                                           | The Go gate self-test (weekly and on demand only; not a required check)  |
| `codeql (javascript-typescript, none)`, `codeql (go, manual)` | CodeQL static analysis                                                   |
| `gitleaks`                                                    | Secrets in the git history                                               |
| `dependency-review`                                           | New dependencies with high-severity vulnerabilities (pull requests only) |

Dependabot (`/.github/dependabot.yml`) opens weekly updates for npm, Go modules and GitHub Actions. Actions are pinned by commit SHA.

### What TypeScript coverage counts

`npm run test:coverage` runs Vitest with v8 coverage and an 80% threshold for lines, branches, functions and statements.

- **Counted:** `app/**`, `lib/**` and `components/**` TypeScript, plus `scripts/**/*.{ts,mts}`.
- **Excluded:** Next.js entry files (`app/**/{layout,page,loading,error,not-found}.tsx` and `app/**/route.ts`), which run inside the framework. The Playwright tests in `e2e/ui/` cover them against the production build, with an axe WCAG 2 A/AA check. Excluding any other file needs a recorded design decision.
- **It can't pass on nothing:** having no test files fails, and `scripts/check-coverage-nonempty.mjs` fails the run when coverage measured 0 statements. Vitest's own thresholds treat 0/0 as passing.

## Go gate self-test

`npm run selftest:go` proves that the Go gates still catch bad code. In a throwaway worktree of `HEAD`, which never touches your checkout, it first requires every gate to pass. Then, one gate at a time, it plants a canary and requires the gate to fail **and** to print the expected reason:

| Gate          | Canary                                                       | Expected in the output |
| ------------- | ------------------------------------------------------------ | ---------------------- |
| gofmt         | An unformatted file                                          | The canary's path      |
| `vet:go`      | `fmt.Sprintf("%d", "not-an-int")`                            | `wrong type`           |
| `lint:go`     | `crypto/md5` and an unchecked `os.Remove`                    | `G401` and `errcheck`  |
| `coverage:go` | As many untested statements as the codebase already has      | `below 80%`            |
| `vuln:go`     | `language.ParseAcceptLanguage` on `golang.org/x/text` v0.3.7 | `GO-2022-1059`         |

- It takes about a minute, needs `golangci-lint` on `PATH`, and must run on Go 1.27.5 like CI. On older Go, the `vuln:go` baseline fails on standard-library advisories.
- `SELFTEST_REF=<branch or commit> npm run selftest:go` tests a committed ref other than `HEAD`. Commit your gate changes first, because the self-test only sees committed files.
- Run it whenever you change Go scripts in `package.json`, `.golangci.yml`, `scripts/` or `/.github/workflows/`. CI runs it only weekly and on demand.
- A gate that passes on its canary, or fails without its marker (for example only `errcheck` after gosec was switched off), makes the self-test fail.

## Required status checks on `main`

`lint`, `unit`, `perf`, `e2e`, `audit`, `govulncheck`, `codeql (javascript-typescript, none)`, `codeql (go, manual)`, `gitleaks` and `dependency-review`.

## Rules

- Coverage thresholds never go down.
- Never disable a lint or security rule to get a green build. A false positive gets a line-level suppression with a reason (for example `// #nosec G202 -- ...`), recorded as a decision in the change's `design.md`.
- Never commit `.env` files, secrets or `data/releases.db`.
