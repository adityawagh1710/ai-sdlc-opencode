# Spec Delta

## Purpose

Defines which CI jobs run for which changes, how the required checks report when jobs are skipped, and the test fixtures that keep the suite fast enough to run on every push and pull request.

## ADDED Requirements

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
