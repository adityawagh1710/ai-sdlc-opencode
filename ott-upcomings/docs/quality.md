# Quality gates

Every push to `main` and every pull request runs the gates below in GitHub Actions. A pull request can only merge into `main` when all required checks pass. Run app commands from `ott-upcomings/`.

## Local commands

| Command                        | What it checks                                                                                   |
| ------------------------------ | ------------------------------------------------------------------------------------------------ |
| `npm run lint`                 | ESLint (next, typescript-eslint strict, jsx-a11y), no warnings allowed                           |
| `npm run format:check`         | Prettier formatting (`npm run format` fixes it)                                                  |
| `npm run typecheck`            | `tsc --noEmit`                                                                                   |
| `gofmt -l internal app`        | Go formatting; must print nothing (`gofmt -w internal app` fixes it)                             |
| `npm run vet:go`               | `go vet` on every package with a valid import path                                               |
| `npm run lint:go`              | golangci-lint (govet, staticcheck, errcheck, gosec, revive, gofmt and more, see `.golangci.yml`) |
| `npm run test:coverage`        | Vitest unit and fast-check property tests, 80% coverage gate                                     |
| `npm run coverage:go`          | `go test -race` on `internal/...` with rapid property tests, 80% statement coverage gate         |
| `npm run perf:go`              | Read-latency budget on a generated 10,000-title catalog                                          |
| `npm run e2e`                  | Playwright against a production build (`next build` + `next start`) with seed data               |
| `npm audit --audit-level=high` | Known vulnerabilities in npm dependencies                                                        |
| `govulncheck ./internal/...`   | Known vulnerabilities in Go code paths that are actually called                                  |

Bracketed route folders such as `app/api/releases/[id]` are not valid Go import paths, so `vet:go` and `lint:go` skip them and `next build` compiles them.

## CI gates

### `ci` workflow (`/.github/workflows/ci.yml`)

| Job    | Gate                                                                                                           |
| ------ | -------------------------------------------------------------------------------------------------------------- |
| `lint` | ESLint, Prettier, `tsc`, gofmt, `go vet`, golangci-lint                                                        |
| `unit` | TypeScript coverage >= 80% (lines, branches, functions, statements) and Go `internal/...` coverage >= 80%      |
| `perf` | p95 < 50 ms for list and search, p95 < 20 ms for suggestions, with 2x headroom on shared runners and one retry |
| `e2e`  | Playwright end-to-end tests against the production build; the report and traces are uploaded on failure        |

### `security` workflow (`/.github/workflows/security.yml`)

Also runs weekly on Monday at 09:00 IST.

| Job                                                           | Gate                                                                     |
| ------------------------------------------------------------- | ------------------------------------------------------------------------ |
| `audit`                                                       | `npm audit --audit-level=high`                                           |
| `govulncheck`                                                 | Called Go vulnerabilities                                                |
| `codeql (javascript-typescript, none)`, `codeql (go, manual)` | CodeQL static analysis                                                   |
| `gitleaks`                                                    | Secrets in the git history                                               |
| `dependency-review`                                           | New dependencies with high-severity vulnerabilities (pull requests only) |

Dependabot (`/.github/dependabot.yml`) opens weekly updates for npm, Go modules and GitHub Actions. Actions are pinned by commit SHA.

## Required status checks on `main`

`lint`, `unit`, `perf`, `e2e`, `audit`, `govulncheck`, `codeql (javascript-typescript, none)`, `codeql (go, manual)`, `gitleaks` and `dependency-review`.

## Rules

- Coverage thresholds never go down.
- Never disable a lint or security rule to get a green build. A false positive gets a line-level suppression with a reason (for example `// #nosec G202 -- ...`), recorded as a decision in the change's `design.md`.
- Never commit `.env` files, secrets or `data/releases.db`.
