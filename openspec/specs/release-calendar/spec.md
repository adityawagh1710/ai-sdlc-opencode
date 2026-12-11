# release-calendar Specification

## Purpose

Shows upcoming OTT releases on a month calendar in IST, so users can see what releases on which day, drill into a day, and share filtered calendar views.

## Requirements

### Requirement: Month counts API
The system SHALL expose `GET /api/releases/calendar?month=YYYY-MM`, with the same facet filters as the list endpoint. It SHALL return `month`, `days` (`{date, count}` of distinct titles for each IST day with a matching `day`-precision release), `month_only_count` and `last_updated`. It SHALL share the list's validation, error envelope, rate limits and ETag caching.

#### Scenario: December counts
- **WHEN** a client calls `GET /api/releases/calendar?month=2026-12&platform=netflix`
- **THEN** the response lists each December 2026 IST day that has Netflix releases, with the distinct title count per day

#### Scenario: IST boundary
- **WHEN** a release is at 2026-11-30T19:00:00Z (1 Dec 00:30 IST)
- **THEN** it is counted on 2026-12-01

#### Scenario: Invalid month
- **WHEN** `month` is `2026-13`, `26-12`, or more than 24 months from the current month
- **THEN** the response is `400` with code `invalid_param`

#### Scenario: Two platforms on the same day
- **WHEN** one title releases on Netflix and Prime Video on the same IST day, and no platform filter is set
- **THEN** that day's count includes the title once

### Requirement: Calendar page with URL state
`/calendar` SHALL show a month grid for the `month` in the URL, defaulting to the current IST month. Filters SHALL offer the same controls as the browse page and be stored in the URL in the same way. Below 640 px wide they SHALL be folded behind a "Filters" button that shows how many are active. `day` in the URL SHALL select a day in that month. Invalid or out-of-range `month`, `day` or filter values SHALL be ignored and replaced by defaults.

#### Scenario: Shared calendar link
- **WHEN** a user opens `/calendar?month=2026-12&platform=netflix&day=2026-12-19`
- **THEN** December 2026 is shown with the Netflix filter applied, 19 December is selected, and its titles are listed

#### Scenario: Day outside the month
- **WHEN** the URL has `month=2026-12&day=2027-01-03`
- **THEN** the day is ignored, and no day is selected

#### Scenario: Filters folded on a phone
- **WHEN** the calendar is opened at 360 px wide with `platform=netflix&genre=drama`
- **THEN** the filter controls are hidden behind a "Filters" button showing 2 active filters, and opening it shows the controls with Netflix and Drama selected

### Requirement: Month grid display
The grid SHALL show weeks starting on Monday, with days from adjacent months dimmed. Each day with releases SHALL show its count, and today (IST) SHALL be marked. When `month_only_count` is above zero, a "Sometime this month: N titles" link SHALL open browse with the calendar's current platform, genre, language and type filters.

#### Scenario: Empty day
- **WHEN** a day has no matching releases
- **THEN** it shows no count, and selecting it shows "No releases on this day"

#### Scenario: Sometime this month link
- **WHEN** the calendar for December 2026 is filtered to Netflix movies and 3 titles have month-only dates
- **THEN** it shows "Sometime this month: 3 titles", linking to browse filtered to Netflix movies

### Requirement: Day cells show how busy each day is
Each day cell with releases SHALL be tinted by its title count in four tiers, 1-2, 3-5, 6-11 and 12 or more, deeper for busier days, in both themes. The count SHALL stay visible in the cell and in its accessible name, so the tint is never the only signal. The selected day SHALL be outlined and lightly tinted, whether or not it has titles, and SHALL stay distinct from today.

#### Scenario: Busy and quiet days
- **WHEN** 4 December has 24 titles and 7 December has 1
- **THEN** 4 December has the deepest tint and 7 December the lightest, and both still show their counts

#### Scenario: Selected empty day
- **WHEN** a user selects 19 December, which has no releases
- **THEN** 19 December is outlined rather than filled, and the list says "No releases on this day"

