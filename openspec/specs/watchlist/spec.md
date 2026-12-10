# watchlist Specification

## Purpose

Lets a signed-in user keep a personal, server-side list of titles they want to follow, available on every device they sign in from.

## Requirements

### Requirement: Manage the watchlist
- `GET /api/watchlist` SHALL return the signed-in user's entries (`title_id`, `preferred_platform` or null, `added_at`) together with title summaries.
- `PUT /api/watchlist` with `{title_id, preferred_platform?}` SHALL add or update an entry, idempotently.
- `DELETE /api/watchlist?title_id=<id>` SHALL remove the entry and its reminders.

All three SHALL require a session and pass the CSRF checks.

#### Scenario: Add twice
- **WHEN** a user PUTs the same title twice
- **THEN** the watchlist contains one entry for it, and both responses are `200`

#### Scenario: Remove clears reminders
- **WHEN** a user removes a title that had reminders
- **THEN** the entry and all its reminders are deleted

#### Scenario: Signed out
- **WHEN** a request without a session calls any watchlist endpoint
- **THEN** the response is `401` with code `unauthenticated`

### Requirement: Watchlist entries reference titles and platforms
`title_id` MUST exist. `preferred_platform`, when given, MUST be a platform on which that title has a release.

#### Scenario: Unknown title
- **WHEN** a user adds title id 999999, which does not exist
- **THEN** the response is `404` with code `not_found`

#### Scenario: Platform not offered
- **WHEN** a user sets preferred platform `zee5` for a title only on Netflix
- **THEN** the response is `400` with code `invalid_param`

### Requirement: Watchlist size limit
A user's watchlist SHALL hold at most 500 titles. Adding beyond that SHALL return `409` with code `limit_reached`.

#### Scenario: Full watchlist
- **WHEN** a user with 500 entries adds another title
- **THEN** the response is `409` with code `limit_reached`

### Requirement: Watchlist in the UI
Signed-in users SHALL see a watchlist toggle on title cards, the hero and the detail page.
- Toggles SHALL update instantly and roll back with a toast if the request fails.
- Watchlisted titles SHALL show a filled state everywhere they appear.
- The home page SHALL show a "My watchlist" row of upcoming watchlisted titles.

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
