# Tasks

## 1. List previews in the API

- [x] 1.1 In `internal/watchlist/lists.go`, add `Preview` (up to 3 poster paths, soonest first) and `NextRelease` (`title_id`, `name`, `date` or null) to `Info`, filled by one user-scoped query in `watchlist.Lists`; expose them from `GET /api/lists` and add them to `ListInfo` in `lib/watchlist/types.ts`. Add Go unit and property tests (ordering, the 3 cap, null next release, no cross-user rows, `?title_id=abc` still `400 invalid_param`). Verify with `go test ./internal/...`

## 2. List page

- [x] 2.1 Add `lib/watchlist/group.ts` `groupEntries(entries, now)` returning "Coming up" (soonest first) and "Out now" (most recent first), plus the summary's next title; unit and property tests. Verify with `npm run test`
- [x] 2.2 Add `components/lists/ListHeader.tsx`: a "List options" menu with Rename (in-place edit; Enter saves, Escape or blur cancels, inline error) and Delete list (existing confirmation; absent on the default list). Replace the always-open rename form. Vitest tests for each path. Verify with `npm run test`
- [x] 2.3 Add an optional `actions` slot to `TitleCard`, and `RemoveTitleButton` plus `useDeferredRemovals` (5 s Undo toast, DELETE on toast end, `keepalive` flush on `pagehide` or unmount, restore and error toast on failure). Render the grouped sections and the summary in `app/lists/[id]/page.tsx`. Vitest tests use fake timers for undo, commit, flush and failure, and check that a card without `actions` renders unchanged. Verify with `npm run test`

## 3. Lists index

- [x] 3.1 Add `components/lists/ListCard.tsx` (collage of up to 3 posters, empty placeholder, count, next release, "Default" badge) and render `/lists` as a responsive grid of cards. Vitest tests for the full, empty and default cards. Verify with `npm run test`

## 4. End-to-end and checks

- [x] 4.1 Extend `e2e/ui/lists.spec.ts` against a production build:
  - grouping;
  - the summary;
  - rename in place, with Escape cancelling;
  - delete from the menu, cancel and confirm;
  - remove with Undo keeping a reminder;
  - remove committing after 5 s;
  - remove committing on navigation;
  - the index cards' posters, counts and badge;
  - a11y on both pages in light and dark at 360 and 1280 px.

  Use ports away from 3000, 1025, 8025, 1125 and 8125. Verify with the Playwright run
- [x] 4.2 Run `npm run lint`, `npm run typecheck`, `npm run -s perf:bundle`, `go test ./internal/...` and `govulncheck ./...`. Verify signed-out first-load JS is unchanged from `main`
- [x] 4.3 Confirm the full CI pipeline is green for this change, on the pull request checks page: lint, unit, perf, e2e, docker and security pass, and TypeScript and Go coverage are both at least 80%
