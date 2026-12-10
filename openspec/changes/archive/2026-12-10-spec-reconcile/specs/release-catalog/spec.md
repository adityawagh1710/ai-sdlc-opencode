## MODIFIED Requirements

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
