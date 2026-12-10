# Daily release sync

The sync refreshes the catalog from three sources for the window "7 days ago to 90 days ahead" (IST):

| Source      | What it supplies                                                                                                 | Needs               |
| ----------- | ---------------------------------------------------------------------------------------------------------------- | ------------------- |
| `tmdb`      | Discovery of India digital film releases and OTT series seasons, plus metadata (poster, cast, synopsis, trailer) | `TMDB_READ_TOKEN`   |
| `watchmode` | Titles on Indian OTT services (free plan), and the platform for TMDB titles that lack one                        | `WATCHMODE_API_KEY` |
| `ours`      | Curated, announced releases shipped with the app, plus local overrides                                           | Nothing             |

Dates come from `ours`, then `tmdb`, then `watchmode`; metadata comes from `tmdb`, then `watchmode`, then `ours`. With no keys at all, the sync still loads the curated dataset.

## Setup

Copy `.env.example` to `.env` and set:

| Key                       | Purpose                                                                                                                                        |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| `SYNC_TOKEN`              | Bearer token for `POST /api/admin/sync`, at least 32 characters (`openssl rand -hex 32`). Without it the endpoint answers `503 sync_disabled`. |
| `APP_URL`                 | Where `npm run sync` reaches the app (default `http://localhost:3000`).                                                                        |
| `TMDB_READ_TOKEN`         | Optional. TMDB **API Read Access Token** (v4). It is sent only in the `Authorization` header.                                                  |
| `WATCHMODE_API_KEY`       | Optional. Watchmode key, sent only in the `X-API-Key` header.                                                                                  |
| `WATCHMODE_DAILY_CREDITS` | Watchmode credits per IST day (default 80, which keeps a month under the free plan's 2,500).                                                   |
| `WATCHMODE_PAID`          | `1` only on a paid plan, to use `/v1/releases`.                                                                                                |
| `OVERRIDES_PATH`          | Local curated overrides (default `data/overrides.json`; git-ignored).                                                                          |

Keys stay in the git-ignored `.env`. They never appear in URLs, logs, run records or API responses.

## Running it

```bash
npm run sync            # full sync now
npm run sync:if-stale   # sync only if no fresh run in the last 20 hours
```

Both print a one-line summary, for example `sync: run 12 success in 4180 ms; inserted 31, updated 4, staled 1; tmdb=ok(58) watchmode=ok(12) ours=ok(43)`. They exit with 0 for success, partial or skipped, 1 for a failed run or HTTP error, and 2 for a missing or short `SYNC_TOKEN`.

### Hourly catch-up on a laptop

A laptop is often asleep at 02:00, so call the `if_stale` mode every hour. It costs nothing when a fresh run finished in the last 20 hours: no source is contacted. A fresh run is a `success`, or a `partial` run with no error, such as one where only the Watchmode budget ran out. A run where a source failed is retried at the next hourly check. With `crontab -e`:

```cron
0 * * * * cd /path/to/ai-sdlc-opencode/ott-upcomings && npm run -s sync:if-stale >> data/sync.log 2>&1
```

The app must be running (`npm run dev` or `npm start`). The Docker setup adds its own scheduler.

## The endpoint

`POST /api/admin/sync` with `Authorization: Bearer <SYNC_TOKEN>` and an optional body `{"mode":"full"}` or `{"mode":"if_stale"}`.

| Response            | When                                                                                                             |
| ------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `200`               | Run summary: `run_id`, `status` (`success`, `partial`, `failed` or `skipped`), row counts and per-source status. |
| `400 invalid_param` | The body isn't one of the two modes.                                                                             |
| `401 unauthorized`  | The token is missing or wrong.                                                                                   |
| `409 sync_running`  | Another sync holds the lock. A crashed run frees it after 10 minutes.                                            |
| `429 rate_limited`  | More than 5 accepted calls in the last hour; see `Retry-After`.                                                  |
| `503 sync_disabled` | `SYNC_TOKEN` is unset or shorter than 32 characters.                                                             |

Every run is recorded in the `sync_runs` table. Per-source status is one of `ok`, `partial`, `failed`, `not_configured`, `plan_unsupported` or `budget_exhausted`. A failed source changes nothing. A source that was only partly fetched never marks anything stale.

## Overrides

`data/overrides.json` uses the same schema as the shipped dataset. Its entries replace shipped entries with the same title and platform, and add new ones. Start from `data/overrides.example.json`. See [curation.md](curation.md) for the schema, sourcing rules and review process.

## Attribution obligations

The free API tiers require credit wherever their data is shown. The web UI change adds this to the footer:

- **TMDB:** "This product uses the TMDB API but is not endorsed or certified by TMDB", with the TMDB logo.
- **JustWatch:** TMDB's watch-provider data comes from JustWatch, which must be credited when platform availability from TMDB is shown.
- **Watchmode:** credit "Streaming data from Watchmode" with a link, when `WATCHMODE_API_KEY` is set.

Both free tiers are for non-commercial use, which matches this local, personal app. Watchmode data that hasn't been refreshed in 30 days is deleted automatically, as its terms require.
