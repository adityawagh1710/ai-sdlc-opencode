# platform-preferences Specification

## Purpose

Lets a signed-in user say which streaming platforms they have, so the home page can highlight upcoming releases on those platforms.

## Requirements

### Requirement: Manage platform preferences
`GET /api/me/platforms` SHALL return the user's chosen platform slugs. `PUT /api/me/platforms` with `{platforms: [...]}` SHALL replace them. Every slug MUST be on the catalog platform allow-list, with at most 20 entries. A body without a `platforms` array SHALL be rejected, so a malformed request never clears the list. Both SHALL require a session, and the PUT SHALL pass the CSRF checks.

#### Scenario: Save preferences
- **WHEN** a user PUTs `{platforms: ["netflix","jiohotstar"]}`
- **THEN** a later GET returns exactly those two slugs

#### Scenario: Unknown platform
- **WHEN** the list contains `"fakeflix"`
- **THEN** the response is `400` with code `invalid_param`, and nothing changes

#### Scenario: Missing list
- **WHEN** a user PUTs `{}` or `{"platforms": null}`
- **THEN** the response is `400` with code `invalid_param`, and the saved platforms are unchanged

### Requirement: New on your platforms row
For a signed-in user with at least one preferred platform, the home page SHALL show "New on your platforms": up to 20 titles with an upcoming release on those platforms, soonest first. Users without preferences SHALL see a prompt to choose platforms instead. Signed-out visitors SHALL see neither.

#### Scenario: Preferences set
- **WHEN** a user who prefers Netflix and Zee5 opens the home page
- **THEN** the row shows only titles with an upcoming Netflix or Zee5 release

#### Scenario: No preferences
- **WHEN** a signed-in user has no preferences
- **THEN** the row is replaced by a "Choose your platforms" prompt linking to the account page

### Requirement: Preferences are personal data
Platform preferences SHALL be included in the account data export, and removed when the account is deleted.

#### Scenario: Export includes preferences
- **WHEN** a user with preferences exports their data
- **THEN** the export contains their platform list
