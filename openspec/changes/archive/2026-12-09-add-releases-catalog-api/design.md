# Design

## Context

The repo is greenfield: only the OpenSpec scaffolding exists. Next.js 16.5.1 ships `experimental.goRoutes`, which works as follows:
- Each `app/**/route.go` is a `package route` with `GET`/`POST`/... functions taking `(http.ResponseWriter, *http.Request)`.
- Dynamic segments come from `r.PathValue("id")`.
- `next build` compiles every Go route into **one** executable, which `next start` (or the standalone `server.js`) runs as a single process.
- `next dev` compiles and runs each route on its own.
- Route packages cannot be run with `go test`.
- Files read at runtime are not traced into the build.
- Dependencies must already be in the module cache.

The target is local-first, personal use with performance as a first-class goal (see `openspec/config.yaml`). The requirements are in `specs/release-catalog` and `specs/api-request-safety`.

## Goals / Non-Goals

**Goals:**
- Provide a project skeleton every later change builds on: the Go module, the `internal/` layout, DB access, error/limit/rate-limit helpers and the CI quality gates.
- Keep `route.go` files thin and all logic unit-testable under `internal/`.
- Make catalog reads fast by construction: indexed queries, FTS5 trigram search, conditional requests.

**Non-Goals:**
- Writing catalog data (the daily sync change), UI (the web UI change) and auth-protected endpoints (the accounts change).
- A server-side response cache in Go. HTTP caching plus the Next.js data cache in the UI change cover it.

## Decisions

1. **Layout and package ownership.** `go.mod` sits in the app root, `ott-upcomings/`, next to `package.json` (`module ott-tracker`, `go 1.26`; raise it to 1.27 once that toolchain is installed). Shared helpers: `internal/ist` (IST date maths) and `internal/textnorm` (name normalisation).
   - `internal/db`: connections, pragmas, embedded migrations (`migrations/*.sql` via `go:embed`, versioned with `PRAGMA user_version`), the data-version counter and the dev seed.
   - `internal/httpx`: JSON responses, the error envelope, request limits, client-IP extraction, the token-bucket rate limiter, common headers and ETag/conditional handling.
   - `internal/releases`: query parsing and validation, allow-lists, SQL building, FTS query escaping, URL sanitising and status derivation.
   - Thin handlers in `app/api/releases/route.go`, `app/api/releases/[id]/route.go`, `app/api/releases/suggest/route.go` and `app/api/health/route.go`.

   *Alternative:* logic inside the route packages. Rejected because it can't be tested with `go test` and ties the code to an experimental feature (source spec §9 risk).

2. **Title-level data model.** Migration 001 creates:
   - `titles(id, title_key UNIQUE, name, name_norm, type, season, synopsis, cast_json, poster_url, backdrop_url, trailer_url, popularity REAL, metadata_source, created_at, updated_at)`. Genres and languages live in the `title_genres` and `title_languages` side tables (decision 4). The column is `cast_json` because `CAST` is an SQL keyword;
   - `releases(id, title_id REFERENCES titles ON DELETE CASCADE, platform, release_at TEXT /* RFC3339 UTC, null when tba */, date_precision, status, source /* winning source */, updated_at, UNIQUE(title_id, platform))`. This is the catalog view the API reads: one row per title and platform.
   - `release_sources(id, release_id REFERENCES releases ON DELETE CASCADE, source CHECK(tmdb|watchmode|ours|seed), external_id, platform, release_at, date_precision, first_seen_at, last_seen_at, stale, UNIQUE(source, external_id, platform))`. It holds each source's own record, merged by the sync change.
   - `titles.metadata_source CHECK(tmdb|watchmode|ours|seed)`.
   - `meta(key PRIMARY KEY, value)`, which holds `data_version` and `last_sync_at`.

   Splitting releases from their source records lets three sources (TMDB, Watchmode, ours) describe the same release without duplicating it in the UI, while keeping per-source provenance. The fictional dev/test seed uses source `seed`.

   `title_key` is stable across sources: `tmdb:movie:<id>`, `tmdb:tv:<id>:s<n>`, `ours:<slug>` or `seed:<slug>`. Watchlist and reminders (a later change) reference `titles.id`. This fills a gap in the source spec: a flat `releases` table can't group the same title across platforms without duplicate reminders.
   - Month precision stores the first day of the month at 00:00 IST.
   - Sorting uses `sort_key`, a STORED generated column: `release_at` for day precision, the last second of that IST month for month precision, and `9999-12-31T23:59:59Z` for TBA. It is indexed in `releases(status, sort_key, title_id)` and `releases(platform, status, sort_key, title_id)`. As a generated column, no writer can get it wrong.
   - A CHECK keeps `release_at` NULL exactly when the precision is `tba`.

