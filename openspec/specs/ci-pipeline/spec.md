# ci-pipeline Specification

## Purpose

Defines which CI jobs run for which changes, how the required checks report when jobs are skipped, and the test fixtures that keep the suite fast enough to run on every push and pull request.

## Requirements

### Requirement: Docs-only pull requests skip the heavy jobs
CI SHALL classify each pull request's changed files. A change is docs-only when every file is under `/openspec/`, or is a Markdown file outside the app folder, at the top of the app folder or under its `docs/` folder. For a docs-only pull request, the unit, e2e, perf and docker jobs SHALL be skipped, and lint and the security checks SHALL run as usual. Any other pull request, and every push to `main`, SHALL run every job.

#### Scenario: Archive pull request
- **WHEN** a pull request changes only `/openspec/specs/release-calendar/spec.md` and moves files under `/openspec/changes/`
- **THEN** lint and the security checks run, and the unit, e2e, perf and docker jobs are skipped

#### Scenario: Mixed pull request
- **WHEN** a pull request changes `/README.md` and `components/calendar/CalendarGrid.tsx`
- **THEN** every job runs

#### Scenario: Markdown inside the app
- **WHEN** a pull request changes only `app/notes.md`
- **THEN** every job runs, because only Markdown at the top of the app folder or under its `docs/` folder counts as documentation

#### Scenario: Push to main
- **WHEN** a docs-only commit is pushed to `main`
- **THEN** every job runs

### Requirement: Classification fails safe
If the changed files cannot be listed or classified, or the list is empty, the pull request SHALL be treated as not docs-only and every job SHALL run. File names from the diff SHALL never be evaluated as shell code or workflow expressions. The classification SHALL produce only a true or false result.

#### Scenario: Classification step fails
- **WHEN** listing the changed files fails on a pull request
- **THEN** the unit, e2e, perf and docker jobs run

#### Scenario: Hostile file name
- **WHEN** a pull request adds a file named `$(curl x).md` under `/openspec/`
- **THEN** the name is classified as plain text, and no command in it runs

### Requirement: Required checks report on every pull request
The required checks `unit`, `perf` and `e2e` SHALL report a result on every pull request, so that a docs-only pull request is never left waiting. A check SHALL pass on a skip only when the pull request was classified as docs-only. When any job behind `perf` or `e2e` fails or is cancelled, that check SHALL fail, as before.

#### Scenario: Docs-only pull request is mergeable
- **WHEN** a docs-only pull request finishes CI
- **THEN** `unit`, `perf` and `e2e` all report success, and nothing is left pending

#### Scenario: A perf job fails
- **WHEN** a code pull request's signed-in perf job fails its budget
- **THEN** the `perf` check fails

### Requirement: Go tests start from a migrated database template
Each Go test that needs an empty database SHALL get its own database at the latest schema. That database SHALL be a copy of one template migrated once per test binary, not a fresh migration. Copies SHALL share no rows with each other or with the template. Tests that exercise migrations themselves SHALL keep migrating from scratch. No assertion, property-test iteration count or coverage threshold SHALL be lowered to make the suite faster.

#### Scenario: Independent copies
- **WHEN** one test writes a row to its database and another test opens a database
- **THEN** the second database has no rows, and its schema version is the latest migration

#### Scenario: Property test speed
- **WHEN** a property test opens a database on each of its 100 iterations under the race detector
- **THEN** each open costs a copy of the template, not a run of every migration

### Requirement: Signed-out Lighthouse pages run in parallel legs
The signed-out Lighthouse check SHALL run as parallel legs of one job. Across the legs, every page listed in the signed-out Lighthouse configuration SHALL be measured exactly once, with the same run count, median assertion and budgets as that configuration. The read-latency test and the home bundle budget SHALL each run once per CI run. The required `perf` check SHALL fail when any leg fails or is cancelled.

#### Scenario: Every page measured once
- **WHEN** CI runs on a code pull request
- **THEN** `/`, `/browse`, `/title/1` and `/calendar` are each measured by exactly one leg, three runs each, against the same budgets

#### Scenario: A page added to the configuration
- **WHEN** a page is added to the signed-out Lighthouse configuration but to no leg
- **THEN** the workflow test fails

#### Scenario: One leg over budget
- **WHEN** the leg measuring `/calendar` finds an LCP of 2.9 s
- **THEN** that leg fails, and the `perf` check fails

### Requirement: End-to-end tests do not sleep out the code cooldown
End-to-end tests that need more than one sign-in code for an address SHALL get them through the test-mode clock on a test-mode server instead of waiting. Exactly one end-to-end test SHALL wait out the real cooldown against the production-mode server, to prove the limit itself. Another SHALL prove that the production-mode server ignores the test clock.

#### Scenario: Sign out everywhere
- **WHEN** the sign-out-everywhere test needs three sessions for one user
- **THEN** it requests its three codes with clock offsets 0, 31 and 62 on the test-mode server, and finishes without a cooldown wait

#### Scenario: The real cooldown stays covered
- **WHEN** the e2e suite runs
- **THEN** one UI test waits 31 seconds against the production-mode server before resending, and one API test shows that server ignores `X-Test-Clock-Offset`
