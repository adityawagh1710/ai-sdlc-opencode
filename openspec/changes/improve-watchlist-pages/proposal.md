# Proposal

## Why

The list pages work but read like an admin form. On `/lists/<id>`:
- the rename field is always open and is the most prominent thing on the page;
- every title carries three controls (bookmark, save to list, a full-width "Remove from list");
- released and upcoming titles are mixed in one grid;
- remove buttons sit at uneven heights;
- removal is instant with no undo;
- the header says only "N titles".

`/lists` is a plain text list of names and counts, with nothing to tell lists apart.

## What Changes

- **List page header:** the list name with a menu holding "Rename" (edits the name in place) and "Delete list" (still confirmed, still absent on the default list). The always-open rename form goes away.
- **Summary line:** "N titles" plus the next release, e.g. "2 titles · next: Esref Tek in 4d".
- **Grouping:** titles split into "Coming up" (soonest first) and "Out now" (most recent first); an empty group is hidden.
- **Compact remove:** a labelled remove control in the card's control row replaces the full-width button, and cards in a row align.
- **Undo:** removing hides the title at once and shows a 5-second "Undo" toast; the title only leaves the list when the toast ends.
- **`/lists` index cards:** each list shows a collage of up to 3 posters, its count, the next release and a "Default" badge. "New list" stays.
- **API:** `GET /api/lists` adds `preview` (up to 3 posters) and `next_release` to each list.
- **Unchanged:** cards on home, browse, calendar and title pages; the 20-list and 500-title limits; reminder rules.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `watchlist`: "List pages" changes (header menu, grouping, summary); new requirements for remove with undo, the list index cards, and the `preview` and `next_release` fields on `GET /api/lists`.

## Impact

- **Depends on:** `add-multiple-watchlists` (archived 2026-12-10), which created lists, `/lists` and `/lists/<id>`, and the lazy Save to list picker from the follow-up fix.
- **Code:** `app/lists/page.tsx`, `app/lists/[id]/page.tsx`, `components/lists/*`, `lib/watchlist/*`, and `internal/watchlist` for the two new fields.
- **Performance:** both pages are signed-in only and are not in the Lighthouse URL list; signed-out first-load JS must not change.
- **External accounts, API keys or manual steps:** none.
