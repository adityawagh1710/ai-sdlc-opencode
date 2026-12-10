# Design

## Context

- Today's model lives in migration `005_watchlist.sql`:
  - one `watchlist` table keyed `(user_id, title_id)`, which carries `preferred_platform`;
  - `reminders` keyed `(user_id, title_id, lead)`.
- Logic is in Go:
  - `internal/watchlist` (`Add`, `MaxEntries = 500`, `ErrLimitReached`);
  - `internal/api/watchlist.go` and `internal/api/reminders.go`;
  - `internal/reminders`, and `internal/account` for export and delete.
- These are exposed through Next Go route handlers under `app/api/**/route.go`.
- The frontend:
  - `components/watchlist/*` renders the bookmark toggle;
  - the toggle reaches no client code for signed-out visitors;
  - `lib/watchlist/server.ts` and `window.ts` feed calendar highlights and the "My watchlist" row.
- The `add-system-theme` change set the pattern of a lightweight trigger that loads its Radix menu on first use.

## Goals / Non-Goals

**Goals:**
- Named lists with CRUD, plus a permanent default list, as in the specs.
- No data loss on upgrade, and existing `/api/watchlist` clients keep working.
- "On the watchlist" means on any list, with no change to reminder timing logic.
- No new first-load JS, and no change to catalog caching.

**Non-Goals:**
- Sharing or public lists, list ordering by drag, and per-list reminders.
- Lists of individual releases.

## Decisions

### D1. Schema: `watchlists` + `watchlist_items` + `title_preferences` (owner: `internal/db` migration `006`)

```
watchlists        (id PK, user_id FK users CASCADE, name, name_key, is_default 0/1, created_at)
                  UNIQUE (user_id, name_key)
                  UNIQUE INDEX one_default ON watchlists(user_id) WHERE is_default = 1
watchlist_items   (list_id FK watchlists CASCADE, title_id FK titles CASCADE, added_at,
                   PRIMARY KEY (list_id, title_id)) WITHOUT ROWID; INDEX (title_id)
title_preferences (user_id, title_id, preferred_platform, PRIMARY KEY (user_id, title_id)) WITHOUT ROWID
```

- **`name_key`** is the trimmed name, lower-cased in Go with `strings.ToLower`. It gives Unicode-aware case-insensitive uniqueness; `COLLATE NOCASE` only folds ASCII.
- **One default list per user:** a partial unique index enforces it in the database, not only in code.
- **`preferred_platform` moves to `title_preferences`**, because the spec stores it once per user and title. That keeps two lists from disagreeing about it.
  - Alternative considered: keep it on each item. Rejected, because it duplicates data and needs a conflict rule.

### D2. Migration copies, then drops the old table (owner: `internal/db`)

In one transaction, migration `006`:
1. creates the tables;
2. inserts a default "Watchlist" for every user who has `watchlist` rows;
3. copies the rows into `watchlist_items`, keeping `added_at`;
4. copies non-null `preferred_platform` into `title_preferences`;
5. drops `watchlist`.

Users with no entries get their default list on first use (D3), so the migration doesn't create thousands of empty lists. Reminders don't change: they're already keyed on title.

- **Alternative considered:** keep `watchlist` as a view. Rejected, because writes through a view need triggers, and every reader moves to `internal/watchlist` anyway.

### D3. `internal/watchlist` owns all list logic

- **Functions:**
  - `EnsureDefault` (get or create, race-safe through the unique index plus `INSERT ... ON CONFLICT DO NOTHING`);
  - `ListLists`, `CreateList`, `RenameList`, `DeleteList`;
  - `AddItem`, `RemoveItem`;
  - `OnAnyList(userID, titleID)` and `UserTitleIDs(userID)`.
- **Limits:** constants `MaxLists = 20` and `MaxEntries = 500`, now per list.
- **Errors:** `ErrLimitReached`, `ErrNotFound`, `ErrConflict` and `ErrInvalidName`.
- **Ownership:** every query that takes a list id also filters on `user_id`. Another user's list therefore reads as not found and returns `404`, as the privacy requirement asks.
- **Reminder clean-up** happens in the same transaction as `RemoveItem` and `DeleteList`: delete `reminders` for affected titles `WHERE NOT EXISTS` an item on another of the user's lists. This keeps "leaves its last list" atomic.

