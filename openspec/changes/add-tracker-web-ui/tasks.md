# Tasks

## 1. Foundations

- [x] 1.0 Persist curated source reference URLs through sync and expose the winning curated reference on release detail; verify backfill on resync, reference-only updates and unchanged reruns.
- [x] 1.1 Add Tailwind design tokens (colour, spacing, radius, shadow, platform chip colours), shadcn/ui base components (Button, Dialog, Popover, Select, Tabs, Toast, Skeleton), lucide-react and Inter via `next/font`; verify `npm run build` succeeds and a token snapshot test passes
- [x] 1.2 Spike: enable `reactCompiler`, render HTML per request, and cache the loopback `/api/releases` fetch with a catalog tag and 300-second revalidation. Verify under `next start` that a second request reuses data and tag expiration shows new data on the next request; record the outcome in `docs/ui-architecture.md`.
- [x] 1.3 Implement `lib/catalog/api.ts` (typed client, cached reads, generic error mapping) and `app/api/internal/revalidate/route.ts` (bearer `SYNC_TOKEN`, constant-time); verify unit tests for error mapping and a Playwright test that revalidate rejects a wrong token with 401
- [x] 1.4 Key cached catalog reads by the current catalog version. Verify a direct sync refreshes a warmed Browse page on the next request and a curated reference-only edit invalidates cached detail without a callback.

## 2. Security policy

- [x] 2.1 Implement `proxy.ts` with per-request nonce CSP (including the documented `style-src-elem`/`style-src-attr` deviation), security headers, dev-only `'unsafe-eval'`, and HSTS only for https `APP_URL`; verify unit tests of the header builder and a Playwright test that two requests get different nonces and all headers are present
- [x] 2.2 Configure `images.remotePatterns` (image.tmdb.org `/t/p/**`), AVIF/WebP, `minimumCacheTTL`, `dangerouslyAllowSVG: false`; verify a Playwright test that an off-list image URL is refused with 4xx
- [x] 2.3 Implement `lib/safe-link.ts` and `<ExternalLink>` (https + host allow-list, `noopener noreferrer`) and an ESLint rule banning `dangerouslySetInnerHTML`; verify a fast-check property that no output is non-https or off-list, and that lint fails on a fixture using `dangerouslySetInnerHTML`

## 3. Shared UI building blocks

- [x] 3.1 Implement `TitleCard`, `PlatformChip`, `PosterImage` (2:3, sizes, blur colour, fallback art), `ReleaseDate` (day/month/tba formatting in IST) and `Skeleton` variants; verify Vitest component tests for each, including the missing-poster case
- [x] 3.2 Implement `lib/catalog/group.ts` (this week / this month / later in IST, month and TBA to later) and `lib/catalog/params.ts` (Zod mini schema, canonical serialisation); verify unit tests plus fast-check properties for bucketing exclusivity and URL round-trip, and that parse never throws
- [x] 3.3 Implement `Countdown` island with a single shared ticker paused when hidden; verify Vitest tests with fake timers and that only one interval exists for many countdowns
- [x] 3.4 Implement motion wrappers (`LazyMotion`, `m` components, reduced-motion config) animating only transform/opacity; verify a component test that reduced-motion renders without animation props

## 4. Pages

- [x] 4.1 Build the root layout: header with "Last updated", theme toggle with pre-paint nonce'd script, footer with TMDB/JustWatch (and conditional Watchmode) attribution; verify Playwright tests for no theme flash on reload and attribution text on every page
- [x] 4.2 Build Home (`/`): hero selection rule, three IST-grouped rows, Suspense skeletons, empty and error states; verify Playwright tests for hero selection, no-hero case and row grouping with seed data
- [x] 4.3 Build Browse (`/browse`): sticky filter bar, sort, grid/list toggle, pagination, URL-driven state, empty state with Clear filters, error state with Try again; verify Playwright tests for shared links, invalid params ignored, back button, empty and error states
- [x] 4.4 Build the search combobox with 200 ms debounce, abort, LRU and keyboard selection; verify Playwright tests for request count while typing and ArrowDown/Enter navigation
- [x] 4.5 Build Detail (`/title/[id]`): backdrop, poster, metadata, all releases with precision-aware dates and countdowns, source labels ("TMDB", "Watchmode", "Curated by us" with reference link via `<ExternalLink>`, "Also reported by ..."), trailer button via `<ExternalLink>`, 404 page; verify Playwright tests for the two-platform scenario, the curated and multi-source label scenarios, no trailer when unsafe, and 404 status

## 5. Quality gates for the UI

- [x] 5.1 Add Playwright security audits: CSP violation listener on every page (including animations), network-origin audit, storage audit, and injected-script block test; verify all pass
- [x] 5.2 Add axe checks for home, browse (filtered), detail, empty and error states in dark and light themes at 360 px and 1280 px, plus keyboard-only and reduced-motion tests; verify no serious or critical violations
- [ ] 5.3 Add `scripts/check-bundle.mjs` (home first-load JS ≤ 200 KB gzipped) and `lighthouserc.json` (LCP < 2.5 s, CLS < 0.1, TBT < 200 ms, mobile throttling, median of 3) to the CI `perf` job; verify the job passes and fails on a deliberately added 300 KB dependency
- [x] 5.4 Document UI architecture, caching, CSP deviation and budgets in `docs/ui-architecture.md`; verify links from `docs/quality.md`
- [ ] 5.5 Confirm the full CI pipeline is green for this change: lint, unit, perf (Go guard, bundle, Lighthouse), e2e and security pass, and TypeScript and Go coverage are both at least 80%; verify on the pull request checks page
