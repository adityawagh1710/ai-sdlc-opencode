## ADDED Requirements

### Requirement: Overdue and suppressed reminders
A reminder still unsent more than 24 hours after it was due SHALL be marked `skipped` and never sent, so a machine that was off for days does not send stale reminders. A reminder marked `suppressed` while the user had reminder emails off SHALL stay suppressed when emails are turned back on. Reminders due after re-enabling SHALL be sent as usual.

#### Scenario: Machine off for two days
- **WHEN** a reminder was due 30 hours ago and the hourly job runs for the first time since
- **THEN** no email is sent for it, and it is marked `skipped`

#### Scenario: Re-enabling emails
- **WHEN** a user's reminder was suppressed while emails were off, and the user turns reminder emails back on
- **THEN** the suppressed reminder is not sent, and the user's next due reminder is sent

### Requirement: Test clock for the reminders job
When the server runs with `NODE_ENV=test`, `POST /api/admin/reminders` SHALL accept an `X-Test-Clock-Offset` header of whole seconds, up to 400 days either way, and run the job as if the clock were shifted by it. In any other mode, or for an invalid value, the header SHALL be ignored and the job SHALL use the real clock.

#### Scenario: Offset in test mode
- **WHEN** the server runs with `NODE_ENV=test` and the job is called with `X-Test-Clock-Offset: 86400`
- **THEN** reminders due within the next day are sent

#### Scenario: Offset outside test mode
- **WHEN** the server runs in production and the job is called with `X-Test-Clock-Offset: 86400`
- **THEN** the header is ignored, and only reminders due by the real clock are sent
