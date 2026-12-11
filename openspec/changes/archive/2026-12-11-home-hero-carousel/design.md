# Design

## Context

- **Two separate heroes.** `components/catalog/Hero.tsx` renders the home hero on `bg-muted` with a radial glow. `components/catalog/TitleDetailView.tsx` renders the title hero with a `next/image` backdrop (`fill`, `sizes="100vw"`, `priority`, 40% opacity) under a gradient. It gives the poster `priority` only when there is no backdrop.
- **Where the backdrop is missing.**
  - The list query in `internal/releases/query.go` reads `COALESCE(poster_url, backdrop_url)` as the poster, and the summary struct has no backdrop field.
  - TMDB backdrops are stored as `w1280` URLs, and `SafeURL(URLImage, ...)` limits image URLs to `image.tmdb.org`.
- **Where the hero title comes from.** The home page reads up to 50 titles in one `listReleases` call. `pickHero` in `lib/catalog/group.ts` picks one title from the "week" bucket.
- **Budgets.**
  - Home first-load JS is 162.9 KB gzipped against a 200 KB budget.
  - Lighthouse runs on the seeded catalog. `internal/db/seed.json` has 25 titles with no posters and no backdrops, so CI never measures a real hero image.

## Goals / Non-Goals

**Goals:**

- One backdrop treatment for both heroes.
- A home carousel of up to 5 titles that is accessible (the WAI-ARIA carousel pattern), keyboard and touch friendly, and respects reduced motion.
- No layout shift and no extra high-priority images.

**Non-Goals:**

- A trailer button or synopsis on home slides. Summaries carry neither.
- Changing which titles qualify (still a `day`-precision release in the next 7 IST days).
- Personalising the carousel.

## Decisions

### D1. `backdrop_url` on every summary, owned by `internal/releases`

- The list query selects `backdrop_url` as its own column and passes it through `SafeURL(URLImage, ...)`, as the detail endpoint does. The poster keeps its `COALESCE` fallback to the backdrop.
- **Why not a second detail call for the hero:** that adds a query on the hottest page, or up to 5 queries for a carousel. The extra field costs about 70 bytes per item.
- Other endpoints that reuse the summary type gain the field. This adds a field and removes none, so existing clients are unaffected.

### D2. `pickHeroes(titles, now, 5)` replaces `pickHero` in `lib/catalog/group.ts`

- It has the same eligibility as today, sorts by popularity descending, breaks ties by lower id, and returns the first 5.
- `pickHero` callers move to `pickHeroes(...)[0]`.
- Unit tests and property tests check:
  - the result is sorted, has at most 5 items, and all are eligible;
  - its first item equals the old `pickHero`.

### D3. A shared `HeroBackdrop` in `components/catalog`

- It takes `src`, `priority` and `sizes`, and renders the image layer and gradient, or nothing when `src` is null. Both heroes use it.
- The poster gets `priority` only when the slide's backdrop is null. Both choices are passed by the caller, so only slide 1 ever has a priority image.

### D4. A server-rendered scroll-snap track with a small client controller

- **Server-rendered slides.** All slides are in the HTML, laid out side by side in a horizontal `scroll-snap` container. Swiping, momentum and snapping come from the browser.
- **The client controller.** `HeroCarousel` is a client component wrapping the track. It:
  - renders the pause or play, previous, next and slide buttons;
  - tracks the visible slide with an `IntersectionObserver`;
  - moves between slides with `scrollTo`, which is smooth unless the user prefers reduced motion;
  - runs the 7-second timer.
- **Why no library:** Embla or Swiper would add 7 to 30 KB to a page with 37 KB of headroom. The browser already supplies the touch handling.
- **Single slide.** With one slide, `Hero` renders the slide without the controller, so no client JS is shipped for it.

### D5. Motion rules (WAI-ARIA APG carousel pattern)

- **Timer:** one interval of 7 s.
- **Pauses:** while hovered (`pointerenter` and `pointerleave`), while focus is inside (`focusin` and `focusout`), and while the page is hidden (`visibilitychange`).
- **Stop:** any control activation, or a scroll that the timer did not start (a swipe), sets `stopped` and shows play. Play clears `stopped`.
- **Reduced motion:** `prefers-reduced-motion: reduce` starts the carousel stopped, with play shown.
- **Live region:** `aria-live="off"` on the track while rotating, and `"polite"` while stopped, so automatic changes are not announced.

### D6. Markup and headings

- The carousel is a `section` with `aria-roledescription="carousel"`, labelled by the visible "Most anticipated this week" text.
- Each slide is a `role="group"` with `aria-roledescription="slide"` and `aria-label="N of M"`.
- Each slide's title stays an `h2` linking to the title page, as today's single hero does. Slide buttons are labelled "Show slide N: <title>", with `aria-current` on the visible one.
- Slides that are scrolled out of view get `inert`, so tabbing does not reach their watchlist buttons.

### D7. Fixed hero height

- Every slide uses the same height (the poster column sets it at each breakpoint), and the backdrop is absolutely positioned. This holds the 0.1 CLS budget when slides differ in backdrop or title length.
- Long titles are clamped to two lines.

### D8. Gap: Lighthouse does not see real hero images (deviation)

- **The gap.** Seed data has no images, and the image optimizer accepts only `image.tmdb.org`, so Lighthouse cannot measure the backdrop's LCP. Pointing CI at TMDB would make the budget depend on an external network.
- **Decision:** keep Lighthouse on the seed data, and cover the image rules with Playwright against a production build. The test:
  - runs on a dedicated seeded e2e app (`carouselPort`) with a known database path. The fake-TMDB app has only one title releasing this week, so it cannot show a carousel, and writing images into the main or stale app would change pages that other specs check;
  - gives that app's titles TMDB-style poster and backdrop URLs, with one title left without a backdrop;
  - fulfils the browser's `/_next/image` requests with a local fixture image through Playwright request interception, so no request leaves the machine;
  - checks that only slide 1's images are requested and only one has `fetchpriority="high"`;
  - checks that the hero's box does not change size across slide changes.
- Lighthouse still checks the carousel's JS cost (TBT, bundle size) and CLS with fallback art.

## Risks / Trade-offs

- **Smooth scrolling with `scrollTo` and `IntersectionObserver`.** These race when a user swipes during an automatic move. The controller treats any scroll it did not start as user input and stops, which is the safe failure.
- **Lazy images in a horizontal scroller.** `loading="lazy"` alone is not enough: CI's headless Chromium fetched slide 3's backdrop on first load because its look-ahead distance reached that far. So later slides render no images, only a poster-sized placeholder, until the carousel first moves (a control, a swipe, or auto-advance). After that they are ordinary lazy images. The D8 test checks both states.
- **Five countdowns.** Each slide has its own countdown component. They tick once a second each, a cost only TBT would show.
- **Unstable order.** Carousel order follows popularity, which changes on every sync. A slide can move between visits, which is acceptable for a "this week" spotlight.
