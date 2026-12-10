# Design

## Context

- **Outbox (`internal/mail/outbox.go`):**
  - `claim` sets due rows to `sending` with `next_attempt_at = now + sendLease` (2 minutes). It picks rows `IN ('pending', 'sending')`, so a row stuck in `sending` is claimed again once the lease passes.
  - `Deliver` sends, then records `sent`, `pending` with backoff, or `failed`.
  - The table already allows `failed`.
- **Catch-up (`internal/catalogsync/lock.go`):**
  - `Fresh` counts any `success` or `partial` run that finished in the last 20 hours.
  - `run.go` writes every source failure and every failed step into `sync_runs.error`.
  - An exhausted Watchmode budget only sets that source's status to `budget_exhausted`, which makes the run `partial` with no `error`.
- **Body size:** `httpx.CheckRequest` returns `413` when `Content-Length` is over 16 KB, and otherwise wraps the body in `http.MaxBytesReader`. A chunked body that grows past 16 KB fails inside the JSON decode, and these readers turn that failure into `400`:
  - `decodeBody` (`internal/api/accounts.go`), used by every JSON write endpoint.
  - The unsubscribe decoder (`reminders_job.go`).
  - `parseMode` (`sync.go`).
- **Revalidate route:** `app/api/internal/revalidate/route.ts` is a TypeScript route. `scripts/scheduler.mjs` calls it after a sync that changed data. It only checks the token.
- **Long jobs:** the sync, reminders and maintenance jobs run without `httpx.DBContext`. That is intended, but the spec doesn't say so.

## Goals / Non-Goals

**Goals:**
- No email is ever sent twice, even after a crash at the worst moment.
- An hourly `if_stale` check retries after any real source or step failure, but not after a deliberate budget stop.
- Every JSON body reader answers `413` for an oversized body.
- The revalidate route gets the same guards as the Go admin routes.

**Non-Goals:**
- No exactly-once delivery. SMTP cannot confirm a send atomically with our database write.
- No new migration, status value or table.
- No per-client keying for the revalidate limiter. Without trusted proxies, every caller shares one peer address anyway; see `api-request-safety` "Client IP without trusted proxies".

## Decisions

### D1: Expire stale `sending` rows to `failed`; claim only `pending` (`internal/mail`)
- At the start of `Deliver`, one statement marks expired `sending` rows `failed`: `UPDATE email_outbox SET status = 'failed' WHERE status = 'sending' AND next_attempt_at <= ? RETURNING id, kind`. Each row is logged with its id and kind, never the address.
- `claim` then selects only `status = 'pending'`.
- Known failures keep their retry path, because `Deliver` already sets them back to `pending` with backoff.
- Alternative: resend once more. Rejected by the user's decision and the spec's "no duplicates". A lost sign-in code costs the user one more request.

### D2: Fresh means `success`, or `partial` with no error (`internal/catalogsync`)
- `Fresh` becomes `status = 'success' OR (status = 'partial' AND error IS NULL)`.
- This relies on the existing rule that every source or step failure writes to `error`. A test pins that rule.
- Alternative: parse `summary_json` per source. Rejected because `error` already captures source and step failures in one place. The JSON is display detail.
- Alternative: count only `success`. Rejected, because budget-limited days would re-sync every hour.

### D3: One helper maps an oversized body to 413 (`internal/httpx`)
- Add `httpx.TooLarge(err) bool`, which uses `errors.As` with `*http.MaxBytesError`.
- `decodeBody` and the unsubscribe decoder answer `413` `payload_too_large` when it is true.
- `parseMode` returns an error kind instead of a bool, so `AdminSync` can tell `413` apart from `400`.
- Alternative: buffer and measure each body before decoding. Rejected as more code for the same result, since `MaxBytesReader` already enforces the limit.

### D4: The revalidate route gets a small in-process limiter (`lib/`)
- Add `lib/token-bucket.ts`, a pure token bucket with the clock passed in, so it can be unit-tested and property-tested with fast-check.
- The route uses one module-level bucket for bad tokens, at 10 per minute with a burst of 5, matching the Go job gate. Valid-token calls never touch it.
- Every response sets `Cache-Control: no-store`. A `Content-Length` over 16 KB gets `413` before the token is checked. The body is never read.
- Alternative: move the route to Go, to reuse `httpx`. Rejected, because `revalidateTag` exists only in the Next.js runtime.

### D5: Long jobs are exempt from the 5-second limit (spec only)
- No code change. The spec now names the three bearer-token jobs as exempt. They are already bounded by their own locks: the sync lock TTL with heartbeat, and the job locks.

## Risks / Trade-offs

- **A crash between the SMTP accept and the `sent` write loses that email's "sent" record.** It shows as `failed`, though the user did get it. → It is logged by id. Failed rows are visible to operators, and nothing is resent.
- **A crash before SMTP accepted the message also drops it.** → A reminder is missed, or a sign-in code must be re-requested. This is the cost of at-most-once, and the user accepted it.
- **The revalidate limiter resets when the process restarts.** → That is acceptable for a local, token-gated route. The token check stays constant-time.
- **A future step error that forgets to write `error` would count as fresh.** → A test asserts that every `partial` status path either writes `error` or is a deliberate stop.
