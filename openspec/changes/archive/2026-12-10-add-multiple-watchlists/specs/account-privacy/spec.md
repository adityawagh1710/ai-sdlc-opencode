# Spec Delta

## MODIFIED Requirements

### Requirement: Data export
`GET /api/me/export` SHALL return a JSON download of all data held about the signed-in user: profile, consent, sessions (without tokens), every watchlist with its name, default flag and entries, and reminders.

#### Scenario: Export
- **WHEN** a signed-in user requests an export
- **THEN** the response is `200` with `Content-Disposition: attachment` and JSON containing their profile and session list, and no token hashes

#### Scenario: Export includes named lists
- **WHEN** a user with a default list and a "Kids" list holding title 42 requests an export
- **THEN** the JSON contains both lists by name, marks the default list, and lists title 42 under "Kids"
