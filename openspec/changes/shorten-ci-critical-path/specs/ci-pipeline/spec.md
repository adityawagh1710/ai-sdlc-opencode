# Spec Delta

## ADDED Requirements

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
