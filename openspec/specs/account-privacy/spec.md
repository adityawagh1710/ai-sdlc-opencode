# account-privacy Specification

## Purpose

Gives users control over the personal data the tracker holds: view, export, edit and delete it. It also keeps that data to the minimum needed, for no longer than necessary, in line with India's DPDP Act.

## Requirements

### Requirement: Current user profile
`GET /api/me` SHALL return the signed-in user's `email`, `display_name`, `status` and `created_at`. `PATCH /api/me` SHALL allow changing `display_name`, with the same validation as sign-up. Unauthenticated calls SHALL return `401` `unauthenticated`.

#### Scenario: Signed out
- **WHEN** a request without a valid session calls `GET /api/me`
- **THEN** the response is `401` with code `unauthenticated`

### Requirement: Data minimisation
The system SHALL store, for each user, only:
- email, display name, status, consent time and notice version;
- sessions, with a coarse device label and no IP address;
- watchlist and reminders;
- pending email-outbox entries.

Logs SHALL NOT contain codes, session tokens or full email addresses; emails are masked, for example `a***@example.com`.

#### Scenario: Log audit
- **WHEN** a full sign-up, sign-in and sign-out runs in a test with logs captured
- **THEN** the logs contain no 6-digit code, no token and no unmasked email

### Requirement: Data export
`GET /api/me/export` SHALL return a JSON download of all data held about the signed-in user: profile, consent, sessions (without tokens), every watchlist with its name, default flag and entries, and reminders.

#### Scenario: Export
- **WHEN** a signed-in user requests an export
- **THEN** the response is `200` with `Content-Disposition: attachment` and JSON containing their profile and session list, and no token hashes

#### Scenario: Export includes named lists
- **WHEN** a user with a default list and a "Kids" list holding title 42 requests an export
- **THEN** the JSON contains both lists by name, marks the default list, and lists title 42 under "Kids"

### Requirement: Account deletion
`DELETE /api/me` SHALL permanently delete the user and everything linked to them: sessions, codes, watchlist, reminders and queued emails. It SHALL clear the session cookie and return `204`. The account page SHALL require typing the account's email to confirm. Copies in nightly backups SHALL age out within 7 days, and the privacy notice SHALL say so.

#### Scenario: Delete account
- **WHEN** a user confirms deletion
- **THEN** no row in any table references their user id or email, and their other sessions stop working

#### Scenario: Re-sign-up after deletion
- **WHEN** the same email signs up again later
- **THEN** a fresh pending account is created with no previous data

#### Scenario: Deleted data in backups
- **WHEN** a user deletes their account and 8 nightly backups have run since
- **THEN** no backup file contains their user id or email

### Requirement: Privacy notice and consent
A `/privacy` page SHALL describe in plain language:
- what is stored and why, and how long it is kept;
- the user's rights: access (export), correction, erasure and withdrawal of consent;
- how to contact the grievance contact;
- that the user will be informed of any breach that affects them.

The notice SHALL carry a version. Sign-up SHALL record which version the user accepted.

#### Scenario: Consent recorded
- **WHEN** a user signs up while notice version `2026-12-09` is current
- **THEN** their account stores that version and the consent time

### Requirement: Retention clean-up
An hourly maintenance job, `POST /api/admin/maintenance`, SHALL require its own bearer token, compared in constant time. It SHALL:
- delete pending accounts older than 7 days;
- delete codes more than 1 day past expiry;
- delete sessions past their absolute or idle expiry;
- delete sent or failed outbox entries older than 7 days.

#### Scenario: Unverified account purge
- **WHEN** the job runs and a pending account was created 8 days ago
- **THEN** that account and its codes are deleted

#### Scenario: Wrong token
- **WHEN** the job is called with the sync token or no token
- **THEN** the response is `401`, and nothing is deleted

### Requirement: Account page
The account page SHALL show the profile with an editable display name, the active sessions with revoke buttons, a "Sign out everywhere" action, a data export button, and account deletion. It SHALL be reachable only when signed in; signed-out visitors are redirected to sign-in.

#### Scenario: Signed-out visit
- **WHEN** a signed-out visitor opens `/account`
- **THEN** they are redirected to `/signin`
