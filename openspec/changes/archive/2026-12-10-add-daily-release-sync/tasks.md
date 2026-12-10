# Tasks

## 1. Schema and restricted outbound client

- [x] 1.1 Add migration 002: `sync_runs`, `sync_calls`, `sync_lock`, `release_changes` with its `AFTER UPDATE` trigger, `watchmode_credits`, `titles.metadata_refreshed_at`; verify `go test ./internal/db` runs migrations 001-002 twice, `user_version` is 2, and updating a release date writes one change row
- [x] 1.2 Implement `internal/outbound` client (host allow-list, cross-host redirect refusal, private/loopback IP refusal, 10 s timeout, 5 MB body cap) and `redact()`; verify unit tests for each guard and a rapid property test that `redact()` never leaves a generated token or key in its output

## 2. Source adapters

- [x] 2.1 Resolve TMDB IN provider ids and network ids for Netflix, Prime Video, JioHotstar, SonyLIV, Zee5 and other mapped platforms, and pin them with a note-synonym table in `internal/sources/tmdb/platforms.go`; verify a unit test asserts every allow-listed platform slug has at least one mapping
- [x] 2.2 Implement the TMDB adapter (movie discover + IN release dates, TV network discover + seasons, bearer header, 20 req/s limiter, pagination, `Complete` flag) against recorded fixtures; verify unit tests for mapping, precision, window filtering, unmapped counting, and that no request URL contains the token
- [x] 2.3 Implement TMDB enrichment (details, credits, videos; only new or >7-day-old titles; https image and trailer URLs); verify a test that a fresh title triggers zero detail requests
- [x] 2.4 Implement the `ours` adapter: the embedded `dataset.json` (layer 1) plus the runtime `OVERRIDES_PATH` file (layer 2) replacing entries by (title, platform), a 1 MB cap per layer, schema validation including an https `reference_url` whose host is in the shared `config/link-hosts.json` (embedded), precision from date format, `tmdb_id` linking, and per-entry skip reporting; verify unit tests for valid, malformed and missing override files, a layer-2-replaces-layer-1 test, a no-network/no-keys test, and a rapid property test that the validator never panics on arbitrary JSON
- [x] 2.5 Curate the initial `internal/sources/ours/dataset.json`: at least 40 real, announced upcoming titles across Netflix, Prime Video, JioHotstar, SonyLIV and Zee5 (at least 5 each), each with an https `reference_url`, `curated_at` and `tmdb_id` where one exists, and write `docs/curation.md` (schema, sourcing rules, fortnightly review); verify a CI test that validates the file, rejects duplicates, and asserts the per-platform minimums
- [x] 2.6 Implement the Watchmode free-plan adapter (`X-API-Key` header, `regions=IN`, 7-day cached source map, list-titles discovery of at most 5 pages, `tmdb_id` linking, platform resolution for unmapped TMDB candidates, DB-persisted daily credit budget reserved before each request, `plan_unsupported` handling, `/releases` only when `WATCHMODE_PAID=1`); verify fixture tests for discovery, resolution, budget exhaustion and plan rejection, plus a rapid property test that daily credits never exceed the budget
- [x] 2.7 With the user's free Watchmode key in `.env`, run one list-titles call and one title-sources call for region IN and record in `docs/source-coverage.md` whether upcoming titles appear and which IN platforms are mapped; verify the doc states whether discovery stays enabled or the adapter keeps platform resolution only

## 3. Sync orchestration

- [x] 3.1 Implement merge into `release_sources` with per-(title, platform) recomputation of `releases` (date precedence ours > tmdb > watchmode, metadata precedence tmdb > watchmode > ours, `source` and `metadata_source` provenance) and batched idempotent upserts that bump `data_version` only on change; verify unit tests for the precedence and provenance scenarios, and rapid properties that any batch run twice yields zero changes and that every release takes its date from the highest-precedence non-stale record
- [x] 3.2 Implement lifecycle (stale source records only for complete sources, release stale only when all its records are stale, revival on reappearance, 30-day Watchmode record purge with recomputation); verify unit tests for each scenario in the `specs/release-sync` lifecycle requirement, including a release kept alive by `ours` after its Watchmode record is purged
- [x] 3.3 Implement the DB lock with expiry and heartbeat, and `if_stale` evaluation; verify unit tests for takeover after expiry and skip within 20 h, and a rapid property test that interleaved claims never grant two holders
- [x] 3.4 Implement run records (`success`, `partial`, `failed`, `skipped`, per-source status including `not_configured` and `plan_unsupported`, per-source counts, unmapped counts, curated entries older than 60 days, redacted error) and `last_sync_at` updates; verify tests that an API-only outage records `partial` with `ours` applied, that a total failure leaves the catalog and `last_updated` unchanged and records `failed`, and that a no-keys run succeeds with `ours` only

## 4. Endpoint and scheduler entry points

- [x] 4.1 Add `app/api/admin/sync/route.go` (`MaxDuration = 300`) with bearer auth (constant-time, disabled under 32 chars), DB-backed 5-per-hour limit, 409 on lock, `if_stale` body, `no-store`; verify `go vet` and golangci-lint pass
- [x] 4.2 Add `scripts/sync.mjs` with `npm run sync` and `npm run sync:if-stale`, and `docs/sync.md` with `.env` keys, the hourly crontab line, overrides schema and TMDB/JustWatch attribution obligations; verify the script against `next dev` returns a run summary using the fake source
- [x] 4.3 Add `.env.example` entries `SYNC_TOKEN`, `TMDB_READ_TOKEN`, `WATCHMODE_API_KEY`, `WATCHMODE_DAILY_CREDITS`, `WATCHMODE_PAID`, `OVERRIDES_PATH` and a sample `data/overrides.example.json`; verify gitleaks passes and `data/overrides.json` is git-ignored

## 5. End-to-end tests and CI gate

- [x] 5.1 Add local fake TMDB and Watchmode servers for Playwright (`e2e/fakes/tmdb.ts`, `e2e/fakes/watchmode.ts`) and the loopback-only, `NODE_ENV=test`-only base-URL overrides; verify a unit test that the overrides are ignored when `NODE_ENV` is not `test` or the host is not loopback
- [x] 5.2 Add Playwright tests `e2e/api/sync.spec.ts` covering 401, 503 when disabled, success summary with per-source counts, a no-keys run loading `ours` only, rerun with zero changes, 409 during a run, 429 after five calls, `if_stale` skipped, and `/api/releases` showing titles from all three sources with correct provenance, the new `last_updated` and a changed ETag; verify `npx playwright test e2e/api/sync.spec.ts` is green
- [x] 5.3 With the user's real TMDB and Watchmode keys, run `npm run sync` locally and append per-platform and per-source row counts and Watchmode credits used to `docs/source-coverage.md`; verify rows exist for all five named platforms (from any source) and credits used are within the daily budget
- [x] 5.4 Confirm the full CI pipeline is green for this change: lint, unit, perf, e2e and security jobs pass, Go `internal/...` and TypeScript coverage are both at least 80%, and `govulncheck` reports no findings; verify on the pull request checks page
