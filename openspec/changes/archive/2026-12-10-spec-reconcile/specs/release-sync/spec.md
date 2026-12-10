## MODIFIED Requirements

### Requirement: Watchmode free-plan usage
The Watchmode adapter SHALL use only endpoints the configured plan allows, and SHALL keep within a daily credit budget (default 80, configurable), persisted across runs. If the budget runs out mid-run, it SHALL stop calling Watchmode, report source status `budget_exhausted` and mark its batch incomplete, so nothing is marked stale. Data from it SHALL be refreshed or deleted within 30 days.

#### Scenario: Budget exhausted
- **WHEN** the adapter has used 80 credits today and more lookups are pending
- **THEN** no further Watchmode request is made today, the source status is `budget_exhausted`, and the run is recorded as `partial`

#### Scenario: Endpoint not in plan
- **WHEN** Watchmode rejects an endpoint because of the plan
- **THEN** the adapter stops using that endpoint for the run, records `plan_unsupported`, and the other sources still apply
