# Spec Delta

## MODIFIED Requirements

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