3. **Two connection pools, opened once per process.**
   - `db.Reader()` opens `file:<path>?mode=ro`, `query_only=ON`, `max(4, GOMAXPROCS)` connections.
   - `db.Writer()` is `MaxOpenConns=1`, `_txlock=immediate`.
   - Both are lazily initialised with `sync.Once`, because production shares one process across routes.
   - The writer runs migrations before the reader opens, so a fresh volume works.
   - `DATABASE_PATH` (default `data/releases.db`) chooses the file. Its directory must already exist: the repo ships `data/.gitkeep`, and the Docker image creates `/app/data`. `Open` performs no filesystem operations on the env-supplied path, because gosec's taint analysis (G703) flags them. A missing directory surfaces as a clear open error. This was changed during apply from "created if missing", to avoid suppressing a security lint rule.

   *Alternative:* a single pool. Rejected because source spec §6 requires read endpoints to use a read-only connection.

4. **SQLite performance settings.**
   - `journal_mode=WAL`, `synchronous=NORMAL`, `busy_timeout=5000`, `cache_size=-65536` (64 MB), `mmap_size=268435456`, `temp_store=MEMORY`, `foreign_keys=ON`.
   - Statements are prepared once per connection and reused.
   - `PRAGMA optimize` runs after migrations and after each sync.
   - Covering indexes: `releases(platform, status, sort_key, title_id)`, `releases(title_id)`, `releases(release_at) WHERE date_precision='day'`.

   Facet filters on JSON arrays (genres, languages) use small side tables, `title_genres(title_id, genre)` and `title_languages(title_id, lang)`, with indexes. *Alternative:* `json_each` scans, rejected because they are slower at 10k rows and above.

5. **Search: FTS5 trigram.** An external-content virtual table, `titles_fts(name_norm) USING fts5(tokenize='trigram')`, is kept in sync by triggers.
   - For `q` of 3 or more chars, user input is wrapped as one quoted phrase with inner `"` doubled (source spec §6), which gives literal substring matching.
   - Trigrams need at least 3 characters, so a 2-char `q` uses a contains match, `instr(name_norm, ?) > 0`. That scans `titles`, which takes about a millisecond at 10k rows and is covered by the performance guard. It keeps the spec's "titles containing the text" rule for every query length. (Changed during apply from the earlier prefix-only fallback, which contradicted the spec.)
   - `name_norm` is the name lowercased, NFKC-normalised and diacritics-folded.
   - Ranking is `bm25` and then popularity.

   *Alternative:* `LIKE '%x%'`. Rejected because it is a full scan per keystroke for suggestions. The source spec allows FTS5 "if search feels slow", and instant suggestions make that case from Day 1.

6. **Status derivation at read time.** The stored status is `upcoming` or `stale`. `released` is computed when a `day`-precision `release_at` is before the start of today in IST. Reads stay correct between daily syncs without writing on the read path.

7. **IST date window.** `from`/`to` become UTC bounds `[from 00:00 IST, to+1 00:00 IST)` and apply only to `day` precision. The maximum is 62 days, so one month view always fits. This fills the source spec's missing `from`/`to` params.

8. **Strict query parsing.** Unknown params and duplicated single-value params return `400`. Allow-lists live in `internal/releases/facets.go`:
   - platforms: netflix, prime-video, jiohotstar, sonyliv, zee5, aha, sunnxt, apple-tv, mx-player, hoichoi, others;
   - types: movie, series;
   - languages: ISO 639-1;
   - a fixed genre slug list.

