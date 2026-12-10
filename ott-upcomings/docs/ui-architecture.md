# UI architecture

The web UI is a Next.js 16.5 App Router app (React 19.3, React Compiler, Turbopack) in front of the Go catalog API in `internal/`. Decisions and their rejected alternatives are recorded in `openspec/changes/add-tracker-web-ui/design.md`; this page describes how the result works.

## Pages and components

| Route         | Page                                 | Main components                                                                             |
| ------------- | ------------------------------------ | ------------------------------------------------------------------------------------------- |
| `/`           | `app/page.tsx`                       | `HomeView`: hero (`Hero`), then "Releasing this week", "Coming this month" and "Later" rows |
| `/browse`     | `app/browse/page.tsx`                | `FilterBar` (client), `BrowseView` grid or list, pagination, empty state                    |
| `/title/[id]` | `app/title/[id]/page.tsx`            | `TitleDetailView`: backdrop, facts, trailer, "Where and when" with source labels, cast      |
| any           | `app/layout.tsx`                     | skip link, header (`SearchBox`, `LastUpdated`, `ThemeToggle`), footer `Attribution`         |
| errors        | `app/error.tsx`, `app/not-found.tsx` | retryable error state without technical details; 404 for unknown titles                     |

Pure logic lives in `lib/` and is unit and property tested: URL state (`lib/catalog/params.ts`), IST bucketing and hero choice (`lib/catalog/group.ts`), freshness formatting, labels, the search suggester (`lib/search/suggest.ts`), the shared ticker (`lib/ticker.ts`) and the theme (`lib/theme.ts`).

## Rendering

The root layout reads the per-request nonce from `proxy.ts`, so every HTML response renders on request. `cacheComponents` stays off because a partially prerendered shell cannot reuse a previous response's nonce. The React Compiler is enabled independently.

Home and browse start their catalog read and wait for it for at most 100 ms (`lib/settle.ts`):

- **Ready in time:** the content renders in the initial HTML. This is the normal case, because reads are cached and local.
- **Slow or failed:** the page frame and a layout-matched skeleton are sent first, and the same promise streams the content in behind `<Suspense>`. A failed read takes this path too, so it reaches `app/error.tsx` unchanged.

Streaming is not the default because React 19.3 holds the first streamed reveal until about 300 ms after the shell paints. That delay landed directly on LCP. The detail page awaits its title before rendering (it must return 404 before streaming starts), so it never streams its main content. There is deliberately no `app/loading.tsx`: it would wrap every page in a boundary and reintroduce the delay.

## Catalog reads and caching

Catalog reads target the Go routes over loopback on the app port. List and detail fetches share the `catalog` tag and a 300-second revalidation interval. `POST /api/internal/revalidate` requires the sync bearer token and expires that tag immediately. Its responses are `no-store`, a declared body over 16 KB is `413`, and wrong tokens are limited to 10 a minute (burst 5) apart from the valid token. The next read waits for fresh data.

Before each data fetch the server requests `/api/health` with `cache: 'no-store'`. Its `X-Catalog-Revision` header combines SQLite's transactional data version with the IST day. Including this header in the catalog fetch key prevents reuse across a sync, a reference correction or midnight. All sync entry points benefit without a callback.

The production-build test in `e2e/api/sync.spec.ts` warms a filtered Browse page, imports the matching title directly through the Go sync API and verifies the next page request shows it before manual expiration.

### Internal reads and rate limits

Next runs Go route handlers in a separate process, so page renders reach the API over loopback on behalf of every visitor. Without an exemption they would all share the `127.0.0.1` rate-limit bucket, and the site would fail for everyone under modest traffic.

