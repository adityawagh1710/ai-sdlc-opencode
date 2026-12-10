# Proposal

## Why

The spec audit found four gaps in background jobs and request handling, plus one spec gap:
- **Reminder emails can be sent twice.** A send that succeeds just before a crash is sent again once its 2-minute lease runs out. The `release-reminders` spec forbids duplicates.
- **Catch-up after an outage waits up to 20 hours.** The `if_stale` check counts a run as fresh even when a source failed in it, so a TMDB outage is not retried.
- **Oversized chunked bodies get the wrong error.** A body over 16 KB sent without `Content-Length` gets `400 invalid_body` instead of `413 payload_too_large`.
- **The internal revalidate route is unguarded.** `/api/internal/revalidate` has none of the shared API guards.
- **The spec has no timeout exception for jobs.** It says all database work stops after 5 seconds, but the long-running jobs rightly do not follow that rule.

## What Changes

- **Outbox:** emails are sent at most once. A row still `sending` after its lease is marked `failed` and logged, never resent. Retries continue only after a send that is known to have failed.
- **`if_stale`:** a run counts as fresh when it succeeded, or when it was `partial` without any source or step error (for example, the Watchmode daily budget ran out). A run where a source failed is retried at the next hourly check.
- **Body size:** every JSON body reader in the Go API answers `413 payload_too_large` when the body passes 16 KB mid-read, as the up-front `Content-Length` check already does.
- **`/api/internal/revalidate`:**
  - Every response carries `Cache-Control: no-store`.
  - A declared body over 16 KB gets `413`.
  - Missing or wrong tokens are limited in their own bucket (`429` `rate_limited` with `Retry-After`), so they never limit the sync's valid calls.
- **Spec:** the bearer-token jobs (sync, reminders, maintenance) are exempt from the 5-second database limit.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-reminders`: "Hourly sending job" gains a scenario for a crash after the SMTP send, and a new requirement makes every outbox email at-most-once.
- `release-sync`: "Catch-up mode" defines which `partial` runs count as fresh.
- `api-request-safety`:
  - "Request size and time limits" adds the chunked-body scenario and the jobs exemption from the 5-second limit.
  - A new requirement covers the guards on the internal revalidate endpoint.

## Impact

- **Go:**
  - `internal/mail/outbox.go`, for claiming and lease expiry.
  - `internal/catalogsync/lock.go` (`Fresh`).
  - `internal/api` body decoders: `decodeBody`, the unsubscribe decoder and `parseMode`.
  - Tests in all three packages.
- **TypeScript:** `app/api/internal/revalidate/route.ts`, plus a small shared limiter in `lib/`, with Vitest tests.
- **E2E:** `e2e/api` cases for the chunked `413` and the revalidate guards.
- **Docs:**
  - `docs/api.md` for the `413` and revalidate behaviour.
  - `docs/reminders.md` for the at-most-once outbox.
  - The sync docs, for `if_stale`.
- **Data:** no migration. The outbox already has a `failed` status, and sync runs already record `error` and per-source status.
- **Depends on:** the archived changes `add-daily-release-sync`, `add-passwordless-accounts`, `add-watchlist-and-reminders`, `add-docker-deployment` and `fix-auth-abuse-limits`.
- **Needs from the user:** nothing. There are no external accounts, keys or manual steps.
