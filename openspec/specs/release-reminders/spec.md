# release-reminders Specification

## Purpose

Emails signed-in users before titles they follow are released. Reminders stay correct when dates are approximate or change, never send twice, and stop as soon as the user opts out.

## Requirements

### Requirement: Manage reminders
- `GET /api/reminders` SHALL list the user's reminders per title, with their offsets and next send times in IST.
- `PUT /api/reminders` with `{title_id, offsets}` SHALL replace that title's reminder set. Offsets are a non-empty subset of `release_day`, `1d`, `1w`. A title on none of the user's lists SHALL be added to the default list.
- `DELETE /api/reminders?title_id=<id>` SHALL remove that title's reminders.

All three SHALL require a session and pass the CSRF checks.

#### Scenario: Set two offsets
- **WHEN** a user PUTs `{title_id: 42, offsets: ["1d","release_day"]}`
- **THEN** title 42 has exactly those two reminders and is on the watchlist

#### Scenario: Invalid offset
- **WHEN** offsets contain `"2h"` or are empty
- **THEN** the response is `400` with code `invalid_param`

#### Scenario: Title already on a named list
- **WHEN** title 42 is only on "Kids" and the user sets reminders on it
- **THEN** title 42 gets the reminders and is not added to the default list

### Requirement: Reminder limit
A user SHALL have reminders on at most 50 titles. Setting reminders on a 51st title SHALL return `409` with code `limit_reached`.

#### Scenario: Fifty-first title
- **WHEN** a user with reminders on 50 titles sets one on another title
- **THEN** the response is `409`, and nothing changes

### Requirement: Send time
A reminder for a title SHALL target the earliest upcoming `day`-precision release among:
- the user's preferred platform, if one is set;
- otherwise, all the title's platforms.

It SHALL be due at 09:00 IST on the release day, the day before, or 7 days before, according to its offset. Times SHALL be stored in UTC. A reminder whose due time has already passed when it is set SHALL NOT be sent.

#### Scenario: One day before
- **WHEN** a release is on 19 Dec 2026 and the user picks `1d`
- **THEN** the reminder is due at 09:00 IST on 18 Dec 2026 (03:30 UTC)

#### Scenario: Offset already past
- **WHEN** a user sets `1w` three days before release
- **THEN** that offset is stored as skipped, and only the remaining offsets are sent

### Requirement: Approximate and unknown dates
Reminders for a title with no `day`-precision upcoming release SHALL wait. When a sync gives the title an exact date, the reminders SHALL be scheduled. The first email for that title SHALL say the exact date has been announced.

#### Scenario: Month becomes exact
- **WHEN** a followed title moves from "January 2027" to 14 Jan 2027
- **THEN** its reminders are scheduled for that date, and the next reminder email notes "date announced"

### Requirement: Date changes recalculate reminders
When a release date changes, unsent reminders SHALL be rescheduled. The next email for that title SHALL state the old and new dates. If the date moved later, reminders already sent for the old date SHALL be re-armed for the new date. A release that becomes stale SHALL pause its reminders until it is upcoming again.

#### Scenario: Postponed after the 1-week reminder
- **WHEN** the 1-week reminder was sent for 12 Dec, and the release then moves to 26 Dec
- **THEN** all offsets are scheduled against 26 Dec, and the next email says "Date changed: 12 Dec -> 26 Dec"

#### Scenario: Release goes stale
- **WHEN** a followed release is marked stale
- **THEN** its pending reminders are not sent while it remains stale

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

### Requirement: Reminder email content
Each reminder email SHALL list, for each title: the name (with season), platform, IST date, any date-change or date-announced note, and a link to its detail page. Each email SHALL include a one-click unsubscribe link and `List-Unsubscribe` plus `List-Unsubscribe-Post: List-Unsubscribe=One-Click` headers. Text from outside sources SHALL be escaped.

#### Scenario: Email headers
- **WHEN** a reminder email is captured in the mail catcher
- **THEN** it has both unsubscribe headers, and the body has an unsubscribe link and a detail link per title

### Requirement: Unsubscribe
The unsubscribe link SHALL carry a signed, user-specific token. A `POST` to it SHALL turn off reminder emails for that user, without a session. Opening the link in a browser SHALL show a confirmation page with a button that sends the `POST`. Re-enabling SHALL be possible from the account page. Tokens SHALL NOT reveal the email address, and a tampered token SHALL be rejected.

#### Scenario: One-click unsubscribe
- **WHEN** a mail client POSTs to the `List-Unsubscribe` URL
- **THEN** reminder emails stop for that user, and the response is `200`

#### Scenario: Tampered token
- **WHEN** the token is altered
- **THEN** the response is `400` with code `invalid_token`, and nothing changes

#### Scenario: Opted-out user
- **WHEN** a user has unsubscribed and a reminder becomes due
- **THEN** no email is sent, and the reminder is marked `suppressed`
### Requirement: Outbox emails are sent at most once
Every queued email, including reminders and sign-in codes, SHALL be sent at most once. An email whose send attempt ended with a known failure SHALL be retried with backoff, up to 5 attempts. An email whose outcome is unknown, because a send was started and never recorded, SHALL NOT be sent again. Once its send lease has passed, it SHALL be marked failed and logged without the recipient's address.

#### Scenario: Known failure is retried
- **WHEN** the mail server rejects a send with a temporary error
- **THEN** the email is sent again after the backoff, and counts toward its 5 attempts

#### Scenario: Unknown outcome is not resent
- **WHEN** an email has been in the sending state for longer than its lease
- **THEN** the next delivery run marks it failed and does not send it
### Requirement: Delivery runs that stop early keep unattempted emails queued
A delivery run that stops early, for example when its deadline passes, SHALL leave every email it has not attempted queued for the next run. An email it did send SHALL be recorded as sent.

#### Scenario: Run stops before reaching an email
- **WHEN** a delivery run's deadline passes after it has sent the first of three queued emails
- **THEN** the first is recorded as sent, and the other two are sent by the next run, not marked failed

#### Scenario: Run stops during a send
- **WHEN** a delivery run's deadline passes while an email is being handed to the mail server
- **THEN** that email's outcome is unknown: it is not retried, and once its send lease has passed it is marked failed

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
