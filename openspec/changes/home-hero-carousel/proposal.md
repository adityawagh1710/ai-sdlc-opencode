# Proposal

## Why

The home hero and the title-page hero look like the same banner but are built differently. The title page shows the title's backdrop photo under a gradient. The home hero shows a flat panel with a faint glow, because the list API never sends a backdrop. The home hero also spotlights only one title, so the other big releases of the week get no prominent slot.

## What Changes

- The list API's title summaries gain `backdrop_url`. It is null when the title has none, and it goes through the same image-URL sanitising as the detail endpoint.
- One shared hero backdrop treatment is used by the home hero and the title page: the photo at reduced opacity under a gradient, or a plain panel when there is no backdrop.
- The home hero becomes a carousel of up to 5 titles releasing this week, ordered by popularity. Each slide keeps today's hero content: poster, title, platform chips, date, live countdown and watchlist button.
- The carousel:
  - advances every 7 seconds;
  - pauses while hovered or focused, and while the tab is hidden;
  - stops for good after any user interaction;
  - never advances on its own when the user prefers reduced motion;
  - has a visible pause or play button, previous and next buttons, and one button per slide;
  - supports swiping on touch screens.
- With a single qualifying title, the hero renders as one banner without carousel controls. With none, it is omitted as today.
- Only the first slide's image loads with high priority. Later slides' images load lazily, and every slide has the same fixed height, so changing slides never shifts the layout.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-browsing-ui`: the home hero becomes a carousel of up to 5 titles with backdrops; imagery rules cover the home hero's backdrop and lazy later slides; a new requirement covers carousel controls, auto-advance and its accessibility.
- `release-catalog`: list items include `backdrop_url`.

## Impact

- **Depends on:** no unmerged change. It builds on the merged `polish-calendar-ui` styling. `shorten-ci-critical-path` (PR #46) is independent: this change adds no Lighthouse URLs.
- **Go:** `internal/releases` gains `backdrop_url` on summaries in the list query. Other endpoints that return summaries gain the field too.
- **Frontend:**
  - `app/_preview/types.ts`: the summary type gains `backdrop_url`.
  - `lib/catalog/group.ts`: picks up to 5 hero titles.
  - `components/catalog`: a new `HeroBackdrop`; `Hero` becomes a server-rendered carousel with a small client controller; `TitleDetailView` uses `HeroBackdrop`.
- **Dependencies:** none. The carousel uses CSS scroll snapping and a small client component, so it stays inside the home page's 200 KB first-load JS budget (162.9 KB today).
- **External accounts or manual steps:** none.
- **Tests:** Go and Vitest unit tests, plus Playwright e2e tests for the carousel controls, reduced motion, image loading and layout stability.
