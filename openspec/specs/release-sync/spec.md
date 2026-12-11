# release-sync Specification

## Purpose

Keeps the catalog current by importing upcoming India OTT releases from three sources: TMDB, Watchmode's free plan, and our own curated dataset. The import is idempotent, failure-safe and protected, and catches up after the machine was offline.

## Requirements

### Requirement: Protected sync trigger
The system SHALL expose `POST /api/admin/sync`, which requires `Authorization: Bearer <SYNC_TOKEN>`, compared in constant time. If `SYNC_TOKEN` is unset or shorter than 32 characters, the endpoint SHALL be disabled.

#### Scenario: Valid token
- **WHEN** the scheduler calls `POST /api/admin/sync` with the correct bearer token and no run is in progress
- **THEN** a sync runs, and the response is `200` with a summary containing the run id, status, rows inserted/updated/staled and duration

#### Scenario: Missing or wrong token
- **WHEN** a request has no bearer token or a wrong one
- **THEN** the response is `401` with error code `unauthorized`, and no sync starts

#### Scenario: Token not configured
- **WHEN** `SYNC_TOKEN` is unset or too short
- **THEN** every call returns `503` with error code `sync_disabled`

### Requirement: One run at a time
At most one sync SHALL run at any time. Restarts SHALL NOT break this: the lock is stored in the database and expires after 10 minutes, so a crashed run can't block syncing forever.

#### Scenario: Concurrent trigger
- **WHEN** a second sync is requested while one is running
- **THEN** the response is `409` with error code `sync_running`, and the running sync is unaffected

#### Scenario: Crashed run
- **WHEN** a previous run died while holding the lock more than 10 minutes ago
- **THEN** the next trigger takes over the lock and runs, and the dead run is recorded as `failed`

### Requirement: Trigger rate limit
The sync endpoint SHALL accept at most 5 authenticated calls per rolling hour. Calls beyond that SHALL return `429` with error code `rate_limited` and a `Retry-After` header.

#### Scenario: Sixth call in an hour
- **WHEN** a sixth call arrives within an hour of the first
- **THEN** the response is `429`, and no sync starts

### Requirement: Catch-up mode
The trigger SHALL accept `{"mode":"if_stale"}`. In that mode it runs only when no fresh run finished in the last 20 hours. Otherwise it returns `200` with `{"status":"skipped"}`, without contacting any source. A fresh run is a `success`, or a `partial` run with no error from any source or step, such as one where only the Watchmode daily budget ran out. A run in which a source failed SHALL NOT count as fresh.

#### Scenario: Machine was asleep at 02:00
- **WHEN** the hourly scheduler calls with `if_stale` at 09:00, and the last success was 31 hours ago
- **THEN** a full sync runs

#### Scenario: Already fresh
- **WHEN** the scheduler calls with `if_stale` 3 hours after a successful run
- **THEN** the response is `200` with status `skipped`, and no outbound request is made

#### Scenario: Source outage is retried
- **WHEN** the 02:00 run was `partial` because TMDB failed, and the scheduler calls with `if_stale` at 03:00
- **THEN** a full sync runs

#### Scenario: Budget-limited run counts as fresh
- **WHEN** the 02:00 run was `partial` only because the Watchmode budget ran out, and the scheduler calls with `if_stale` at 03:00
- **THEN** the response is `200` with status `skipped`, and no outbound request is made

### Requirement: Sync window and sources
Each run SHALL import releases for India dated from 7 days before today to 90 days after today (IST), from three sources:
- `tmdb`, when its token is configured;
- `watchmode`, when its key is configured;
- `ours`, always.

Each source's platforms SHALL map to catalog platform slugs. Unmapped releases SHALL be skipped and counted per source.

#### Scenario: Several platforms imported
- **WHEN** a sync completes against sources returning Netflix, Prime Video, JioHotstar, SonyLIV and Zee5 releases
- **THEN** the catalog contains releases for each of those platform slugs

