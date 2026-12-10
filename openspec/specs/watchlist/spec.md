# watchlist Specification

## Purpose

Lets a signed-in user keep a personal, server-side list of titles they want to follow, available on every device they sign in from.

## Requirements

### Requirement: Manage the watchlist
The existing watchlist endpoints SHALL act on the user's default list.
- `GET /api/watchlist` SHALL return its entries (`title_id`, `preferred_platform` or null, `added_at`) with title summaries.
- `PUT /api/watchlist` with `{title_id, preferred_platform?}` SHALL add or update an entry, idempotently.
- `DELETE /api/watchlist?title_id=<id>` SHALL remove the entry.

All three SHALL require a session and pass the CSRF checks.

#### Scenario: Add twice
- **WHEN** a user PUTs the same title twice
- **THEN** the default list contains one entry for it, and both responses are `200`

#### Scenario: Remove clears reminders
- **WHEN** a user removes a title that had reminders from the default list, and the title is on no other list
- **THEN** the entry and all its reminders are deleted

#### Scenario: Signed out
- **WHEN** a request without a session calls any watchlist endpoint
- **THEN** the response is `401` with code `unauthenticated`

#### Scenario: Invalid title id
- **WHEN** a user calls `DELETE /api/watchlist?title_id=abc`
- **THEN** the response is `400` with code `invalid_param`

### Requirement: Watchlist entries reference titles and platforms
`title_id` MUST exist. `preferred_platform`, when given, MUST be a platform on which that title has a release.

#### Scenario: Unknown title
- **WHEN** a user adds title id 999999, which does not exist
- **THEN** the response is `404` with code `not_found`

#### Scenario: Platform not offered
- **WHEN** a user sets preferred platform `zee5` for a title only on Netflix
- **THEN** the response is `400` with code `invalid_param`

### Requirement: Watchlist size limit
A user SHALL have at most 20 lists, counting the default list. Each list SHALL hold at most 500 titles. Creating a list or adding a title beyond these limits SHALL return `409` with code `limit_reached`.

#### Scenario: Full watchlist
- **WHEN** a user whose default list has 500 entries adds another title to it
- **THEN** the response is `409` with code `limit_reached`

#### Scenario: Too many lists
- **WHEN** a user with 20 lists creates another list
- **THEN** the response is `409` with code `limit_reached`, and no list is created

### Requirement: Watchlist in the UI
Signed-in users SHALL see a watchlist toggle on title cards, the hero and the detail page. It SHALL add the title to, or remove it from, the default list.
- Toggles SHALL update instantly and roll back with a toast if the request fails.
- Titles on any of the user's lists SHALL show a filled state everywhere.
- The home page SHALL show a "My watchlist" row of upcoming titles from any list.

Signed-out users who press the toggle SHALL be sent to sign in and returned to the same page.

#### Scenario: Optimistic toggle with failure
- **WHEN** a user taps the watchlist button and the request fails
- **THEN** the button shows the filled state at once, then reverts, and a toast says the change was not saved

#### Scenario: Signed-out toggle
- **WHEN** a signed-out user taps the watchlist button on `/title/42`
- **THEN** they are sent to `/signin`, and after signing in they return to `/title/42`

### Requirement: Watchlist highlighting does not slow catalog pages
Catalog content SHALL remain served from the shared catalog cache for signed-in users. The user's watchlist state SHALL be loaded separately and SHALL NOT delay the catalog content.

#### Scenario: Signed-in browse
- **WHEN** a signed-in user loads `/browse`
- **THEN** the catalog grid comes from the shared cache, and watchlist highlights appear when the user's watchlist data arrives

### Requirement: Save to list picker
Next to the watchlist toggle, a "Save to list..." control SHALL open a picker showing all of the user's lists as checkboxes, ticked for lists holding the title. Toggling a box SHALL add the title to, or remove it from, that list. The picker's code SHALL load only when it is first opened, and the picker SHALL be operable from the keyboard. Signed-out visitors SHALL NOT see the control; the watchlist toggle already sends them to sign in.

#### Scenario: Save to a named list
- **WHEN** a user opens "Save to list..." on title 42 and ticks "Kids"
- **THEN** title 42 is added to "Kids", the box stays ticked, and the title shows the filled state

#### Scenario: Picker from the keyboard
- **WHEN** a keyboard user focuses "Save to list...", presses Enter, arrows to "Kids" and presses Space
- **THEN** the picker opens with focus inside it, and title 42 is added to "Kids"

#### Scenario: No picker code for signed-out visitors
- **WHEN** a signed-out visitor loads `/browse`
- **THEN** no picker code is downloaded, and first-load JavaScript stays within the existing budget

### Requirement: Named lists
A signed-in user SHALL be able to manage their own named lists.
- `GET /api/lists` SHALL return the user's lists (`id`, `name`, `is_default`, `item_count`, `created_at`), default first, then by creation time.
- `POST /api/lists` with `{name}` SHALL create a list and return `201`.
- `PATCH /api/lists/<id>` with `{name}` SHALL rename it.
- `DELETE /api/lists/<id>` SHALL delete a non-default list and its entries.

All SHALL require a session and pass the CSRF checks.

#### Scenario: Create a list
- **WHEN** a user POSTs `{name: " Weekend binge "}`
- **THEN** the response is `201` with a list named "Weekend binge", `is_default` false and `item_count` 0

#### Scenario: Rename
- **WHEN** a user PATCHes list 7 with `{name: "Binge"}`
- **THEN** list 7 is named "Binge" and keeps its entries

#### Scenario: Signed out
- **WHEN** a request without a session calls any `/api/lists` endpoint
- **THEN** the response is `401` with code `unauthenticated`

