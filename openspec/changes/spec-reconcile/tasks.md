# Tasks

## 1. Check catalog, calendar and UI statements against the code

- [x] 1.1 Confirm `page` above 10,000 returns `400` `invalid_param`, and the health body includes `sync` with `stale` on a fresh database. Name the existing Go tests in `internal/releases` and `internal/api` that prove each, or check with `curl` against `localhost:3000`.
- [x] 1.2 Confirm CI sets `PERF_BUDGET_FACTOR=2`, the `internal/releases` perf tests apply it to all three budgets, and the calendar runs its two count queries in one read transaction.
- [x] 1.3 Confirm the "Sometime this month" link carries only the calendar's platform, genre, language and type filters, and a title without a backdrop renders no hero and a priority poster. Name the Vitest or Playwright tests that prove each.
- [x] 1.4 Confirm the picker trigger is named "Save {title} to a list", its module loads on `pointerover` or `focusin`, and signed-out pages ship no picker code. Name the tests that prove each.

## 2. Check API, sync, reminder and auth statements against the code

- [x] 2.1 Confirm the three catalog read endpoints reject unknown parameters, and the watchlist and lists endpoints ignore them.
- [x] 2.2 Confirm the 60-a-minute per-user write limit covers the watchlist, list, reminder, reminder-email and platform-preference writes and not their reads, and the internal read secret bypasses only the per-IP catalog limits. Name the tests that prove each.
- [x] 2.3 Confirm Watchmode reports `budget_exhausted` and the run is `partial`. Confirm reminders more than 24 hours overdue become `skipped`, suppressed reminders stay suppressed after re-enabling, and `X-Test-Clock-Offset` is ignored outside `NODE_ENV=test`.
- [x] 2.4 Confirm `AUTH_SECRET_PREVIOUS` validation, and that codes and unsubscribe tokens verify under the previous secret. Name the `internal/config`, `internal/auth` and `internal/reminders` tests that prove it.
- [x] 2.5 Confirm backups keep 7 snapshots, the privacy page states the 7-day retention, and `compose.yaml` gives the read-only container a `/tmp` tmpfs.
- [x] 2.6 For any statement in 1.1 to 2.5 that the code does not match, correct the delta spec. List any statement no test pins in the PR description as a follow-up; do not add code in this change.

## 3. Validate and land

- [x] 3.1 Run `openspec validate spec-reconcile --strict` and `openspec validate --specs`.
- [ ] 3.2 Open the PR, which changes OpenSpec files only and no secrets, `.env` files or `data/releases.db`, and confirm the full CI pipeline is green, with Go and TS coverage still at or above 80%.