#### Scenario: Outside the window
- **WHEN** a source returns a release dated 120 days ahead
- **THEN** it is not imported

#### Scenario: No API keys configured
- **WHEN** neither the TMDB token nor the Watchmode key is set
- **THEN** the sync runs with `ours` only, succeeds, and the run record lists `tmdb` and `watchmode` as `not_configured`

### Requirement: Our curated dataset
The project SHALL ship a curated dataset of real, announced India OTT releases with the application, as the `ours` source. Each entry SHALL carry a public reference URL for its announcement. A curator MAY add a local overrides file on the data volume, which extends the shipped dataset and replaces matching entries (same title and platform). The `ours` source SHALL work with no network access and no API keys.

#### Scenario: Fresh install without keys
- **WHEN** the app starts for the first time on an empty database with no API keys
- **THEN** the first sync loads the shipped curated dataset, and the catalog is not empty

#### Scenario: Local override replaces a shipped entry
- **WHEN** the shipped dataset lists a title on Zee5 for "January 2027", and the local overrides file lists it on Zee5 for 9 Jan 2027
- **THEN** the release has 9 Jan 2027 with day precision

#### Scenario: Entry without a reference
- **WHEN** a shipped or local entry has no `reference_url`, or a non-https one
- **THEN** that entry is skipped and reported in the run record

### Requirement: Watchmode free-plan usage
The Watchmode adapter SHALL use only endpoints the configured plan allows, and SHALL keep within a daily credit budget (default 80, configurable), persisted across runs. If the budget runs out mid-run, it SHALL stop calling Watchmode, report source status `budget_exhausted` and mark its batch incomplete, so nothing is marked stale. Data from it SHALL be refreshed or deleted within 30 days.

#### Scenario: Budget exhausted
- **WHEN** the adapter has used 80 credits today and more lookups are pending
- **THEN** no further Watchmode request is made today, the source status is `budget_exhausted`, and the run is recorded as `partial`

#### Scenario: Endpoint not in plan
- **WHEN** Watchmode rejects an endpoint because of the plan
- **THEN** the adapter stops using that endpoint for the run, records `plan_unsupported`, and the other sources still apply

### Requirement: Source provenance
Every release SHALL record which source supplied it (`tmdb`, `watchmode` or `ours`). A title SHALL record which source supplied its metadata. The catalog API SHALL expose both, so users can see where data came from.

#### Scenario: Merged title
- **WHEN** TMDB supplies a title's metadata and Netflix release, and our dataset adds its Zee5 release
- **THEN** the title shows metadata source `tmdb`, and its releases show `tmdb` and `ours` respectively

### Requirement: Idempotent upsert
Titles SHALL be keyed by `title_key`, source records by `(source, external_id, platform)`, and catalog releases by `(title, platform)`. Running the same sync twice with the same source data SHALL leave the catalog unchanged and SHALL NOT bump `data_version`.

#### Scenario: Rerun with identical data
- **WHEN** two consecutive syncs receive identical source responses
- **THEN** the second run inserts and updates 0 rows, and `data_version` is unchanged

#### Scenario: Same title on two platforms
- **WHEN** TMDB reports a title on Netflix and our dataset adds it on Prime Video
- **THEN** the catalog has one title with two releases

#### Scenario: Same release from two sources
- **WHEN** TMDB and Watchmode both report the same title on Netflix
- **THEN** the title shows a single Netflix release, chosen by source precedence

### Requirement: Source precedence
When sources disagree about the same title and platform, the release date and precision SHALL come from `ours` first, then `tmdb`, then `watchmode`. Title metadata (synopsis, cast, images, trailer) SHALL come from `tmdb` first, then `watchmode`, then `ours`. Entries that fail validation SHALL be skipped and reported in the run record, without failing the run.

#### Scenario: Our data corrects a date
- **WHEN** TMDB says a release is "December 2026" and our dataset gives 19 Dec 2026 with day precision
- **THEN** the release has our date and precision

