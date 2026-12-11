# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Day cells show how busy each day is

Each day cell with releases SHALL be tinted by its title count in four tiers, 1-2, 3-5, 6-11 and 12 or more, deeper for busier days, in both themes. The count SHALL stay visible in the cell and in its accessible name, so the tint is never the only signal. The selected day SHALL be outlined and lightly tinted, whether or not it has titles, and SHALL stay distinct from today.

#### Scenario: Busy and quiet days

- **WHEN** 4 December has 24 titles and 7 December has 1
- **THEN** 4 December has the deepest tint and 7 December the lightest, and both still show their counts

#### Scenario: Selected empty day

- **WHEN** a user selects 19 December, which has no releases
- **THEN** 19 December is outlined rather than filled, and the list says "No releases on this day"
