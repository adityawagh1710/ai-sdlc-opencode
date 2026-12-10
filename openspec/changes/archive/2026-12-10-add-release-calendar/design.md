# Design

## Context

Pieces already in place from earlier changes:
- **Catalog:** `releases.release_at` (UTC) with `date_precision`, the facet side tables, IST window logic in `internal/releases`, ETag caching from `data_version`, and the benchmark harness.
- **Web UI:** the shared Zod URL schema, filter bar, cached `'use cache'` reads with `cacheTag('catalog')`, and Suspense streaming.
- **Watchlist:** `WatchlistProvider`.

Requirements are in `specs/release-calendar`.

## Goals / Non-Goals

**Goals:**
- One request for a month view. Day lists load only on demand.
- A correct IST day mapping everywhere: SQL, Go and the browser.

**Non-Goals:**
- A week or day timeline with hours. Release times are shown on the cards only.
- iCal or ICS export (a possible later addition).

## Decisions

1. **Month counts query.** `internal/releases.MonthCounts(month, filters)` converts the IST month to UTC bounds and runs:

   `SELECT date(release_at, '+5 hours', '+30 minutes') AS ist_day, COUNT(DISTINCT title_id) FROM releases JOIN <facet filters> WHERE date_precision='day' AND status != 'stale' AND release_at >= ? AND release_at < ? GROUP BY ist_day`

   - IST is a fixed +05:30 with no daylight saving, so the SQL offset is exact.
   - It is served by the partial index `releases(release_at) WHERE date_precision='day'` from the catalog change.
   - A second small query counts `month_only_count`.
   - Both run in one read transaction, so they see a consistent snapshot.

2. **Endpoint.** `app/api/releases/calendar/route.go` reuses the strict parser with a `month` param. `month` is limited to the current IST month ±24, and unknown params return `400`. It also reuses ETag and `Cache-Control` handling.

3. **Shared IST helpers.**
   - **Go:** `internal/releases/ist.go` (catalog change) gains `MonthBounds` and `DaysInMonth`.
   - **TypeScript:** `lib/catalog/ist.ts` uses `Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' })` to turn instants into IST dates, plus pure month-grid math (Monday-first weeks, leading and trailing days).
   - There is no date library, which keeps the bundle small.

4. **Page composition.**
   - `app/calendar/page.tsx` is a server component. It parses `searchParams` with the shared schema extended by `month` and `day`.
   - Inside `<Suspense>` with a grid-shaped skeleton, it fetches counts through a `'use cache'` function tagged `catalog`.
   - When `day` is set, a second `<Suspense>` region fetches the day list (`from=to=day`, cached).
   - The grid is a client island (`CalendarGrid`) that receives the counts as props. It handles keyboard navigation and updates `day`/`month` with `router.replace(..., { scroll: false })` inside `startTransition`, so only the affected regions re-render.

5. **Mobile layout.**
   - CSS breakpoints switch between `MonthGrid` and `WeekAgenda`. Both are rendered from the same counts data and hidden with `hidden sm:grid`/`sm:hidden` classes, so there is no layout jump and no JS media query on first paint.
   - The agenda week is the one containing the selected day, or today, or the first day of the month.
   - The agenda lists that week's titles with one extra request, `from=monday&to=sunday` (7 days, within the 62-day cap).

6. **Watchlist highlights.** `WatchlistProvider` supplies watchlisted ids. To highlight days, the client needs to know which titles fall on which day. A per-user request, `GET /api/watchlist?from&to`, returns the user's watchlisted titles with releases in the month, filtered by the existing watchlist query (one indexed join). It is a separate, uncached Suspense region, so the counts are never delayed. Each highlight has a visible marker plus `aria-label` text.

7. **Accessibility.**
   - The grid uses the ARIA grid pattern (`role="grid"`, rows, `gridcell` buttons) with roving `tabIndex`.
   - Arrow keys, Home/End and PageUp/PageDown are handled.
   - Focus is restored after the month changes.
   - Each cell's label reads like "Friday 19 December 2026, 4 releases, includes your watchlist".

8. **Testing.**
   - **Go:** unit tests for month bounds, counts (including the IST boundary and distinct-title cases) and validation. A rapid property test checks that the sum of daily counts equals the number of distinct (title, IST day) pairs computed independently in Go for any generated dataset. The benchmark guard extends `perf_test.go` with month queries (p95 under 30 ms).
   - **TypeScript:** Vitest tests for the grid math, with fast-check properties:
     - every month grid has 4 to 6 full weeks;
     - it covers the month exactly once;
     - IST date conversion matches a reference offset calculation for any instant.

     Component tests cover keyboard navigation.
   - **Playwright:** shared-link restoration, invalid params ignored, day selection updating the URL, month navigation keeping filters, the 360 px agenda without horizontal scroll, signed-in highlights, keyboard navigation, axe in both themes, and a CSP-violation check.
   - **Lighthouse CI:** `/calendar` is added to `lighthouserc.json`.

## Risks / Trade-offs

- [Hard-coding the +05:30 offset in SQL] → India has no daylight saving, so the offset is exact. It lives in one constant shared with the Go helper, and tests pin the boundary.
- [Rendering both layouts doubles the DOM] → A month grid has at most 42 cells and the agenda shows one week, so the cost is negligible next to the reduced layout shift.
- [The extra watchlist-by-month query for signed-in users] → It is one indexed join over the user's own watchlist (at most 500 rows) and doesn't block the counts.

## Migration Plan

Additive. No schema change. Rollback means removing the route and page.

## Open Questions

- None.
