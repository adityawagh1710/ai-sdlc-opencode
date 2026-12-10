# Proposal

## Why

Each user has exactly one watchlist, so someone tracking "weekend binge" titles, kids' shows and a partner's picks has to mix them in one list of up to 500 titles. Users need to group titles into several named lists of their own and manage those lists (create, rename, delete, add and remove titles).

## What Changes

- Users get **multiple named watchlists**. Each list holds titles (not individual releases), and a title can be on several lists at once.
- Every user has a **default list** named "Watchlist". It is created automatically, can be renamed and cannot be deleted. All existing watchlist entries move into it, so no data is lost.
- The one-click **bookmark keeps adding to and removing from the default list**. A new "Save to list..." picker lets the user tick or untick any of their lists for a title. The picker's code loads only when it is opened, and nothing new loads for signed-out visitors.
- New pages: `/lists` shows the user's lists with title counts and a "New list" action. `/lists/[id]` shows one list's titles, sorted by next release date, with rename, delete and remove-title actions.
- New API, as Go route handlers, all for the signed-in user only:
  - `GET /api/lists` and `POST /api/lists`;
  - `PATCH /api/lists/[id]` and `DELETE /api/lists/[id]`;
  - `PUT /api/lists/[id]/items/[titleId]` and `DELETE /api/lists/[id]/items/[titleId]`.
- Limits: up to 20 lists per user and up to 500 titles per list. Going over returns `409 limit_reached`. List names are 1-60 characters and unique per user, ignoring case.
- Deleting a list asks for confirmation, then removes the list and its entries. A title's reminders end only when that title is on none of the user's lists.
- "On my watchlist" now means **on any of the user's lists**. Reminders, calendar highlights and `preferred_platform` stay keyed on the title.
- `GET/PUT/DELETE /api/watchlist` keep working and act on the default list.
  - **Behaviour change:** `DELETE /api/watchlist` removes the title's reminders only when the title is on no other list.
- Lists are private to their owner. Sharing is out of scope.

## Capabilities

### New Capabilities

None. Named lists extend the existing `watchlist` capability rather than forming a separate one.

### Modified Capabilities
- `release-browsing-ui`: the signed-out LCP budget rises from 2.5 s to 2.6 s; the signed-in budget stays at 2.5 s.

- `watchlist`:
  - adds named lists and their CRUD, plus the default list;
  - limit of 20 lists per user, and the 500 cap now applies per list;
  - adds the "Save to list..." picker and the `/lists` pages;
  - "on the watchlist" now means on any list.
- `release-reminders`:
  - setting reminders on a title that is on no list adds it to the default list;
  - reminders end only when a title leaves its last list.
- `account-privacy`: the data export includes each list with its name and entries. Account deletion removes all lists.

## Impact

- **Depends on:** the archived `add-watchlist-and-reminders` change, which created the watchlist, reminders and the `/api/watchlist` contract.
  - The archived `add-system-theme` change set the lazy-loaded menu pattern, which the picker reuses.
  - The archived `watchlist` speed work keeps watchlist code off pages for signed-out visitors and off the catalog cache.
- **Database:** new migration `006`:
  - adds `watchlists (id, user_id, name, is_default, created_at)` and `watchlist_items (list_id, title_id, preferred_platform, added_at)`;
  - copies existing `watchlist` rows into a default list for each user, then retires the old table.
  - Reminder and calendar queries change from "in `watchlist`" to "in any of the user's lists".
- **Go routes:** new routes under `app/api/lists/**/route.go`. `app/api/watchlist/route.go`, the reminders job and the export and delete routes are updated.
- **Frontend:**
  - `components/watchlist/*` gains the picker and a lists provider;
  - new pages `app/lists/page.tsx` and `app/lists/[id]/page.tsx`;
  - `lib/watchlist/*` server and window helpers are updated.
- **Tests:**
  - unit and Go tests for the limits, the migration and the "any list" rules;
  - Playwright tests for list CRUD and the picker;
  - existing watchlist, reminder and calendar tests must stay green.
- **Performance:** existing first-load JS and Lighthouse budgets apply unchanged. The picker must not add to first-load JS.
- **External accounts, API keys or manual steps:** none.
