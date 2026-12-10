# Design

## Context

`add-releases-catalog-api` provides the pieces this change builds on:
- the `titles`/`releases`/`release_sources` schema: titles keyed by `title_key`, releases by `(title_id, platform)`, and source records by `(source, external_id, platform)`;
- the single writer connection and the `data_version` / `last_sync_at` meta keys;
- `internal/httpx`.

Facts about the sources, checked 2026-12-09:
- **Watchmode's free plan:** 2,500 credits a month and non-commercial use with attribution. Cached data must be refreshed within 30 days, and streaming sources are limited to 3 countries. Its `/releases` (release dates) endpoint is paid-only, but search, title details, title sources and list-titles are available.
- The user has free TMDB and Watchmode keys (2026-12-09), and wants three sources in the catalog: TMDB, Watchmode, and our own curated data.
- **TMDB watch providers:** these list *current* availability, supplied by JustWatch, so they are thin for unreleased titles. Showing them requires JustWatch attribution.

The app runs locally, often on a laptop that sleeps, under `next dev` (one process per route) or `next start` (one shared Go process). Requirements are in `specs/release-sync`.

## Goals / Non-Goals

**Goals:**
- Use a source-adapter architecture with three sources:
  - `tmdb`: primary for discovery and metadata;
  - `watchmode`: free-plan discovery plus platform resolution, within a credit budget;
  - `ours`: a curated, shipped dataset plus local overrides, authoritative for dates and platforms.
- Keep each source's record separately, so every release can show where its data came from.
- Keep syncs cheap: a full run normally makes fewer than 300 TMDB requests and finishes in under 60 s.
- Make it correct under sleep, restarts and partial failures.

**Non-Goals:**
- Showing attribution in the UI (the web UI change), sending reminders (the reminders change) and the container scheduler (the Docker change).
- Scraping OTT websites. Rejected for terms-of-service and fragility reasons.

## Decisions

1. **Packages.**
   - `internal/sources` defines `type Source interface { Name() string; Fetch(ctx, window) (Batch, error) }`, where `Batch` holds normalised `TitleRecord` and `ReleaseRecord` values and a `Complete bool` flag.
   - The implementations are `internal/sources/tmdb`, `internal/sources/watchmode` and `internal/sources/ours` (the shipped dataset plus local overrides).
   - `internal/sync` orchestrates the run: lock, fetch, merge, upsert, lifecycle, enrichment and run record.
   - `internal/outbound` is the restricted HTTP client.
   - `app/api/admin/sync/route.go` handles only auth, rate limiting and calling `sync.Run`.

2. **The TMDB strategy for India.** Queries cover the window [today−7, today+90] in IST:
   - **Movies:** `/3/discover/movie?region=IN&with_release_type=4|6&release_date.gte&release_date.lte&sort_by=popularity.desc`, paged up to 10 pages. For each candidate, `/3/movie/{id}/release_dates` gives the IN digital date.
     - The platform comes from the release-date `note` (for example "Netflix"), matched with a synonym table.
     - If there's no note, it comes from IN watch providers (`flatrate`) once they exist.
     - If neither gives a platform, the candidate goes to the Watchmode platform-resolution queue (decision 5). If it is still unresolved, it is counted as `unmapped`, and our dataset can supply it.
   - **Series:** `/3/discover/tv?with_networks=<Indian OTT network ids>&air_date.gte&air_date.lte`. Then `/3/tv/{id}` finds seasons with an `air_date` in the window. Each season becomes a title, `tmdb:tv:<id>:s<n>`.
   - **Platform mapping:** network ids and provider ids for each slug live in `internal/sources/tmdb/platforms.go`. They are resolved once, in task 2.1, from `/3/watch/providers/movie?watch_region=IN` and a network lookup, and pinned in code with a test.
   - **Precision:** a date with only a month known in the note or override is `month`. Missing dates are `tba` and come only from overrides.
   - **Auth:** `Authorization: Bearer <TMDB_READ_TOKEN>` (the v4 read token), never the `api_key` query param, so keys never appear in URLs or logs.
   - **Load:** a client-side limiter at 20 req/s with 4 concurrent requests, well under TMDB's limits.

