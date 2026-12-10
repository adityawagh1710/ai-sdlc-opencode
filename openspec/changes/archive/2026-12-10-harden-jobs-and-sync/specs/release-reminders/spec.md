# Spec Delta

## MODIFIED Requirements

### Requirement: Hourly sending job
`POST /api/admin/reminders` SHALL require the jobs bearer token, compared in constant time. It SHALL send every reminder due at or before now. Each reminder SHALL be sent at most once per (reminder, target date). A run that crashes or is retried SHALL NOT send duplicates. Concurrent runs SHALL be prevented, with `409` `job_running`.

#### Scenario: Retry after crash
- **WHEN** a run crashes after queuing emails and the job is called again
- **THEN** no user receives the same reminder twice

#### Scenario: Crash after the email is handed to the mail server
- **WHEN** a reminder email is accepted by the mail server, the app crashes before recording it as sent, and the job runs again after the send lease has passed
- **THEN** the email is not sent again, and it is recorded as failed

#### Scenario: Wrong token
- **WHEN** the job is called with the sync token
- **THEN** the response is `401`, and nothing is sent

## ADDED Requirements

### Requirement: Outbox emails are sent at most once
Every queued email, including reminders and sign-in codes, SHALL be sent at most once. An email whose send attempt ended with a known failure SHALL be retried with backoff, up to 5 attempts. An email whose outcome is unknown, because a send was started and never recorded, SHALL NOT be sent again. Once its send lease has passed, it SHALL be marked failed and logged without the recipient's address.

#### Scenario: Known failure is retried
- **WHEN** the mail server rejects a send with a temporary error
- **THEN** the email is sent again after the backoff, and counts toward its 5 attempts

#### Scenario: Unknown outcome is not resent
- **WHEN** an email has been in the sending state for longer than its lease
- **THEN** the next delivery run marks it failed and does not send it
