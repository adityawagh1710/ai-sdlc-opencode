# Spec Delta

## MODIFIED Requirements

### Requirement: Catch-up mode
The trigger SHALL accept `{"mode":"if_stale"}`. In that mode it runs only when no fresh run finished in the last 20 hours. Otherwise it returns `200` with `{"status":"skipped"}`, without contacting any source. A fresh run is a `success`, or a `partial` run with no error from any source or step, such as one where only the Watchmode daily budget ran out. A run in which a source failed SHALL NOT count as fresh.

#### Scenario: Machine was asleep at 02:00
- **WHEN** the hourly scheduler calls with `if_stale` at 09:00, and the last success was 31 hours ago
- **THEN** a full sync runs

#### Scenario: Already fresh
- **WHEN** the scheduler calls with `if_stale` 3 hours after a successful run
- **THEN** the response is `200` with status `skipped`, and no outbound request is made

#### Scenario: Source outage is retried
- **WHEN** the 02:00 run was `partial` because TMDB failed, and the scheduler calls with `if_stale` at 03:00
- **THEN** a full sync runs

#### Scenario: Budget-limited run counts as fresh
- **WHEN** the 02:00 run was `partial` only because the Watchmode budget ran out, and the scheduler calls with `if_stale` at 03:00
- **THEN** the response is `200` with status `skipped`, and no outbound request is made
