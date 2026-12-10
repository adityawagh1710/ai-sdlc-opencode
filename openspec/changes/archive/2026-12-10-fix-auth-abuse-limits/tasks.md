# Tasks

## 1. Verify lockout ends on schedule (`internal/auth`, D1)

- [x] 1.1 Add a failing test in `internal/auth/signin_test.go`. It makes 20 failures, keeps sending wrong codes every 10 minutes for 24 hours, then sends a correct fresh code 24 hours after the first failure, and expects success. Verify it fails on the current code with `go test ./internal/auth/ -run Verify`.
- [x] 1.2 Change `Service.Verify` so a locked address returns the generic failure without calling `VerifyCode` or `RecordVerifyFailure`, keeping the `locked=true` log line. Verify that 1.1 and the existing lock test (`signin_test.go:57`) pass.
- [x] 1.3 Add a rapid property test: for any sequence of attempts, the number of recorded `verify_failed` events in any 24-hour window never exceeds 20. Verify with `go test ./internal/auth/ -run Property`.
- [x] 1.4 Extend `e2e/api/auth.spec.ts`: after 20 failures, further wrong attempts and a correct code all get `400` `invalid_code` in the error envelope. Verify with `npx playwright test e2e/api/auth.spec.ts` against a production build.

## 2. Per-IP code-request window crosses midnight (`internal/auth`, D2)

- [x] 2.1 Add a failing test in `internal/auth/limits_test.go`. It sends 5 code requests from one IP between 23:40 and 23:59 UTC and a sixth at 00:05 UTC, and expects a positive retry-after. Verify it fails on the current code.
- [x] 2.2 Change the per-IP check to count events matching the hashes for the days of `now` and `now - IPCodeLimit.Window` (fixed SQL with `ip_hash IN (?, ?)`), still recording under today's hash. Verify that 2.1 and all existing `limits_test.go` tests pass.
- [x] 2.3 Add a rapid property test: for any request times, the number of allowed requests per IP in any 60-minute window is at most 5, including windows that span 00:00 UTC. Also check that the stored hash for one IP differs between two UTC days. Verify with `go test ./internal/auth/ -run Property`.

## 3. Admin jobs authenticate before rate limiting (`internal/api`, D3)

- [x] 3.1 Add failing tests in `internal/api/maintenance_test.go` and `internal/api/reminders_job_test.go`. Each sends 20 no-token calls (expecting `401`, then `429`, in the error envelope), then a valid-token call, and expects it not to get `429`. Verify they fail on the current code.
- [x] 3.2 Reorder `AdminMaintenance` and `AdminReminders`: run the request checks, then the jobs-disabled check, then `authorized()`. Bad tokens charge a per-route failure limiter (`401`, or `429` with `Retry-After` once it is empty), and valid tokens charge a per-route success limiter. Verify that 3.1 passes and the existing wrong-token and `job_running` tests still pass.
- [x] 3.3 Add a test that valid-token calls beyond the allowance get `429` `rate_limited` with `Retry-After`, and that using up the reminders route's budget leaves maintenance unaffected. Verify with `go test ./internal/api/`.
- [x] 3.4 Add a Playwright case in `e2e/api/maintenance.spec.ts`: a burst of no-token calls followed by a jobs-token call that succeeds. Verify with `npx playwright test e2e/api/maintenance.spec.ts` against a production build.

## 4. Rate-limit spec and docs for the local default (D4)

- [x] 4.1 Add a test in `internal/httpx/httpx_test.go` (if not already covered): with no trusted proxies, a forged `X-Forwarded-For` is ignored and the request is keyed to the peer. Verify with `go test ./internal/httpx/`.
- [x] 4.2 In `docs/api.md` ("Client IP and rate limiting"), link to the `api-request-safety` requirement and document that admin jobs authenticate before rate limiting. Verify that the documented `curl` examples still run as written against `npm run dev`.

## 5. Integration

- [x] 5.1 Run `go test -race -coverprofile ./internal/...`, `npm run lint`, `npm run typecheck`, `npm run test` and the full Playwright suite against a production build. Verify that everything passes, coverage is still at least 80% for Go and TS, and the full CI pipeline is green on the pull request.
- [x] 5.2 Run `openspec validate fix-auth-abuse-limits --strict` and verify it passes.

## Workflow follow-up

- Archive the change after the pull request is merged, and sync the `passwordless-auth` and `api-request-safety` deltas into the main specs.
