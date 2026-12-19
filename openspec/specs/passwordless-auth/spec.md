# passwordless-auth Specification

## Purpose

Lets people create an account and sign in with only their email address, using short-lived one-time codes. Abuse limits and non-enumeration protect both users and the service.

## Requirements

### Requirement: Email normalisation
Every endpoint that accepts an email address SHALL trim it and lowercase it. It SHALL then reject the address with `400` `invalid_email` unless it has exactly one `@`, is at most 254 characters, has a local part of at most 64 characters, and has a domain containing a dot with valid DNS label characters.

#### Scenario: Mixed case and spaces
- **WHEN** a user submits `  Asha@Example.COM `
- **THEN** the address is handled as `asha@example.com`

#### Scenario: Malformed address
- **WHEN** a user submits `asha@@example` or a 300-character address
- **THEN** the response is `400` with error code `invalid_email`

### Requirement: Sign up creates a pending account
`POST /api/auth/signup` SHALL accept `email`, an optional `display_name` and `consent: true`. For a new address, it SHALL create a pending account recording the consent time and privacy-notice version, then send a code. For an existing address, it SHALL send a sign-in code instead. In both cases the response is `202` `{"status":"code_sent"}`.

#### Scenario: New user signs up
- **WHEN** a new user signs up with consent
- **THEN** a pending account exists, a code email is queued, and the response is `202` `{"status":"code_sent"}`

#### Scenario: Existing email signs up again
- **WHEN** someone signs up with an email that already has an account
- **THEN** a sign-in code is sent, no account data changes, and the response is identical to the new-user case

#### Scenario: Consent missing
- **WHEN** `consent` is absent or false
- **THEN** the response is `400` with error code `consent_required`, and no account is created

#### Scenario: Invalid display name
- **WHEN** `display_name` is longer than 40 characters or contains a URL, `<`, `>` or control characters
- **THEN** the response is `400` with error code `invalid_display_name`

### Requirement: Request a sign-in code
`POST /api/auth/request-code` SHALL accept `email`. It SHALL return `202` `{"status":"code_sent"}` whether or not an account exists. It SHALL send a code only to existing accounts.

#### Scenario: Unknown email
- **WHEN** someone requests a code for an address with no account
- **THEN** the response is the same `202` body, no email is sent, and response timing does not reveal the difference (median within 50 ms of the known-account case)

### Requirement: Code generation and storage
Codes SHALL meet all of these rules:
- 6 decimal digits from a cryptographically secure source;
- stored only as an HMAC-SHA256 keyed with the server secret, with a key version;
- valid for 10 minutes and usable once;
- issuing a new code for an address SHALL invalidate any earlier one.

#### Scenario: New code replaces old
- **WHEN** a user requests a second code and then enters the first one
- **THEN** verification fails

#### Scenario: Expired code
- **WHEN** a code is entered 11 minutes after it was issued
- **THEN** verification fails with the generic error

#### Scenario: Code not stored in plain text
- **WHEN** the database is inspected after a code is issued
- **THEN** no column contains the 6-digit code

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

### Requirement: Abuse limits on code requests
Code emails SHALL be limited to:
- 5 per hour per address and 5 per hour per client IP;
- 10 per day per address;
- one per 30 seconds per address.

Requests over a limit SHALL get `429` `rate_limited` with `Retry-After`. These responses SHALL look the same for known and unknown addresses. Each hourly limit SHALL be a continuous rolling window that does not reset at a calendar or UTC day boundary.

#### Scenario: Resend too soon
- **WHEN** a user requests another code 10 seconds after the last one
- **THEN** the response is `429` with `Retry-After` of about 20 seconds, and no email is sent

#### Scenario: Email bombing
- **WHEN** an attacker requests codes for one address 50 times in a day from many IPs
- **THEN** at most 10 code emails reach that address that day

#### Scenario: Per-IP limit across UTC midnight
- **WHEN** one client IP requests codes for different addresses 5 times between 23:40 and 23:59 UTC, and again at 00:05 UTC
- **THEN** the request at 00:05 UTC gets `429` `rate_limited` with a `Retry-After` header, and no email is sent

