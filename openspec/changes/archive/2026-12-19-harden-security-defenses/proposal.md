# Proposal

## Why

A read-only security review of `ott-upcomings/` found no critical or high-severity vulnerabilities, but surfaced four concrete defense-in-depth and operational hardening gaps:

1. The in-memory rate limiter (`internal/httpx/ratelimit.go`) has no maximum bucket cap, allowing unbounded memory growth if exposed behind `TRUSTED_PROXIES` and flooded with unique IPs within the 10-minute idle window.
2. `GET /api/releases/{id}` (`internal/releases/query.go`) sanitizes `poster_url`, `backdrop_url`, and `trailer_url` on read, but returns `reference_url` directly from SQLite without verifying it against `linkhosts.Allowed`.
3. `authService()` (`internal/api/accounts.go`) caches `*auth.Service` keyed only on `store.Writer` and `c.Secret`, so rotating `AUTH_SECRET_PREVIOUS` or changing mail settings without changing `AUTH_SECRET` leaves the process using stale config.
4. `VerifyCode` (`internal/auth/codes.go`) computes a dummy `codeMAC` for unknown emails to equalize timing, but returns early before `codeMAC` for used, expired, locked, or mismatched-key rows.

## What Changes

- Bound the in-memory `httpx.Limiter` bucket map with a maximum capacity and eviction strategy so unique-key floods cannot grow memory without limit.
- Sanitize `reference_url` on read in `internal/releases.Get` using `linkhosts.Allowed` (returning `null` if unsafe or not allow-listed), matching `poster_url`, `backdrop_url`, and `trailer_url`.
- Include `PreviousSecret` and mail configuration (`SMTPURL`, `EmailAPIKey`, `EmailFrom`) in the `authService` cache key so config changes rebuild the service cleanly.
- Equalize `VerifyCode` timing on used, expired, attempt-locked, and mismatched-key rows by computing a dummy `codeMAC` before returning `false`.
- Add unit tests and property-based tests (Go `pgregory.net/rapid`) for the bounded limiter and `reference_url` sanitization.
- Run dependency and static security checks (`npm audit --audit-level=high`, `npm run vuln:go`) to verify no known high/critical dependency vulnerabilities exist.

### Dependencies

Depends on the already-archived changes:
- `add-releases-catalog-api`
- `add-passwordless-accounts`
- `fix-auth-abuse-limits`
- `add-tracker-web-ui`

### External accounts, API keys, or manual steps

None. No new API keys, external accounts, or manual user steps are required.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `api-request-safety`: Require the per-key in-memory rate limiter to bound its bucket table so memory cannot grow unboundedly under unique-client floods.
- `release-catalog`: Extend read-time URL sanitization (`Release data is safe to render`) to cover `reference_url` against the `linkhosts` allow-list.
- `passwordless-auth`: Ensure secret rotation (`AUTH_SECRET_PREVIOUS`) and mail settings take effect without being shadowed by a stale cached service, and equalize `VerifyCode` timing across non-matching states.

## Impact

- `internal/httpx/ratelimit.go` (and its unit/property tests)
- `internal/releases/query.go` (and its unit/property tests)
- `internal/api/accounts.go` (and its tests)
- `internal/auth/codes.go` (and its tests)
- No breaking API changes; no schema or migration changes; no new dependencies.
