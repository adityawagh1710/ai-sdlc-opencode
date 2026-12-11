# Catalog API

Read-only JSON API over the release catalog, served by Go route handlers (`app/api/**/route.go`) that forward to `internal/api`. All paths below are relative to the app origin, e.g. `http://localhost:3000`.

## Data model

- **Title**: a film, or one season of a series (`season` is set for series). It is the unit users browse, watchlist and get reminded about.
- **Release**: one platform availability of a title. A title on Netflix and Prime Video has two releases.
- `release_date` is an RFC 3339 UTC instant. `date_precision` says how exact it is:
  - `day`: an exact release instant;
  - `month`: only the month is known; the date is 00:00 IST on the 1st;
  - `tba`: no date; `release_date` is `null`.
- `status`:
  - `upcoming`;
  - `released`: an exact date before today in IST, derived at read time;
  - `stale`: no longer reported by any source. Stale releases are only shown on the detail endpoint.
- Provenance: each title has `metadata_source`, and each release has `source` (the source that supplied its date). One of `tmdb`, `watchmode`, `ours`, `seed`. The detail endpoint also lists every contributing source per release.
- Dates and days are interpreted in IST (Asia/Kolkata, UTC+05:30).

## Endpoints

### `GET /api/releases`

A paginated list of titles, each with its matching releases.

| Parameter                               | Rules                                                                                                   |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `platform`, `genre`, `language`, `type` | Allow-listed slugs. Repeat a parameter for "any of"; different parameters combine with AND.             |
| `q`                                     | Title search, 2 to 80 characters after trimming, case-insensitive substring, matched literally          |
| `from`, `to`                            | Both or neither. `YYYY-MM-DD` IST days, inclusive, at most 62 days; only `day`-precision releases match |
| `sort`                                  | `date_asc` (default), `date_desc`, `popularity`, `title_asc`                                            |
| `page`                                  | Integer of 1 or more (default 1)                                                                        |
| `page_size`                             | Integer from 1 to 50 (default 20)                                                                       |

Without `from`/`to`, only upcoming releases are listed. Unknown parameters are rejected.

Allow-lists:

- platforms: `netflix`, `prime-video`, `jiohotstar`, `sonyliv`, `zee5`, `aha`, `sunnxt`, `apple-tv`, `mx-player`, `hoichoi`, `others`;
- types: `movie`, `series`;
- genres and languages (ISO 639-1): see `internal/releases/facets.go`.

```bash
curl 'http://localhost:3000/api/releases'
curl 'http://localhost:3000/api/releases?platform=netflix&type=movie'
curl 'http://localhost:3000/api/releases?platform=zee5&platform=hoichoi'
curl 'http://localhost:3000/api/releases?q=monsoon'
curl 'http://localhost:3000/api/releases?from=2026-12-01&to=2026-12-31'
curl 'http://localhost:3000/api/releases?sort=title_asc&page_size=5&page=2'
```

Response:

```json
{
  "items": [
    {
      "id": 1,
      "name": "Monsoon Protocol",
      "type": "movie",
      "season": null,
      "languages": ["hi", "ta"],
      "genres": ["action", "thriller"],
      "poster_url": null,
      "popularity": 92.5,
      "metadata_source": "seed",
      "releases": [
        {
          "platform": "netflix",
          "release_date": "2026-12-11T06:30:00Z",
          "date_precision": "day",
          "status": "upcoming",
          "source": "seed"
        }
      ]
    }
  ],
  "page": 1,
  "page_size": 20,
  "total": 24,
  "last_updated": null
}
```

`last_updated` is the time of the latest successful sync, or `null`.

### `GET /api/releases/{id}`

One title with synopsis, cast, backdrop and trailer URLs, and all of its releases, including released and stale ones. Each release also has a `sources` list and a `reference_url`: the announcement for the winning curated date, or `null` when unavailable. Existing curated records gain their links on resync.

```bash
curl 'http://localhost:3000/api/releases/1'
```

`404 not_found` for an unknown id; `400 invalid_param` for an id that isn't a positive integer.

### `GET /api/releases/suggest?q=`

Up to 8 `{id, name, season, type}` suggestions, ordered by match quality (exact, then prefix, then substring) and then popularity. `q` follows the list's search rules, and no other parameter is allowed.

