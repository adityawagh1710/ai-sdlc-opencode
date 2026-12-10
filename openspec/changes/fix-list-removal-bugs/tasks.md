# Tasks

## 1. Unknown titles get 404 on removal (`internal/watchlist`, `internal/api`, D3)

- [x] 1.1 Add failing tests in `internal/api` for title `999999`, which does not exist:
  - `DELETE /api/watchlist?title_id=999999` gets `404` `not_found`.
  - `DELETE /api/lists/<own id>/items/999999` gets `404` `not_found`.
  - `DELETE /api/lists/<own id>/items/<existing title not on the list>` still gets `204`.
  - `DELETE /api/lists/<other user's id>/items/999999` still gets "No such list" `404`.

  Verify the `404` cases fail on the current code with `go test ./internal/api/ -run Delete`.
- [x] 1.2 Call `checkTitle` inside the `Remove` and `RemoveItem` transactions, after the list ownership check. Route `DeleteWatchlist` errors through `writeListError`. Verify that 1.1 and every existing `internal/watchlist` and `internal/api` test pass with `go test -race ./internal/watchlist/ ./internal/api/`.

## 2. Remove a title from every list (`internal/watchlist`, `internal/api`, D1, D2)

- [x] 2.1 Add failing unit tests in `internal/watchlist` for `RemoveEverywhere`:
  - A title on the default list and on "Kids" with a reminder leaves both lists, and its reminders and preferred platform are deleted.
  - Another user's copy of the same title is untouched.
  - An unknown title returns `ErrTitleNotFound`.
  - A title on no list returns `false` with no error.

  Verify they fail to compile or fail on the current code.
- [x] 2.2 Implement `RemoveEverywhere` in one transaction (`checkTitle`, a delete scoped to the user's lists, `releaseOrphans`). Verify that 2.1 passes with `go test -race ./internal/watchlist/`.
- [x] 2.3 Add a rapid property test: after any sequence of adds to random lists followed by `RemoveEverywhere`, the title is on none of the user's lists and has no reminders, and other users' rows are unchanged. Verify with `go test ./internal/watchlist/ -run Property`.
- [x] 2.4 Add tests in `internal/api` covering four cases:
  - `scope=all` returns `204` and removes from every list.
  - `scope=some` returns `400` `invalid_param` in the error envelope, with no list changed.
  - `scope=all` with an unknown title returns `404`.
  - Without a session the call returns `401`.

  Then make `DeleteWatchlist` accept no `scope` or `scope=all` only. Verify with `go test -race ./internal/api/`.
- [x] 2.5 Extend `e2e/api/watchlist.spec.ts` with the `scope=all` removal, the invalid scope and the unknown-title `404`, for both `DELETE` endpoints. Verify with `npx playwright test e2e/api/watchlist.spec.ts` against a production build.

## 3. Account page Remove clears every list (`components/watchlist`, D5)

- [x] 3.1 Add Vitest tests for `PersonalSections` in `components/watchlist/watchlist.test.tsx`:
  - Remove calls `DELETE /api/watchlist?title_id=<id>&scope=all`.
  - On success it drops the entry and its reminders and shows "Removed from all your lists."
  - On failure the entry stays and the error is shown.

  Verify they fail on the current code with `npm run test -- components/watchlist`.
- [x] 3.2 Change `removeEntry` in `PersonalSections.tsx` to use `scope=all` and the new message. Verify that 3.1 passes.
- [x] 3.3 Add a Playwright case in `e2e/ui/account.spec.ts`: put a title only on a named list, press Remove on `/account`, then reload. The title is gone from `/account` and from that list's page. Verify with `npx playwright test e2e/ui/account.spec.ts` against a production build.

## 4. Home row shows upcoming titles only (`components/watchlist`, `lib/watchlist`, D4)

- [x] 4.1 Add Vitest tests for `PersonalRows`. Given entries releasing tomorrow, next week, undated and released last month, the row lists them as tomorrow, next week, undated, with no released title. It is hidden when every title is released, and "See all" links to `/lists`. Verify they fail on the current code.
- [x] 4.2 Render `groupEntries(data.entries, data.now).comingUp` in `PersonalRows.tsx` and point "See all" at `/lists`. Verify that 4.1 and the existing `lib/watchlist/group.test.ts` tests pass with `npm run test`.
- [x] 4.3 Extend `e2e/ui/home.spec.ts` (or `e2e/ui/watchlist.spec.ts`): a saved, already-released title is not in the "My watchlist" row, an upcoming one is, and "See all" opens `/lists`. Verify with `npx playwright test e2e/ui/home.spec.ts` against a production build.

## 5. Stale rapid failure file and docs (D6)

- [x] 5.1 Delete `internal/watchlist/testdata/rapid/TestPropertyRemindersOnlyWhileListed/TestPropertyRemindersOnlyWhileListed-20261210110944-449905.fail`. Verify that `go test ./internal/watchlist/ -run TestPropertyRemindersOnlyWhileListed -count=1` passes and that no `testdata/rapid` files remain in `git status`.
- [x] 5.2 Update `docs/api.md`: document `DELETE /api/watchlist?title_id=<id>&scope=all`, the `400` for other `scope` values, and the `404` for unknown titles on both `DELETE` endpoints. Verify that the documented `curl` examples run as written against `npm run dev`.

## 6. Integration

- [ ] 6.1 Run `go test -race -coverprofile ./internal/...`, `npm run lint`, `npm run typecheck`, `npm run test` and the full Playwright suite against a production build. Verify that everything passes, coverage stays at or above 80% for Go and TS, and the full CI pipeline is green on the pull request.
- [x] 6.2 Run `openspec validate fix-list-removal-bugs --strict` and verify it passes.

## Workflow follow-up

- After the pull request merges, sync the `watchlist` delta into the main spec and archive the change.
