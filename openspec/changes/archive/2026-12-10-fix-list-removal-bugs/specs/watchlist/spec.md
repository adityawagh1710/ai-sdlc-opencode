# Spec Delta

## MODIFIED Requirements

### Requirement: Watchlist entries reference titles and platforms
`title_id` MUST exist, when adding and when removing. Removing a title that exists but is not on the list SHALL succeed with `204`. `preferred_platform`, when given, MUST be a platform on which that title has a release.

#### Scenario: Unknown title
- **WHEN** a user adds title id 999999, which does not exist
- **THEN** the response is `404` with code `not_found`

#### Scenario: Remove an unknown title
- **WHEN** a user calls `DELETE /api/watchlist?title_id=999999`, with or without `scope=all`, and title 999999 does not exist
- **THEN** the response is `404` with code `not_found`

#### Scenario: Platform not offered
- **WHEN** a user sets preferred platform `zee5` for a title only on Netflix
- **THEN** the response is `400` with code `invalid_param`

### Requirement: Watchlist in the UI
Signed-in users SHALL see a watchlist toggle on title cards, the hero and the detail page. It SHALL add the title to, or remove it from, the default list.
- Toggles SHALL update instantly and roll back with a toast if the request fails.
- Titles on any of the user's lists SHALL show a filled state everywhere.

Signed-out users who press the toggle SHALL be sent to sign in and returned to the same page.

#### Scenario: Optimistic toggle with failure
- **WHEN** a user taps the watchlist button and the request fails
- **THEN** the button shows the filled state at once, then reverts, and a toast says the change was not saved

#### Scenario: Signed-out toggle
- **WHEN** a signed-out user taps the watchlist button on `/title/42`
- **THEN** they are sent to `/signin`, and after signing in they return to `/title/42`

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

#### Scenario: Remove an unknown title from a list
- **WHEN** a user calls `DELETE /api/lists/<id>/items/999999` on their own list, and title 999999 does not exist
- **THEN** the response is `404` with code `not_found`, and the list is unchanged

#### Scenario: Remove a title that is not on the list
- **WHEN** a user calls `DELETE /api/lists/<id>/items/42` on their own list, and title 42 exists but is not on that list
- **THEN** the response is `204`, and the list is unchanged

## ADDED Requirements

### Requirement: Remove a title from every list
`DELETE /api/watchlist?title_id=<id>&scope=all` SHALL remove the title from every one of the user's lists in one step, and return `204`. Its reminders and preferred platform SHALL be deleted with it. Any `scope` value other than `all` SHALL return `400` with code `invalid_param`. The endpoint SHALL require a session and pass the CSRF checks.

#### Scenario: Remove from every list
- **WHEN** title 42 is on the default list and on "Kids" with a reminder, and the user calls `DELETE /api/watchlist?title_id=42&scope=all`
- **THEN** the response is `204`, title 42 is on none of the user's lists, and its reminders and preferred platform are deleted

#### Scenario: Unknown scope on delete
- **WHEN** a user calls `DELETE /api/watchlist?title_id=42&scope=some`
- **THEN** the response is `400` with code `invalid_param` in the `{"error":{"code","message"}}` envelope, and no list changes

### Requirement: Home watchlist row
The home "My watchlist" row SHALL show titles from any of the user's lists that have a release still to come or no release date yet. Titles whose every release is out SHALL NOT appear. Dated titles SHALL come first, soonest release first, then undated titles. The row's "See all" link SHALL go to `/lists`. When no title qualifies, the row SHALL be hidden.

#### Scenario: Released titles left out
- **WHEN** a user's lists hold one title releasing next week, one releasing tomorrow, one with no date and one released last month
- **THEN** the row shows the title releasing tomorrow, then next week's title, then the undated one, and not the released title

#### Scenario: See all
- **WHEN** a user follows the row's "See all" link
- **THEN** they land on `/lists`

#### Scenario: Nothing upcoming
- **WHEN** every title on the user's lists has already been released
- **THEN** the home page shows no "My watchlist" row

### Requirement: Account page watchlist removal
The account page's Watchlist section SHALL list every title on any of the user's lists. Its Remove button SHALL take the title off every one of the user's lists, which also clears its reminders and preferred platform, and SHALL say that it did. A failed removal SHALL leave the title listed and show an error message.

#### Scenario: Title only on a named list
- **WHEN** title 42 is only on "Kids" and the user presses Remove for it on the account page
- **THEN** the page says the title was removed from all lists, and title 42 is still absent after a reload and from `/lists/<Kids id>`

#### Scenario: Removal fails
- **WHEN** the user presses Remove and the request fails
- **THEN** the title stays in the list and an error message is shown
