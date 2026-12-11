# Spec Delta

## MODIFIED Requirements

### Requirement: Hourly sending job
`POST /api/admin/reminders` SHALL require the jobs bearer token, compared in constant time. It SHALL send every reminder due at or before now. Each reminder SHALL be sent at most once per (reminder, target date). A run that crashes or is retried SHALL NOT send duplicates. Concurrent runs SHALL be prevented, with `409` `job_running`. A failure for one user SHALL NOT stop the run for other users or skip delivery; the run SHALL still report the failure.

#### Scenario: Retry after crash
- **WHEN** a run crashes after queuing emails and the job is called again
- **THEN** no user receives the same reminder twice

#### Scenario: Crash after the email is handed to the mail server
- **WHEN** a reminder email is accepted by the mail server, the app crashes before recording it as sent, and the job runs again after the send lease has passed
- **THEN** the email is not sent again, and it is recorded as failed

#### Scenario: Wrong token
- **WHEN** the job is called with the sync token
- **THEN** the response is `401`, and nothing is sent


#### Scenario: One user's failure
- **WHEN** queuing the digest for one user fails during a run, and two other users also have reminders due
- **THEN** the other two users' digests are queued and delivered in that run, and the job reports the failure

### Requirement: Digest and daily cap
All of a user's reminders due in the same run SHALL be sent as one email listing each title. A user SHALL receive at most 5 reminder emails per IST day. Reminders beyond the cap SHALL go into the next day's first digest, and SHALL NOT be dropped.

#### Scenario: Three reminders due together
- **WHEN** three of a user's reminders are due in one run
- **THEN** the user receives one email listing all three titles

#### Scenario: Cap reached
- **WHEN** a user has already received 5 reminder emails today and another reminder is due
- **THEN** it is sent in the first digest after 00:00 IST

#### Scenario: Deferred reminder after its title changes
- **WHEN** a reminder deferred by the cap belongs to a title whose release is updated before the next IST day, without its date moving
- **THEN** it is still sent in the first digest after 00:00 IST, not skipped

## ADDED Requirements

### Requirement: Delivery runs that stop early keep unattempted emails queued
A delivery run that stops early, for example when its deadline passes, SHALL leave every email it has not attempted queued for the next run. An email it did send SHALL be recorded as sent.

#### Scenario: Run stops before reaching an email
- **WHEN** a delivery run's deadline passes after it has sent the first of three queued emails
- **THEN** the first is recorded as sent, and the other two are sent by the next run, not marked failed

#### Scenario: Run stops during a send
- **WHEN** a delivery run's deadline passes while an email is being handed to the mail server
- **THEN** that email's outcome is unknown: it is not retried, and once its send lease has passed it is marked failed
