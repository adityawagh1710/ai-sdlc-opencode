# release-catalog Specification

## Purpose

Gives the web UI and calendar fast, public, read-only access to upcoming and recent OTT titles and their platform releases, with filtering, search, suggestions, date windows, pagination and HTTP caching.

## Requirements

### Requirement: Titles group platform releases
The catalog SHALL expose titles as the user-facing unit, where a title is a film or one season of a series. Each title SHALL include one or more releases. Each release has a `platform`, a `release_date`, a `date_precision` (`day`, `month` or `tba`) and a `status`.

#### Scenario: Same title on two platforms
- **WHEN** a film is announced on both Netflix and Prime Video
- **THEN** the API returns one title with two releases, one per platform, and the title appears once in the list

#### Scenario: Seasons are separate titles
- **WHEN** season 2 and season 3 of a series are both in the catalog
- **THEN** they are two titles with the same series name and different `season` values

### Requirement: List titles
The system SHALL expose `GET /api/releases` returning JSON with these fields:
- `items`: title summaries, each with its matching releases and its `backdrop_url` (null when the title has none);
- `page`, `page_size` and `total` (the number of matching titles);
- `last_updated`: the time of the latest successful sync, or null.

By default it SHALL return non-stale titles that have at least one upcoming release, page 1, page size 20, sorted by `date_asc`.

#### Scenario: Default listing
- **WHEN** a client calls `GET /api/releases` with no parameters
- **THEN** the response is `200` with up to 20 titles that have an upcoming release, plus `page` 1, `page_size` 20 and the total match count

#### Scenario: Backdrop in summaries
- **WHEN** a listed title has a TMDB backdrop and another has none
- **THEN** the first item's `backdrop_url` is its `https://image.tmdb.org/t/p/` URL, and the second's is null

#### Scenario: Unsafe backdrop URL
- **WHEN** a stored backdrop URL is not `https` or its host is not on the allow-list
- **THEN** that item's `backdrop_url` is null

#### Scenario: Invalid parameter
- **WHEN** a client calls `GET /api/releases?page_size=0`
- **THEN** the response is `400` with error code `invalid_param` in the `{"error":{"code","message"}}` envelope, and no items are returned

### Requirement: Sort releases with imprecise dates
`date_asc` SHALL order titles by their earliest matching release.
- A `day`-precision date sorts at that day.
- A `month`-precision date sorts after every `day`-precision date in that month.
- A `tba` date sorts last.

Ties SHALL break by popularity (descending), then by title id.

#### Scenario: Month and TBA ordering
- **WHEN** releases exist for 31 Dec 2026 (day), "December 2026" (month) and TBA
- **THEN** `date_asc` returns them in that order

### Requirement: Filter by allow-listed facets
The list endpoint SHALL accept `platform`, `genre`, `language` and `type` filters. Every value MUST belong to a fixed allow-list of lowercase slugs.
- Repeating a parameter SHALL mean "any of" its values.
- Different parameters SHALL combine with AND.
- A platform filter SHALL return only the releases on matching platforms within each title.

#### Scenario: Filter by platform and type
- **WHEN** a client calls `GET /api/releases?platform=netflix&type=movie`
- **THEN** every returned title is a movie, and every release included in it is on Netflix

#### Scenario: Multiple values for one facet
- **WHEN** a client calls `GET /api/releases?platform=netflix&platform=zee5`
- **THEN** the returned titles have a release on Netflix or Zee5

#### Scenario: Multi-language title
- **WHEN** a title is released in Hindi, Tamil and Telugu and a client filters by `language=ta`
- **THEN** the title is returned

#### Scenario: Unknown facet value
- **WHEN** a client calls `GET /api/releases?platform=hulu-fake`
- **THEN** the response is `400` with error code `invalid_param` and no data is queried

### Requirement: Search titles
The list endpoint SHALL accept `q`, a title search of 2 to 80 characters after trimming. Matching SHALL find titles containing the text, ignoring case. Input SHALL be treated as literal text, never as query syntax.