3. **Enrichment.** `/3/movie/{id}?append_to_response=credits,videos` (or the TV equivalent) is fetched only when `metadata_refreshed_at` is null or more than 7 days old. Stored values:
   - poster and backdrop as `https://image.tmdb.org/t/p/w500/...` and `/w1280/...`, a host the catalog allow-lists;
   - the first official YouTube trailer as `https://www.youtube.com/watch?v=...`, also allow-listed, and opened in a new tab by the UI;
   - the top 10 cast names, popularity and the synopsis as plain text.

   This caps steady-state enrichment at the number of new titles per day.

4. **Our source (`ours`): two layers.**
   - **Layer 1, the shipped dataset:** `internal/sources/ours/dataset.json`, committed to the repo and compiled in with `go:embed`.
     - It is always present, even in the Docker image, because runtime file reads aren't traced into Go-route builds.
     - It needs no network access or keys.
     - It holds real, announced India OTT releases, each with a `reference_url` (the official announcement, trailer or platform press page) and a `curated_at` date.
     - Maintainers update it through pull requests. CI validates it (task 2.5).
   - **Layer 2, local overrides:** `OVERRIDES_PATH`, default `data/overrides.json`, read from disk at runtime. A curator can edit it without rebuilding. Its entries replace layer-1 entries with the same (title, platform), and add new ones. A missing file means no overrides.
   - **Schema (both layers):** an array of `{title_key?, tmdb_id?, tmdb_type?, season?, name, type, platform, release_date ("YYYY-MM-DD" | "YYYY-MM" | null), languages[], genres[], reference_url (https), synopsis?, note?}`, validated in Go. `release_date` sets the precision. When `tmdb_id` is given, the title links to the TMDB title (shared `title_key`) and gets TMDB metadata. Otherwise the title is `ours:<slug>`, with our own synopsis and no poster, so the UI fallback art shows.
   - **Size cap:** 1 MB per layer.
   - **Reference-link hosts (decided during apply):** the shared host allow-list lives in `internal/linkhosts/link-hosts.json`, not `config/link-hosts.json` as `add-tracker-web-ui` design decision 10 assumed.
     - Go's `go:embed` can't reach a parent directory, so a file under `config/` can't be embedded by `internal/sources/ours`.
     - Code outside `internal/` and `app/` is also skipped by the Go gates (`scripts/go-packages.sh`).
     - The web UI imports the same JSON file from its new path, so there is still exactly one list. `add-tracker-web-ui` must update its path reference when it's applied.
   - **Validation details (apply):**
     - Unknown fields are rejected.
     - Titles without a TMDB id get `ours:<slug>`, with `-s<n>` for seasons. A non-Latin name needs an explicit `title_key`.
     - `curated_at` is optional per entry, but the shipped dataset's CI test requires it.
     - An unreadable overrides file applies layer 1 only and marks the batch incomplete, so override-backed releases aren't marked stale by a typo.
     - Entries outside the window are dropped silently, while TBA entries are always kept.
   - **Separate from test fixtures:** the fictional seed from the catalog change (`SEED_DEV_DATA`) is test and demo data only. It is never mixed into `ours`, so real users never see invented titles.

