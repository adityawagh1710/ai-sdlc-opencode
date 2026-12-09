# Proposal

## Why

The OTT Upcoming Releases Tracker needs a fast, trustworthy read API before any UI, sync, account or calendar work can start, because every later change reads releases from it. Building it first also proves the riskiest part of the stack on Day 1, while falling back is still cheap: experimental Next.js 16.5 Go route handlers with pure-Go SQLite.

## What Changes

- Scaffold the project: Next.js 16.5.1 (pinned exactly, App Router, Turbopack) with `experimental.goRoutes: true`, a root Go module, Tailwind and TypeScript. It runs locally with `npm run dev`.
- Add a two-level catalog data model:
  - **titles**: a film, or one season of a series, with languages (a list), genres, synopsis, cast, poster, backdrop, trailer and popularity;
  - **releases**: one row per platform availability of a title, with a release date, a date precision (`day`, `month`, `tba`) and a status.

  The same title on two platforms is one title with two releases.
- Add a dev/test-only seed of about 25 sample titles. Real data comes from the daily sync, which is a separate change.
- Add `GET /api/releases`, a paginated list of titles with their platform releases. It supports:
  - filters for `platform`, `genre`, `language` and `type` (allow-listed);
  - title search `q` (2 to 80 chars);
  - an IST date window `from`/`to`, which the calendar needs;
  - an allow-listed `sort`, plus `page` and `page_size` (max 50).
- Add `GET /api/releases/{id}` (one title with all its releases), `GET /api/releases/suggest` (instant search suggestions) and `GET /api/health`.
- Performance features:
  - SQLite FTS5 trigram search;
  - tuned SQLite settings and covering indexes;
  - `ETag`/`304` responses with short public caching tied to a data version;
  - CI-measured latency budgets.
- Shared API safety rules:
  - a uniform error envelope `{"error":{"code","message"}}`;
  - request size and time limits, and per-IP rate limits;
  - generic errors, and parameterized SQL only;
  - a read-only database connection for read endpoints.
- Set up the quality gates and GitHub Actions CI that every later change uses:
  - unit tests with at least 80% coverage (Vitest with v8 for TypeScript, `go test -race -cover` for `internal/...`), enforced as a failing threshold;
  - property-based tests (fast-check, `pgregory.net/rapid`);
  - Playwright end-to-end tests against a production build;
  - lint and format checks (ESLint, Prettier, `tsc`, gofmt, go vet, golangci-lint);
  - security checks (npm audit, govulncheck, gosec, CodeQL, gitleaks, dependency review, Dependabot).
- Prepare the schema for three data sources (TMDB, Watchmode free plan, and our curated dataset). Each source keeps its own record per release, and the API shows which source each value came from.

## Capabilities

### New Capabilities
- `release-catalog`: Public read access to titles and their platform releases. Covers the list with filters, search, date window, sorting and pagination; suggestions; single-title lookup; liveness check; and HTTP caching.
- `api-request-safety`: Cross-cutting rules every Go API endpoint follows: input validation and the error envelope, size and time limits, per-IP rate limiting, generic errors, and parameterized SQL.

### Modified Capabilities
- None (no existing specs).

## Impact

- New files:
  - `package.json`, `next.config.ts`, `go.mod`/`go.sum`;
  - routes `app/api/releases/route.go`, `app/api/releases/[id]/route.go`, `app/api/releases/suggest/route.go`, `app/api/health/route.go`;
  - packages `internal/db`, `internal/httpx`, `internal/releases`.
- New dependency: `modernc.org/sqlite` (pure Go with FTS5; Go routes build with CGO disabled).
- New dev tooling: Vitest, `@vitest/coverage-v8`, fast-check, Playwright, `@axe-core/playwright`, ESLint (typescript-eslint, jsx-a11y), Prettier, `pgregory.net/rapid`, golangci-lint, govulncheck.
- New CI files (assumes the repo is hosted on GitHub):
  - `/.github/workflows/ci.yml`: lint, typecheck, unit tests with coverage, e2e, and performance budgets;
  - `/.github/workflows/security.yml`: audit, govulncheck, CodeQL, gitleaks, dependency review;
  - `/.github/dependabot.yml`.
- Toolchain: Node 22, and Go 1.24 or later on `PATH` for `next dev`/`next build`. The spec targets Go 1.27; the installed Go 1.26 is the fallback.
- Runtime data: `data/releases.db` is created at runtime, git-ignored and kept outside `public/`.
- Depends on: none. Every later change (sync, UI, accounts, reminders, calendar, Docker) depends on this one.
- Needs from the user: nothing to build and test this change, which uses seed data. A TMDB read access token is needed only for the Day 1 coverage check in task 8.1.
