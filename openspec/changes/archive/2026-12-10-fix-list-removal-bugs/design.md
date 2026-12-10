# Design

## Context

- `internal/watchlist` owns list membership:
  - `Remove` acts on the default list.
  - `RemoveItem` acts on one named list.
  - Both end in `removeItemTx`, which deletes the row and then runs `releaseOrphans`. That drops reminders and the preferred platform once a title is on none of the user's lists.
- Neither function checks that the title exists, so the handlers in `internal/api` (`DeleteWatchlist`, `DeleteListItem`) always answer `204`.
- `watchlist_items.title_id` references `titles(id) ON DELETE CASCADE` (migration 006). An item can never point at a missing title.
- The account page (`components/watchlist/PersonalSections.tsx`) reads `GET /api/watchlist?scope=all` but removes with `DELETE /api/watchlist?title_id=`. The home row (`components/watchlist/PersonalRows.tsx`) renders every entry from the same `scope=all` read.
- `lib/watchlist/group.ts` `groupEntries` already splits entries into "Coming up" (soonest first, undated last) and "Out now" for the list pages.

## Goals / Non-Goals

**Goals:**
- Make every removal path match what the page showing it lists.
- Return `404` for unknown titles on every `DELETE` that names a title.
- Use one definition of "upcoming" for list pages and the home row.

**Non-Goals:**
- No undo or confirmation on the account page. It stays a direct action, as it is today.
- No change to the default-list toggle on cards, or to list-page removal with undo.
- No other audit findings: jobs and sync hardening and spec reconciliation are separate changes.

## Decisions

### D1: One transactional "remove everywhere" in `internal/watchlist`
- Add `RemoveEverywhere(ctx, w, userID, titleID) (bool, error)`. It works in one transaction:
  1. `checkTitle`.
  2. Delete the title from every list the user owns, with `DELETE ... WHERE title_id = ? AND list_id IN (SELECT id FROM watchlists WHERE user_id = ?)`.
  3. `releaseOrphans`.
- Alternative: have the client call `DELETE /api/lists/<id>/items/<title>` once per list. Rejected, because it isn't atomic, a partial failure leaves the title half-removed, and it needs the list ids up front.

### D2: `scope=all` on the existing `DELETE /api/watchlist`, strictly validated
- This mirrors `GET /api/watchlist?scope=all`, so the account page reads and removes through the same scope. No new route file is needed.
- `DeleteWatchlist` accepts no `scope` or `scope=all`. Any other value is `400` `invalid_param`.
- This is stricter than `GET`, which ignores unknown `scope` values. The deviation is deliberate: a typo on a destructive call should fail loudly, not fall back to the default list.
- Alternative: a new `DELETE /api/watchlist/all` route. Rejected as one more Go route package for the same resource.

### D3: The title-exists check runs inside the removal transaction
- `Remove` and `RemoveItem` call `checkTitle` inside their transaction, after the list ownership check. That way another user's list still returns "No such list" first, so list ids reveal nothing.
- `DeleteWatchlist` maps errors through `writeListError`, as `DeleteListItem` already does. `ErrTitleNotFound` becomes `404` `not_found`.
- An existing title that is not on the list stays `204`, so retries remain idempotent.
- There is no risk of stranding a saved item: the `ON DELETE CASCADE` foreign key means a saved item always has its title.

### D4: The home row reuses `groupEntries(...).comingUp`
- `PersonalRows` shows `groupEntries(data.entries, data.now).comingUp`, and "See all" points at `/lists`.
- "Upcoming" here includes undated (month-precision or TBA) titles, placed last. This is a reading of the source spec's "upcoming titles", recorded as a decision: an undated saved title is still to come, and the list pages already treat it that way.
- Alternative: `lib/catalog/group.ts` `earliestUpcoming`. Rejected, because it counts only day-precision dates and would hide month and TBA titles from the row.

### D5: The account page keeps its non-optimistic Remove
- Remove calls `DELETE /api/watchlist?title_id=<id>&scope=all`. On success it drops the entry and its reminders from local state, refreshes, and says "Removed from all your lists."
- On failure the entry stays and the API error message is shown.
- The account page requirement lives in `watchlist`, not `account-privacy`. That fills a gap: no spec described the account page's watchlist section.

### D6: Delete the stale rapid failure file
- `internal/watchlist/testdata/rapid/TestPropertyRemindersOnlyWhileListed/...-449905.fail` replays and passes today, so it guards nothing.
- If the property ever fails again, rapid writes a fresh file.

## Risks / Trade-offs

- **Clients that relied on `204` for unknown ids now get `404`.** → The only callers are this app's UI and e2e tests, and both send real ids. `docs/api.md` documents the change.
- **Remove on the account page now also clears reminders for titles on named lists, which is more destructive than before.** → The spec requires it, the confirmation message names it, and the user can add the title back.
- **The home row may now be hidden for users whose saved titles are all released.** → That is intended. `/lists` still shows them under "Out now".