5. **Watchmode adapter (free plan).** Enabled when `WATCHMODE_API_KEY` is set. It uses the `X-API-Key` header and `regions=IN` only, so one of the free plan's three countries.
   - **Source map:** `/v1/sources/?regions=IN` is cached for 7 days in `meta`. It maps Watchmode `source_id` values to our platform slugs (Netflix, Prime Video, Hotstar/JioHotstar, Sony LIV, Zee5, Sun Nxt, ...).
   - **Discovery:** `/v1/list-titles/?source_ids=<IN OTT ids>&regions=IN&release_date_start=<today-7>&release_date_end=<today+90>&sort_by=release_date_asc` returns titles on those services with an original release date in the window, which fits streaming originals. It costs 1 credit per page of up to 250 titles, with at most 5 pages.
     - Each hit becomes a `watchmode` source record, with `day` precision when the release date is set.
     - Its `tmdb_id` links it to the TMDB title where one exists.
   - **Platform resolution:** for TMDB candidates still missing a platform, `/v1/title/{movie|tv}-{tmdb_id}/sources/?regions=IN` is called (1 credit each). The `sub` or `free` sources found become `watchmode` source records carrying TMDB's date.
   - **Credit budget:** each run checks `watchmode_credits(day, used)` in the DB (default 80 a day, `WATCHMODE_DAILY_CREDITS`), and each request reserves a credit before it is sent. Once the budget is spent, the batch is marked incomplete. 80 × 30 = 2,400 credits a month, under the 2,500 allowance.
   - **Plan limits:** an endpoint rejected by the plan (`401`/`403` with a plan message) is skipped for the run and recorded as `plan_unsupported`. `/v1/releases/` is never called unless `WATCHMODE_PAID=1`.
   - **Freshness:** source records not refreshed within 30 days are deleted, as the free-plan terms require (decision 7). Task 2.6 verifies list-titles on the user's free key before relying on it.
   - **Changed during apply (task 2.6):**
     - **Discovery runs one list-titles query per platform,** with that platform's sub/free source ids and at most 2 pages each, instead of one combined query of up to 5 pages. A combined query doesn't say which of the services a hit is on, and finding out would cost a title-sources credit per hit. With about 10 mapped platforms, discovery costs about 10 credits a day, well within the budget.
     - **List-titles hits carry no release date.** A hit TMDB already dated (`Input.Known`) uses TMDB's date at no cost. Otherwise one `/v1/title/{id}/details/` lookup (1 credit) supplies the date and Watchmode metadata, capped at 40 lookups per run. Hits beyond the cap make the batch incomplete.
     - **Title keys:** a hit with a TMDB id links to `tmdb:movie:<id>`, or to `tmdb:tv:<id>:s1`, because list-titles filters a series by its first release. Hits without one get `wm:<id>`.
     - **Plan rejection** is recognised as `401`/`402`/`403` with "plan" in the body. A `401` without it means a bad key and fails the source.
     - **Stopping:** a `429` stops Watchmode for the run, and the batch is incomplete.
     - **The source list** is cached in `meta` under `watchmode_sources` for 7 days.
     - **Checked on the real free key (task 2.7):**
       - `404` from title-sources or details means "Watchmode doesn't know this title" (common for new TMDB ids). It is treated as no data, not a failure. Before this fix, a run was marked incomplete every day.
       - `200 []` means a known title with no sources yet.
       - Source names containing "(Via ..." or "Channel" are resellers inside another service and are not mapped; otherwise "Discovery+ (Via Amazon Prime)" would count as Prime Video. `AppleTV+` (no space) is a synonym for `apple-tv`.
       - Every reason a batch becomes incomplete is reported in the run record's `skipped` list, aggregated by endpoint and cause.
     - **Credits** are reserved atomically with `INSERT ... ON CONFLICT DO UPDATE ... WHERE used < budget RETURNING`, so concurrent runs can't overspend.