- `instrumentation.ts` generates a 256-bit `CATALOG_INTERNAL_TOKEN` at server start, before the Go process inherits the environment. An operator-set value is kept.
- `lib/catalog/api.ts` sends it as `X-Catalog-Internal` on its health and catalog reads.
- The Go `guard` in `internal/api/catalog.go` skips the per-IP limiter only on a constant-time match (`httpx.IsInternal`). A missing or short token never matches, so a misconfiguration falls back to normal limits.
- Browser calls to `/api/*`, including search suggestions, keep their existing limits: per client when `TRUSTED_PROXIES` is set behind a reverse proxy, otherwise one shared bucket (see [API rate limiting](api.md#client-ip-and-rate-limiting)).
- **Known gap:** page requests themselves have no per-visitor limit, so one client can force many uncached catalog reads (for example `/browse?q=<random>`). A per-visitor limit on page requests belongs at the reverse proxy and is planned with the deployment change.

The token never leaves the server: it is not a `NEXT_PUBLIC_` variable, and the browser never calls the API with it.

## Client islands

Only interactive parts are client components; everything else is a Server Component.

- **`SearchBox`:** an ARIA combobox with a native listbox, so focus stays in the input. Suggestions after 2 characters and a 200 ms pause, stale requests aborted, a 20-entry LRU. Enter without a highlight submits the `/browse?q=` form, which also works without JavaScript.
- **`FilterBar`:** platform chips (`aria-pressed`) and native selects. Every change pushes the canonical URL inside `startTransition`, with `useOptimistic` so controls update at once; Back restores the previous filters.
- **`Countdown`:** reads time from one shared ticker (`lib/ticker.ts`) through `useSyncExternalStore`, with the server time as the hydration snapshot. The ticker pauses while the tab is hidden.
- **`ThemeToggle`:** a nonce'd inline script in `<head>` applies the stored theme before first paint; the toggle then reads and writes `localStorage`.
- **Motion (no client JavaScript):** card entry (a 40 ms stagger from `opacity: 0.4` and a 16 px offset) and the hover lift are CSS on `[data-motion]` items (`components/motion/Stagger.tsx`, `app/globals.css`), animating only `transform` and `opacity` and only under `prefers-reduced-motion: no-preference`. The Motion library was used first; starting it after hydration re-rendered every card and added 110 to 250 ms of blocking time on slower CI runners.

## Security headers and CSP

`proxy.ts` (with `lib/security-headers.ts`) creates a nonce per request and applies the policy from the `web-security-policy` spec to every non-static response: scripts are `'self'` plus the nonce with `'strict-dynamic'`, and HSTS is sent only when `APP_URL` is `https://`.

**Deviation from the source spec:** the policy adds `style-src-elem 'self' 'nonce-…'` and `style-src-attr 'unsafe-inline'`. Without them, `style=""` attributes emitted by `next/image` and the card stagger index are blocked, and nonces cannot apply to attributes. Style attributes cannot run script and React escapes them, so script injection stays blocked. `e2e/ui/audits.spec.ts` fails on any CSP violation and checks that an injected script is refused.

Outbound links go through `ExternalLink`, which allows only `https` URLs on listed hosts.

## Accessibility

- Text and controls meet WCAG 2.2 AA contrast in both themes. The amber accent has a separate text token, `signal-ink`, which is darker in the light theme.
- Every control has a visible focus ring. Form fields use `:focus`, and date inputs `:focus-within`, because Chrome focuses their inner segments.
- `e2e/ui/a11y.spec.ts` runs axe (serious and critical rules) on home, filtered browse, detail, empty and error pages in both themes at 360 and 1280 px, checks for horizontal overflow, walks the browse page by keyboard only, and checks reduced motion.

## Performance budgets

| Budget                   | Limit             | Gate                                               |
| ------------------------ | ----------------- | -------------------------------------------------- |
| Home first-load JS       | <= 200 KB gzipped | `npm run perf:bundle` (`scripts/check-bundle.mjs`) |
| Largest Contentful Paint | < 2.6 s           | `npm run perf:lighthouse` (`lighthouserc.json`)    |
| Cumulative Layout Shift  | < 0.1             | `npm run perf:lighthouse`                          |
| Total Blocking Time      | < 200 ms          | `npm run perf:lighthouse`                          |

Both gates run in the CI `perf` job after `npm run build`; Lighthouse reports are uploaded when it fails.

- **Bundle:** first-load JS is the shared runtime (`rootMainFiles` in the build manifest) plus every chunk the home route's segments need, gzipped at level 9. The `nomodule` polyfill is excluded because modern browsers never download it. At the time of writing it is 148 KB; a deliberately added 300 KB dependency took it to 390 KB and failed the gate.
- **Lighthouse:** mobile form factor with simulated throttling, three runs per URL, median run asserted, against `next start` with seed data on `/`, `/browse` and `/title/1`.
- **Keeping within budget:** keep heavy libraries out of the layout and of client components on every page (the search box builds its URL without Zod for this reason), load optional features by dynamic import, and give images fixed boxes so nothing shifts.

Simulated TBT and LCP scale with the host CPU. On a busy developer machine (Lighthouse warns about a slow CPU), the same build has measured TBT from 83 to 2426 ms, so a local failure is not conclusive. The CI job is the gate; locally, compare runs on a quiet machine.

## Tests

| Layer                   | Where                                                                   | Covers                                                                     |
| ----------------------- | ----------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| Unit and property       | `**/*.test.ts(x)` (Vitest, fast-check)                                  | URL state, bucketing, freshness, suggester, ticker, components, islands    |
| Browser-like            | `components/interactions.test.tsx`, `components/ui/ui.test.tsx` (jsdom) | filter, search and theme interactions; UI primitives                       |
| End to end              | `e2e/ui/*.spec.ts` (Playwright)                                         | every UI requirement scenario, CSP, network-origin and storage audits, axe |
| Production API and sync | `e2e/api/*.spec.ts`                                                     | catalog API, sync and cache invalidation against a production build        |
