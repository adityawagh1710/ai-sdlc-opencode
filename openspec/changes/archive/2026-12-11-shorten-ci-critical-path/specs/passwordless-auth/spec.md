# Spec Delta

## ADDED Requirements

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