9. **HTTP caching.**
   - `data_version` is an integer in `meta`, bumped in the same transaction as any catalog write (sync, overrides).
   - `ETag = W/"<data_version>-<hash(normalised query)>"`. Handlers check `If-None-Match` before querying, so a 304 costs one indexed read of `meta`.
   - `Cache-Control: public, max-age=60, stale-while-revalidate=600` on successful catalog reads; `no-store` everywhere else.
   - JSON is encoded with a pooled buffer. Pagination is capped at 50, so payloads stay well under 64 KB.

10. **Rate limiting.** An in-memory token bucket keyed by client IP in `internal/httpx`. It is safe because production runs one Go process. Under `next dev`, each route gets its own bucket, which is acceptable for development.
    - The client IP is the request's remote address. `X-Forwarded-For` is honoured only when `TRUSTED_PROXIES` lists the peer; it is empty locally. When honoured, it is walked right to left, skipping trusted hops.
    - **Found during apply (Next.js 16.5.1):** the Go process always sees Next itself (`127.0.0.1`) as the peer, and Next sets `X-Forwarded-For` only when the client didn't send one (`base-server.js`: `??=`), so a client-sent value passes through unchanged. Consequences:
      - **Default (`TRUSTED_PROXIES` empty):** nothing can be spoofed, but every request shares one bucket keyed `127.0.0.1`, so the limit acts as a global limit. That is acceptable for single-user local use.
      - **`TRUSTED_PROXIES=127.0.0.1`:** per-client buckets, but a client can spoof the header to dodge its limit.
      - **Before going public:** put a reverse proxy in front that overwrites (not appends) `X-Forwarded-For`, and list Next plus that proxy in `TRUSTED_PROXIES`.
      - The specs' "other IPs are unaffected" scenario holds at the unit level and behind such a proxy. Choosing between the two local options is pending the user's decision.
    - Limits: list/detail 60/min with burst 30; suggest 120/min with burst 20.
    - Buckets expire after 10 minutes idle.

