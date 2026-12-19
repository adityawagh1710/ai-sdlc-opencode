# Design

## Context

This change addresses four small defense-in-depth and operational hardening gaps identified during a read-only security review of `ott-upcomings/`:
- `internal/httpx/ratelimit.go` — unbounded `buckets` map with periodic idle eviction only.
- `internal/releases/query.go` — `rd.ReferenceURL` returned directly from SQLite in `Get()` without read-time allow-list validation.
- `internal/api/accounts.go` — `authService()` caches `*auth.Service` keyed only on `store.Writer` and `c.Secret`.
- `internal/auth/codes.go` — `VerifyCode()` returns early before `codeMAC()` for used, expired, attempt-locked, and mismatched-key rows.

No database schema changes, API envelope changes, or new dependencies are needed.

## Goals / Non-Goals

**Goals:**
- Guarantee bounded memory for `httpx.Limiter` under arbitrary unique-key floods while preserving accurate limits for active callers.
- Ensure `reference_url` in `GET /api/releases/{id}` enforces the same read-time defense-in-depth sanitization as `poster_url`, `backdrop_url`, and `trailer_url`.
- Ensure `authService()` reflects changes to `PreviousSecret` and mail settings (`SMTPURL`, `EmailAPIKey`, `EmailFrom`) without stale cache reuse.
- Ensure `VerifyCode()` performs a dummy `codeMAC()` on every non-matching row state, matching the unknown-email branch.
- Verify no known high/critical dependency vulnerabilities via `npm audit --audit-level=high` and `npm run vuln:go`.

**Non-Goals:**
- Changing rate-limit allowances, burst values, or idle expiry duration (`10 * time.Minute`).
- Changing `linkhosts/link-hosts.json` allow-list entries.
- Changing session cookie, CSRF, or `X-Test-Clock-Offset` behavior.
- Adding public hosting / distributed rate-limiting storage (Redis, etc.).

## Decisions

### 1. Bounded bucket table in `internal/httpx`
- Add `DefaultMaxBuckets = 10_000` (and keep an optional internal field `maxBuckets` defaulting to `DefaultMaxBuckets` so unit and property tests can test small caps directly without allocating 10,000 entries).
- When `Allow(key, now)` sees a new key and `len(l.buckets) >= l.maxBuckets`:
  1. First sweep all entries idle for longer than `IdleExpiry`.
  2. If still at capacity, evict the single entry with the oldest `last` timestamp (linear scan over `l.buckets` only when at cap, avoiding extra heap/linked-list overhead on the normal fast path).
- **Rationale:** Local-first usage never approaches 10,000 unique IPs, so normal calls pay zero overhead. Under a proxy-backed IP flood, memory stays strictly bounded by `maxBuckets`.
- **Alternative considered:** Full LRU with `container/list`. Rejected because the extra pointer allocations per request are unnecessary when eviction only triggers at `maxBuckets`.

### 2. Read-time `reference_url` sanitization in `internal/releases`
- In `internal/releases/query.go` inside `Get()`, pass `rd.ReferenceURL` through `sanitizeReferenceURL(rd.ReferenceURL)` which checks `rd.ReferenceURL != nil && linkhosts.Allowed(*rd.ReferenceURL)` and sets it to `nil` otherwise.
- Reuse `internal/linkhosts.Allowed` (already embedded and used by the curated data loader and UI) so there is a single source of truth.
- **Note:** This closes a gap relative to `openspec/specs/release-catalog/spec.md`, which previously required read-time nulling for poster, backdrop, and trailer URLs but omitted `reference_url`.

### 3. Complete cache key for `authService` in `internal/api`
- Track a small `svcKey` struct alongside `svcCache` in `internal/api/accounts.go` containing:
  - `db *sql.DB` (`store.Writer`)
  - `secret` and `previousSecret` (`string(c.Secret)`, `string(c.PreviousSecret)` — or SHA-256 hashes of them to avoid retaining extra plaintext secret copies)
  - `smtpURL`, `emailAPIKey`, `emailFrom`
- Rebuild `svcCache` whenever any field differs.
- **Rationale:** Hashing the secret fields for comparison avoids keeping extra secret strings in package-level cache metadata while guaranteeing `AUTH_SECRET_PREVIOUS` and mail setting updates take effect immediately.

### 4. Uniform `codeMAC` work on non-matching states in `internal/auth`
- In `internal/auth/codes.go` inside `VerifyCode()`, compute `_ = codeMAC(k.Current, email, code)` before returning `false, nil` when `used.Valid || attempts >= MaxCodeAttempts || expires <= now.UTC().Format(timeLayout) || keyID != codeKeyID`, matching the existing `sql.ErrNoRows` branch.
- **Rationale:** Eliminates the trivial timing distinction between unknown emails and used/expired/locked rows with a single line and negligible CPU cost (one SHA-256 HMAC per rejected verification).

## Risks / Trade-offs

- **Risk:** Evicting the oldest bucket when at `maxBuckets` could theoretically let an attacker with >10,000 source IPs rotate through buckets.
  - **Mitigation:** For local-first use, 10,000 is far above normal traffic; if publicly hosted later, edge/WAF rate limiting sits in front of the app.
- **Risk:** Linear eviction scan at 10,000 entries takes microseconds under lock.
  - **Mitigation:** Only runs when `len(buckets) >= maxBuckets` and idle sweep freed zero slots.
- **Trade-off:** Using `linkhosts.Allowed` on read adds one `url.Parse` per curated release row on `GET /api/releases/{id}` — negligible compared to SQLite I/O.