### D4. HTTP: new Go routes; `/api/watchlist` becomes a thin default-list adapter (owner: `internal/api`)

- **Routes:**
  - `app/api/lists/route.go` (GET, POST);
  - `app/api/lists/[id]/route.go` (PATCH, DELETE);
  - `app/api/lists/[id]/items/[titleId]/route.go` (PUT, DELETE).
- **Shared code:** handlers in `internal/api/lists.go` reuse the existing session, CSRF, body-size and error-envelope helpers.
- **Default list:** `internal/api/watchlist.go` calls `EnsureDefault` and then the same functions.
- **New error code:** `CodeConflict = "conflict"`, for a duplicate name or deleting the default list. No existing code fits, and `invalid_param` would hide that the input is valid but clashes.

### D5. "Any list" reads (owner: `internal/watchlist`, used by `internal/reminders`, `internal/releases` and `internal/account`)

- **Membership:** reminder eligibility, calendar highlights and the "My watchlist" row use `EXISTS (SELECT 1 FROM watchlist_items i JOIN watchlists l ON l.id = i.list_id WHERE l.user_id = ? AND i.title_id = ?)`, or the set form for windows.
- **Index:** `watchlists(user_id)` plus `watchlist_items` primary key and title index keep these as index lookups.
- **Reminders:** `PUT /api/reminders` adds to the default list only when `OnAnyList` is false.
- **Export** writes `lists: [{name, is_default, items: [...]}]`. Account deletion already cascades through `users`.

### D6. Frontend: lazy "Save to list..." picker and server-rendered `/lists` pages

- **The picker** is `components/watchlist/SaveToList.tsx`, a small trigger button next to `WatchlistToggle`, rendered only for signed-in users.
  - **Loading:** on first pointerdown, focus or keydown it does `import('./SaveToListMenu')`, which uses Radix `DropdownMenuCheckboxItem` with `modal={false}`. The CSP blocks a modal menu's inline style.
  - **State:** it is optimistic per checkbox and rolls back with a toast.
  - **Effect on the bookmark:** `WatchlistProvider` state changes from a title set to "title ids on any list", plus the default list id, so the bookmark's filled state follows D5.
- **The pages** are `app/lists/page.tsx` and `app/lists/[id]/page.tsx`. They are dynamic, uncached, server components that read through the Go API.
  - **Signed out:** `proxy.ts` sends signed-out visitors to `/signin` with the return path, as for other account pages.
  - **Missing or foreign list:** `notFound()` renders the not-found page.
  - **Forms:** create and rename use a small client form. Delete uses the existing confirm dialog pattern.
- **Header:** a "My lists" link is added to the signed-in account menu.

## Risks / Trade-offs

- **[Risk] The migration runs on a live SQLite file.** → It runs in one transaction, so it rolls back on error. It is covered by a Go migration test seeded with users, entries, preferences and reminders, which asserts counts and values before and after. The existing backup drill covers a rollback.
- **[Risk] Reminders deleted by mistake when one of several lists changes.** → The clean-up runs in the same transaction with `NOT EXISTS`. Property tests add and remove random titles across random lists and check that reminders exist exactly when the title is on at least one list.
- **[Risk] The picker or provider changes grow first-load JS or slow catalog pages.** → Measured: home first-load JS rose 2.3 KB (160.7 to 163.0 KB) because the small trigger ships in each signed-in card; this is accepted, within the 200 KB budget. The picker loads on first use and nothing is added for signed-out visitors. `perf:bundle` and Lighthouse budgets stay unchanged and gate CI.
- **[Trade-off] Two ways to remove from the default list** (bookmark and picker). → Both call the same endpoint, so the state stays consistent.
- **[Risk] Deleting a list by mistake.** → A confirmation is required, and the default list can't be deleted.

## Migration Plan

1. Deploy: migration `006` runs automatically at start-up, as earlier migrations do.
2. Verify: run `scripts/check-persistence.mjs`, extended to assert that a user's entries survive in the default list.
3. Roll back: restore the pre-deploy backup (`docs/deployment.md` restore drill). `006` has no down migration, matching the existing migrations.