#### Scenario: Substring search
- **WHEN** a client calls `GET /api/releases?q=ushpa`
- **THEN** titles whose name contains "ushpa" (any case), such as "Pushpa 3", are returned

#### Scenario: Search syntax is not interpreted
- **WHEN** a client searches for `"a" OR title:*`, `NEAR(x)` or `%_'`
- **THEN** the input is matched literally, the response is `200` and no database error occurs

#### Scenario: Search too short or too long
- **WHEN** `q` is 1 character or more than 80 characters after trimming
- **THEN** the response is `400` with error code `invalid_param`

### Requirement: Search suggestions
The system SHALL expose `GET /api/releases/suggest?q=`. It SHALL return at most 8 suggestions (`id`, `name`, `season`, `type`), ordered by match quality and then popularity, using the same `q` rules as the list.

#### Scenario: Typing a query
- **WHEN** a client calls `GET /api/releases/suggest?q=pan`
- **THEN** the response is `200` with up to 8 titles whose names contain "pan", for example "Panchayat" season 5

### Requirement: Filter by IST date window
The list endpoint SHALL accept `from` and `to` as ISO dates (`YYYY-MM-DD`). They are calendar days in IST (Asia/Kolkata), inclusive, and only `day`-precision releases match a window. `to` MUST NOT be before `from`, and the window MUST NOT exceed 62 days.

#### Scenario: Month window for the calendar
- **WHEN** a client calls `GET /api/releases?from=2026-12-01&to=2026-12-31`
- **THEN** only titles with a `day`-precision release on 1 to 31 December 2026 in IST are returned, and month-precision or TBA releases are excluded

#### Scenario: IST day boundary
- **WHEN** a release is at 2026-12-31T19:00:00Z (01 Jan 2027 00:30 IST)
- **THEN** it appears in a window covering 2027-01-01 and not in one ending 2026-12-31

#### Scenario: Invalid window
- **WHEN** `to` is before `from`, a date is malformed, or the window is longer than 62 days
- **THEN** the response is `400` with error code `invalid_param`

### Requirement: Sort and paginate
The list endpoint SHALL accept these parameters:
- `sort`, from the allow-list `date_asc`, `date_desc`, `popularity`, `title_asc`;
- `page`, an integer from 1 to 10,000;
- `page_size`, an integer from 1 to 50.

A value outside these ranges SHALL get `400` `invalid_param` in the `{"error":{"code","message"}}` envelope.

#### Scenario: Page size above the cap
- **WHEN** a client calls `GET /api/releases?page_size=500`
- **THEN** the response is `400` with error code `invalid_param`

#### Scenario: Page beyond the end
- **WHEN** a client requests a page past the last result
- **THEN** the response is `200` with an empty `items` array and the correct `total`

#### Scenario: Page above the cap
- **WHEN** a client calls `GET /api/releases?page=10001`
- **THEN** the response is `400` with error code `invalid_param`, and no data is queried

### Requirement: Get one title
The system SHALL expose `GET /api/releases/{id}`. It SHALL return the full title (synopsis, cast, poster, backdrop and trailer URLs, languages, genres, season) and all of its releases, including released and stale ones.

#### Scenario: Existing title
- **WHEN** a client calls `GET /api/releases/42` and title 42 exists
- **THEN** the response is `200` with that title and all its releases

#### Scenario: Missing or malformed id
- **WHEN** the id does not exist
- **THEN** the response is `404` with error code `not_found`; a non-positive-integer id returns `400` with `invalid_param`

### Requirement: Data provenance is exposed
Each title SHALL include `metadata_source`. Each release SHALL include `source`: the source that supplied its date, one of `tmdb`, `watchmode`, `ours` or `seed`. The detail endpoint SHALL also list every contributing source for each release.

#### Scenario: Release confirmed by two sources
- **WHEN** a Netflix release is reported by TMDB and by our curated dataset
- **THEN** the detail response shows `source: "ours"` for that release, and lists `tmdb` and `ours` as contributing sources

