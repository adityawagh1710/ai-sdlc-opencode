# Tasks

## 1. Outbox sends at most once (`internal/mail`, D1)

- [x] 1.1 Rewrite `TestDeliverReclaimsAnAbandonedSend` in `internal/mail/outbox_test.go` as `TestDeliverNeverResendsAnAbandonedSend`. A row left in `sending` is not sent again inside its lease, and after the lease it is marked `failed`, not sent, with `Result.Failed` counting it. Verify it fails on the current code with `go test ./internal/mail/ -run Abandoned`.
- [x] 1.2 In `Deliver`, expire `sending` rows past their lease to `failed`, logging id and kind only, before claiming. Make `claim` select only `pending` rows. Verify that 1.1 passes and that `TestDeliverBacksOffThenFails` and `TestConcurrentDeliverSendsEachRowOnce` still pass with `go test -race ./internal/mail/`.
- [x] 1.3 Add a rapid property test: for any interleaving of enqueues, delivery runs, send outcomes (ok, temporary error, crash after send) and clock steps, the fake sender never receives the same row twice, and a row only reaches `sent` or `failed` after at most `MaxAttempts` sends. Verify with `go test ./internal/mail/ -run Property`.
- [x] 1.4 Add a test that a reminder whose email crashed mid-send is not sent again when `POST /api/admin/reminders` runs after the lease. Put it in `internal/api/reminders_job_test.go`, or in `internal/reminders` if delivery is driven from there. Verify with `go test -race ./internal/api/ ./internal/reminders/`.

## 2. `if_stale` retries after a source failure (`internal/catalogsync`, D2)

- [x] 2.1 Extend `TestFresh` in `internal/catalogsync/lock_test.go`:
  - A `partial` run with an `error` inside 20 hours is not fresh.
  - A `partial` run with `error` NULL is fresh.
  - `success` is still fresh.
  - Anything older than 20 hours is not fresh.

  Verify the first case fails on the current code.
- [x] 2.2 Change `Fresh` to `status = 'success' OR (status = 'partial' AND error IS NULL)`. Verify that 2.1 and every `internal/catalogsync` test pass with `go test -race ./internal/catalogsync/`.
- [x] 2.3 Add a test in `internal/catalogsync/run_test.go`:
  - A run where TMDB fails records a non-empty `error` and is not fresh.
  - A run where only the Watchmode budget runs out records `partial` with `error` NULL and is fresh.

  Verify with `go test ./internal/catalogsync/`.

## 3. Oversized bodies are 413 everywhere (`internal/httpx`, `internal/api`, D3)

- [x] 3.1 Add failing tests that send a chunked body over 16 KB with no `Content-Length` and expect `413` `payload_too_large` in the error envelope. Cover:
  - one `decodeBody` endpoint (`PUT /api/watchlist`);
  - the unsubscribe endpoint;
  - the sync trigger (`POST /api/admin/sync`).

  Verify they fail on the current code with `go test ./internal/api/ -run TooLarge`.
- [x] 3.2 Add `httpx.TooLarge(err)` with a unit test in `internal/httpx`. Use it in `decodeBody` and the unsubscribe decoder, and make `parseMode` report the too-large case so `AdminSync` answers `413`. Verify that 3.1 and all `internal/api` and `internal/httpx` tests pass with `go test -race ./internal/api/ ./internal/httpx/`.
- [x] 3.3 Add a Playwright case in `e2e/api` that streams a chunked body over 16 KB to `PUT /api/watchlist` and expects `413` `payload_too_large`. Verify with `npx playwright test e2e/api` against a production build.

## 4. Revalidate route guards (`app/api/internal/revalidate`, `lib/`, D4)

- [x] 4.1 Add `lib/token-bucket.ts`, a pure bucket with an injected clock. Write Vitest unit tests first, and a fast-check property: over any sequence of call times, the allowed calls in any 60 s window never exceed the burst plus the per-minute rate. Verify that `npm run test -- lib/token-bucket` fails first, then passes.
- [x] 4.2 Add Vitest tests for the route:
  - Every response has `Cache-Control: no-store`.
  - `Content-Length` over 16 KB gets `413` `payload_too_large`, and `revalidateTag` is not called.
  - Repeated wrong tokens get `401`, then `429` with `Retry-After`, in the error envelope.
  - A valid token still gets `204` after the bad-token bucket is empty.

  Verify they fail on the current code.
- [x] 4.3 Implement the guards in `route.ts` using the bucket at 10 per minute with a burst of 5. Verify that 4.2 passes and the existing `scripts/scheduler.test.ts` revalidate cases still pass with `npm run test`.
- [x] 4.4 Extend `e2e/api/sync.spec.ts` with a burst of wrong-token revalidate calls, followed by a valid-token call that gets `204`, and a check that responses carry `Cache-Control: no-store`. Verify with `npx playwright test e2e/api/sync.spec.ts` against a production build.

## 5. Docs (D5)

- [x] 5.1 Update the docs:
  - `docs/api.md`: the chunked `413`, the revalidate guards, and the jobs exemption from the 5-second limit.
  - `docs/reminders.md`: at-most-once outbox delivery, and what a `failed` row after a crash means.
  - `docs/sync.md`: which `partial` runs count as fresh for `if_stale`.

  Verify that the documented `curl` examples still run as written against `npm run dev`.

## 6. Integration

- [x] 6.1 Run `go test -race -coverprofile ./internal/...`, `npm run lint`, `npm run typecheck`, `npm run test`, `npm audit --audit-level=high` and the full Playwright suite against a production build. Verify that everything passes, coverage stays at or above 80% for Go and TS, and the full CI pipeline is green on the pull request.
- [x] 6.2 Run `openspec validate harden-jobs-and-sync --strict` and verify it passes.

## Workflow follow-up

- After the pull request merges, sync the `release-reminders`, `release-sync` and `api-request-safety` deltas into the main specs and archive the change.
