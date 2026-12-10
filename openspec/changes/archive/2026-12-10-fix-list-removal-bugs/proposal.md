# Proposal

## Why

The account page's Watchlist section shows titles from every list, but its Remove button only removes from the default list. For a title that is only on a named list, the page says "Removed", and the title comes back after the refresh. Two other list behaviours also break the `watchlist` spec:
- Removing an unknown title returns `204`, where the spec requires `404`.
- The home "My watchlist" row shows released titles too, where the spec says upcoming only.

## What Changes

- `DELETE /api/watchlist?title_id=<id>&scope=all` removes the title from every one of the user's lists in one transaction. Its reminders and preferred platform go with it.
- The account page's Remove uses that call, so it removes the title from every list. Its message says so.
- `DELETE /api/watchlist` and `DELETE /api/lists/<id>/items/<title_id>` return `404` `not_found` for a title id that does not exist. Removing an existing title that is not on the list still returns `204`.
- The home "My watchlist" row shows only titles with a release still to come (or no date yet), soonest first and undated last. Its "See all" link goes to `/lists`.
- The stale rapid failure file `internal/watchlist/testdata/rapid/TestPropertyRemindersOnlyWhileListed/...-449905.fail` is deleted. It replays and passes today, so it records no live bug.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `watchlist`:
  - "Watchlist entries reference titles and platforms" requires the title to exist when removing too.
  - "List entries" gains `DELETE` scenarios for unknown titles and for titles not on the list.
  - "Watchlist in the UI" moves its home-row bullet into its own requirement.
  - New requirements:
    - "Remove a title from every list"
    - "Home watchlist row"
    - "Account page watchlist removal"
  - "Manage the watchlist" is unchanged.

## Impact

- **Go:**
  - `internal/watchlist/watchlist.go`: a new remove-from-every-list function.
  - `internal/api/watchlist.go` (`DeleteWatchlist`) and `internal/api/lists.go` (`DeleteListItem`).
  - Tests in `internal/watchlist` and `internal/api`.
- **TypeScript:**
  - `components/watchlist/PersonalSections.tsx`.
  - `components/watchlist/PersonalRows.tsx`, which reuses `groupEntries` from `lib/watchlist/group.ts`.
  - Unit tests for both.
- **E2E:** `e2e/api` list and watchlist specs, plus the account page and home page flows.
- **Docs:** `docs/api.md`, for the new `scope=all` delete and the `404`.
- **API:** the new `scope=all` value on `DELETE` is additive. The only status that changes is `204` to `404` for title ids that do not exist; existing callers only send real ids.
- **Depends on:** the archived changes `add-watchlist-and-reminders`, `add-multiple-watchlists` and `improve-watchlist-pages`.
- **Needs from the user:** nothing. There are no external accounts, keys or manual steps.
