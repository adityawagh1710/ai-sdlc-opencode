# Design

## Context

- **`/lists/<id>`** (`app/lists/[id]/page.tsx`) is a server page that reads `listData(id)` and renders, in order:
  - the name and count;
  - `ListActions`: an always-open rename form plus a "Delete list" dialog;
  - a 5-column grid of the shared `TitleCard`, each with a full-width `RemoveFromList` button below it.
- **`/lists`** (`app/lists/page.tsx`) renders `NewListForm` and a text list from `listsData()`, which returns `ListInfo` (`id`, `name`, `is_default`, `item_count`).
- **List logic** is owned by `internal/watchlist` (`lists.go`, `items.go`). `GET /api/lists` is `app/api/lists/route.go`, which calls `watchlist.Lists`.
- **Removing a title** calls `DELETE /api/lists/<id>/items/<title>`. When the title is then on no list, that also deletes its reminders and preferred platform, per the "Reminders end when a title leaves its last list" requirement.
- **Toasts** already exist; `WatchlistButton` uses them for rollbacks.
- **Performance:** both pages are signed-in only and are not Lighthouse URLs. The shared `TitleCard` is on signed-out pages that are.

## Goals / Non-Goals

**Goals:**
- Make the titles the focus of the list page, with fewer and better-placed controls.
- Make removal reversible without losing reminders or `added_at`.
- Make lists recognisable on `/lists` at a glance.

**Non-Goals:**
- Changing cards on home, browse, calendar or title pages.
- Reordering titles by hand, sharing lists, or adding filters on the list page.
- Changing list limits or reminder rules.

## Decisions

### D1. Header menu replaces the always-open rename form

- **The menu:** a "List options" menu button next to the `h1` holds "Rename" and, on non-default lists, "Delete list".
- **Rename:** turns the heading into an input with the current name, focused and selected. Enter saves through the existing `PATCH /api/lists/<id>`; Escape or blur cancels. A server error such as a duplicate name shows inline under the input and keeps it open.
- **Delete:** keeps its existing confirmation dialog.
- **Where the code lives:** `components/lists/ListHeader.tsx` (client), replacing `ListActions`' rename form; the delete dialog moves into it unchanged.
- **Alternative rejected:** an "Edit list" page. It's an extra navigation for a one-field change.

### D2. Grouping and the summary are computed on the server

- **Grouping:** the page splits `entries` into "Coming up" (next release today or later, soonest first) and "Out now" (released, most recent first), using the release date already on each entry and the request's `now`.
- **Summary:** "N titles", plus "· next: <title> in <countdown>" when "Coming up" isn't empty.
- **Code:** a pure helper `groupEntries(entries, now)` in `lib/watchlist/group.ts`, with unit and property tests.
- **Spec gap closed:** the old requirement said "sorted by next release date", which doesn't say where released titles go. "Out now" settles that.

### D3. List-page card controls via a `TitleCard` slot

- **The slot:** `TitleCard` gains an optional `actions` prop, rendered in its control row next to the bookmark and save-to-list buttons. Only list pages pass it.
- **What list pages pass:** a 40 px remove button with `aria-label="Remove <title> from <list>"` and a tooltip.
- **Alignment:** the full-width button below the card goes, so card heights only differ by title length. The grid uses `items-start`, so rows align at the poster.
- **Other pages:** pass nothing, so their markup and JS are unchanged.

### D4. Undo by delaying the DELETE, not by re-adding

- **Removing:** hides the title in client state and shows a toast, "Removed <title> · Undo", for 5 seconds.
- **Commit:** the `DELETE` is sent only when the toast ends.
- **Undo:** clears the timer and shows the title again. No request is made, so `added_at`, the preferred platform and reminders are untouched.
- **Leaving the page:** on `pagehide`, or when the component unmounts, pending removals are sent with `fetch(..., { keepalive: true })`, so they still commit.
- **Failure:** a failed `DELETE` restores the title and shows an error toast.
- **Code:** `components/lists/useDeferredRemovals.ts` (hook) and `RemoveTitleButton.tsx`; no server change.
- **Alternative rejected:** delete immediately and undo by re-adding. When the title was on no other list, the reminders and preferred platform would already be gone, and `added_at` would reset.

### D5. `preview` and `next_release` on `GET /api/lists`

- **The fields:** `watchlist.Lists` in `internal/watchlist/lists.go` adds `Preview []string` (up to 3 poster paths) and `NextRelease *NextRelease` (`title_id`, `name`, `date`) to `Info`.
- **The query:** one query ordered by each title's next release, using the same date rule as the list page. The 3-per-list cut uses a window function (`ROW_NUMBER() OVER (PARTITION BY list_id ...)`). Everything is scoped by `user_id`, like every other list query.
- **Tests:** Go unit and property tests in `internal/watchlist`.
- **Errors:** unchanged; an invalid `title_id` is still `400 invalid_param`.

### D6. Index cards with a poster collage

- **The card:** `components/lists/ListCard.tsx` (server) renders up to 3 posters through the existing `next/image` loader at thumbnail size, overlapping. An empty list shows a neutral placeholder block.
- **Text:** the name, a "Default" badge, "N titles", and "Next: <title> · <date>".
- **Layout:** `/lists` becomes a responsive grid of these cards; `NewListForm` stays above it.

## Risks / Trade-offs

- **[Risk] A pending removal is lost if the browser is killed** before `keepalive` fires. → The title simply stays on the list, the safe direction.
- **[Risk] The remove control on the poster is easy to hit by mistake.** → Undo covers it, and it's labelled and set apart from the bookmark.
- **[Trade-off] Posters on `/lists`** add up to 60 thumbnail requests at the 20-list limit. → Lazy-loaded below the fold; signed-in page only.
- **[Risk] Changing the shared `TitleCard`.** → The `actions` slot is optional and renders nothing when absent; a test checks home and browse markup is unchanged.
