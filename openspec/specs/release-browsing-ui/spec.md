# release-browsing-ui Specification

## Purpose

Defines the public, signed-out web experience for discovering upcoming OTT releases: home, browse and detail pages, plus the search, filtering, theming, motion, accessibility and performance behaviour users rely on.

## Requirements

### Requirement: Home page groups upcoming titles
The home page SHALL show a hero for the most anticipated title, followed by rows titled "Releasing this week", "Coming this month" and "Later".
- The hero is the highest-popularity title with a `day`-precision release in the next 7 IST days.
- Rows are bucketed by each title's earliest upcoming release in IST.
- Month-precision and TBA titles appear only in "Later".

#### Scenario: Hero selection
- **WHEN** three titles release in the next 7 days with popularity 10, 50 and 30
- **THEN** the hero shows the popularity-50 title with its poster, platform chips, date and a live countdown

#### Scenario: No release this week
- **WHEN** no title has a `day`-precision release in the next 7 days
- **THEN** the hero is omitted, and the page starts with the first non-empty row

#### Scenario: IST bucketing at midnight
- **WHEN** a release is at 18:45 UTC on a Sunday, which is 00:15 IST on Monday
- **THEN** it is grouped by the Monday IST date

### Requirement: Browse with filters in the URL
The browse page SHALL show a poster grid, with a list view option. Its sticky filter bar SHALL offer platform chips, genre, language, type, an IST date range and sort. All filter, search, sort, view and page state SHALL live in the URL query string, so any view can be shared and restored.

#### Scenario: Shared link restores the view
- **WHEN** a user opens `/browse?platform=netflix&genre=thriller&sort=popularity&view=list`
- **THEN** the page renders with those filters applied, in list view, and the controls reflect them

#### Scenario: Unknown or invalid URL params are ignored
- **WHEN** a user opens `/browse?platform=fake&page=-3&foo=<script>`
- **THEN** the invalid values are dropped, the page renders with defaults for them, and no error is shown

#### Scenario: Back button
- **WHEN** a user changes two filters and presses the browser back button
- **THEN** the previous filter state is restored

### Requirement: Search with instant suggestions
The search box SHALL show up to 8 suggestions once the user has typed at least 2 characters and paused for 200 ms. Older requests SHALL be cancelled. Choosing a suggestion SHALL open that title's detail page, and Enter SHALL apply the search to the browse results.

#### Scenario: Typing quickly
- **WHEN** a user types "panch" at normal speed
- **THEN** at most one suggestion request per pause is sent, and only the latest response is shown

#### Scenario: Keyboard selection
- **WHEN** a user presses ArrowDown twice and then Enter in the suggestion list
- **THEN** the second suggestion's detail page opens

### Requirement: Detail page
The detail page SHALL show:
- the backdrop and poster, name, season, type, languages and genres;
- the synopsis and cast;
- every platform release with its IST date (or "December 2026" / "Date TBA" according to its precision);
- a countdown for each upcoming `day`-precision release.

A trailer button SHALL appear only when a safe trailer URL exists, and SHALL open it in a new tab without embedding a player.

#### Scenario: Title on two platforms
- **WHEN** a title has releases on Netflix (19 Dec 2026) and Prime Video (month precision, January 2027)
- **THEN** both are listed, with "19 Dec 2026" plus a countdown, and "January 2027" with no countdown

#### Scenario: Unknown title
- **WHEN** a user opens `/title/999999` for a missing title
- **THEN** a friendly not-found page is shown with HTTP status 404

### Requirement: Data source labels
The detail page SHALL label each release with where its date came from: "TMDB", "Watchmode" or "Curated by us". Releases from our curated data SHALL show a link to their public reference. The labels SHALL be text, not logos.

#### Scenario: Curated release
- **WHEN** a release's date comes from our curated dataset
- **THEN** it shows "Curated by us", with a link to its reference that opens in a new tab

#### Scenario: Multiple contributing sources
- **WHEN** a release is reported by TMDB and Watchmode
- **THEN** it shows the winning source, and lists the other source as "Also reported by Watchmode"

### Requirement: Imagery
Posters SHALL use a fixed 2:3 ratio, responsive `srcset` sizes, lazy loading below the fold and a blur placeholder. The hero image SHALL load with high priority. When a poster is missing, built-in fallback artwork SHALL be shown. When a backdrop is missing, the detail page SHALL show no hero image, and the poster SHALL load with high priority instead.

#### Scenario: Missing poster
- **WHEN** a title has `poster_url: null`
- **THEN** the card shows the fallback artwork in the same 2:3 box, and the layout does not shift

#### Scenario: Missing backdrop
- **WHEN** a user opens the detail page of a title with `backdrop_url: null`
- **THEN** no hero image or fallback backdrop is shown, and the poster loads with high priority

