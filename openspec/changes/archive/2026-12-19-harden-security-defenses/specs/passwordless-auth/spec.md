## MODIFIED Requirements

### Requirement: Secret rotation
The server secret SHALL rotate without breaking pending codes or sent unsubscribe links. When `AUTH_SECRET_PREVIOUS` is set, tokens SHALL be issued with the current secret and accepted under either. `AUTH_SECRET_PREVIOUS` MUST be at least 32 bytes and differ from `AUTH_SECRET`. Updates to `AUTH_SECRET_PREVIOUS` or mail settings SHALL take effect without changing `AUTH_SECRET`.

#### Scenario: Code issued before rotation
- **WHEN** a code is issued, the operator moves the old secret to `AUTH_SECRET_PREVIOUS` and sets a new `AUTH_SECRET`, and the user then enters the code within 10 minutes
- **THEN** the user is signed in

#### Scenario: Unsubscribe link from before rotation
- **WHEN** a reminder email was sent before the rotation and its unsubscribe link is used afterwards
- **THEN** reminder emails are turned off for that user

#### Scenario: Invalid previous secret
- **WHEN** `AUTH_SECRET_PREVIOUS` equals `AUTH_SECRET` or is shorter than 32 bytes
- **THEN** the app refuses to start and names the variable

#### Scenario: Previous secret or mail config changes without changing AUTH_SECRET
- **WHEN** `AUTH_SECRET_PREVIOUS`, `SMTP_URL`, `EMAIL_API_KEY`, or `EMAIL_FROM` changes while `AUTH_SECRET` stays the same
- **THEN** subsequent auth requests rebuild the auth service with the updated configuration

### Requirement: Verify a code
`POST /api/auth/verify-code` SHALL accept `email` and `code`, and compare codes in constant time.
- **Success:** the code is consumed, a pending account becomes active, a new session starts, and the response is `200` with the user profile.
- **Failure:** every reason (wrong, expired, used, unknown email, locked) returns the same `400` `invalid_code` response, performing the same MAC computation work so timing does not distinguish non-matching states.

#### Scenario: Correct code
- **WHEN** a user enters the correct, unexpired code
- **THEN** a session cookie is set, the account is active, and the code cannot be reused

#### Scenario: Fifth wrong attempt
- **WHEN** a code receives its fifth wrong attempt
- **THEN** that code is invalidated, and even the correct code no longer works

#### Scenario: Non-matching states return uniform failure
- **WHEN** verification fails because the code is used, expired, attempt-locked, key-mismatched, or for an unknown email
- **THEN** the response is `400` `invalid_code` after computing a MAC
