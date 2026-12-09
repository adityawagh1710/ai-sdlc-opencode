# user-sessions Specification

## Purpose

Keeps signed-in users authenticated safely across requests, and lets them see and end their sessions. Authenticated actions are protected against cross-site request forgery.

## Requirements

### Requirement: Session cookie
A successful verification SHALL create a new session. The session's token SHALL be 256 bits from a CSPRNG and stored only as a SHA-256 hash. It SHALL be sent as a cookie named with the `__Host-` prefix, with `HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/` and no `Domain`. Any session cookie the browser already held SHALL be replaced.

#### Scenario: Cookie attributes
- **WHEN** a user signs in
- **THEN** the `Set-Cookie` header has the `__Host-` name, `HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/` and no `Domain`

#### Scenario: Session fixation
- **WHEN** a browser that already holds a session cookie signs in again
- **THEN** a new token is issued, and the old token no longer authenticates

### Requirement: Session lifetime
A session SHALL end 30 days after creation, or after 7 days without use, whichever comes first. Using a session SHALL refresh its idle timer, recorded at most once every 5 minutes.

#### Scenario: Idle expiry
- **WHEN** a session is used again 8 days after its last use
- **THEN** the request is treated as signed out, with `401` `unauthenticated` from APIs

#### Scenario: Absolute expiry
- **WHEN** a session used daily reaches 30 days old
- **THEN** it stops authenticating

### Requirement: List and revoke sessions
`GET /api/sessions` SHALL list the user's active sessions with `id`, `created_at`, `last_seen_at`, a coarse device label (browser and OS family) and `current: true|false`. `DELETE /api/sessions/{id}` SHALL revoke one of the user's own sessions. A session id belonging to another user SHALL return `404`.

#### Scenario: Revoke another device
- **WHEN** a user revokes their laptop session from their phone
- **THEN** the laptop's next request is unauthenticated, and the phone stays signed in

#### Scenario: Another user's session id
- **WHEN** a user tries to delete a session id they do not own
- **THEN** the response is `404` with code `not_found`, and nothing changes

### Requirement: Sign out and sign out everywhere
`POST /api/auth/logout` SHALL end the current session and clear the cookie. `POST /api/auth/logout-all` SHALL end every session of the user, including the current one.

#### Scenario: Sign out everywhere
- **WHEN** a user with three sessions calls logout-all
- **THEN** all three stop authenticating, and the response clears the cookie

### Requirement: CSRF protection for state-changing requests
Every `POST`, `PUT`, `PATCH` and `DELETE` to the API SHALL require an `Origin` header equal to the configured app origin, and a `Content-Type` of `application/json` when there is a body. Requests failing either check SHALL get `403` `forbidden_origin` or `415` `unsupported_media_type`, before any state changes. Admin endpoints with bearer tokens are exempt from the Origin check.

#### Scenario: Cross-site form post
- **WHEN** a page on another origin submits a form POST to `/api/auth/logout-all` with the user's cookie
- **THEN** the response is `403`, and the sessions remain

#### Scenario: Missing Origin
- **WHEN** a state-changing request has no `Origin` header
- **THEN** the response is `403`

### Requirement: Authenticated responses are private
Responses to requests carrying a valid session SHALL include `Cache-Control: no-store` and `Vary: Cookie`, and SHALL never carry an `ETag` shared with anonymous responses.

#### Scenario: Profile response headers
- **WHEN** a signed-in user calls `GET /api/me`
- **THEN** the response has `Cache-Control: no-store`

### Requirement: Client clears user data on sign-out
On sign-out, the UI SHALL discard all user-specific data held in memory and refresh server-rendered views, so no previous user's data remains visible.

#### Scenario: Shared computer
- **WHEN** user A signs out and the browser back button is pressed
- **THEN** user A's account page and watchlist data are not shown
