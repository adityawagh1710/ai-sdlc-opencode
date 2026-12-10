# Spec Delta

## MODIFIED Requirements

### Requirement: Per-IP rate limiting
API endpoints SHALL apply a per-client-IP token bucket. Public list and detail reads SHALL allow at least 60 requests per minute per IP. Suggestions SHALL allow at least 120 per minute, since typing sends a request per pause. Exceeding a limit SHALL return `429` with code `rate_limited` and a `Retry-After` header. Forwarded-for headers SHALL be trusted only from configured proxies.

#### Scenario: Burst over the limit
- **GIVEN** a trusted proxy is configured and it sets the forwarded-for header to the real client address
- **WHEN** one IP sends 200 list requests within a minute
- **THEN** requests beyond the allowance receive `429` with a `Retry-After` header, and other IPs are unaffected

## ADDED Requirements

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
