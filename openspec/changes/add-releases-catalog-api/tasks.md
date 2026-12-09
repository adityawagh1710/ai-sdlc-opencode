# Tasks

## 1. Project scaffold

- [x] 1.1 Create the Next.js 16.5.1 app (App Router, TypeScript, Tailwind, Turbopack) with `next` pinned to exactly `16.5.1`; verify `npm run dev` serves `/` and `package.json` has no caret on `next`
- [x] 1.2 Enable `experimental.goRoutes: true` and `poweredByHeader: false` in `next.config.ts`; verify a temporary `app/api/ping/route.go` answers via `curl localhost:3000/api/ping`, then delete it
- [x] 1.3 Create root `go.mod` (`module ott-tracker`), add `modernc.org/sqlite` and `pgregory.net/rapid`, run `go mod download`; verify `CGO_ENABLED=0 go build ./...` succeeds
- [x] 1.4 Add `.gitignore` entries for `.env*` (except `.env.example`), `data/*.db*`, `.next/`, `node_modules/`, `coverage/`, `playwright-report/` and a `.env.example` with `DATABASE_PATH`, `SEED_DEV_DATA`, `TRUSTED_PROXIES`; verify `git status` does not list `.env` or `data/releases.db`

## 2. Quality tooling

- [x] 2.1 Add ESLint (next, typescript-eslint strict, jsx-a11y), Prettier and `npm run lint`, `format:check`, `typecheck` scripts; verify all three exit 0 on the scaffold
- [x] 2.2 Add `.golangci.yml` enabling govet, staticcheck, errcheck, gosec, revive and gofmt; verify `golangci-lint run ./...` exits 0
- [x] 2.3 Add Vitest with `@vitest/coverage-v8` and fast-check, with 80% thresholds for lines, branches, functions and statements in `vitest.config.ts`; verify `npm run test:coverage` fails on a deliberately untested file and passes once it is removed
- [x] 2.4 Add `scripts/go-coverage.sh` that runs `go test -race -coverprofile` on `internal/...` and fails below 80% total; verify it fails on an untested stub package and passes once tests exist
- [x] 2.5 Add Playwright (`@playwright/test`, `@axe-core/playwright`) with a `webServer` that runs `next build && next start` using a temp `DATABASE_PATH` and `SEED_DEV_DATA=1`; verify `npx playwright test` runs a placeholder health test green

## 3. CI pipeline (GitHub Actions)

- [ ] 3.1 Add `/.github/workflows/ci.yml` (running in `ott-upcomings/`) with `lint`, `unit` (Vitest coverage and `go-coverage.sh`), `perf` and `e2e` (Playwright, report and traces uploaded on failure) jobs, setting up Node 22 and the pinned Go version with caches; verify all jobs pass on a pull request
- [ ] 3.2 Add `/.github/workflows/security.yml` with `npm audit --audit-level=high`, `govulncheck ./...`, CodeQL (`javascript-typescript`, `go`), gitleaks and dependency review on pull requests, also scheduled weekly; verify all jobs pass and gitleaks flags a test commit containing a fake key
- [ ] 3.3 Add `/.github/dependabot.yml` for npm and gomod (`directory: /ott-upcomings`) and github-actions (`/`), and pin all actions by commit SHA; verify GitHub's Dependabot page lists the three ecosystems
- [ ] 3.4 Document local commands and CI gates in `docs/quality.md` and make `lint`, `unit`, `perf`, `e2e` and `security` required status checks; verify a pull request with a lint error cannot be merged

## 4. Database

- [x] 4.1 Implement `internal/db` writer and read-only reader with the performance pragmas from design decision 4; verify `go test ./internal/db` proves a write on the reader fails and reads back each pragma value
- [x] 4.2 Add embedded migration 001: `titles` (with `metadata_source`), `releases` (`UNIQUE(title_id, platform)`, winning `source`, `date_precision`, sort key), `release_sources` (`UNIQUE(source, external_id, platform)`), `title_genres`, `title_languages`, `meta`, the FTS5 trigram table with sync triggers, and covering indexes; verify the test runs migrations twice without error, `user_version` is 1, an FTS trigram query works with `CGO_ENABLED=0`, and inserting a second `releases` row for the same title and platform fails
- [x] 4.3 Implement the `data_version` counter bumped inside write transactions; verify a unit test that a write increments it and a rolled-back write does not
- [x] 4.4 Add the embedded dev seed (25 titles, 35 releases covering all platforms, types, precisions and seasons) loaded only when `SEED_DEV_DATA=1` and the catalog is empty; verify seeding twice leaves 25 titles and that it is skipped when the flag is unset

