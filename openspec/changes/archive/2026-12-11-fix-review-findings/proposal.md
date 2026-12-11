# Proposal

## Why

A deep review of `main` at `b207c9b` produced 25 verified findings (report: `.claude/PRPs/reviews/repo-b207c9b-review.md`). None is critical or high. Two are medium:
- **G1, lost emails.** The outbox claims a whole batch up front. If the caller's context ends mid-batch, the rows not yet reached stay `sending` and are later marked `failed` without ever being sent. Reminder digests are already recorded as sent, so they are lost.
- **T3, sign-in form wipes input.** After a failed sign-up or sign-in, React 19 resets the form, so the email, display name and consent box are cleared while the error shows.

The other 23 are low: hardening, consistency with the specs, and CI or script gaps.

## What Changes

- **Outbox (G1):** delivery claims one row at a time, so a cancelled run leaves unattempted emails `pending`. Results are recorded even when the run's context has ended, and only for rows still `sending`.
- **Reminders job (G4):** one user's error no longer stops the run for later users or skips delivery. Errors are logged and returned together at the end.
- **Migrations (G2):** each migration re-reads the schema version inside its transaction, so two processes opening a fresh database don't both apply it.
- **Watchmode (G3):** an empty or unmappable source list marks the batch incomplete, so nothing is staled.
- **Recompute (G6):** the status watermark uses `>=`, so a change in the same second is not missed.
- **Sync heartbeat (G8):** a run that loses its lock stops instead of writing alongside the new holder.
- **API:**
  - S1: `/api/admin/sync` limits wrong-token calls in their own bucket, as the spec requires.
  - S3: STARTTLS is required for non-loopback `smtp://` servers. `?starttls=optional` opts a private relay out, and Compose sets it for Mailpit.
  - A1: `PUT /api/me/platforms` without `platforms` is rejected.
  - A2: `LogoutAll` gets the 5-second database timeout.
  - A3: a wrongly typed body field is `invalid_param`.
  - A4: `If-None-Match: *` on an unknown title is `404`.
  - A5: a failed health check is logged.
- **Front end:**
  - T1: a failed list toggle rolls back only that list.
  - T3: the email step keeps what the user typed after an error.
  - T4: a refresh keeps in-flight bookmark changes and the rollback toast.
  - T5: focus returns to the first code box after a wrong code.
  - T6: failed suggestion fetches are not cached.
  - T7: the genre and language selects show "All" when the URL has several values.
- **Infrastructure:**
  - I1: the scheduler check fails on any failed job outcome.
  - I2: the restore drill refuses to run on a project other than `ott-ci` without `--live`, and restarts the stack if a step fails.
  - I3: the scheduler container no longer receives the session secret or provider keys.
  - I5: `scripts/*.mjs` count toward TypeScript coverage.
  - I6: every CI job has a timeout, and runs on `main` are not cancelled by a newer push.
  - I7: the runtime check covers the scheduler container too.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-reminders`:
  - "Hourly sending job" covers one user's failure.
  - A new requirement keeps unattempted emails queued when a delivery run stops early.
- `release-sync`: a new requirement treats an empty Watchmode source list as a partial fetch.
- `platform-preferences`: "Manage platform preferences" rejects a missing list.
- `api-request-safety`: "Uniform error envelope" covers a wrongly typed body field.
- `release-catalog`: "Read responses support HTTP caching" covers `If-None-Match: *` on an unknown title.
- `passwordless-auth`: a new requirement keeps typed values after an email-step error and returns focus after a wrong code.

## Impact

- **Go:**
  - `internal/mail` (outbox, SMTP).
  - `internal/reminders` (job, recompute).
  - `internal/db/migrate.go`.
  - `internal/sources/watchmode`.
  - `internal/catalogsync` (heartbeat).
  - `internal/api`: sync, accounts, watchlist, catalog.
- **TypeScript:**
  - `components/auth`.
  - `components/watchlist/SaveToListMenu.tsx`.
  - `lib/watchlist/store.ts`.
  - `lib/search/suggest.ts`.
  - `components/browse/FilterBar.tsx`.
- **Infrastructure:**
  - `compose.yaml`.
  - `scripts/` (check-scheduler, check-runtime, restore-drill).
  - `vitest.config.ts`.
  - `.github/workflows/ci.yml` and `security.yml`.
  - `docs/deployment.md`.
- No schema migration. No new dependencies.
