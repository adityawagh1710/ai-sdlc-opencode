# Design

## Context

The catalog API (`add-releases-catalog-api`) serves titles with grouped releases, conditional caching and suggestions. The sync (`add-daily-release-sync`) bumps `data_version` and `last_sync_at`.

Facts from the Next.js 16.5.1 docs:
- A nonce-based CSP requires dynamic rendering of the page.
- Go route handlers can't be called during `next build`, so prerendering can't fetch catalog data.
- `proxy.ts` (formerly middleware) runs before every request.

The app is local-first, with performance as a first-class goal. Requirements are in `specs/release-browsing-ui` and `specs/web-security-policy`.

## Goals / Non-Goals

**Goals:**
- Fast first paint and LCP with a strict, nonce-based CSP.
- Minimal client JS: server components by default, with small client islands for the filter bar, search, theme toggle, countdown and motion.
- One typed, validated path for URL state and API data.

**Non-Goals:**
- Sign-in screens, the watchlist, reminders and the account page (accounts and reminders changes), and the calendar (calendar change).
- The "New on your platforms" row, which needs user platform preferences, added by the watchlist change.
- A client-side data cache library.

## Decisions

1. **Rendering: dynamic shell plus cached data, streamed.**
   - The source spec mandates a nonce CSP, and nonces require per-request rendering. So pages render on each request, but rendering is cheap because all catalog data comes from cached functions.
   - `lib/catalog/api.ts` wraps fetches to the Go API, at `http://127.0.0.1:${PORT}` over loopback, in `'use cache'` functions with `cacheTag('catalog')` and `cacheLife({ revalidate: 300, expire: 86400 })`.
   - Each data region sits in `<Suspense>` with a layout-matched skeleton, so the frame streams immediately.
   - `cacheComponents: true` is set.
   - *Alternative A:* a static or PPR shell with a hash/SRI CSP. Rejected because streamed RSC payload scripts are inline and can't be pre-hashed, so a strict CSP without nonces fails on streamed content.
   - *Alternative B:* `'unsafe-inline'` scripts. Rejected because it breaks the source spec's CSP requirement.
   - Locally, a cached render costs only a few milliseconds of server time, so LCP is dominated by the hero image, which decision 4 addresses.

2. **Cache invalidation after a sync.**
   - `app/api/internal/revalidate/route.ts`, a TypeScript route handler, accepts `POST` with `Authorization: Bearer <SYNC_TOKEN>` (constant-time compare) and calls `revalidateTag('catalog')`.
   - `scripts/sync.mjs` (sync change) calls it after any run that reports changes.
   - *Alternative:* polling `data_version`. Rejected because it adds a request per render.

3. **URL state.**
   - `lib/catalog/params.ts` defines one Zod (`zod/mini`) schema shared by server pages and the client filter bar. Invalid or unknown values are dropped rather than throwing.
   - Serialisation is canonical (sorted keys, repeated facets in allow-list order), so cache keys and shared links are stable.
   - Filter changes use `router.replace` with `scroll: false` inside `startTransition`. Back-button history is kept for each committed filter change.

4. **Images and LCP.**
   - `images.remotePatterns: [{ protocol: 'https', hostname: 'image.tmdb.org', pathname: '/t/p/**' }]`, `formats: ['image/avif','image/webp']`, `minimumCacheTTL: 604800`, `dangerouslyAllowSVG: false`.
   - Posters use `sizes` per breakpoint and `aspect-[2/3]` boxes, so CLS is about 0.
   - The hero gets `priority` and `fetchPriority="high"`.
   - Blur placeholders come from a tiny per-title colour stored at sync time. If none exists, a static neutral data URL is used. This avoids per-image base64 bloat in HTML.
   - Fallback artwork is a local static asset.

5. **Client JS budget.**
   - React Compiler is on.
   - Motion is used through `LazyMotion` + `domAnimation` + `m.*` (about 15 KB), loaded only in the islands that animate.
   - lucide-react imports are tree-shaken through `optimizePackageImports`.
   - shadcn components are copied in, so only the Radix primitives in use are bundled (Dialog, Popover, Select, Tabs, Toast).
   - There is no TanStack Query. Server data plus `useOptimistic` in later changes covers the need. The spec's "query cache cleared on sign-out" is met by `router.refresh()` and the absence of any client cache, as decided in the accounts change.
   - The CI script `scripts/check-bundle.mjs` reads the Next build manifest, gzips the home route's first-load chunks and fails above 200 KB. Lighthouse CI double-checks.

