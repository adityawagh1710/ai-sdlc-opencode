# Tasks

## 1. Schema and migration

- [x] 1.1 Add `internal/db/migrations/006_watchlists.sql` per design D1 and D2. It creates `watchlists`, `watchlist_items` and `title_preferences` with their indexes, copies existing entries into a default "Watchlist" per user, moves `preferred_platform`, and drops `watchlist`. Verify with `go test ./internal/db/...`: a migration test seeded with users, entries, preferences and reminders asserts that every entry, `added_at`, `preferred_platform` and reminder survives, and that each user has exactly one default list
- [x] 1.2 Verify the one-default rule and name uniqueness in the database: a second `is_default = 1` row, or a duplicate `name_key`, fails with a constraint error in `go test ./internal/db/...`

## 2. List logic in `internal/watchlist`

- [x] 2.1 Implement `EnsureDefault`, `ListLists`, `CreateList`, `RenameList` and `DeleteList`, with name trimming, 1-60 characters and the case-insensitive `name_key`. Add `MaxLists = 20`, keep `MaxEntries = 500` per list, and add `ErrNotFound`, `ErrConflict` and `ErrInvalidName`. Every query filters on `user_id`. Verify with `go test ./internal/watchlist/...`:
  - the limits;
  - duplicate and invalid names, including a 61-character and a non-ASCII case-fold;
  - another user's list returns `ErrNotFound`;
  - deleting the default list returns `ErrConflict`;
  - concurrent `EnsureDefault` calls create one list
- [x] 2.2 Implement `AddItem`, `RemoveItem`, `OnAnyList` and `UserTitleIDs`, plus same-transaction reminder clean-up when a title leaves its last list (design D3). Move `preferred_platform` reads and writes to `title_preferences`. Verify with unit tests, plus a property-based test (`testing/quick` or `rapid`): after random add, remove and delete-list sequences across random lists, a title has reminders only while it is on at least one list

## 3. HTTP API

- [x] 3.1 Add `internal/api/lists.go` and Go routes `app/api/lists/route.go`, `app/api/lists/[id]/route.go` and `app/api/lists/[id]/items/[titleId]/route.go`. Add `CodeConflict = "conflict"`. Verify with `go test ./internal/api/...`: for every endpoint, check success, `401 unauthenticated`, a CSRF failure, `400 invalid_param` (bad ids, bad names, non-JSON), `404 not_found` (unknown title, another user's list), `409 conflict` and `409 limit_reached`, all in the error envelope
- [x] 3.2 Make `internal/api/watchlist.go` act on the default list through `EnsureDefault`, and make `PUT /api/reminders` add to the default list only when the title is on no list. Verify with the existing `watchlist_test.go` and `reminders_test.go`, unchanged except where the specs changed behaviour, plus new tests for "remove keeps reminders while on another list" and "title already on a named list"

## 4. Any-list reads, export and delete

- [x] 4.1 Switch reminder eligibility (`internal/reminders`), calendar highlights and the "My watchlist" row (`internal/releases`, `lib/watchlist/server.ts`, `window.ts`) to "on any list" (design D5). Verify with Go tests and Vitest: a title only on a named list is highlighted and gets reminders
- [x] 4.2 Update `internal/account` export to write every list with name, default flag and items, and confirm that account deletion removes lists, items and preferences. Verify with `go test ./internal/account/...`

## 5. Frontend

- [x] 5.1 Update `WatchlistProvider` and `WatchlistToggle` to track "title ids on any list" plus the default list id. Keep the signed-out path free of watchlist client code. Verify with Vitest in `components/watchlist/*.test.tsx`, and with `npm run -s perf:bundle` showing first-load JS within the 200 KB budget (home measured 163.0 KB, up 2.3 KB from the "Save to list..." trigger in signed-in cards)
- [x] 5.2 Add the lazy `SaveToList` trigger and `SaveToListMenu` (Radix checkbox items, `modal={false}`, optimistic with rollback toast). Verify with Vitest: the menu module is not imported until first open, ticking calls `PUT` and unticking calls `DELETE`, a failed request rolls back with a toast, and keyboard Enter, arrow and Space work
- [x] 5.3 Add `app/lists/page.tsx` and `app/lists/[id]/page.tsx` with create, rename, delete (with confirmation, and none for the default list) and remove-title. Add a "My lists" link in the account menu and the `/lists` sign-in redirect in `proxy.ts`. Verify with Vitest render tests and `npm run lint`, `npm run typecheck` and `npm run test`
- [x] 5.4 Add Playwright tests against a production build:
  - create, rename and delete a list, including cancelling the confirmation;
  - save a title to two lists from the picker, by mouse and by keyboard only;
  - the bookmark still toggles the default list;
  - a title only on a named list shows filled and is highlighted on the calendar;
  - signed-out `/lists` redirects and returns;
  - another user's list id shows not found;
  - a11y checks on `/lists` and `/lists/[id]` in light and dark

## 6. Docs, persistence check and CI

- [x] 6.1 Extend `scripts/check-persistence.mjs` to assert that the default list and a named list survive a rebuild. Document the new endpoints in `docs/`. Verify by running the Docker persistence check
- [x] 6.2 Run `npm run -s perf:bundle` and `npm run -s perf:lighthouse`. Verify that first-load JS and the Lighthouse budgets pass. The signed-out LCP budget was raised from 2.5 s to 2.6 s by the project owner (spec updated); all other budgets are unchanged. Passed in CI on 48a4d4c
- [x] 6.3 Confirm the full CI pipeline is green for this change, on the pull request checks page: lint, unit, perf, e2e, docker and security pass, and TypeScript and Go coverage are both at least 80%

## Workflow follow-up

- Archive `add-multiple-watchlists` after its PR merges. The archive syncs the `watchlist`, `release-reminders` and `account-privacy` deltas into the main specs.