#### Scenario: List response
- **WHEN** a client lists titles
- **THEN** every item has `metadata_source`, and every release in it has `source`

### Requirement: Release data is safe to render
Title and release records SHALL contain only plain-text fields and `https` URLs. A poster, backdrop, trailer or reference URL that is not `https`, or whose host is not on its allow-list, MUST be returned as null.

#### Scenario: Unsafe trailer URL
- **WHEN** a stored trailer URL is `http://example.com/t` or `javascript:alert(1)`
- **THEN** the API returns `trailer_url: null` for that title

#### Scenario: Unsafe reference URL
- **WHEN** a stored curated release `reference_url` is `http://example.com/r`, `javascript:alert(1)`, or on a host not in the reference allow-list
- **THEN** `GET /api/releases/{id}` returns `reference_url: null` for that release

### Requirement: Release status lifecycle
Each release SHALL have a `status` of `upcoming`, `released` or `stale`. A `day`-precision release whose date is before today in IST SHALL be reported as `released`, regardless of the stored value.

#### Scenario: Release date passes
- **WHEN** a release dated yesterday (IST) is read
- **THEN** its status is `released`, and its title is excluded from the default listing unless another of its releases is upcoming or the request's window covers it

### Requirement: Read responses support HTTP caching
List, suggestion and detail responses SHALL include an `ETag` derived from the catalog data version and the normalised request. They SHALL also include `Cache-Control: public, max-age=60, stale-while-revalidate=600`. A request whose `If-None-Match` matches the current ETag SHALL receive `304` with no body. `If-None-Match: *` SHALL match only an existing title, so an unknown title still gets `404`.

#### Scenario: Unchanged data
- **WHEN** a client repeats a list request with `If-None-Match` set to the ETag it received, and no sync has run since
- **THEN** the response is `304 Not Modified` with no body

#### Scenario: Data changed
- **WHEN** a sync changes the catalog and the client repeats the request with the old ETag
- **THEN** the response is `200` with a new ETag

#### Scenario: Wildcard validator for an unknown title
- **WHEN** a client requests `GET /api/releases/99999999` with `If-None-Match: *`
- **THEN** the response is `404` with code `not_found`, not `304`

### Requirement: Read latency budget
With a catalog of 10,000 titles and 20,000 releases, the p95 latency SHALL be under 50 ms for filtered list and search queries. Suggestion queries SHALL have a p95 under 20 ms. Both SHALL be measured in CI at the data layer. Because shared CI runners are noisy, CI SHALL enforce these budgets with at most 2x headroom; a local run enforces them as written.

#### Scenario: Benchmark guard
- **WHEN** the CI performance test runs list, search and suggest queries on the generated 10,000-title dataset
- **THEN** the measured p95 values are within budget, or the job fails

#### Scenario: CI headroom
- **WHEN** the CI performance test measures a list p95 of 80 ms
- **THEN** the job passes, and a list p95 of 101 ms fails it

### Requirement: Liveness check
The system SHALL expose `GET /api/health`. It SHALL return `200` `{"status":"ok","sync":"ok"|"stale"}` when the database is readable, and `503` `{"status":"unavailable"}` otherwise, without revealing internal details. `sync` SHALL be `stale` when no successful or partial sync finished in the last 36 hours, including when none has ever run.

#### Scenario: Healthy service
- **WHEN** a client calls `GET /api/health` and the database is readable
- **THEN** the response is `200` with `"status":"ok"`

#### Scenario: Catalog never synced
- **WHEN** a client calls `GET /api/health` on a fresh database
- **THEN** the response is `200` with `{"status":"ok","sync":"stale"}`

### Requirement: Read endpoints cannot modify data
Catalog read endpoints SHALL use a database connection opened read-only, so no read request can change stored data.

#### Scenario: Write attempted on the read connection
- **WHEN** code running on the read connection attempts an INSERT, UPDATE or DELETE
- **THEN** the database rejects it and stored data is unchanged
