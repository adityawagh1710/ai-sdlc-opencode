## MODIFIED Requirements

### Requirement: Month grid display
The grid SHALL show weeks starting on Monday, with days from adjacent months dimmed. Each day with releases SHALL show its count, and today (IST) SHALL be marked. When `month_only_count` is above zero, a "Sometime this month: N titles" link SHALL open browse with the calendar's current platform, genre, language and type filters.

#### Scenario: Empty day
- **WHEN** a day has no matching releases
- **THEN** it shows no count, and selecting it shows "No releases on this day"

#### Scenario: Sometime this month link
- **WHEN** the calendar for December 2026 is filtered to Netflix movies and 3 titles have month-only dates
- **THEN** it shows "Sometime this month: 3 titles", linking to browse filtered to Netflix movies

### Requirement: Calendar performance
Month counts SHALL be served from one read transaction of two indexed queries, one for per-day counts and one for the month-only count, with a combined p95 under 30 ms on the 10,000-title benchmark dataset. CI SHALL enforce this with at most 2x headroom, as for the catalog read budget. The calendar page SHALL meet the same Lighthouse budgets as the browse page.

#### Scenario: Benchmark guard
- **WHEN** the CI performance test runs month-count queries with random filters on the benchmark dataset
- **THEN** p95 is under 30 ms (60 ms in CI), or the job fails
