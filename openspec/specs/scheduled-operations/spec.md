# scheduled-operations Specification

## Purpose

Runs the tracker's time-based work on the local machine (daily sync, hourly reminders and maintenance, nightly backups), and catches up after the machine was asleep or off.

## Requirements

### Requirement: Scheduled sync with catch-up
The scheduler SHALL request a full sync at 02:00 IST daily. It SHALL also request an `if_stale` sync at the start of every hour and when it starts, so a missed 02:00 run is made up within an hour of the machine being available.

#### Scenario: Laptop asleep at 02:00
- **WHEN** the machine sleeps from 23:00 to 08:30 IST
- **THEN** a sync runs at the 09:00 hourly check, or at scheduler start-up if that comes sooner

#### Scenario: Normal night
- **WHEN** the machine is on all night
- **THEN** exactly one full sync runs at 02:00 IST, and the hourly checks report `skipped`

### Requirement: Hourly jobs
Every hour, the scheduler SHALL call the reminders job and then the maintenance job, using the jobs token. After a sync that changed data, it SHALL request catalog revalidation.

#### Scenario: Hourly run
- **WHEN** the clock reaches the top of an hour
- **THEN** the scheduler calls `POST /api/admin/reminders` and then `POST /api/admin/maintenance`, each with the jobs token

### Requirement: Scheduler resilience
Each scheduled call SHALL be retried up to 3 times with backoff on network errors or `5xx`. It SHALL NOT be retried on `401`, `409` or `429`. Every outcome SHALL be logged with the job name, status and duration, without tokens.

#### Scenario: App restarting
- **WHEN** the app is unavailable for 20 seconds during an hourly run
- **THEN** the scheduler retries, the job eventually runs, and the log shows the retries

#### Scenario: Job already running
- **WHEN** the reminders job returns `409`
- **THEN** the scheduler logs it, and does not retry until the next hour

### Requirement: Nightly backups
Once per IST day, the maintenance job SHALL write a consistent snapshot of the database to `/app/data/backups/releases-YYYY-MM-DD.db` without blocking readers. It SHALL keep only the 7 most recent snapshots. Snapshot files SHALL be readable only by the app user.

#### Scenario: Retention
- **WHEN** the eighth daily backup is written
- **THEN** the oldest backup is deleted, and 7 remain

#### Scenario: Deleted account ages out of backups
- **WHEN** a user deleted their account 8 days ago
- **THEN** no remaining backup contains their email

### Requirement: Restore procedure
The documented restore SHALL replace the live database with a chosen snapshot while the app is stopped. After restore, the app SHALL start and serve the restored data.

#### Scenario: Restore drill
- **WHEN** the restore procedure is run with yesterday's snapshot
- **THEN** the app starts healthy, and data created after that snapshot is absent