### Requirement: List names
List names SHALL be trimmed, 1-60 characters long, and unique per user ignoring case. A missing, empty, over-long or non-string name SHALL return `400` with code `invalid_param` in the `{"error":{"code","message"}}` envelope. A name already used by another of the user's lists SHALL return `409` with code `conflict`.

#### Scenario: Duplicate name
- **WHEN** a user who has a list "Kids" POSTs `{name: "kids"}`
- **THEN** the response is `409` with code `conflict`

#### Scenario: Invalid name
- **WHEN** a user POSTs `{name: ""}`, a 61-character name, or `{name: 5}`
- **THEN** the response is `400` with code `invalid_param`

### Requirement: Default list
Every signed-in user SHALL have exactly one default list, named "Watchlist" unless renamed. It SHALL be created the first time it is needed. It SHALL be renameable and SHALL NOT be deletable.

#### Scenario: Default created on first use
- **WHEN** a user with no lists adds a title with the bookmark
- **THEN** a default list named "Watchlist" exists holding that title

#### Scenario: Default cannot be deleted
- **WHEN** a user calls `DELETE /api/lists/<id>` on their default list
- **THEN** the response is `409` with code `conflict`, and the list is unchanged

### Requirement: List entries
- `PUT /api/lists/<id>/items/<title_id>` SHALL add the title to the list, idempotently, and return `200`.
- `DELETE /api/lists/<id>/items/<title_id>` SHALL remove the title from the list.

The title MUST exist, or the response SHALL be `404` with code `not_found`. Non-numeric ids SHALL return `400` with code `invalid_param`. Both endpoints SHALL require a session and pass the CSRF checks.

#### Scenario: Add to two lists
- **WHEN** a user PUTs title 42 into "Kids" and into "Weekend binge"
- **THEN** title 42 is on both lists, and adding it to "Kids" again changes nothing

#### Scenario: Unknown title
- **WHEN** a user PUTs title 999999, which does not exist, into a list
- **THEN** the response is `404` with code `not_found`

### Requirement: Reminders end when a title leaves its last list
Removing a title from a list, by any endpoint, or deleting a list SHALL remove the title's reminders and preferred platform only when the title is then on none of the user's lists. Otherwise both SHALL remain.

#### Scenario: Remove keeps reminders while on another list
- **WHEN** a user removes a title with reminders from the default list, and the title is also on their "Kids" list
- **THEN** the default-list entry is deleted and the reminders remain

#### Scenario: Delete a list
- **WHEN** a user deletes "Kids", which holds title 42 with reminders, and title 42 is on no other list
- **THEN** the list, its entries and title 42's reminders are deleted

### Requirement: List lookups
Reads for the signed-in user's own lists:
- `GET /api/lists/<id>` SHALL return one list with its entries.
- `GET /api/lists?title_id=<id>` SHALL add `contains` to each list.
- `GET /api/watchlist?scope=all` SHALL return entries from every list.
- `GET /api/watchlist?ids_only=1` SHALL return `title_ids`, `default_ids` and `other_ids`.

#### Scenario: Picker ticks
- **WHEN** title 42 is on "Kids" only and the user calls `GET /api/lists?title_id=42`
- **THEN** "Kids" has `contains` true and every other list has `contains` false

#### Scenario: Another user's list by id
- **WHEN** user A calls `GET /api/lists/<id>` for a list owned by user B
- **THEN** the response is `404` with code `not_found`

### Requirement: Lists are private to their owner
A list SHALL be readable and changeable only by the user who owns it. A request naming another user's list, or a list that does not exist, SHALL return `404` with code `not_found`, so list ids do not reveal whether another user's list exists.

#### Scenario: Another user's list
- **WHEN** user A calls `GET`, `PATCH`, `DELETE` or an items endpoint on a list owned by user B
- **THEN** the response is `404` with code `not_found`, and B's list is unchanged

### Requirement: On the watchlist means on any list
A title SHALL count as on the user's watchlist when it is on any of the user's lists. This SHALL drive the filled state, the "My watchlist" row, calendar highlights and reminder eligibility. `preferred_platform` SHALL be stored once per user and title, not per list.

#### Scenario: Title only on a named list
- **WHEN** title 42 is on "Kids" but not on the default list, and releases on 19 December
- **THEN** its card shows the filled state, and the calendar highlights 19 December

### Requirement: List pages
Signed-in users SHALL have a `/lists` page showing their lists with entry counts and a "New list" action. `/lists/<id>` SHALL show that list's titles sorted by next release date, with rename, delete (after a confirmation) and remove-title actions. The default list SHALL show no delete action. Signed-out visitors SHALL be sent to sign in and returned to the page. Another user's list id SHALL render the not-found page.

#### Scenario: Create from the page
- **WHEN** a user on `/lists` chooses "New list", types "Kids" and confirms
- **THEN** "Kids" appears in the list with 0 titles

#### Scenario: Delete needs confirmation
- **WHEN** a user chooses delete on "Kids" and cancels the confirmation
- **THEN** "Kids" and its titles are unchanged

#### Scenario: Signed-out visit
- **WHEN** a signed-out visitor opens `/lists`
- **THEN** they are sent to `/signin`, and after signing in they return to `/lists`

### Requirement: Existing watchlists move to the default list
On upgrade, every user's existing watchlist entries SHALL move into that user's default list, keeping `added_at` and `preferred_platform`. No entry or reminder SHALL be lost.

#### Scenario: Upgrade keeps entries
- **WHEN** a user with 3 watchlist entries and reminders on one of them upgrades
- **THEN** their default list holds the same 3 titles with the same `added_at` and `preferred_platform`, and the reminders are unchanged
