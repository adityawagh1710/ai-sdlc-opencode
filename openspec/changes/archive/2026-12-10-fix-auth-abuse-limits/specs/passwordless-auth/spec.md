# Spec Delta

## MODIFIED Requirements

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