### Requirement: Failed verification cap
An address SHALL accept at most 20 failed verifications in a rolling 24 hours. Beyond that, verification for that address SHALL fail with the generic `invalid_code` response until the window passes. Attempts rejected because the address is locked SHALL NOT count as failures and SHALL NOT extend the lock.

#### Scenario: Guessing across many codes
- **WHEN** an attacker makes 20 wrong guesses across several codes for one address within a day
- **THEN** further verifications for that address fail, even with a correct code, until 24 hours after the first failure

#### Scenario: Guessing while locked does not extend the lock
- **WHEN** an address is locked after 20 failures, and an attacker keeps sending wrong codes for it every few minutes
- **THEN** each of those attempts gets the generic `400` `invalid_code` response, and a correct, unexpired code for that address is accepted once 24 hours have passed since the first of the 20 failures

### Requirement: Code emails
Code emails SHALL contain the code, its 10-minute validity and a note that the user can ignore the message. They SHALL NOT contain a sign-in link. The display name SHALL be escaped in the HTML part. Emails SHALL be queued and sent asynchronously, and failed sends retried, up to 5 attempts over 1 hour.

#### Scenario: Email content
- **WHEN** a code email is captured in the local mail catcher
- **THEN** it contains the 6-digit code, no `http` link to the app, and a plain-text part

### Requirement: Sign-in and sign-up screens
The sign-up screen SHALL offer email, an optional display name and a privacy consent checkbox linked to `/privacy`. The sign-in screen SHALL offer email only. Both SHALL continue to a code screen in the same tab, with:
- six single-digit inputs using `autocomplete="one-time-code"` and `inputmode="numeric"`;
- paste of a full code, auto-advance and backspace-to-previous;
- a 30-second resend timer.

Email and code SHALL never appear in the URL, and error messages SHALL be generic.

#### Scenario: Paste a code
- **WHEN** a user pastes "482913" into the first box
- **THEN** all six boxes fill, and verification is submitted

#### Scenario: URL stays clean
- **WHEN** a user completes sign-in
- **THEN** no URL visited during the flow contained the email or the code

#### Scenario: Accessible code input
- **WHEN** a screen-reader user reaches the code screen
- **THEN** the group is labelled "6-digit code", and each box announces its position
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

### Requirement: Sign-in screens recover from errors in place
After an error on the email step, the fields SHALL keep what the user entered. After a wrong code, the code boxes SHALL be cleared and focus SHALL return to the first box.

#### Scenario: Email step keeps its values after an error
- **WHEN** a user submits the sign-up form with email, display name and consent, and the request fails
- **THEN** the error is shown, and the email, display name and consent box still hold what the user entered

#### Scenario: Wrong code returns focus
- **WHEN** a keyboard user enters a wrong code
- **THEN** the boxes are cleared, and focus is on the first box

### Requirement: Test clock for code requests
When the server runs with `NODE_ENV=test`, `POST /api/auth/request-code` and `POST /api/auth/signup` SHALL accept an `X-Test-Clock-Offset` header of whole seconds from 0 to 3600. They SHALL check and record that one request's code limits as if the clock were that far ahead. The code, its expiry and its email SHALL keep the real clock. In any other mode the header SHALL be ignored and logged. A malformed, negative or larger value SHALL also be ignored, and SHALL never produce an error response.

#### Scenario: Second code without waiting in test mode
- **WHEN** a test-mode server gets a request-code for an address, then another for it 1 second later with `X-Test-Clock-Offset: 31`
- **THEN** both get `202`, and the second code replaces the first

#### Scenario: Header ignored in production
- **WHEN** a server with `NODE_ENV=production` gets a request-code for an address, then another for it 1 second later with `X-Test-Clock-Offset: 31`
- **THEN** the second gets `429` `rate_limited` with `Retry-After`, no second email is sent, and the ignored header is logged

#### Scenario: Out-of-range offset
- **WHEN** a test-mode server gets `X-Test-Clock-Offset: 86400`, `-31` or `abc` on a request-code sent 1 second after the last one
- **THEN** the header is ignored and the response is `429` `rate_limited`

#### Scenario: Hourly limits still apply in test mode
- **WHEN** a test-mode server gets six request-codes for one address with offsets 0, 31, 62, 93, 124 and 155
- **THEN** the first five get `202`, and the sixth gets `429` because it is the sixth code within an hour
