# release-browsing-ui Specification

## Purpose

Defines the public, signed-out web experience for discovering upcoming OTT releases: home, browse and detail pages, plus the search, filtering, theming, motion, accessibility and performance behaviour users rely on.

## Requirements

### Requirement: Home page groups upcoming titles
The home page SHALL show a hero carousel of the most anticipated titles, followed by rows titled "Releasing this week", "Coming this month" and "Later".
- The carousel holds up to 5 titles with a `day`-precision release in the next 7 IST days, by popularity (highest first), ties by lower id.
- Rows are bucketed by each title's earliest upcoming release in IST.
- Month-precision and TBA titles appear only in "Later".

#### Scenario: Hero selection
- **WHEN** three titles release in the next 7 days with popularity 10, 50 and 30
- **THEN** the carousel has three slides, in the order 50, 30, 10, and each slide shows its title's backdrop, poster, platform chips, date, a live countdown and the watchlist button

#### Scenario: More than five candidates
- **WHEN** eight titles release in the next 7 days
- **THEN** the carousel shows the five most popular, and the other three appear only in their rows

#### Scenario: Single candidate
- **WHEN** exactly one title releases in the next 7 days
- **THEN** the hero shows that title as one banner, with no slide buttons, previous or next buttons, or pause button

#### Scenario: No release this week
- **WHEN** no title has a `day`-precision release in the next 7 days
- **THEN** the hero is omitted, and the page starts with the first non-empty row

#### Scenario: IST bucketing at midnight
- **WHEN** a release is at 18:45 UTC on a Sunday, which is 00:15 IST on Monday
- **THEN** it is grouped by the Monday IST date

### Requirement: Hero carousel controls
A hero carousel of two or more slides SHALL offer a pause or play button, previous and next buttons, and one button per slide naming its title. All controls SHALL work by keyboard with visible focus. The carousel SHALL be announced as a carousel, and each slide as "slide N of M". Touch users SHALL be able to swipe between slides. Every slide SHALL have the same height, so changing slides never shifts the page layout.

#### Scenario: Keyboard navigation
- **WHEN** a keyboard user tabs to the carousel's next button and presses Enter
- **THEN** the second slide is shown, its slide button is marked current, and focus stays on the next button

#### Scenario: Slide buttons
- **WHEN** a user activates the button for slide 4
- **THEN** slide 4 is shown and announced as "4 of 5"

#### Scenario: Layout stays stable
- **WHEN** the carousel moves between a slide with a backdrop and one without
- **THEN** the hero's height and the position of the rows below it do not change

### Requirement: Hero carousel motion
A hero carousel of two or more slides SHALL advance every 2 seconds, wrapping from the last slide to the first. It SHALL pause while the pointer is over it, while focus is inside it, and while the page is hidden. It SHALL stop once the user activates any carousel control or swipes, until the user presses play. It SHALL never advance on its own when the user prefers reduced motion. While advancing on its own, slide changes SHALL NOT be announced to screen readers.

#### Scenario: Auto-advance
- **WHEN** the home page shows a three-slide carousel and the user does nothing for 2 seconds
- **THEN** the second slide is shown

#### Scenario: Pause on focus
- **WHEN** a keyboard user moves focus into the carousel
- **THEN** it stops advancing until focus leaves it

#### Scenario: Interaction stops rotation
- **WHEN** a user presses the previous button once
- **THEN** the previous slide is shown, the pause button changes to play, and the carousel does not advance on its own until the user presses play

#### Scenario: Reduced motion
- **WHEN** the OS setting "reduce motion" is on
- **THEN** the carousel shows the first slide and never advances on its own, and the controls still change slides

### Requirement: Hero carousel progress segments
A hero carousel's slide buttons SHALL appear as a row of progress segments: slides before the current one full, later ones empty. While the carousel rotates on its own, the current segment SHALL fill over the advance interval. While it is paused, the fill SHALL freeze; when rotation resumes, the fill and the wait for the next slide SHALL restart together. While rotation is stopped, the current segment SHALL be solid and SHALL NOT fill.

#### Scenario: Fill while rotating
- **WHEN** the home page shows a three-slide carousel that is rotating on its own, on its second slide
- **THEN** the first segment is full, the second segment is filling, and the third is empty

#### Scenario: Paused fill restarts with the timer
- **WHEN** a mouse user hovers the carousel partway through a slide and then moves the pointer away
- **THEN** the fill freezes while hovered, and after the pointer leaves the current segment fills again from empty and the next slide appears 2 seconds later

