# Proposal

## Why

People plan their viewing around dates. A month calendar answers "what's coming when" at a glance, in a way the list and grid views can't. The source spec asks for a month grid with per-day counts, day drill-down, a mobile agenda view, URL-shareable filters, IST day boundaries and watchlist highlights.

## What Changes

- Add `/calendar?month=YYYY-MM&day=YYYY-MM-DD&platform=...&genre=...&language=...&type=...`:
  - **Month grid:** shows the number of exact-date releases per IST day. Selecting a day lists that day's titles.
  - **Navigation:** previous month, next month and today.
  - **Approximate dates:** a "Sometime this month" note counts titles that have only a month date.
- On phones (under 640 px), the grid becomes a week strip plus an agenda list.
- The calendar uses the same filters as browse, kept in the URL and validated with the shared schema. Unknown values are ignored.
- Add `GET /api/releases/calendar?month=YYYY-MM&<filters>`, which returns per-day counts for one IST month in a single indexed query. It also returns the number of month-precision titles. Day lists reuse `GET /api/releases?from=<day>&to=<day>`. This replaces the source spec's "load the month from `GET /api/releases?from=&to=`", which would need several 50-item pages for a busy month.
- For signed-in users, days and titles on their watchlist are highlighted.
- The grid is fully keyboard-operable using the ARIA grid pattern, with Playwright, axe and Lighthouse coverage.

## Capabilities

### New Capabilities
- `release-calendar`: The calendar view and its month-count API: IST-day aggregation, filters in the URL, day drill-down, mobile agenda layout, watchlist highlights and keyboard accessibility.

### Modified Capabilities
- None. The `release-catalog` list endpoint already supports `from`/`to` day windows, and it is used unchanged.

## Impact

- Depends on:
  - `add-releases-catalog-api` (data model, caching, IST window logic);
  - `add-tracker-web-ui` (design system, filter bar, URL schema, cached reads);
  - `add-watchlist-and-reminders` (`WatchlistProvider` for highlights).
- New code:
  - `internal/releases/calendar.go`;
  - route `app/api/releases/calendar/route.go`;
  - page `app/calendar/page.tsx`;
  - `components/calendar/*`;
  - an extension to `lib/catalog/params.ts` (`month`, `day`).
- No new dependencies. The calendar grid is built in-house with `Intl.DateTimeFormat` for `Asia/Kolkata`, with no date library.
- Needs from the user: nothing.
