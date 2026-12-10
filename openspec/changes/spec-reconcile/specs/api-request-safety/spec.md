## MODIFIED Requirements

### Requirement: Unknown parameters are rejected
The catalog read endpoints (`GET /api/releases`, `GET /api/releases/suggest` and `GET /api/releases/calendar`) SHALL reject unknown query parameters and repeated values for single-value parameters with `400` `invalid_param` in the `{"error":{"code","message"}}` envelope. Other endpoints SHALL ignore query parameters they do not use.

#### Scenario: Unknown parameter
- **WHEN** a client calls `GET /api/releases?orderBy=title`
- **THEN** the response is `400` with code `invalid_param`

#### Scenario: Unknown parameter on the calendar
- **WHEN** a client calls `GET /api/releases/calendar?month=2026-12&foo=1`
- **THEN** the response is `400` with code `invalid_param`

## ADDED Requirements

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