#### Scenario: Stopped carousel
- **WHEN** a user presses the next button
- **THEN** the new current segment is solid, no segment fills, and the slide buttons keep their labels and current marking

#### Scenario: Reduced motion
- **WHEN** the OS setting "reduce motion" is on
- **THEN** the current segment is solid and no segment animates

### Requirement: Hero carousel backdrop zoom
While a home hero carousel rotates on its own, the current slide's backdrop SHALL zoom in slowly to 105% over the advance interval, animating only `transform`. The zoom SHALL freeze while the carousel is paused, restart with the slide when rotation resumes, and SHALL NOT run while rotation is stopped or when the user prefers reduced motion. Backdrops outside the home carousel, including the title page's, SHALL NOT zoom.

#### Scenario: Zoom while rotating
- **WHEN** the home carousel is rotating on its own
- **THEN** the current slide's backdrop scales up gradually, and no other slide's backdrop is animating

#### Scenario: No zoom on the title page
- **WHEN** a user opens a title page that has a backdrop
- **THEN** its backdrop does not zoom

#### Scenario: Reduced motion
- **WHEN** the OS setting "reduce motion" is on
- **THEN** no backdrop zooms and the layout is unchanged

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
Posters SHALL use a fixed 2:3 ratio, responsive `srcset` sizes, lazy loading below the fold and a blur placeholder. When a poster is missing, built-in fallback artwork SHALL be shown. The home and detail heroes SHALL show the title's backdrop under a gradient; without one they SHALL show a plain panel and no fallback backdrop. Only one hero image SHALL load with high priority: the backdrop, or the poster when there is no backdrop. Later carousel slides SHALL load their images lazily.

#### Scenario: Missing poster
- **WHEN** a title has `poster_url: null`
- **THEN** the card shows the fallback artwork in the same 2:3 box, and the layout does not shift

#### Scenario: Missing backdrop
- **WHEN** a user opens the detail page of a title with `backdrop_url: null`
- **THEN** no hero image or fallback backdrop is shown, and the poster loads with high priority

#### Scenario: Home hero backdrop
- **WHEN** the first carousel slide's title has a backdrop
- **THEN** the slide shows it under the gradient, the backdrop loads with high priority, and the slide's poster does not

#### Scenario: Later slides load lazily
- **WHEN** the home page loads with a five-slide carousel
- **THEN** only the first slide's images are requested before the user or the carousel moves to another slide, and no later slide image has high priority

### Requirement: Loading, empty and error states
Pages SHALL stream layout-matched shimmer skeletons when reads exceed 100 ms, and render directly without a skeleton when ready within 100 ms. Client navigations SHALL show a non-blocking top progress bar without adding `app/loading.tsx`. In-flight search suggestions, filter transitions, and mutating controls SHALL show subtle pending feedback (`aria-busy` / spinner / dimming) without shifting layout. Empty results SHALL offer "Clear filters", and failures SHALL show a retryable error.

#### Scenario: Slow catalog read
- **WHEN** the catalog read for a page takes longer than 100 ms
- **THEN** the page frame and a layout-matched shimmer skeleton are sent first, and the content replaces the skeleton when it arrives

#### Scenario: Fast catalog read
- **WHEN** the catalog read for a page completes within 100 ms
- **THEN** the content is part of the initial HTML and no skeleton is shown

#### Scenario: No results
- **WHEN** filters match no titles
- **THEN** the page shows an empty state with a "Clear filters" button that resets the URL to `/browse`

#### Scenario: API unavailable
- **WHEN** the catalog API fails
- **THEN** the page shows an error state with a "Try again" button, and no stack trace or status code text

#### Scenario: Client navigation pending
- **WHEN** a user activates an internal link whose destination takes time to respond (such as `/title/[id]`)
- **THEN** a thin top progress bar appears using `transform` animation without shifting page layout or blocking interaction

#### Scenario: Search suggestion request in flight
- **WHEN** the search box is waiting for `/api/releases/suggest` to respond
- **THEN** an inline spinner appears inside the search input slot without changing the input's width

#### Scenario: Mutating control pending
- **WHEN** a user submits an auth, watchlist, list, or account action that is in flight
- **THEN** the control sets `aria-busy="true"`, stays disabled until completion, and shows an inline spinner without shifting button layout

#### Scenario: Reduced motion disables loader animation
- **WHEN** the OS setting "reduce motion" is enabled
- **THEN** shimmer skeletons, spinners, and the navigation progress bar remain visible as static indicators with animations disabled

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