### Requirement: Loading, empty and error states
Pages SHALL stream: the page frame and skeletons shaped like the final layout appear first, then content replaces them. Content that is ready within 100 ms SHALL instead render in the initial HTML without a skeleton, because a streamed reveal delays the largest contentful paint. Empty results SHALL show a friendly message with a "clear filters" action. API failures SHALL show a retryable error state without technical details.

#### Scenario: Slow catalog read
- **WHEN** the catalog read for a page takes longer than 100 ms
- **THEN** the page frame and a layout-matched skeleton are sent first, and the content replaces the skeleton when it arrives

#### Scenario: Fast catalog read
- **WHEN** the catalog read for a page completes within 100 ms
- **THEN** the content is part of the initial HTML and no skeleton is shown

#### Scenario: No results
- **WHEN** filters match no titles
- **THEN** the page shows an empty state with a "Clear filters" button that resets the URL to `/browse`

#### Scenario: API unavailable
- **WHEN** the catalog API fails
- **THEN** the page shows an error state with a "Try again" button, and no stack trace or status code text

### Requirement: Freshness and attribution
Every page SHALL show "Last updated <relative time>", with the IST timestamp as a tooltip, taken from the catalog's `last_updated`. Every page footer SHALL credit TMDB, and JustWatch for availability data (plus Watchmode when that source is enabled), using the wording each provider requires.

#### Scenario: Freshness display
- **WHEN** the last successful sync was at 02:03 IST today
- **THEN** the header shows "Last updated" with that time

#### Scenario: Attribution present
- **WHEN** any page renders
- **THEN** the footer contains the TMDB notice "This product uses the TMDB API but is not endorsed or certified by TMDB." and a JustWatch credit

### Requirement: Theme
The UI SHALL offer Light, Dark and System themes in a keyboard-accessible header menu that marks the current choice. System SHALL follow the device appearance, track it live, and be the default when nothing is saved. Light or Dark SHALL persist in `localStorage`; System SHALL clear it. Every choice SHALL apply before first paint, with no flash of the wrong theme.

#### Scenario: Returning user prefers light
- **WHEN** a user who chose light reloads the page
- **THEN** the first paint is already light

#### Scenario: First visit follows the device
- **WHEN** a visitor with no saved choice loads a page on a device set to light appearance
- **THEN** the first paint is already light, and the menu marks System as the current choice

#### Scenario: Saved choice overrides the device
- **WHEN** a user who chose dark loads a page on a device set to light appearance
- **THEN** the page is dark

#### Scenario: System tracks a device change
- **WHEN** System is chosen and the device appearance changes from light to dark while the page is open
- **THEN** the page switches to dark without a reload

#### Scenario: Choosing System clears the saved choice
- **WHEN** a user who had chosen light picks System from the menu
- **THEN** no theme value remains in `localStorage` and the page follows the device appearance

#### Scenario: Menu is keyboard accessible
- **WHEN** a keyboard user opens the theme menu from the header
- **THEN** they can move between Light, Dark and System with the arrow keys, select one with Enter, and the menu marks it as checked for assistive technology

#### Scenario: Storage is unavailable
- **WHEN** `localStorage` throws (for example in private mode) and the user picks Light
- **THEN** the page still switches to light for this page view, and on the next load it follows the device appearance

### Requirement: Motion respects user preference
Animations (card hover lift, staggered list entry, page and sheet transitions, countdown ticks) SHALL animate only `transform` and `opacity`. They SHALL be disabled when the user prefers reduced motion.

#### Scenario: Reduced motion
- **WHEN** the OS setting "reduce motion" is on
- **THEN** cards appear without staggered or slide animations, and hover does not lift them

### Requirement: Accessibility
Pages SHALL meet WCAG 2.2 AA:
- full keyboard operation and visible focus;
- labelled controls;
- text contrast of at least 4.5:1, including over image overlays;
- usable layouts from 360 px wide.

#### Scenario: Automated audit
- **WHEN** axe runs on home, browse (with filters), detail, empty and error states in light and dark themes
- **THEN** it reports no serious or critical violations

#### Scenario: Keyboard-only browse
- **WHEN** a keyboard user tabs through the filter bar and grid
- **THEN** every control is reachable in a logical order with a visible focus ring, and a title can be opened with Enter

### Requirement: Performance budgets
Measured by Lighthouse CI on a production build with mobile 4G throttling:
- home, browse and detail SHALL have LCP under 2.6 s, CLS under 0.1 and Total Blocking Time under 200 ms;
- home first-load JavaScript SHALL be at most 200 KB gzipped.

#### Scenario: Budget regression
- **WHEN** a change pushes home first-load JS above 200 KB gzipped, or LCP above 2.6 s
- **THEN** the CI performance job fails

### Requirement: Catalog changes appear promptly
After a successful sync, pages SHALL show the new data on the next request. Without a sync, cached catalog data SHALL be reused for up to 5 minutes.

#### Scenario: After a sync
- **WHEN** a sync adds a new title and a user loads `/browse`
- **THEN** the new title is visible without waiting for a cache to expire
