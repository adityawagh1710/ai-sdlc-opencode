# Tasks

Each task is test-first: write the test, confirm it fails on the current code, implement, confirm it passes. Run app commands from `ott-upcomings/`.

## 1. Backdrop in list summaries (D1)

- [x] 1.1 Add `backdrop_url` to the list summaries in `internal/releases`. Select it as its own column, pass it through `SafeURL(URLImage, ...)`, and keep the poster's fallback to the backdrop. Go tests:
  - a title with a TMDB backdrop returns its URL;
  - a title without one returns null;
  - an `http` or off-allow-list backdrop returns null;
  - `page_size=0` still gets `400` `invalid_param`.

  Add a property test that a summary's `backdrop_url` is always null or an `https://image.tmdb.org/t/p/` URL. Verify with `go test -race ./internal/releases/... ./internal/api/...`.
- [x] 1.2 Add `backdrop_url: string | null` to `TitleSummary` in `app/_preview/types.ts`. Update the fixtures and Vitest tests that build summaries. Run `npm run typecheck` and `npm run test`.

## 2. Hero selection and shared backdrop (D2, D3)

- [x] 2.1 Replace `pickHero` with `pickHeroes(titles, now, limit)` in `lib/catalog/group.ts`. Vitest tests:
  - the popularity order 50, 30, 10;
  - eight candidates trimmed to five;
  - ties broken by lower id;
  - month-precision, TBA and next-week titles excluded;
  - no candidates gives an empty list.

  Add fast-check properties: the result is sorted, has at most `limit` items, and all are eligible; its first item equals the old single-hero choice.
- [x] 2.2 Extract `HeroBackdrop` into `components/catalog` (image, gradient, nothing when `src` is null) and use it in `TitleDetailView`. The existing detail e2e tests must still pass, including the missing-backdrop case.

## 3. Hero carousel (D4 to D7)

- [x] 3.1 Build the slide: `Hero` renders one slide per title with `HeroBackdrop`, a fixed height and the title clamped to two lines. Only slide 1 gets a priority image: its backdrop, or its poster when the backdrop is null. Later slides' images are lazy, and with one title no carousel controls render. Add Vitest render tests for the priority and lazy attributes and for the single-slide case.
- [x] 3.2 Build `HeroCarousel`, the client controller:
  - pause or play, previous, next and slide buttons;
  - the visible slide tracked by `IntersectionObserver`;
  - `inert` on slides out of view;
  - carousel and slide ARIA roles and labels, and `aria-live` that follows the stopped state;
  - a 7-second timer that pauses on hover, focus and hidden page, stops on any control or swipe, and starts stopped under reduced motion.

  Vitest tests with fake timers cover each rule from the "Hero carousel motion" requirement.
- [x] 3.3 Wire `HomeView` to `pickHeroes(titles, now, 5)`. Update the home skeleton to the fixed hero height. Run `npm run build` and `npm run perf:bundle`: home first-load JS must stay at most 200 KB gzipped. Record the new size in the PR.

## 4. End-to-end tests (D8)

- [ ] 4.1 Add Playwright tests in `e2e/ui/home-carousel.spec.ts` against the production build. Behaviour tests use the main app's seed data. Image and layout tests use a dedicated seeded app (`carouselPort`) whose titles the test gives TMDB-style image URLs, and they fulfil `/_next/image` requests with a local fixture image. Tests:
  - slide order and the five-slide cap;
  - keyboard next and slide buttons, with focus and `aria-current`;
  - auto-advance after 7 s, using Playwright's clock;
  - pause while focused, and stop after a control, with play to resume;
  - reduced motion: never advances on its own;
  - before any slide change, only slide 1's images are requested, and exactly one image has high priority;
  - the hero's bounding box and the first row's position do not change across slide changes;
  - axe reports no serious or critical violations in light and dark themes.

  Update existing home tests that expect a single hero.

## 5. Verify

- [ ] 5.1 Run `npm run lint`, `npm run format:check`, `npm run typecheck`, the Vitest suite with coverage, `npm run coverage:go`, `npm audit --audit-level=high` and `npm run vuln:go`. Coverage must be at least 80% for Go and TS. Open the pull request. The full CI pipeline must be green, including both Lighthouse legs, every e2e shard and the bundle budget.
