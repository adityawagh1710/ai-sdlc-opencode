# Proposal

## Why

The catalog API and daily sync give the tracker current data, but people need a fast, attractive and safe way to browse it. The source spec asks for a premium, poster-led streaming-app feel, with page-load (LCP) under 2.5 s on 4G, layout shift (CLS) under 0.1, a home page of about 200 KB gzipped JS or less, and a strict CSP. This change delivers the public, signed-out experience. Sign-in, watchlist and calendar screens build on it later.

## What Changes

- **Design system:**
  - a dark-first cinematic theme with a light option, using Tailwind CSS design tokens and shadcn/ui on Radix;
  - lucide-react icons and one self-hosted variable font loaded with `next/font`;
  - text-only platform chips, each with its own colour.
- **Home (`/`):**
  - a hero for the most anticipated title releasing this week (poster, platform, countdown);
  - rows for Releasing this week, Coming this month and Later (bucketed by IST).
- **Browse (`/browse`):**
  - a poster grid with a sticky filter bar (platform chips, genre, language, type, date) and sorting;
  - search with instant suggestions;
  - a list/grid toggle;
  - all filter state kept in the URL and validated with Zod, with unknown values ignored.
- **Detail (`/title/[id]`):**
  - backdrop, poster, synopsis, cast, every platform release with its date and a countdown for exact dates;
  - a trailer button that opens the trailer in a new tab.
- **Loading and motion:**
  - skeleton screens and friendly empty and error states;
  - motion (card hover lift, staggered entry, page transitions, countdown) that animates only `transform` and `opacity` and switches off under `prefers-reduced-motion`.
- **"Last updated" and attribution:** a "Last updated" time from the catalog, and a credits footer naming TMDB and JustWatch (and Watchmode when enabled), which the free API terms require.
- **Performance architecture:**
  - streamed server rendering with cached catalog reads, invalidated after each sync;
  - `next/image` with AVIF/WebP, blur placeholders, fixed 2:3 ratio and a priority hero image;
  - a minimal client JS footprint, with the React Compiler on.
- **Security:**
  - a nonce-based CSP and the full security-header set, set in `proxy.ts`;
  - posters served only through the image optimizer from an allow-listed host;
  - external links `https`-only, from allow-listed hosts, with `rel="noopener noreferrer"`;
  - text rendered only through React;
  - `localStorage` used only for the theme.
- **Quality:**
  - Lighthouse CI budgets and a first-load JS budget check in CI;
  - Playwright e2e tests for every screen, with axe accessibility checks;
  - Vitest component, unit and property tests.

## Capabilities

### New Capabilities
- `release-browsing-ui`: The public home, browse and detail experience, covering grouping, filters and search in the URL, suggestions, theme, motion, loading states, freshness, attribution, accessibility and performance budgets.
- `web-security-policy`: Browser-facing security for every page: CSP, security headers, image proxying, external link rules, safe text rendering and client storage limits.

### Modified Capabilities
- None. The catalog specs are still in flight and are used as they are.

## Impact

- Depends on: `add-releases-catalog-api` (API, data model, caching) and `add-daily-release-sync` (`last_updated`, and the revalidation call after a sync).
- New code:
  - routes `app/layout.tsx`, `app/page.tsx`, `app/browse/page.tsx`, `app/title/[id]/page.tsx`, `app/loading.tsx`/`error.tsx`/`not-found.tsx`, `app/api/internal/revalidate/route.ts`;
  - `proxy.ts` (nonce CSP and headers);
  - `components/ui/*` (shadcn), `components/catalog/*`, `lib/catalog/*` (typed API client, Zod URL schemas, IST grouping).
- New dependencies, pinned: shadcn/ui primitives (Radix), lucide-react, motion, zod, `@lhci/cli` (dev), `@testing-library/react` (dev).
- Config: enable `reactCompiler`, restrict remote images to `image.tmdb.org`, configure image formats and keep `poweredByHeader: false`. Cache catalog reads independently of request-time HTML.
- Needs from the user: nothing. Seed data is enough to build and test, and real data needs only the TMDB token from the sync change.
