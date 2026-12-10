# Design

## Context

See proposal.md (Why) for the motivation. The relevant current state:

- `internal/auth` `Service.Verify` (`signin.go`) checks `VerifyLocked`. Then, on any non-success, including when the address is already locked, it calls `RecordVerifyFailure`. The lock is a rolling count over `auth_events` (`VerifyFailCap = {20, 24h}`). Each failure recorded while locked therefore keeps the count at 20 or more.
- `internal/auth` `ipHash` derives an HMAC key from `AUTH_SECRET` plus the UTC date. A rolling count over `ip_events` matches one hash only, so events from the previous UTC day become invisible at 00:00 UTC. The per-day key exists for privacy: hashes can't be linked across days.
- `internal/api` `AdminMaintenance` and `AdminReminders` call `httpx.RateLimit(jobsLimiter)` (10/min, burst 5, keyed by client IP) before `authorized()`. Both routes share one limiter. With `TRUSTED_PROXIES` empty, every caller is `127.0.0.1`.
- `internal/httpx` `ClientIP` trusts `X-Forwarded-For` only from configured proxies. Next.js passes a client-sent `X-Forwarded-For` through unchanged, so trusting loopback by default would allow spoofing (`docs/api.md`, "Client IP and rate limiting").

## Goals / Non-Goals

**Goals:**
- Make each limit behave as the spec states, without weakening any protection or storing raw IPs.
- Keep every fix inside the `internal/` package that already owns the logic.

**Non-Goals:**
- Real per-client rate limiting in the default local deployment. That would require Next.js to set a trusted client address itself, and is deferred until public hosting is in scope.
- Changing any limit value (20/24h, 5/h, 10/min).
- `POST /api/admin/sync`. Its database-backed limit already runs after the token check.

## Decisions

### D1. Locked attempts are rejected without being recorded (`internal/auth`)
When `VerifyLocked` returns true, `Verify` returns the generic failure without calling `VerifyCode` or `RecordVerifyFailure`. The response, timing class and log line (`locked=true`) stay as they are.
- *Why:* this matches the spec text, where the lock lasts until 24 hours after the first failure. Recording attempts made while locked serves no purpose, because the cap has already been reached.
- *Alternative considered:* a fixed lock-until timestamp per address. This needs a new column and duplicates the rolling-window model. Rejected.
- *Note:* sending wrong codes while locked still does no work and leaks nothing. Code-request limits (5/h, 10/day) still bound how many codes exist to guess.

### D2. The per-IP count checks the hashes for both days the window touches (`internal/auth`)
Keep the per-UTC-day key, so stored hashes still can't be linked across days. In the IP check, compute the hash for the day of `now` and, when it is a different day, for the day of `now - IPCodeLimit.Window`. Count events that match either hash (`ip_hash IN (?, ?)`), and record new events under today's hash only.
- *Why:* the window becomes continuous across 00:00 UTC, and the privacy property is kept.
- *Alternative considered:* one stable key for all time. That makes every request from an IP linkable forever, which works against the data-minimisation intent of `account-privacy`. Rejected.
- *Alternative considered:* rotating the key by hour. This has the same boundary bug at every hour. Rejected.
- `countIPEvents` stays a fixed SQL string, now with two placeholders. When both days are the same, the same hash is passed twice.

### D3. Admin jobs authenticate first, with a separate bucket for failures (`internal/api`)
The new order for `AdminMaintenance` and `AdminReminders` is:
1. `CheckRequest`
2. jobs-disabled check
3. `authorized()` (constant time)
4. on failure, charge `jobsFailLimiter` (same 10/min, burst 5) and return `429` if it is empty, otherwise `401`
5. on success, charge `jobsLimiter`

Each route gets its own pair of limiters, so a reminders run never uses up maintenance's budget.
- *Why:* only valid-token calls can use up the scheduler's allowance, and guessing tokens is still throttled.
- *Alternative considered:* drop the limiter for authenticated calls. Rejected, because the spec requires a limit and a valid-token loop should still be bounded.
- *Deviation recorded:* the jobs-disabled `503` now comes before the rate limit. It reveals only that `JOBS_TOKEN` is unset, which the endpoint already reveals today.

### D4. The spec describes the loopback default as it really works; no code change (`internal/httpx`)
The `api-request-safety` delta states that with no trusted proxies, all browser traffic shares the direct peer's bucket. It keeps per-client buckets for deployments that configure trusted proxies. `docs/api.md` already documents this behaviour and stays as it is, apart from a cross-reference to the spec.
- *Why:* trusting loopback by default would let any client choose its own bucket through `X-Forwarded-For`, which is worse than one shared bucket. For a personal, local-only app, one shared bucket is the safe default.
- *Alternative considered:* have `proxy.ts` overwrite `X-Forwarded-For` with the socket address. Next 16 doesn't give proxy code a reliable socket address, so this needs a spike, and it only matters once the app is public. Deferred (see Non-Goals).

## Risks / Trade-offs

- [The lock now ends on schedule, so an attacker can make another 20 guesses each day] → This is the behaviour the spec intends. Combined with the 10-codes-per-day cap and 10-minute codes, the chance of guessing a code in a day stays about 20 in 10^6.
- [`ip_events` rows written before the deploy use the same per-day key] → No migration is needed. D2 reads them correctly, and the retention clean-up purges them after 24 hours.
- [Two limiters per admin route adds a little state] → They are fixed-size in-memory buckets and are tested like the existing ones.
- [The shared bucket in local deployments stays] → Documented and specified. It is revisited when public hosting comes into scope.

## Migration Plan

Deploy as normal. No schema or config changes. Rollback means reverting the commit. No data has to be undone, because `auth_events` and `ip_events` keep the same shape.