## 5. Shared API safety (`internal/httpx`)

- [x] 5.1 Implement JSON writer (pooled buffers), error envelope and generic 500 handling with server-side logging; verify unit tests check body shape, `Content-Type`, `nosniff`, and `no-store` plus no `ETag` on errors
- [x] 5.2 Implement body (16 KB), query-string (2 KB) and 5 s DB timeout limits; verify tests return 413, 414 and 503 respectively
- [x] 5.3 Implement client-IP extraction honouring `X-Forwarded-For` only from `TRUSTED_PROXIES`; verify a test that a spoofed header from an untrusted peer is ignored
- [x] 5.4 Implement per-IP token bucket with per-endpoint limits, idle expiry and `Retry-After`; verify a unit test where one IP gets 429 while another still gets 200, and a rapid property test that no request sequence exceeds capacity plus refill
- [x] 5.5 Implement ETag computation and `If-None-Match` handling that runs before the main query; verify unit tests for 304 on match, 200 with a new ETag after a `data_version` bump, and weak-ETag comparison

## 6. Catalog queries (`internal/releases`)

- [x] 6.1 Implement strict query parsing: facet allow-lists, repeated facets, `q` 2 to 80 chars, `from`/`to` IST window max 62 days, `sort`, `page`, `page_size` max 50, unknown params rejected; verify table-driven tests cover every valid and `400` case in `specs/release-catalog`, and a rapid property test shows any query string either parses to allow-listed values or returns `invalid_param` without panicking
- [x] 6.2 Implement IST date-window conversion (day precision only); verify the 19:00Z boundary scenario and a rapid property test that every valid window maps to UTC bounds spanning exactly `(to - from + 1)` whole IST days
- [x] 6.3 Implement name normalisation and FTS phrase escaping with the 2-char contains fallback; verify a rapid property test that any generated name is found by any 3+ char substring and that no input raises an FTS syntax error
- [x] 6.4 Implement the list query (titles with matching releases, facet side tables, sort keys with day < month < tba, popularity tie-break, total count) using bound parameters only; verify tests for each sort, multi-language filtering, injection inputs, and a rapid property test of sort-key ordering
- [x] 6.5 Implement suggestions (max 8, bm25 then popularity) and get-by-id with 400/404, including `metadata_source`, each release's `source` and its contributing sources; verify unit tests for ranking, limit, errors and provenance fields
- [x] 6.6 Implement status derivation (`released` from IST today) and `https` + host allow-list URL sanitising for poster, backdrop and trailer; verify unit tests and a rapid property test that no sanitised output is non-https or off the allow-list
- [x] 6.7 Add the performance guard `perf_test.go` (10k titles, 20k releases, fixed seed, 500 mixed queries); verify p95 is under 50 ms for list/search and under 20 ms for suggest locally, and that the CI `perf` job runs it

## 7. Route handlers and end-to-end tests

- [x] 7.1 Add `app/api/releases/route.go`, `app/api/releases/[id]/route.go`, `app/api/releases/suggest/route.go` and `app/api/health/route.go` as thin wrappers with `MaxDuration`; verify `npm run vet:go` (all packages with valid import paths; bracketed dynamic-route folders such as `[id]` are not valid Go import paths and are compiled by `next build` instead) and golangci-lint pass, and `next build` compiles every route
- [x] 7.2 Add Playwright API tests (`e2e/api/releases.spec.ts`) covering list, grouping, every filter, search, suggestions, date window, sorting, pagination, detail, 404, the 400 envelope, unknown params, 413, 429, response headers, ETag/304 and health against the production build; verify `npx playwright test e2e/api` is green
- [x] 7.3 Document the API, data model, query params, caching and error codes in `docs/api.md`; verify every example in it is exercised by a test in `e2e/api`

## 8. Day 1 checks and CI gate

- [ ] 8.1 With the user's TMDB token, query TMDB discover for region IN (digital releases and OTT networks, next 90 days) and record per-platform counts for Netflix, Prime Video, JioHotstar, SonyLIV and Zee5 in `docs/source-coverage.md`; verify the file lists which platforms need Watchmode resolution or entries in our curated dataset
- [ ] 8.2 Confirm the full CI pipeline is green for this change: lint, unit, perf, e2e and security jobs pass, and Go `internal/...` and TypeScript coverage are both at least 80%; verify on the pull request checks page
