# Proposal

## Why

A spec-versus-code audit (2026-12-10) found that several abuse limits do the opposite of what they are meant to do. A stranger can lock any user out of sign-in forever. The per-IP code-request limit resets at UTC midnight. Unauthenticated calls can use up the rate budget of the hourly admin jobs, which makes the scheduler skip reminders and maintenance. Separately, the per-IP rate-limit spec promises per-client buckets that the default local deployment cannot provide. These are small fixes with a large effect, so they come before any other follow-up from the audit.

## What Changes

- **Verify lockout stops refreshing itself.** While an address is locked, failed attempts are rejected without being recorded. The lock now ends 24 hours after the failure that started it, as the spec already says, and does not run on as long as an attacker keeps guessing.
- **Per-IP code-request limit becomes a true rolling hour.** The hourly count now includes requests from just before 00:00 UTC, so the 5-per-hour limit can't be doubled across midnight. Hashes still rotate daily, and raw IPs are still never stored.
- **Admin jobs check the token before rate limiting.** `POST /api/admin/reminders` and `POST /api/admin/maintenance` verify the bearer token first. Calls with a missing or wrong token go to a separate failure bucket, so they can't use up the scheduler's budget.
- **The per-IP rate-limit spec matches the deployment.** With `TRUSTED_PROXIES` unset, the default local setup (Go behind Next on loopback) keys every browser request to one shared bucket. The requirement says so explicitly and keeps per-client buckets for deployments that configure trusted proxies. No behaviour change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `passwordless-auth`: "Failed verification cap" gains a scenario saying that attempts made while locked do not extend the lock. "Abuse limits on code requests" gains a scenario saying that the per-IP hourly window is continuous across UTC midnight.
- `api-request-safety`: "Per-IP rate limiting" states how the default loopback deployment keys requests. It also requires that token-gated admin endpoints authenticate before charging shared limits.

## Impact

- **Code:** `internal/auth/signin.go`, `internal/auth/limits.go` (+ tests, including rapid property tests for the limiter windows), `internal/api/maintenance.go`, `internal/api/reminders_job.go` (+ tests), `e2e/api/auth.spec.ts`, `e2e/api/maintenance.spec.ts`.
- **Data:** `ip_events` rows hashed with the old per-day key expire within 24 hours through the existing retention clean-up. No migration is needed.
- **Docs:** `docs/api.md` (client IP and rate limiting).
- **APIs:** no contract changes. Admin routes still return `401` for a bad token. A burst of bad-token calls now gets `429` only from the failure bucket.
- **Depends on:** `add-passwordless-accounts`, `add-watchlist-and-reminders` and `add-docker-deployment` (all archived).
- **Needs from the user:** nothing. No external accounts, keys or manual steps.
