# Design

## Context

See proposal.md for why. The calendar is rendered on the server:

- `app/calendar/page.tsx` streams the month grid, the day list (640 px and up) and the week agenda (below 640 px), each in its own Suspense region.
- `components/calendar/CalendarGrid.tsx` is the client-side ARIA grid.
- `components/calendar/CalendarParts.tsx` holds the month navigation, day cards, day list, week agenda and skeletons.
- `components/calendar/CalendarFilters.tsx` wraps the shared `components/browse/FilterBar.tsx` in its facets-only mode. That bar is `sticky` below the header.

The data comes from two existing endpoints: month counts (`GET /api/releases/calendar`) and the catalog list with `from` and `to`. Every day-precision release in the current data is at 00:00 IST.

## Goals / Non-Goals

**Goals:**

- Meet the requirements in `specs/release-calendar/spec.md` using only the existing endpoints.
- Keep the ARIA grid keyboard model, the cell accessible names and the axe results unchanged.
- Keep the phone first paint at least as light as today, since Lighthouse runs with mobile emulation and `/calendar` LCP is close to its budget.

**Non-Goals:**

- Any Go change. No `internal/` package is touched: no API, query, cache or database change.
- Titles, posters or platform marks inside grid cells.
- Changing the browse page's layout or behaviour.

## Decisions

### D1. Logic lives in the front-end catalog helpers

There is no server-side logic in this change, so no `internal/` package owns any of it. The two new pure functions go in `lib/catalog/`, next to the code they extend, and get unit tests:

- `countTier(n)` in `lib/catalog/calendar.ts` returns the tint tier, 0 to 4.
- `releaseTime(iso)` in `lib/catalog/ist.ts` returns the IST time label, or `null` at 00:00 IST.

Components only map their results to classes and markup.

### D2. The release time is shown only when known (deviation from the source spec)

The source specification lists "release times" on day cards. Providers give a date with no time, which the catalog stores as 00:00 IST, so every card currently says "00:00 IST". That is noise, and it suggests a midnight drop that may not be true.

- **Decision:** treat 00:00 IST as "date only" and show no time. Any other time is shown as now.
- **Trade-off:** a release that really is at 00:00 IST is shown without its time.
- **Rejected:** a separate "time known" flag from the sources. It would need a schema and sync change for no visible gain today.

### D3. Folded filters on phones (deviation from the source spec)

The source spec says the calendar shows filters "in the same way as on the browse page". Below 640 px, the calendar now shows a "Filters (n)" toggle button (`aria-expanded`, `aria-controls`) that reveals the same `FilterBar`. From 640 px the button is hidden and the bar is always shown.

- **Counting active filters:** each selected platform counts once, and genre, language and type count once each when set.
- **Shared component:** `FilterBar` gains an optional `sticky` prop that defaults to `true`, so the browse page is unchanged. The calendar passes `false` at every width: the sticky grid on wide screens (D4) and the sticky week strip on phones (D7) take its place, and a sticky filter bar plus a sticky grid would not fit on screen together.
- **Rejected:** `<details>`, because it can't be forced open on wide screens without script.

### D4. Wide screens: the grid sticks, the list scrolls with the page

From 1280 px, the page lays out the grid and the day list in two columns, with the list in a fixed-width column of about 26 rem. The grid column is `sticky`, so it stays in view while a long day list scrolls with the page. In the narrow column the list is a single column of cards.

- **Rejected:** a sticky list with its own scroll area. A nested scroll region needs its own focus handling for axe and keyboard users, and is harder to read.
- **Below 1280 px:** the layout is unchanged.

### D5. Heat tint tiers and selected-day style

`countTier` uses fixed thresholds: 0, 1-2, 3-5, 6-11, 12 and more. The tiers map to increasing tints of the theme's primary colour.

- **Rejected:** tiers relative to the month's busiest day. With those, the same count would look different from one month to the next.
- **Selected day:** a thick foreground-colour outline and a light tint, replacing the solid fill.
- **Today:** keeps its signal-colour ring, so a selected today shows both.
- **Contrast:** the day number and count badge must keep AA contrast on the deepest tint in both themes. The axe run on `/calendar` in both themes checks this.

### D6. Phone agenda: day data and strip counts

- **A day is selected:** the agenda fetches only that day through the list endpoint, with `from` and `to` set to the day. It paginates above 50 titles, as the desktop list does.
- **No day is selected:** it fetches the week, as now.
- **Strip counts:** these always come from month counts. When the week crosses into another month, a second month-counts call (cached, ETag) fills that month's days. Before this change those counts came from the week list, which a day-only fetch no longer loads.

### D7. Sticky week strip and month buttons

- **Week strip:** below 640 px it is `sticky` at the top of the viewport. The calendar's filter row is not sticky (D3), so only one bar sticks on a phone. The site header wraps to several rows on a phone, so a small client component publishes its real height as `--header-h`, and every sticky bar sits just below it.
- **Month buttons:** below 640 px the visible "Previous month" and "Next month" text is visually hidden. The text stays in the link, so the accessible names are unchanged and the arrows remain.

## Risks / Trade-offs

- **[Risk]** The sticky grid on wide screens may not fit a short window. → Make it sticky only when the viewport is at least about 800 px tall (a `min-height` media query). Otherwise it scrolls normally.
- **[Risk]** Heat tints could fail contrast in dark mode. → Pick the tints with a contrast check, and run the axe e2e test in both themes.
- **[Risk]** The `/calendar` LCP budget is tight. → The phone first paint gets lighter (folded filters), and the desktop-only side panel doesn't affect the mobile Lighthouse run. Lighthouse CI confirms it.
- **[Trade-off]** A selected phone day no longer shows the rest of its week below it. The week strip, with counts, is one tap away.

## Migration Plan

This is a UI-only release with no data or API change. Rolling back means reverting the change's commits.
