# api-request-safety Specification

## Purpose

Defines the shared input-validation, error, limit and rate-limit behavior that every Go API endpoint in the tracker follows, so each endpoint is safe by default.

## Requirements

### Requirement: Uniform error envelope
Every API error SHALL be JSON of the form `{"error":{"code":"<code>","message":"<message>"}}` with an appropriate status. Messages MUST be generic and MUST NOT include stack traces, SQL, file paths or internal identifiers. A JSON body that parses but has a field of the wrong type SHALL get code `invalid_param`; `invalid_body` is for a body that is not valid JSON.

#### Scenario: Validation failure
- **WHEN** a request has an invalid query parameter
- **THEN** the response is `400` with `Content-Type: application/json` and `{"error":{"code":"invalid_param","message":...}}` naming the parameter but not echoing raw input

#### Scenario: Unexpected server failure
- **WHEN** a handler hits an unexpected error
- **THEN** the response is `500` with code `internal` and a generic message, and the detail is written only to the server log

#### Scenario: Wrongly typed body field
- **WHEN** a client PUTs `{"title_id":"abc"}` to `/api/watchlist`
- **THEN** the response is `400` with code `invalid_param`, as for `title_id=abc` in a query string

### Requirement: Unknown parameters are rejected
The catalog read endpoints (`GET /api/releases`, `GET /api/releases/suggest` and `GET /api/releases/calendar`) SHALL reject unknown query parameters and repeated values for single-value parameters with `400` `invalid_param` in the `{"error":{"code","message"}}` envelope. Other endpoints SHALL ignore query parameters they do not use.

#### Scenario: Unknown parameter
- **WHEN** a client calls `GET /api/releases?orderBy=title`
- **THEN** the response is `400` with code `invalid_param`

#### Scenario: Unknown parameter on the calendar
- **WHEN** a client calls `GET /api/releases/calendar?month=2026-12&foo=1`
- **THEN** the response is `400` with code `invalid_param`

### Requirement: Request size and time limits
API endpoints SHALL reject request bodies over 16 KB with `413`, whether or not the size is declared up front, and reject URLs with a query string over 2 KB with `414`. Database work for a request SHALL stop after 5 seconds, returning `503`. The bearer-token jobs (sync, reminders and maintenance) are exempt from the 5-second limit, since their work is expected to run longer.

#### Scenario: Oversized body
- **WHEN** a client sends a 1 MB body to any API endpoint
- **THEN** the response is `413` with code `payload_too_large` and the body is not processed

#### Scenario: Oversized chunked body
- **WHEN** a client sends a 1 MB JSON body with chunked transfer encoding and no `Content-Length` to a JSON endpoint
- **THEN** the response is `413` with code `payload_too_large` in the `{"error":{"code","message"}}` envelope, not `400`

#### Scenario: Long job is not cut off
- **WHEN** the scheduler calls the sync job and the run takes longer than 5 seconds
- **THEN** the run completes and is recorded, with no `503`

### Requirement: Per-IP rate limiting
API endpoints SHALL apply a per-client-IP token bucket. Public list and detail reads SHALL allow at least 60 requests per minute per IP. Suggestions SHALL allow at least 120 per minute, since typing sends a request per pause. Exceeding a limit SHALL return `429` with code `rate_limited` and a `Retry-After` header. Forwarded-for headers SHALL be trusted only from configured proxies.

#### Scenario: Burst over the limit
- **GIVEN** a trusted proxy is configured and it sets the forwarded-for header to the real client address
- **WHEN** one IP sends 200 list requests within a minute
- **THEN** requests beyond the allowance receive `429` with a `Retry-After` header, and other IPs are unaffected

### Requirement: Client IP without trusted proxies
With no trusted proxies configured, the client IP used for rate limiting SHALL be the direct peer address, and forwarded-for headers SHALL be ignored. In the default local deployment, where the API is reached through the local Next.js server, all browser traffic therefore shares one bucket.

#### Scenario: Default local deployment
- **GIVEN** no trusted proxies are configured and the API is reached through the local Next.js server
- **WHEN** a client sends a request with a forged `X-Forwarded-For` header
- **THEN** the header is ignored, and the request is counted against the shared bucket of the direct peer

### Requirement: Admin endpoints authenticate before shared limits
Bearer-token admin endpoints SHALL verify the token before charging the rate limit that authenticated callers use. Calls with a missing or wrong token SHALL be limited in a separate bucket and SHALL get `401` `unauthorized` in the standard error envelope, or `429` `rate_limited` with `Retry-After` once that bucket is exhausted. They SHALL NOT reduce the allowance of calls with a valid token.