6. **Merge, provenance and upsert.**
   - **Storage:** each source's data is stored as `release_sources(id, release_id, source, external_id, platform, release_at, date_precision, first_seen_at, last_seen_at, stale, UNIQUE(source, external_id, platform))`, which comes from catalog migration 001.
   - **Catalog view:** `releases` holds one row per `(title_id, platform)`. Its date and precision come from the highest-precedence non-stale source record: `ours`, then `tmdb`, then `watchmode`. Its `source` column names that winner.
   - **Metadata:** `titles.metadata_source` records which source supplied the metadata: `tmdb`, then `watchmode` (title details only when no TMDB id), then `ours`.
   - **Title matching:** by `title_key`. Watchmode and our records link through `tmdb_id` when present, so the same film from all three sources is one title.
   - **Upsert:** source records are upserted in batches of 200 per `BEGIN IMMEDIATE` transaction, using `INSERT ... ON CONFLICT DO UPDATE ... WHERE <any column differs>`. Affected `releases` rows are then recomputed in the same transaction, which keeps reruns idempotent.
   - `data_version` is bumped once, at the end, only if any `releases` or `titles` row changed.
   - **Changed during apply:**
     - **Package name:** the orchestrator lives in `internal/catalogsync`, not `internal/sync`, so it doesn't shadow the standard `sync` package that its heartbeat needs.
     - **Version bumps:** `data_version` is bumped inside each write transaction that changed something, instead of once at the end. If a later transaction fails, the committed changes still invalidate ETags. A rerun with identical data still bumps nothing.
     - **What counts as a change:** new or changed per-source records count too (`source_changes`), because they change the detail endpoint's contributing sources. A refreshed `last_seen_at` alone doesn't count.
     - **Earlier titles:** a release whose title wasn't in this run's batches is linked to the stored title; it is skipped only when the title doesn't exist at all.

7. **Lifecycle.**
   - After all batches, for each source with `Complete=true`: `UPDATE release_sources SET stale=1 WHERE source=? AND last_seen_at < run_start AND release in window`.
   - A `releases` row becomes `stale` only when all of its source records are stale, and goes back to `upcoming` when any of them reappears.
   - Watchmode source records whose `last_seen_at` is more than 30 days old are deleted, and their releases are recomputed.
   - `released` is derived at read time (catalog design 6).

8. **Date-change log.** Migration 002 adds `release_changes(id, release_id, old_release_at, old_precision, new_release_at, new_precision, changed_at, processed_at NULL)`. It is written by an `AFTER UPDATE OF release_at, date_precision` trigger, so it can't be forgotten in Go code. The reminders change consumes it and sets `processed_at`.

9. **Lock and catch-up.**
   - The lock is a row in `sync_lock(id=1, run_id, expires_at)`, claimed with `UPDATE ... WHERE expires_at < now` in a write transaction, and refreshed every minute while a run is active. This works across `next dev` per-route processes and restarts, unlike a Go mutex.
   - `if_stale` checks for the latest `success`/`partial` run with `finished_at > now−20h`. Twenty hours rather than 24 tolerates scheduler drift.
   - A local machine needs only an **hourly** caller to approximate "daily at 02:00 IST when awake".

10. **Trigger rate limit.** "5 per hour" is counted from `sync_runs` rows plus rejected-call counters in the DB (`sync_calls(at)`), not in memory, so it holds across processes. `skipped` calls count too; an hourly scheduler stays well within the limit.

11. **Execution model.** The run is synchronous, with `const MaxDuration = 300` in `route.go` and a 4-minute context budget. *Alternative:* 202 plus a background goroutine. Rejected because, under `next dev`, route processes can be recycled after a rebuild, and a synchronous call makes results and tests simple.

12. **Restricted outbound client.**
    - `internal/outbound.New(allowedHosts...)` returns an `http.Client` with:
      - `CheckRedirect`, which rejects any redirect to another host;
      - a `DialContext` that resolves the name and refuses private, loopback and link-local IPs;
      - `Timeout: 10s`;
      - `io.LimitReader(5 MB)` on bodies.
    - Base URLs are fixed constants. Tests inject an `httptest` server through an unexported option that the HTTP handler never sets. This prevents SSRF through env misconfiguration.
    - Errors are wrapped with the host and path only, and pass through `redact()`, which strips `Authorization` and any `key=`/`token=` patterns before they reach logs or `sync_runs.error`.

13. **Scheduler entry points.**
    - `scripts/sync.mjs` reads `APP_URL` and `SYNC_TOKEN` from `.env` and POSTs to the endpoint, with `--if-stale` as an option. `npm run sync` and `npm run sync:if-stale` call it.
    - `docs/sync.md` documents a user crontab line (`0 * * * * npm run sync:if-stale`) for local `npm run dev`/`start` use.
    - The Docker change adds a scheduler service.

