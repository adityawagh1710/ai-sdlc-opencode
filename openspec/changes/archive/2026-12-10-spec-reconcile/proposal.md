## Why

The spec audit found places where the code is right but the spec is stale (group B), and behaviour that no spec describes (group C). Until the specs match, they can't be trusted as the reference for reviews or later changes. This is the last of the four follow-ups from that audit.

## What Changes

Spec-only. No code, test or config changes.

Group B, where the spec now follows the code:
- Performance budgets stay 50, 20 and 30 ms, but CI enforces them with 2x headroom (`PERF_BUDGET_FACTOR=2`). Calendar month counts come from one read transaction with two indexed queries, not one query.
- `GET /api/health` also returns `sync: "ok" | "stale"`. The page cap is 10,000. Unknown-parameter rejection applies to the catalog read endpoints.
- The "Sometime this month" link opens browse with the calendar's current filters.
- Fallback artwork is for posters. A missing backdrop hides the hero, and the poster loads with high priority instead.
- The save-to-list picker code loads on first hover, focus or open, never for signed-out visitors. The button is named "Save {title} to a list".
- When the Watchmode budget runs out, the source status is `budget_exhausted` and the run is `partial`.
- The read-only container also has a writable `/tmp` tmpfs.

Group C, where behaviour is now specified:
- A per-user limit of 60 writes a minute on watchlist, list, reminder and platform-preference endpoints.
- Server-side page renders bypass the per-IP read limits with an internal token.
- Reminders more than 24 hours overdue are skipped, and suppressed reminders stay suppressed after re-enabling emails.
- `AUTH_SECRET_PREVIOUS` keeps codes and unsubscribe links valid during a secret rotation.
- A deleted account's data can stay in backups for up to 7 days.
- `X-Test-Clock-Offset` shifts the reminders job clock only when `NODE_ENV=test`.

Already settled elsewhere, so not in this change:
- The home "My watchlist" row was fixed in code by `fix-list-removal-bugs`.
- The long-job timeout exemption was added by `harden-jobs-and-sync`.
- The "Data may be out of date" notice is already in `local-deployment`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-catalog`: read latency budget, health `sync` field, page cap
- `release-calendar`: month-count queries and budget, "Sometime this month" link
- `release-browsing-ui`: imagery fallback for a missing backdrop
- `watchlist`: save-to-list picker loading and name
- `release-sync`: Watchmode budget status
- `api-request-safety`: unknown parameters on catalog endpoints, per-user write limit, internal read token
- `release-reminders`: overdue and suppressed reminders, test clock offset
- `passwordless-auth`: secret rotation
- `account-privacy`: deleted data in backups
- `local-deployment`: `/tmp` tmpfs in the hardened runtime

## Impact

- Specs only. Code, tests, docs and CI are unchanged.
- Depends on `fix-auth-abuse-limits` (#33), `fix-list-removal-bugs` (#34) and `harden-jobs-and-sync` (#35, #36), all merged. The deltas build on the specs as they stand after those changes.
- Needs no external account, API key or manual step.