#### Scenario: Bad-token flood does not block the scheduler
- **WHEN** a local process sends 50 `POST /api/admin/reminders` requests with no token within a minute, and the scheduler then calls the same endpoint with the jobs token
- **THEN** the unauthenticated requests get `401` or `429` with `{"error":{"code","message"}}`, and the scheduler's call is not rate limited

#### Scenario: Valid token is still rate limited
- **WHEN** a caller with the valid jobs token calls `POST /api/admin/maintenance` more often than its allowance
- **THEN** the extra calls get `429` `rate_limited` with a `Retry-After` header

### Requirement: Database access is parameterized
All values derived from requests SHALL reach the database only as bound parameters. Column names, sort orders and other SQL fragments MUST come from fixed allow-lists in code.

#### Scenario: Injection attempt
- **WHEN** a client sends `q=x'); DROP TABLE releases;--`
- **THEN** the request is handled as an ordinary search and the `releases` table is unchanged

### Requirement: Caching is opt-in per endpoint
API responses SHALL include `Cache-Control: no-store`, unless an endpoint's spec explicitly defines public caching. The public catalog reads (list, suggest, detail) are the only endpoints that do. Responses for authenticated or administrative requests MUST NOT be publicly cacheable. Every API response SHALL include `X-Content-Type-Options: nosniff`.

#### Scenario: Default response headers
- **WHEN** a client calls `GET /api/health`
- **THEN** the response includes `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`

#### Scenario: Error responses are never cached
- **WHEN** a catalog read returns `400`, `404`, `429` or `500`
- **THEN** the response has `Cache-Control: no-store` and no `ETag`
### Requirement: Internal revalidate endpoint guards
`POST /api/internal/revalidate` SHALL require the sync bearer token, compared in constant time. Every response SHALL carry `Cache-Control: no-store`. A declared body over 16 KB SHALL get `413` `payload_too_large`. Calls with a missing or wrong token SHALL get `401` `unauthorized`, or `429` `rate_limited` with `Retry-After` once their own bucket is exhausted, and SHALL NOT limit calls with the valid token.

#### Scenario: Bad-token flood does not block the sync
- **WHEN** a local process sends 50 requests with a wrong token within a minute, and the scheduler then calls with the sync token
- **THEN** the bad calls get `401` or `429` in the `{"error":{"code","message"}}` envelope, and the scheduler's call gets `204`

#### Scenario: Responses are never cached
- **WHEN** any call is made to the endpoint
- **THEN** the response has `Cache-Control: no-store`

#### Scenario: Oversized body
- **WHEN** a client sends a request declaring a 1 MB body
- **THEN** the response is `413` with code `payload_too_large`, and nothing is revalidated
### Requirement: Per-user write limit
Writes by a signed-in user to the watchlist, list, reminder, reminder-email and platform-preference endpoints SHALL share a per-user token bucket of 60 requests a minute. Reads SHALL NOT draw from it. Exceeding it SHALL return `429` `rate_limited` with `Retry-After` in the `{"error":{"code","message"}}` envelope, and SHALL NOT affect other users.

#### Scenario: Write burst
- **WHEN** a signed-in user sends 70 `PUT /api/watchlist` requests within a minute
- **THEN** the requests beyond the allowance get `429` `rate_limited` with `Retry-After`, and another user's writes still succeed

#### Scenario: Reads are not limited by writes
- **WHEN** a user has used up the write allowance and then calls `GET /api/watchlist`
- **THEN** the response is `200`

### Requirement: Server-side page renders skip per-IP read limits
Catalog and health reads made by the app's own server while rendering pages SHALL NOT draw from the per-IP read limits, since they reach the API over loopback for many visitors. They SHALL prove this with a secret generated at server start and never sent to browsers. A missing, short or wrong secret SHALL be rate limited like any client.

#### Scenario: Many visitors render pages
- **WHEN** 200 visitors load `/browse` within a minute
- **THEN** none of the page renders fail with `429`

#### Scenario: Forged internal header
- **WHEN** a client sends catalog reads with a made-up internal secret
- **THEN** its requests are limited per IP, and beyond the allowance get `429` `rate_limited`

### Requirement: Bounded rate-limiter memory
The in-memory per-key rate limiter SHALL enforce a maximum number of tracked keys. When adding a new key would exceed the cap, it SHALL first evict idle entries and, if still at capacity, evict the least-recently-used entry so memory cannot grow unboundedly under unique-client floods.

#### Scenario: Flood of unique keys stays bounded
- **GIVEN** a rate limiter with a configured maximum key capacity
- **WHEN** more unique client keys than the cap send requests within the idle window
- **THEN** the number of tracked buckets never exceeds the cap

#### Scenario: Active keys keep their limits
- **WHEN** a client key exceeds its rate limit and a different idle key is evicted to make room for a new caller
- **THEN** the active client key remains tracked and continues to receive `429` `rate_limited` with `Retry-After`
