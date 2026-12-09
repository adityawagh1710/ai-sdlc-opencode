# Tasks

## 1. Month counts API

- [x] 1.1 Add `MonthBounds`/`DaysInMonth` to `internal/releases/ist.go` and implement `MonthCounts` (distinct titles per IST day, day precision, non-stale, facet filters, `month_only_count`, one read transaction); verify unit tests for the IST boundary, distinct-title and empty-month cases, and a rapid property that daily counts match an independent Go computation
- [x] 1.2 Add `app/api/releases/calendar/route.go` with strict parsing (`month` ±24 months, filters, unknown params rejected), ETag and caching headers; verify Playwright API tests for valid, invalid and 304 responses
- [ ] 1.3 Extend `perf_test.go` with month-count queries under random filters; verify p95 under 30 ms locally and in the CI `perf` job
- [ ] 1.4 Add `GET /api/watchlist?from&to` (watchlisted titles with releases in a window) to the watchlist package; verify unit tests and a 401 test when signed out

## 2. Calendar UI

- [x] 2.1 Implement `lib/catalog/ist.ts` and month-grid math (Monday-first, leading/trailing days) and extend the URL schema with `month` and `day` (invalid values dropped); verify Vitest tests and fast-check properties for grid coverage and IST conversion
- [x] 2.2 Build `app/calendar/page.tsx` with cached counts in Suspense, grid skeleton, filter bar reuse, "Sometime this month" link, and day list region with pagination; verify Playwright tests for shared links, invalid params, empty days and day selection updating the URL
- [x] 2.3 Build `CalendarGrid` with ARIA grid pattern, roving tabindex, arrow/Home/End/PageUp/PageDown, Enter to select, and descriptive cell labels; verify Vitest keyboard tests and a Playwright keyboard-only test
- [x] 2.4 Build `WeekAgenda` for under 640 px (week strip with counts, agenda list via one 7-day request); verify a Playwright test at 360 px with no horizontal scroll
- [x] 2.5 Add month navigation (previous, next, today) preserving filters; verify a Playwright test for the next-month scenario
- [ ] 2.6 Add signed-in watchlist highlights for days and cards in a separate Suspense region with text labels; verify a Playwright test that the highlight appears and counts render before it

## 3. Quality gates

- [ ] 3.1 Add axe checks for the calendar in both themes at 360 px and 1280 px, a CSP-violation check, and `/calendar` to `lighthouserc.json`; verify no serious or critical violations and budgets pass
- [ ] 3.2 Document the calendar URL format and API in `docs/api.md`; verify every documented example is covered by a Playwright test
- [ ] 3.3 Confirm the full CI pipeline is green for this change: lint, unit, perf, e2e and security pass, and TypeScript and Go coverage are both at least 80%; verify on the pull request checks page
