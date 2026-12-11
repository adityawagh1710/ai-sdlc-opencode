# Tasks

Each fix is test-first: write the test, confirm it fails on the current code, fix, confirm it passes.

## 1. Go jobs and data

- [x] 1.1 G1 (D1): test in `internal/mail/outbox_test.go` that a run whose context is cancelled after the first send records it as sent and leaves the other rows `pending`, and that the next run sends them. Make `Deliver` claim one row at a time, record results with `context.WithoutCancel` and `AND status = 'sending'`. Verify with `go test -race ./internal/mail/`, including the property test.
- [x] 1.2 G4 (D2): test in `internal/reminders` that a failure for one user still queues and delivers the other users' digests, and `Run` returns an error. Make `Run` log and continue, returning the joined errors.
- [x] 1.3 G2 (D3): test in `internal/db` that two `Migrate` calls racing on a fresh database both succeed. Re-read `user_version` inside each migration's transaction.
- [x] 1.4 G3: test in `internal/sources/watchmode` that an empty or unmappable `/v1/sources` gives an incomplete batch with a note. Note it in `loadSources`.
- [x] 1.5 G6: test in `internal/reminders` that a status flip with `updated_at` equal to the saved watermark is recomputed. Use `>=`. This makes recompute rerun the watermark's own second, which exposed an existing bug: recompute reset a cap-deferred reminder's `due_at` to its original, already-past time, so it was marked skipped and never sent. Test that a deferral survives a recompute, and keep a later `due_at` when the target has not moved.
- [x] 1.6 G8: test in `internal/catalogsync` that a run whose heartbeat reports the lock lost stops with an error. Cancel the run's context when `Heartbeat` returns false.

## 2. Go API and mail

- [x] 2.1 S1 (D4): test that wrong-token calls to `/api/admin/sync` get `429` once their bucket is exhausted, and a valid call still succeeds. Charge them to a bad-token bucket.
- [x] 2.2 S3: test that a non-loopback `smtp://` server without STARTTLS is refused before `MAIL`. Require STARTTLS there, with `?starttls=optional` as the explicit opt-out for a private relay. Set it on Compose's `smtp://mailpit:1025`, since Mailpit offers no STARTTLS, and document it in `docs/auth.md`.
- [x] 2.3 A1: test that `PUT /api/me/platforms` with `{}` or `{"platforms":null}` gets `400 invalid_param` and leaves the saved list unchanged, and that `[]` returns `[]`. Reject a nil list in the handler.
- [x] 2.4 A2: test that `LogoutAll` gives up after the database timeout with `503`. Use `httpx.DBContext`.
- [x] 2.5 A3: test that `{"title_id":"abc"}` to `PUT /api/watchlist` and `PUT /api/reminders` gets `invalid_param`. Map JSON type errors in `decodeBody`.
- [x] 2.6 A4 (D5): test that `If-None-Match: *` on an unknown title gets `404` and on a known title `304`.
- [x] 2.7 A5: test that a failed health check writes a log line without internal detail in the response.

## 3. Front end

- [x] 3.1 T3: test that the sign-up step keeps email, display name and consent after a failed submit. Return the values from the action and use them as defaults.
- [x] 3.2 T5: test that a wrong code leaves focus on the first box. Focus it when the input is re-enabled in the invalid state.
- [x] 3.3 T1: test that a failed toggle of list A after a successful toggle of list B keeps B ticked. Roll back from the latest lists.
- [x] 3.4 T4: test that `hydrateWatchlist` keeps a pending id's optimistic state and the current message.
- [x] 3.5 T6: test that a failed fetch is not served from the cache on the next identical query. Throw on non-OK responses.
- [x] 3.6 T7: test that `?genre=drama&genre=thriller` shows the genre select as "All". Use the `length === 1` guard for genre and language.

## 4. Infrastructure and CI

- [x] 4.1 I1: make `check-scheduler.sh` fail on any `"outcome":"failed"` line. Check it against sample log lines.
- [x] 4.2 I2 (D7): make `restore-drill.sh` refuse a project other than `ott-ci` unless the first argument is `--live`, and restart `app` and `scheduler` on exit after a stop. Update `docs/deployment.md`.
- [x] 4.3 I3 (D7): blank the scheduler's unneeded secrets in `compose.yaml`. Add a runtime check that the scheduler has no `AUTH_SECRET`.
- [x] 4.4 I7: add uid, read-only root and `/tmp` checks for the scheduler to `check-runtime.sh`.
- [x] 4.5 I5: include `scripts/**/*.mjs` in Vitest coverage, and confirm the total stays at or above 80%.
- [x] 4.6 I6: add `timeout-minutes` to every job in `ci.yml` and `security.yml`, and stop cancelling in-progress runs on `main`.

## 5. Verify and ship

- [x] 5.1 Run lint, format, typecheck, the full Vitest suite with coverage, `go vet`, golangci-lint and Go coverage. Confirm TS and Go coverage are at or above 80%.
- [x] 5.2 Open the PR and confirm the full CI pipeline is green, including the docker job's runtime and scheduler checks.

## 6. Follow-ups from the review of PR #41

- [x] 6.1 `decodeBody` answers `invalid_body`, not `invalid_param` with an empty name, when the body itself is the wrong type.
- [x] 6.2 The reminders job stops before the next user once its context is cancelled.
- [x] 6.3 A send cut off by the run's own cancellation is left to its lease and marked failed, not retried.
- [x] 6.4 An unmoved scheduled reminder follows a same-date switch to another release, keeping its due time.
- [x] 6.5 Focus returns to the first code box only after a wrong code, not after a failed resend.
- [x] 6.6 `restore-drill.sh` sets its restart trap before stopping `app` and `scheduler`.
- [x] 6.7 `docs/api.md` and `docs/reminders.md` cover the wildcard 404, `invalid_body` and the platforms list rule.
- [x] 6.8 Design D4 describes the standalone `syncBadTokens` limiter.
