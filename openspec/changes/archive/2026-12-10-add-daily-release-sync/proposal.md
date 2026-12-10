# Proposal

## Why

The tracker is only useful if its release list is current, and hand-maintained data goes stale within days. The catalog must refresh itself daily from sources that cover Indian OTT platforms (Netflix, Prime Video, JioHotstar, SonyLIV, Zee5 and others).

Watchmode was the source spec's primary source, but its free plan excludes the release-dates endpoint (Watchmode pricing page, checked 2026-12-09). The user has free TMDB and Watchmode keys and wants three kinds of data: TMDB, Watchmode, and our own curated data. No single source covers Indian OTT premieres well, so combining all three gives the best coverage at no cost.

The app runs on a laptop that is often off at 02:00, so a fixed daily run alone would miss days.

## What Changes

- Add a protected `POST /api/admin/sync` endpoint that runs one sync:
  - bearer `SYNC_TOKEN`, compared in constant time;
  - one run at a time, using a database lock that survives restarts;
  - at most 5 calls per hour.

  An `if_stale` mode runs only when the last successful sync is more than 20 hours old. That lets a scheduler call it hourly and catch up after the machine was asleep.
- Fetch India releases for the window "7 days ago to 90 days ahead" from **three sources**:
  - **TMDB** (`tmdb`): discovery and metadata. It finds digital releases for region IN and upcoming seasons of series on Indian OTT networks.
  - **Watchmode** (`watchmode`, free plan): discovery of titles on Indian OTT services through list-titles, and the platform for TMDB titles that lack one. It stays within a daily credit budget sized to the 2,500 free monthly credits, and never uses the paid-only `/releases` endpoint.
  - **Ours** (`ours`): a curated dataset of real, announced releases, each with a reference link. It ships with the app, so it works with no keys or network, and a local overrides file can extend or correct it.
- Merge with clear precedence: dates and platforms come from ours, then TMDB, then Watchmode; metadata comes from TMDB, then Watchmode, then ours. Each release keeps one record per source and shows which source it came from.
- Enrich only new titles, or titles not refreshed in 7 days, with TMDB metadata: poster, backdrop, cast, synopsis, trailer and popularity.
- Upsert titles on `title_key` and releases on `(source, external_id, platform)`, so reruns never create duplicates.
- Lifecycle rules:
  - a source record that disappears from a fully fetched source is marked stale, and a release becomes `stale` only when all of its sources are stale;
  - nothing is deleted, except Watchmode records not refreshed within 30 days, as its terms require.
- Record every date change in `release_changes`, which the reminders change reads.
- Record every run in `sync_runs` (`started_at, finished_at, status, rows, error`). Each batch is one transaction, and a failed run keeps the old data.
- On success, bump the catalog `data_version`, which invalidates ETags and UI caches, and set `last_sync_at`.
- Security for outbound calls:
  - they go only to allow-listed API hosts, with timeouts and response-size caps;
  - API keys are sent only in request headers and kept only in the git-ignored `.env`;
  - redirects to other hosts are refused.
- Add a local scheduler: an `npm run sync` script for manual runs, plus an hourly `if_stale` call. The script is documented here; the Docker change wires it in.

## Capabilities

### New Capabilities
- `release-sync`: Scheduled, idempotent import of upcoming India releases from three sources (TMDB, Watchmode free plan, and our curated dataset) into the catalog. Covers source precedence and provenance, the Watchmode credit budget, the protected trigger, catch-up runs, run history, failure safety, lifecycle rules and date-change tracking.

### Modified Capabilities
- None. `release-catalog` already exposes `last_updated`, the `stale` status and the data version; it isn't archived into the main specs yet.

## Impact

- Depends on: `add-releases-catalog-api` (schema, writer connection, `data_version`, `internal/httpx`).
- New code:
  - `internal/sync` (orchestrator, merge with precedence, upsert, lifecycle, lock, run history);
  - `internal/sources/tmdb`, `internal/sources/watchmode`, `internal/sources/ours` (embedded `dataset.json` plus the local overrides reader);
  - `internal/outbound` (allow-listed HTTP client);
  - `app/api/admin/sync/route.go`;
  - migration 002 (`sync_runs`, `sync_calls`, `sync_lock`, `release_changes`, `watchmode_credits`, `metadata_refreshed_at`);
  - `scripts/sync.mjs`;
  - `docs/curation.md`.
- New env vars: `SYNC_TOKEN`, `TMDB_READ_TOKEN`, `WATCHMODE_API_KEY`, `WATCHMODE_DAILY_CREDITS` (default 80), `WATCHMODE_PAID` (default off), `OVERRIDES_PATH` (default `data/overrides.json`).
- Needs from the user:
  - the free TMDB API read access token and the free Watchmode API key they already have, placed in the git-ignored `.env` and never shared in chat or commits;
  - optionally, local overrides for titles they care about.

  With no keys at all, the app still has real data from our shipped dataset. Every test uses local fake servers.
- Outbound network access to `api.themoviedb.org` and `api.watchmode.com` only.
- Credit is shown in the UI for TMDB, JustWatch and Watchmode, as the free plans require (web UI change).
