## MODIFIED Requirements

### Requirement: List pages
Signed-in users SHALL have a `/lists` page showing their lists and a "New list" action. `/lists/<id>` SHALL show the list name with a menu holding "Rename" and "Delete list", a summary line, and the list's titles in two groups: "Coming up", soonest first, and "Out now", most recent first. Delete SHALL ask for confirmation and SHALL be absent on the default list. Signed-out visitors SHALL be sent to sign in and returned. Another user's list id SHALL render not found.

#### Scenario: Create from the page
- **WHEN** a user on `/lists` chooses "New list", types "Kids" and confirms
- **THEN** "Kids" appears in the list with 0 titles

#### Scenario: Delete needs confirmation
- **WHEN** a user chooses delete on "Kids" and cancels the confirmation
- **THEN** "Kids" and its titles are unchanged

#### Scenario: Signed-out visit
- **WHEN** a signed-out visitor opens `/lists`
- **THEN** they are sent to `/signin`, and after signing in they return to `/lists`

#### Scenario: Titles grouped by release
- **WHEN** a list holds one title released yesterday and two releasing next week
- **THEN** "Coming up" shows the two, soonest first, "Out now" shows the one, and the summary names the soonest as next

#### Scenario: Empty group hidden
- **WHEN** every title on a list is already released
- **THEN** only "Out now" is shown and the summary has no next release

#### Scenario: Rename in place
- **WHEN** a user chooses "Rename" from the menu, types "Weekend" and presses Enter
- **THEN** the heading reads "Weekend" without leaving the page, and Escape instead leaves the name unchanged

## ADDED Requirements

### Requirement: Remove with undo
On `/lists/<id>`, each title SHALL have a labelled remove control. Removing SHALL hide the title at once and show an "Undo" toast for 5 seconds. The title SHALL leave the list only when the toast ends or the user leaves the page. Undo SHALL restore the title in place with its `added_at`, preferred platform and reminders unchanged. A failed removal SHALL bring the title back with an error message.

#### Scenario: Undo keeps everything
- **WHEN** a user removes "Esref Tek", which has a reminder, and chooses Undo within 5 seconds
- **THEN** the title is back in its place, and its `added_at` and reminder are unchanged

#### Scenario: Removal commits
- **WHEN** a user removes a title and the 5 seconds pass
- **THEN** the title is no longer on the list after a reload

#### Scenario: Leaving commits
- **WHEN** a user removes a title and navigates away within 5 seconds
- **THEN** the title is no longer on the list

### Requirement: List index cards
On `/lists`, each list SHALL show as a card with up to 3 posters of its soonest titles, its title count, its next release when it has one, and a "Default" badge on the default list. An empty list SHALL show a placeholder instead of posters. Each card SHALL link to its list page.

#### Scenario: Card content
- **WHEN** "Kids" holds 5 titles, the soonest releasing tomorrow
- **THEN** its card shows 3 posters, "5 titles" and that title as next

#### Scenario: Empty list card
- **WHEN** "Weekend" holds no titles
- **THEN** its card shows the placeholder, "0 titles" and no next release

### Requirement: List previews in the lists API
`GET /api/lists` SHALL add to each list `preview`, up to 3 poster paths of its soonest titles, and `next_release`, the soonest upcoming title's id, name and date, or null. Both SHALL only ever describe the caller's own lists. An invalid `title_id` SHALL still return `400` with the `{"error":{"code","message"}}` envelope.

#### Scenario: Preview fields
- **WHEN** a user with a list of 4 titles calls `GET /api/lists`
- **THEN** that list has 3 `preview` entries, the soonest first, and `next_release` names the soonest upcoming title

#### Scenario: No cross-user data
- **WHEN** user A calls `GET /api/lists`
- **THEN** no `preview` or `next_release` refers to a title only on user B's lists

#### Scenario: Invalid title id
- **WHEN** a user calls `GET /api/lists?title_id=abc`
- **THEN** the response is `400` with code `invalid_param` in the error envelope
