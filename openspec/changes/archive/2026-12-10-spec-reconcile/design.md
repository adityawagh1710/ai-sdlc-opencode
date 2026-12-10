# Design

## Context

The audit compared all 14 specs with the code. Three earlier changes fixed the code bugs (group A). This change covers the rest: places where the spec is stale (group B) and behaviour no spec describes (group C). Every behaviour written here was checked against the code on `main` at `e4e2182`. Each delta describes what the code already does.

## Goals / Non-Goals

**Goals:**
- Every spec statement in the affected requirements matches the code on `main`.
- Behaviour users or operators can observe (limits, headers, retention, rotation) has a requirement with scenarios.

**Non-Goals:**
- Changing any code, test, CI setting or doc.
- Adding new behaviour. A month-only browse filter or fallback backdrop art would each need their own change.

## Decisions

**D1. The specs follow the code for all four disputed items.** The user chose this for each:
- **Perf budget:** CI enforces the budgets with 2x headroom (`PERF_BUDGET_FACTOR=2` in `internal/releases` perf tests); local runs enforce them as written. The alternative, enforcing 1x on shared runners, would make CI flaky.
- **"Sometime this month" link:** it opens browse with the calendar's current filters. Browse has no month-only filter, and adding one would be new behaviour.
- **Missing backdrop:** the detail page shows no hero, and the poster takes the high-priority load. Fallback art stays for posters only.
- **Picker loading:** picker code loads on the first hover, focus or open. Warming the module on intent removes the delay on open, and signed-out visitors still download nothing.

**D2. Calendar counts are "one read transaction of two indexed queries".** `internal/releases` runs the per-day counts and the month-only count separately inside one read transaction, so both see the same snapshot. Merging them into one query would gain nothing visible. The 30 ms budget covers the pair.

**D3. Limits and secrets are specified by behaviour, not mechanism.**
- The per-user write limit lives in `internal/api` (watchlist, platform-preference, lists, reminders and reminder-email handlers) on top of `internal/httpx` token buckets.
- The internal read secret is in `internal/httpx`.
- Secret rotation is configured in `internal/config` and verified in `internal/auth` and `internal/reminders`.

The specs give the observable rules: who is limited, what the response is, and when a secret is accepted. Header names and env generation stay out of them, except `AUTH_SECRET_PREVIOUS`, which operators must set.

**D4. Test-only behaviour is specified.** `X-Test-Clock-Offset` (`internal/api`) changes job behaviour, so the spec states that it applies only with `NODE_ENV=test` and that the header is ignored otherwise. That makes its safety property testable.

**D5. Backup retention goes under Account deletion in `account-privacy`.** The privacy notice already promises it, and `scheduled-operations` "Nightly backups" already keeps 7 snapshots (`internal/maintenance`). Putting it under deletion ties the user-facing promise to the mechanism.

**D6. Items settled elsewhere are left out.**
- The home "My watchlist" row was fixed in code by `fix-list-removal-bugs`.
- The long-job timeout exemption was added by `harden-jobs-and-sync`.
- The health `503` body and the "Data may be out of date" notice already match the specs.

## Risks / Trade-offs

- **A spec now promises behaviour that no test pins**, such as "Other endpoints ignore unknown parameters" or the picker loading on hover. Mitigation: the tasks check each statement against the code or an existing test before archiving, and record any untested statement.
- **Writing the code's current behaviour down also blesses it.** Mitigation: the four disputed items were decided by the user. The rest are limits and guards that the earlier changes already reviewed.
