# Tasks

Each task is test-first: write the test, confirm it fails on the current code, implement, confirm it passes. Run app commands from `ott-upcomings/`.

## 1. Catalog helpers

- [x] 1.1 `countTier(n)` in `lib/catalog/calendar.ts` (D1, D5): unit tests for the tier boundaries 0, 1, 2, 3, 5, 6, 11, 12 and 24, and a fast-check property that the tier never decreases as the count grows and stays within 0 to 4. Verify with `npx vitest run lib/catalog`.
- [x] 1.2 `releaseTime(iso)` in `lib/catalog/ist.ts` (D1, D2): unit tests that 2026-12-18T18:30:00Z gives `null` and 2026-12-19T06:30:00Z gives "12:00 IST", and a fast-check property that it returns `null` exactly when the IST time is 00:00. Verify with `npx vitest run lib/catalog`.

## 2. Desktop grid and day list

- [x] 2.1 Heat tint and selected-day style in `CalendarGrid` (D5): component tests that a 24-title day and a 1-title day get different tier classes, that both keep their count and accessible name, and that a selected empty day is outlined rather than filled. Pick the tints with an AA contrast check on the day number and badge in both themes. Verify with `npx vitest run components/calendar`.
- [x] 2.2 Release time on day cards (D2): component test that a `DayCard` for a 00:00 IST release shows the platform chip and no time, and one for 12:00 IST shows "12:00 IST". Verify with `npx vitest run components/calendar`.
- [x] 2.3 Wide-screen layout (D4): from 1280 px, lay out the grid and day list in two columns, with the grid column sticky when the viewport is at least about 800 px tall and the list a single column of cards. Playwright test at 1440 px that selecting a busy day lists its titles beside the grid, and that the grid stays in view after scrolling the list.

## 3. Phone layout

- [x] 3.1 Folded filters (D3): add an optional `sticky` prop to `FilterBar`, defaulting to `true`, and a "Filters (n)" toggle in `CalendarFilters` below 640 px. Component tests that the count is 2 for `platform=netflix&genre=drama`, that the toggle sets `aria-expanded` and reveals the bar, and that the browse page's bar is still sticky. Playwright test at 360 px that the controls start hidden and open with Netflix and Drama selected.
- [x] 3.2 Icon-only month buttons (D7): component test that the month links keep "Previous month" and "Next month" as accessible names. Playwright test at 360 px that neither button wraps onto two lines.
- [x] 3.3 Selected day shows only that day (D6): fetch the day's list when a day is selected (paginated above 50), the week otherwise, and take strip counts from month counts, adding the neighbouring month when the week crosses into it. Component tests for a selected day, no day, and a week crossing a month boundary. Update the phone agenda test in `e2e/ui/calendar.spec.ts` so tapping Friday 4 December lists only that day's titles.
- [x] 3.4 Sticky week strip (D7): make the strip sticky below 640 px, with the filter row not sticky there. Playwright test at 360 px that the strip is still at the top of the viewport after scrolling a long agenda, with no horizontal scrolling.

## 4. Verify and ship

- [x] 4.1 Run the axe e2e test (`e2e/ui/a11y.spec.ts`, which covers `/calendar` with a day selected) in both themes, with no serious or critical violations, and check that the calendar keyboard e2e test still passes.
- [x] 4.2 Run lint, `format:check`, typecheck, and the full Vitest suite with coverage at or above 80%. Run `coverage:go` to confirm Go coverage is still at or above 80%.
- [ ] 4.3 Open the PR and confirm the full CI pipeline is green, including the Lighthouse budgets for `/calendar` and the e2e shards. Commit no secrets, `.env` files or `data/releases.db`.

## Workflow follow-up

- Sync the delta specs and archive the change after the PR merges.