11. **Limits.** `http.MaxBytesReader` at 16 KB, a 2 KB query-length check, `context.WithTimeout(r.Context(), 5s)` on DB calls, and `const MaxDuration = 10` in each `route.go`.
    - **Found during apply:** when the Go handler answers `413` without reading the body, Go closes the connection, and Next.js (still forwarding the body) fails with `EPIPE` and returns its own `500`. The handler therefore discards up to 10 MB of an oversized body (Next's default `proxyClientMaxBodySize`) before replying, so clients get the specified `413`. Bodies above 10 MB are cut off by Next itself.
    - Bracketed dynamic-route folders such as `app/api/releases/[id]` aren't valid Go import paths. `npm run vet:go` and `npm run lint:go` check every valid package, and `next build` compiles the bracketed folders. **Found during apply:** passing `./app/...` straight to golangci-lint makes it exit non-zero on the `[id]` type-check error and stops gosec early, hiding findings. CI therefore installs golangci-lint and runs `npm run lint:go`.
    - **Decision (apply, gosec G202):** the catalog queries in `internal/releases/query.go` build SQL by joining fixed fragments (filter conditions, `ASC`/`DESC`, allow-listed `ORDER BY` clauses and `?` placeholder lists). That's unavoidable with variable-length `IN (?,...)` lists and per-request filter combinations. Every request value is a bound parameter, which meets the `api-request-safety` parameterization rule. These six statements carry a line-level `#nosec G202` with that justification, and G202 stays enabled everywhere else. *Alternative:* one constant query per sort with optional `json_each(?)` predicates. Rejected because optional predicates tend to defeat SQLite's index selection and put the read-latency budget at risk.

12. **Seed.** `internal/db/seed.json` (go:embed) holds 25 titles with 35 releases across every platform, type, precision and a few seasons, with dates relative to "today". It loads only when `SEED_DEV_DATA=1` and the catalog is empty, and its rows carry source `seed`. This resolves the source spec's tension between "seed 20 to 30 rows" (§4) and "seed data only for tests" (§1). It is separate from the real curated dataset (`ours`) that the sync change ships. The seed is fictional and never loads outside development and tests.

13. **Test layers.**
    - **Unit tests** in `internal/...` run against a temp SQLite file.
    - **Property-based tests** use `pgregory.net/rapid` for:
      - query parsing: any input yields allow-listed values or `400`, and never panics;
      - IST window math: bounds span whole IST days;
      - FTS phrase escaping: any generated name is found by any 3+ char substring of it, and no input causes an FTS syntax error;
      - sort keys: day < month < tba within a month;
      - URL sanitising;
      - the token bucket: it never exceeds capacity plus refill.
    - **Performance guard:** `internal/releases/perf_test.go` generates 10k titles and 20k releases, runs 500 mixed list/search/suggest queries, and fails if p95 is over budget. It runs in CI with a fixed seed. The budgets have 2x headroom for CI runners and are measured, not asserted.
    - **End-to-end tests** use Playwright's `request` fixture against `next build && next start`, with `SEED_DEV_DATA=1` and a temp `DATABASE_PATH`. They prove that routing, `PathValue`, env handling, headers and 304s work through the real Next.js Go runtime.
    - Route packages are excluded from Go coverage, and e2e tests cover them instead.

14. **Quality gates and CI (GitHub Actions).** These are set up here, because this change scaffolds the repo.
    - **Location:** workflows live at the repo root in `/.github/`, because GitHub only reads them there. They set `defaults.run.working-directory: ott-upcomings`, and cache keys hash `ott-upcomings/package-lock.json` and `ott-upcomings/go.sum`. Dependabot uses `directory: /ott-upcomings` for npm and gomod, and `/` for github-actions.
    - `ci.yml` jobs, which run on push and pull request with npm and Go caches:
      - `lint`: ESLint (typescript-eslint strict, jsx-a11y), Prettier `--check`, `tsc --noEmit`, gofmt, `go vet`, and golangci-lint with staticcheck, errcheck, gosec and revive;
      - `unit`: Vitest with v8 coverage and 80% thresholds, plus `go test -race -coverprofile` with an 80% gate on `internal/...`;
      - `perf`: the Go performance guard;
      - `e2e`: Playwright, uploading the report and traces on failure.
    - `security.yml`: `npm audit --audit-level=high`, `govulncheck ./...`, CodeQL (`javascript-typescript`, `go`), gitleaks and `actions/dependency-review-action`. It also runs weekly.
      - **Found during apply:** CodeQL doesn't support `build-mode: none` for Go, and `autobuild` runs `go build ./...`, which stops at the `[id]` folder. The Go analysis therefore uses `build-mode: manual` and builds the same valid-package list as `vet:go`. JavaScript/TypeScript keeps `none`.
    - `dependabot.yml` covers npm, gomod and github-actions. Actions are pinned by SHA.
    - Lighthouse CI and Trivy are added by the web UI and Docker changes.
    - *Alternative:* SonarCloud. Rejected because it is an extra external account, and native thresholds plus golangci-lint cover the same ground.

## Risks / Trade-offs

- [Go routes are experimental] → Pin `next` to exactly `16.5.1` and keep handlers to a few lines each.
- [`modernc.org/sqlite` FTS5 trigram support] → Task 4.2 verifies `tokenize='trigram'` works under CGO-disabled builds. If it fails, fall back to an indexed n-gram side table built in Go; the spec is unchanged.
- [In-memory rate limits reset on restart and are per-route in `next dev`] → Acceptable for a single local process; documented.
- [A 60 s public cache can show data up to a minute old after a sync] → Acceptable for daily data, and `stale-while-revalidate` keeps it fast.
- [The performance budget is flaky on shared CI runners] → Use a fixed seed, warm-up queries, 2x headroom and p95 rather than the max; on failure, rerun once before failing.
- [Go coverage counts only `internal/...`] → Keep route files tiny; Playwright covers them.
- [The Watchmode free plan has no release-dates endpoint (verified on the pricing page, 2026-12-09)] → The sync change combines TMDB, Watchmode's free endpoints and our curated dataset, and this schema stores per-source records for that. Task 8.1 records how well TMDB covers Indian platforms.

## Migration Plan

Greenfield. Migrations are forward-only and run at writer start-up. Rollback means restoring the previous build and the database file (or a backup made with `sqlite3 .backup`).

## Open Questions

- The final platform slug list beyond the named platforms. It can be extended through data without changing the specs.
