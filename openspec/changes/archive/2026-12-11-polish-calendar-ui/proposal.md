# Proposal

## Why

The calendar works but is awkward to use. On desktop, a selected day's titles are listed below the grid, out of view. An empty selected day gets the page's strongest highlight. Busy and quiet days look alike. Every card says "00:00 IST", because providers give a date with no time. On a phone, the filters fill the first screen, and a tapped day is buried in its week's agenda.

This change polishes the existing calendar without changing its API, queries or performance budgets. Showing titles or platforms inside the grid cells is left for a later change.

## What Changes

- **Desktop day list:** from 1280 px wide, the selected day's titles appear in a sticky side panel next to the grid. Below that width they stay under the grid.
- **Selected day:** a thick outline and a light tint, the same whether or not the day has titles. The solid fill goes away. Today keeps its ring.
- **Heat shading:** day cells are tinted by title count in fixed tiers (1-2, 3-5, 6-11, 12+), deeper for busier days, in both themes. The count stays in the cell and in its accessible name.
- **Release time:** cards show a release time only when one is known. A release at IST midnight is treated as date only and shows no time.
- **Phone filters:** below 640 px, the calendar's filters are folded behind a "Filters" button that shows how many are active. The browse page and the shared filter bar are unchanged.
- **Phone month buttons:** below 640 px, previous and next month are arrow-only buttons named "Previous month" and "Next month" for assistive technology.
- **Phone week strip:** stays at the top of the screen while the agenda scrolls.
- **Phone selected day:** when a day is selected, the agenda lists only that day. With no day selected, it lists the whole week, as now.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-calendar`:
  - Modified "Calendar page with URL state": phone filters are folded behind a button.
  - Modified "Day drill-down": release times shown only when known, and the side panel on wide screens.
  - Modified "Mobile agenda layout": a selected day shows only that day, the week strip stays visible, and the month buttons are icon-only.
  - Added "Day cells show how busy each day is": heat shading and the selected-day style.

## Impact

- **Code:**
  - `app/calendar/page.tsx`
  - `components/calendar/` (`CalendarGrid`, `CalendarParts`, `CalendarFilters`)
  - `lib/catalog/` helpers for count tiers and release-time display
  - Vitest tests in `components/calendar/calendar.test.tsx`
  - Playwright tests in `e2e/ui/calendar.spec.ts` (the phone agenda test changes), `e2e/ui/a11y.spec.ts` and `e2e/ui/audits.spec.ts`
- **No change** to the calendar or list APIs, the database, the month-count queries or their performance budget.
- **Performance risk:** `/calendar` LCP measured 2633 ms against the 2600 ms budget in one CI run on 2026-12-11. The side panel and filter changes must not delay the first paint. The Lighthouse job checks this.
- **Depends on:** `add-release-calendar` (archived 2026-12-10), which built the calendar this change refines.
- **External accounts, API keys or manual steps:** none.
