# Tasks

## 1. Schema

- [x] 1.1 Add migration 005 (`watchlist`, `reminders`, `reminder_sends`, `user_platforms`, `users.reminder_emails_enabled`, `job_lock`, indexes and cascades); verify `go test ./internal/db` runs migrations 001-005 twice and `user_version` is 5, and that deleting a user cascades to all four new tables

## 2. Watchlist and platform preferences

- [x] 2.1 Implement `internal/watchlist` (idempotent add, preferred-platform validation, 500 cap in-transaction, remove with reminders, `ids_only` listing) and routes; verify unit tests for each scenario in `specs/watchlist` and Playwright API tests for 401, 404, 400 and 409
- [x] 2.2 Implement `internal/prefs` and `/api/me/platforms` (allow-list, max 20, replace semantics) and extend account export and deletion to include preferences; verify unit tests and an export test containing the platform list
- [x] 2.3 Implement the per-user write rate limit (60/min) for watchlist, reminders and preferences; verify a unit test returning 429 on the 61st write

## 3. Reminder scheduling

- [x] 3.1 Implement the pure `target()` and `dueAt()` functions (preferred platform, day precision, non-stale, 09:00 IST, offsets, past-offset skip); verify table tests and rapid properties for platform choice and 09:00 IST alignment
- [x] 3.2 Implement `PUT/GET/DELETE /api/reminders` (offset validation, auto-add to watchlist, 50-title cap, waiting/paused/scheduled states); verify unit tests for every scenario in the manage, limit and send-time requirements
- [x] 3.3 Implement recompute from `release_changes` and status flips (date_changed and date_announced notes, re-arm only when moved later, pause on stale); verify unit tests for the postponement, announcement and stale scenarios

## 4. Sending job and emails

- [x] 4.1 Implement the job runner (DB `job_lock`, claim-then-send transaction per user, `reminder_sends` ledger, suppression for opted-out users, >24 h overdue skip) and `app/api/admin/reminders/route.go` with `JOBS_TOKEN`; verify unit tests for 401, 409, suppression and overdue skip
- [x] 4.2 Implement digests and the 5-per-IST-day cap with carry-over to the next day; verify unit tests for the three-together and cap-reached scenarios
- [x] 4.3 Implement reminder email templates (escaped text, detail links, change/announced notes) with `List-Unsubscribe` and `List-Unsubscribe-Post` headers; verify template tests and a header test
- [x] 4.4 Add a rapid model-based property test over random sequences of date changes, job runs and simulated crashes; verify at-most-once per (reminder, target), eventual delivery of due non-suppressed reminders, and no IST day above the cap
- [x] 4.5 Implement unsubscribe tokens, `POST /api/reminders/unsubscribe` (one-click form and JSON, no session, idempotent, per-IP limit) and `app/unsubscribe/page.tsx` (GET shows confirm only); verify unit tests and a rapid property that any single-byte change invalidates a token
- [x] 4.6 Add the test-only clock offset (honoured only with `NODE_ENV=test`) and document the hourly crontab lines for reminders and maintenance in `docs/reminders.md`; verify a unit test that the offset is ignored in production mode

## 5. UI

- [x] 5.1 Add `WatchlistProvider` in its own Suspense boundary and the optimistic `WatchlistButton` on cards, hero and detail with rollback toast and signed-out redirect-back; verify Vitest tests and a Playwright test with a forced 500 that the state reverts
- [x] 5.2 Add the reminder bell with offset picker on the detail page, showing next send times in IST and waiting/paused states; verify Playwright tests for setting, changing and clearing reminders
- [x] 5.3 Add home rows "My watchlist" and "New on your platforms" (or the choose-platforms prompt) as per-user Suspense regions; verify Playwright tests for signed-out, no-preferences and with-preferences states
- [x] 5.4 Add account sections for watchlist management, reminder settings, platform preferences and the reminder email on/off switch; verify Playwright tests and axe with no serious or critical violations

## 6. End-to-end and CI gate

- [x] 6.1 Add Playwright end-to-end flows with Mailpit and the fake sync: set reminders, advance the clock, run the job, assert one digest with headers, postpone via fake sync, assert "Date changed" email, one-click unsubscribe, assert suppression; verify all pass
- [x] 6.2 Confirm the Lighthouse budgets for `/` and `/browse` still pass when signed in, and that catalog content is not delayed by watchlist data; verify in the CI `perf` job
- [ ] 6.3 Confirm the full CI pipeline is green for this change: lint, unit, perf, e2e and security pass, and TypeScript and Go coverage are both at least 80%; verify on the pull request checks page