### Requirement: Day drill-down
Selecting a day SHALL list that day's titles as cards with platform chips, and with release times when known. A release at 00:00 IST has a date but no known time, so it SHALL show no time. At 1280 px wide and above, the list SHALL appear beside the month grid. Selecting SHALL update `day` in the URL without a full page reload. The list SHALL use the catalog list endpoint with `from` and `to` both set to that day, and SHALL paginate if there are more than 50 titles.

#### Scenario: Select a day
- **WHEN** a user clicks 19 December
- **THEN** the URL gains `day=2026-12-19`, and the titles releasing that IST day are listed

#### Scenario: Date-only release
- **WHEN** a title's Netflix release is at 2026-12-18T18:30:00Z (19 December 00:00 IST)
- **THEN** its card on 19 December shows the Netflix chip and no time

#### Scenario: Release with a known time
- **WHEN** a title's Netflix release is at 2026-12-19T06:30:00Z (19 December 12:00 IST)
- **THEN** its card on 19 December shows the Netflix chip and "12:00 IST"

#### Scenario: Wide screen
- **WHEN** a user at 1440 px wide selects a day
- **THEN** that day's titles are listed beside the month grid, and the grid stays in view

### Requirement: Month navigation
The calendar SHALL provide previous month, next month and "Today" controls, which update `month` in the URL and keep the filters.

#### Scenario: Next month keeps filters
- **WHEN** a user viewing December with `platform=zee5` presses "Next month"
- **THEN** the URL becomes `month=2027-01&platform=zee5`

### Requirement: Mobile agenda layout
Below 640 px wide, the calendar SHALL show a week strip with per-day counts, which stays visible while the agenda scrolls. With no day selected, the agenda SHALL list the week's days with their titles. With a day selected, it SHALL list only that day. Previous and next month SHALL be icon buttons named "Previous month" and "Next month". It SHALL use the same URL state.

#### Scenario: Phone view
- **WHEN** the calendar is opened at 360 px wide
- **THEN** a week strip and agenda list are shown, and there is no horizontal scrolling

#### Scenario: Selected day on a phone
- **WHEN** a user at 360 px wide taps Friday 4 December in the week strip
- **THEN** the URL gains `day=2026-12-04`, and the agenda lists only 4 December's titles

#### Scenario: Week strip stays visible
- **WHEN** a user at 360 px wide scrolls down a long agenda
- **THEN** the week strip stays at the top of the screen

### Requirement: Watchlist highlights
For signed-in users, days containing a watchlisted title, and watchlisted title cards in the day list, SHALL be visibly highlighted, with a text label for assistive technology. The highlights SHALL load without delaying the counts.

#### Scenario: Highlighted day
- **WHEN** a signed-in user's watchlisted title releases on 19 December
- **THEN** that day shows a highlight marker, labelled "includes your watchlist"

### Requirement: Calendar accessibility
The month grid SHALL follow the ARIA grid pattern:
- arrow keys move by day and week, Home and End move within a week, and Page Up and Page Down change month;
- Enter selects a day;
- each day cell's accessible name includes its full date and release count.

The page SHALL have no serious or critical axe violations in both themes.

#### Scenario: Keyboard navigation
- **WHEN** a keyboard user focuses 10 December and presses ArrowDown and then Enter
- **THEN** 17 December is selected, and its titles are listed

### Requirement: Calendar performance
Month counts SHALL be served from one read transaction of two indexed queries, one for per-day counts and one for the month-only count, with a combined p95 under 30 ms on the 10,000-title benchmark dataset. CI SHALL enforce this with at most 2x headroom, as for the catalog read budget. The calendar page SHALL meet the same Lighthouse budgets as the browse page.

#### Scenario: Benchmark guard
- **WHEN** the CI performance test runs month-count queries with random filters on the benchmark dataset
- **THEN** p95 is under 30 ms (60 ms in CI), or the job fails