```bash
curl 'http://localhost:3000/api/releases/suggest?q=pa'
```

### `GET /api/releases/calendar?month=`

Per-day counts of distinct upcoming titles for one IST month, for the release calendar.

- `month` (`YYYY-MM`) is required, given once, and must be within 24 months of the current IST month.
- The only other parameters allowed are the list's facet filters (`platform`, `genre`, `language`, `type`). They are validated in the same way.
- `days` lists only the IST days that have releases, in date order. A title with several releases on one day counts once.
- `month_only_count` counts the titles known only to the month ("sometime this month"). They are not on any day.
- Stale releases are left out.

```bash
curl 'http://localhost:3000/api/releases/calendar?month=2026-12&platform=netflix'
```

```json
{
  "month": "2026-12",
  "days": [{ "date": "2026-12-12", "count": 1 }],
  "month_only_count": 0,
  "last_updated": "2026-12-09T18:30:00Z"
}
```

Any other parameter, a malformed month or an out-of-range month gives `400 invalid_param`. To list the titles behind a day, call `/api/releases?from=D&to=D` with the same filters.

### Calendar page URL

`/calendar` keeps its state in the URL, so a link restores the view exactly. The parameters are `month` (`YYYY-MM`), `day` (`YYYY-MM-DD`, inside `month`), `page` (the day list's page, used only with `day`), and the facet filters. For example:

```text
/calendar?month=2026-12&platform=netflix&day=2026-12-19
```

The page ignores invalid or out-of-range values and does not return an error. An invalid `month` falls back to the current IST month, and a `day` outside the month is dropped.

### `GET /api/health`

`200 {"status":"ok"}` when the database is readable, otherwise `503 {"status":"unavailable"}`.

```bash
curl 'http://localhost:3000/api/health'
```

### Personal lists: `/api/lists`

Signed-in only: each route needs a session cookie, writes need the same-origin `Origin` header, and writes count toward 60 a minute per user. Every user has one default list ("Watchlist", created on first use) and up to 20 lists in all, each holding up to 500 titles. Names are 1-60 characters and unique per user, ignoring case.

| Method and path                          | Result                                                                                       |
| ---------------------------------------- | -------------------------------------------------------------------------------------------- |
| `GET /api/lists[?title_id=]`             | `200 {"lists": [...]}`, default list first; with `title_id`, each list has `contains`        |
| `POST /api/lists` `{name}`               | `201 {"list": {...}}`; `409 conflict` for a duplicate name, `409 limit_reached` at 20 lists  |
| `GET /api/lists/{id}`                    | `200 {"list": {...}, "entries": [...]}`, soonest release first                               |
| `PATCH /api/lists/{id}` `{name}`         | `200 {"list": {...}}`                                                                        |
| `DELETE /api/lists/{id}`                 | `204`; `409 conflict` for the default list                                                   |
| `PUT /api/lists/{id}/items/{titleId}`    | `200 {"entry": {...}}`, idempotent; `409 limit_reached` at 500                               |
| `DELETE /api/lists/{id}/items/{titleId}` | `204`, also when the title isn't on the list; `404 not_found` for a title that doesn't exist |

In `GET /api/lists`, each list also has:

- `preview`: up to 3 poster URLs of its soonest titles, soonest first;
- `next_release`: `{title_id, name, date, date_precision}` for its soonest upcoming dated release, or `null`.

Another user's list, or one that doesn't exist, is `404 not_found`. A title's reminders and preferred platform are released only when it leaves its last list. `/api/watchlist` keeps working on the default list, and `DELETE /api/watchlist?title_id=&scope=all` removes a title from every list; see [reminders.md](reminders.md) for it and the other user routes.

## Caching

Successful list, detail, calendar and suggestion responses carry:

- `Cache-Control: public, max-age=60, stale-while-revalidate=600`;
- a weak `ETag` built from the catalog data version, the IST date and the normalised request.

Send it back in `If-None-Match` to get `304 Not Modified` with no body. The check runs before the main query, except that `If-None-Match: *` on `/api/releases/{id}` first checks the title exists, so an unknown id is `404`. Errors and every other endpoint send `Cache-Control: no-store`.

```bash
etag=$(curl -sI 'http://localhost:3000/api/releases?platform=zee5' | awk -F': ' 'tolower($1)=="etag"{print $2}' | tr -d '\r')
curl -i -H "If-None-Match: $etag" 'http://localhost:3000/api/releases?platform=zee5'   # 304
```

## Errors

All errors are JSON, `{"error":{"code":"...","message":"..."}}`, with `Cache-Control: no-store` and no `ETag`. Messages name the parameter but never echo raw input, SQL or paths.

| Status | Code                      | When                                                                                                                                                         |
| ------ | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 400    | `invalid_param`           | Unknown parameter, value off an allow-list, bad search length, bad date window, page or size out of range, malformed id, a JSON body field of the wrong type |
| 400    | `invalid_body`            | A request body that isn't valid JSON or isn't a JSON object                                                                                                  |
| 404    | `not_found`               | Unknown title id                                                                                                                                             |
| 413    | `payload_too_large`       | Request body over 16 KB, declared up front or found while reading a chunked body                                                                             |
| 414    | `uri_too_long`            | Query string over 2 KB                                                                                                                                       |
| 429    | `rate_limited`            | Per-client limit exceeded (list and detail 60/min with burst 30; suggest and health 120/min with burst 20); see `Retry-After`                                |
| 500    | `internal`                | Unexpected failure (details only in server logs)                                                                                                             |
| 503    | `timeout` / `unavailable` | Database work over 5 s (the sync, reminders and maintenance jobs are exempt), or the database can't be opened                                                |

```bash
curl 'http://localhost:3000/api/releases?platform=hulu-fake'   # 400 invalid_param
curl 'http://localhost:3000/api/releases/999999'               # 404 not_found
```

## Client IP and rate limiting

Limits are keyed by client IP. `X-Forwarded-For` is trusted only when the direct peer is listed in `TRUSTED_PROXIES` (comma-separated IPs or CIDRs).

Behind Next.js the Go process always sees Next itself (`127.0.0.1`) as the peer, and Next passes a client-sent `X-Forwarded-For` through unchanged. So:

- **Default (empty):** one shared bucket for all clients. Safe, and fine for local use.
- **`TRUSTED_PROXIES=127.0.0.1`:** per-client buckets, but spoofable unless a reverse proxy in front overwrites `X-Forwarded-For`.

This is the "Client IP without trusted proxies" requirement in `openspec/specs/api-request-safety`.

The admin job routes (`POST /api/admin/maintenance` and `POST /api/admin/reminders`) check the bearer token before any rate limit. Each route has two buckets of 10 calls a minute (burst 5): one for calls with the jobs token and one for calls without it. A flood of bad-token calls gets `401`, then `429`, and never uses up the scheduler's allowance.

## Example coverage

Every example above is exercised by `e2e/api/*.spec.ts` against a production build:

| Example                                | Test                                                                                              |
| -------------------------------------- | ------------------------------------------------------------------------------------------------- |
| Default list, caching headers          | `list › default listing …`                                                                        |
| `platform` + `type`, repeated platform | `list › filters …`                                                                                |
| `q=monsoon`, literal search            | `list › search is case-insensitive substring and literal`, `list › same title on two platforms …` |
| `from`/`to` window                     | `list › IST date window …`, `list › past releases appear as released …`                           |
| `sort`, `page_size`, `page`            | `list › sorting …`, `list › pagination …`                                                         |
| `/api/releases/1`, 404, bad id         | `detail and suggestions › detail …`                                                               |
| `/api/releases/suggest?q=pa`           | `detail and suggestions › suggestions …`                                                          |
| `/api/health`                          | `health reports ok without caching`                                                               |
| Calendar counts, filters               | `calendar.spec › month counts …`, `calendar.spec › filters narrow the counts …`                   |
| Calendar 400s, ETag / 304              | `calendar.spec › invalid months …`, `calendar.spec › a repeat request with the ETag …`            |
| Calendar page URL                      | `ui/calendar.spec › a shared link restores …`, `ui/calendar.spec › invalid params are ignored …`  |
| ETag / 304                             | `list › ETag and 304`                                                                             |
| 400, 413, 414, 429                     | `validation and limits › …`                                                                       |