#### Scenario: Malformed curated entry
- **WHEN** one curated entry has an unknown platform slug
- **THEN** that entry is skipped, the others are applied, and the run's `error` field lists the skipped entry

### Requirement: Metadata enrichment
Titles that are new, or whose metadata is more than 7 days old, SHALL be enriched from TMDB with synopsis, cast (top 10), poster, backdrop, trailer URL and popularity. Other titles SHALL NOT be re-fetched.

#### Scenario: Existing fresh title
- **WHEN** a title was enriched 2 days ago and appears again
- **THEN** no TMDB detail request is made for it

### Requirement: Stale and released lifecycle
- A source record missing from a source that was fetched completely in this run SHALL be marked stale. A release SHALL be marked `stale` only when all of its source records are stale. Neither is deleted.
- A release that reappears SHALL return to `upcoming`.
- If a source failed or was only partly fetched, none of its releases SHALL be marked stale in that run.
- Watchmode-sourced releases not refreshed for 30 days SHALL be deleted, as its free-plan terms require.

#### Scenario: Title vanishes from TMDB
- **WHEN** a release imported yesterday is absent from today's complete TMDB fetch
- **THEN** it is marked `stale` and stays in the database

#### Scenario: Source fetch fails midway
- **WHEN** TMDB times out after half its pages
- **THEN** no TMDB releases are marked stale in that run

### Requirement: Date changes are recorded
When a sync changes a release's date or precision, the system SHALL record the old and new values, with a timestamp, in a change log that downstream features can read.

#### Scenario: Release postponed
- **WHEN** a release moves from 12 Dec to 26 Dec 2026
- **THEN** a change record holds both dates, and the release shows 26 Dec

### Requirement: Failure safety and run history
Every run SHALL be recorded with `started_at`, `finished_at`, `status` (`success`, `partial`, `failed`, `skipped`), row counts and a sanitised error. Writes SHALL be applied in one transaction per batch. A failed batch SHALL leave the previous data intact.

#### Scenario: API outage
- **WHEN** TMDB and Watchmode return errors for every request
- **THEN** the run is recorded as `partial`, our dataset is still applied, and no TMDB or Watchmode data is changed or marked stale

#### Scenario: Total failure
- **WHEN** every source fails, including an unreadable curated dataset
- **THEN** the run is recorded as `failed`, the catalog is unchanged, and `last_updated` still shows the previous success

#### Scenario: Error text is sanitised
- **WHEN** a run fails
- **THEN** the stored error and the response contain no API keys, tokens or full request URLs with credentials

### Requirement: Freshness signal
A successful or partial run that changes data SHALL bump the catalog `data_version`. Any successful or partial run SHALL update `last_sync_at`, which the catalog reports as `last_updated`.

#### Scenario: Last updated after a sync
- **WHEN** a sync succeeds at 02:03 IST
- **THEN** `GET /api/releases` reports `last_updated` as that time

### Requirement: Restricted outbound calls
Sync network calls SHALL meet all of these rules:
- go only to `api.themoviedb.org` and, when configured, `api.watchmode.com` over HTTPS;
- refuse redirects to any other host;
- use a 10-second per-request timeout and a 4-minute total run budget;
- cap response bodies at 5 MB;
- send credentials only in request headers.

#### Scenario: Redirect to another host
- **WHEN** a source responds with a redirect to `https://evil.example`
- **THEN** the request fails, and no request reaches `evil.example`

#### Scenario: Credentials never in URLs
- **WHEN** any outbound request is made
- **THEN** its URL contains no API key or token

### Requirement: An empty Watchmode source list is a partial fetch
A Watchmode run whose source list is empty, or maps to no catalog platform, SHALL count as only partly fetched, so none of its releases are marked stale in that run.

#### Scenario: Watchmode returns no usable sources
- **WHEN** Watchmode's source list comes back empty, or none of its sources maps to a catalog platform
- **THEN** the Watchmode batch is incomplete, and no Watchmode releases are marked stale in that run
