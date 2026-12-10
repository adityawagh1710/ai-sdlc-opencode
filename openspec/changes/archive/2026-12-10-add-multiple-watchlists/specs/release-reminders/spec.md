# Spec Delta

## MODIFIED Requirements

### Requirement: Manage reminders
- `GET /api/reminders` SHALL list the user's reminders per title, with their offsets and next send times in IST.
- `PUT /api/reminders` with `{title_id, offsets}` SHALL replace that title's reminder set. Offsets are a non-empty subset of `release_day`, `1d`, `1w`. A title on none of the user's lists SHALL be added to the default list.
- `DELETE /api/reminders?title_id=<id>` SHALL remove that title's reminders.

All three SHALL require a session and pass the CSRF checks.

#### Scenario: Set two offsets
- **WHEN** a user PUTs `{title_id: 42, offsets: ["1d","release_day"]}`
- **THEN** title 42 has exactly those two reminders and is on the watchlist

#### Scenario: Invalid offset
- **WHEN** offsets contain `"2h"` or are empty
- **THEN** the response is `400` with code `invalid_param`

#### Scenario: Title already on a named list
- **WHEN** title 42 is only on "Kids" and the user sets reminders on it
- **THEN** title 42 gets the reminders and is not added to the default list