6. **Fonts and theme.**
   - `next/font/google` with Inter variable (`display: 'swap'`, `adjustFontFallback`). It is downloaded at build time and self-hosted, so the browser contacts no third party. Devanagari and Tamil text fall back to system fonts.
   - Theme: a nonce'd inline script in `<head>` (about 300 bytes) reads `localStorage.theme` and sets `class="dark|light"` before paint. No `next-themes` dependency.

7. **CSP and headers in `proxy.ts`.**
   - A nonce is made per request with `crypto.randomUUID()`, base64-encoded, and passed to the page through the `x-nonce` request header.
   - The full policy and header set from `specs/web-security-policy` is applied to all non-static responses. `'unsafe-eval'` is added only in development.
   - **Deviation from the source spec:** a style directive is added, `style-src-elem 'self' 'nonce'` plus `style-src-attr 'unsafe-inline'`. The source spec's policy leaves `style-src` to default to `'self'`, which blocks the `style=""` attributes that `next/image` and Motion emit, and nonces can't apply to attributes. Style attributes can't run script, and React escapes them, so the risk is minimal.
   - HSTS is sent only when `APP_URL` starts with `https://`.

8. **Countdown.** A client island renders the server-computed remaining time, then ticks with one shared `requestAnimationFrame`-throttled 1 s interval for all countdowns on the page. It shows days and hours on cards, and adds minutes only on the detail hero, to avoid needless re-renders. It doesn't run when the tab is hidden.

9. **Search suggestions.** A client island debounces by 200 ms, uses `AbortController` to cancel stale requests, keeps a small in-memory LRU of 20 queries and follows the ARIA combobox pattern (Radix Popover with a listbox). It calls `/api/releases/suggest` directly on the same origin, as `connect-src 'self'` allows.

10. **Source labels.** `components/catalog/SourceLabel.tsx` renders the release `source` and contributing sources from the detail API. Curated reference links go through `<ExternalLink>`. Because announcement pages can live on many hosts (platform press sites, YouTube, news outlets), the reference-link host allow-list lives in one file, `config/link-hosts.json`. `lib/safe-link.ts` imports it, and the Go curated-data validator (sync change) embeds it, so the UI and the sync can never disagree about which hosts are allowed.

11. **Attribution and platform chips.** `components/catalog/Attribution.tsx` holds the provider-required wording. Platform chips are text-only, with a colour token per platform slug, to avoid using trademark logos. Watchmode credit appears only when the server sees `WATCHMODE_API_KEY` set. The footer server component reads only whether the key is present and never sends the key's value to the client. No API change is needed.

12. **Testing.**
    - **Vitest + Testing Library:** components (cards, chips, filter bar, search combobox, countdown, empty/error states).
    - **fast-check properties:**
      - `parse(serialize(state))` round-trips for any valid state, and `parse` never throws on arbitrary strings;
      - IST bucketing is consistent for any instant (each instant lands in exactly one of this week, this month or later);
      - the link sanitiser never outputs non-https or off-list hosts.
    - **Playwright:**
      - every requirement scenario, including the CSP-violation listener, the network-origin audit and the storage audit;
      - axe in both themes at 360 px and 1280 px, plus keyboard navigation;
      - reduced-motion emulation.
    - **Lighthouse CI:** `lighthouserc.json` covers `/`, `/browse` and one detail page, with mobile throttling and assertions for LCP, CLS, TBT and script size. It runs in the `perf` CI job against `next start` with seed data.

## Risks / Trade-offs

- [Dynamic rendering per request versus a static shell] → Catalog data is cached and the shell is streamed. Lighthouse CI enforces LCP, so a regression fails the build.
- [`cacheComponents` and Go-route fetch interplay is new in 16.5] → Task 1.2 is a spike proving cached loopback fetches and `revalidateTag` work in `next start`. If it fails, fall back to `fetch` with `next: { tags: ['catalog'], revalidate: 300 }`, with the same behaviour.
- [`style-src-attr 'unsafe-inline'` weakens CSP slightly] → It applies to attributes only and is documented as a deliberate deviation. Scripts stay nonce-only.
- [Google font download at build needs network in CI] → Builds already need the network for npm. If that becomes a problem, the font file can be vendored and used with `next/font/local`.
- [Lighthouse scores vary on CI runners] → Use the median of 3 runs and assert on metrics, not the score.

## Migration Plan

Additive. There are no data changes. Rollback means reverting the UI build; the APIs are unaffected.

## Open Questions

- The exact platform chip colours and accent colour. They are a design-token choice and can be tuned without spec changes.
