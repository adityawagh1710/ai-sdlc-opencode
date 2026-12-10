## MODIFIED Requirements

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