14. **Testing.**
    - **Fake servers:** `httptest` servers serve recorded TMDB and Watchmode JSON fixtures from `internal/sources/*/testdata`.
    - **Unit tests:** cover mapping, precision, the curated-data validator, both `ours` layers, merge precedence, provenance, the Watchmode credit budget, lifecycle, the lock, `if_stale`, rate counting, the redirect/IP guards and redaction.
    - **Property-based tests:** `rapid`:
      - running a sync twice on any generated batch gives zero changes the second time;
      - for any mix of the three sources, each `releases` row takes its date from the highest-precedence non-stale record, and its `source` names that record;
      - Watchmode credits used per day never exceed the budget for any request sequence;
      - window filtering is correct for any date;
      - `redact()` never leaves a generated token in its output;
      - the lock never grants two holders when claims are interleaved.
    - **E2e harness, as built (apply):**
      - `scripts/e2e-server.mjs` starts four processes from one build: the fakes (`e2e/fakes`, run with `node --experimental-strip-types`), sync app A on the fakes with `NODE_ENV=test`, sync app B with no keys, and the main app, which has no `SYNC_TOKEN` and covers the 503 case.
      - Every key is set explicitly (empty where unused), because `next start` would otherwise read a developer's real keys from `.env`.
      - App A gets an overrides file with a fictional curated title dated relative to today, so `ours` provenance is tested even after the shipped dataset's dates pass.
      - Go route workers inherit Next's environment, so `NODE_ENV=test` reaches them (checked 2026-12-09).
      - The overrides use `outbound.TestOverride`, a client that can reach only loopback addresses.
    - **Playwright e2e:** the production build is started with `TMDB_BASE_URL` pointing at a local fake server. That is allowed only when `NODE_ENV=test` and the host is loopback; otherwise the value is ignored. The tests cover the endpoint (401, 409, 429, skipped, success) and confirm `/api/releases` shows the synced titles and the new `last_updated`.

## Risks / Trade-offs

- [TMDB coverage for JioHotstar, SonyLIV and Zee5 originals may be thin (dates missing, no `note`)] → Watchmode platform resolution and our curated dataset are the designed fallbacks. Catalog task 8.1 measures coverage per platform, and the sync reports `unmapped` counts per source so gaps are visible.
- [Watchmode list-titles may not include titles before they appear on a service] → Task 2.6 checks this on the real free key. If it returns nothing upcoming, the adapter keeps only platform resolution, and the specs are unchanged.
- [Our curated dataset goes stale if nobody maintains it] → Each entry has a `curated_at` date. The run record counts curated entries older than 60 days, and `docs/curation.md` describes a fortnightly review.
- [Curated titles without a TMDB id have no poster] → The UI shows fallback art, and adding `tmdb_id` later links the title automatically.
- [TMDB network/provider ids or Indian platform branding change (for example Hotstar becoming JioHotstar)] → The mapping is pinned in one file with a test, plus a synonym table for notes.
- [A test-only base-URL override could be misused] → It applies only with `NODE_ENV=test` and a loopback host, and the outbound client still refuses non-allow-listed hosts outside tests.
- [A synchronous 300 s request] → Typical runs take under 60 s, and the 4-minute budget plus partial status bound the worst case.
- [The 30-day Watchmode purge conflicts with "never delete"] → It is scoped to Watchmode source records only, as a licensing requirement. TMDB and `ours` records are never deleted, so a release backed by another source survives.
- [Free API terms] → Non-commercial, local use, with attribution shown by the UI change, which this change depends on before any public use.

## Migration Plan

Migration 002 is additive (new tables, a new column and a trigger). The first run on an existing DB imports everything as inserts. Rollback means disabling the scheduler; the data stays valid for the catalog.

## Open Questions

- The exact TMDB network ids for SonyLIV, Zee5 and JioHotstar. They are resolved and pinned in task 2.1, without changing the specs.
