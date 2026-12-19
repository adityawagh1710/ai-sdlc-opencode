# Design

## Context

`ott-upcomings/` already uses:
- `lib/settle.ts` (100 ms race before streaming `<Suspense>` skeletons on `/` and `/browse`).
- `components/ui/skeleton.tsx` (`animate-pulse rounded-md bg-accent`), composed into `HomeSkeleton`, `BrowseSkeleton`, `GridSkeleton`, and `ListSkeleton`.
- `useTransition()` + `aria-busy={pending}` in `components/browse/FilterBar.tsx`.
- `busy` state + `disabled={busy}` in `components/auth/AuthFlow.tsx`.
- Next.js `16.5.1`, which exports `useLinkStatus` from `next/link`.

Hard constraints from `openspec/specs/release-browsing-ui/spec.md` and `docs/ui-architecture.md`:
- Do **not** add `app/loading.tsx` (React 19.3 holds the first streamed reveal ~300 ms, hurting LCP).
- Animate **only** `transform` and `opacity` (do not animate `background-position`), and disable animations under `prefers-reduced-motion: reduce`.
- Keep home first-load JS `<= 200 KB` gzipped (currently ~148 KB), CLS `< 0.1`, LCP `< 2.6 s`, TBT `< 200 ms`.
- Keep CSP clean (all keyframes and styles in `app/globals.css`, no runtime inline `<style>` injection).

## Goals / Non-Goals

**Goals:**
- Provide immediate, non-blocking navigation feedback when clicking internal links (especially `/title/[id]`).
- Upgrade all existing skeletons in one place with a GPU-composited directional CSS shimmer.
- Add minimal, accessible inline pending indicators (`Spinner`, `aria-busy`, `opacity-60` transition dimming) for search suggestions, filters, and mutating forms/buttons.
- Zero new dependencies; keep added gzipped JS under ~1 KB.

**Non-Goals:**
- Adding `app/loading.tsx` or any full-page splash/interstitial loader.
- Adding third-party progress bar (`nprogress`), loader, or Lottie libraries.
- Changing backend Go endpoints, API caching, or `lib/settle.ts`'s 100 ms threshold.

## Decisions

### 1. Top navigation progress bar using `next/link` `useLinkStatus`
- Create `components/layout/NavLink.tsx` (or a small `LinkProgress` child rendered inside `<Link>`) that reads `const { pending } = useLinkStatus()` and renders a fixed top hairline (`pointer-events-none fixed inset-x-0 top-0 z-50 h-0.5 origin-left bg-primary`).
- Animate only `transform: scaleX(...)` and `opacity` via CSS keyframes in `app/globals.css` with a short appearance delay (~120 ms) so instant navigations never flicker.
- Render it inside `<Link>` elements for primary navigation (`TitleCard`, header links, list cards). Because `useLinkStatus` is built into Next.js `16.5.1`, it requires no monkey-patching of `window.history` or custom router context.
- **Alternative considered:** `nprogress` or a custom `history.pushState` interceptor. Rejected to avoid extra JS weight, fragile router coupling, and CSP style-injection issues.

### 2. GPU-composited CSS shimmer on `Skeleton`
- In `app/globals.css`, add a `.skeleton-shimmer` utility (`position: relative; overflow: hidden`) whose `::after` pseudo-element carries a subtle linear gradient using existing theme tokens (`--panel` / `--signal` at low opacity) and sweeps horizontally with `@keyframes skeleton-sweep` animating **only `transform: translateX(-100%) -> translateX(100%)`**.
- Wrap the animation in `@media (prefers-reduced-motion: no-preference)`; under `reduce`, show a crisp static surface with zero motion.
- Update `components/ui/skeleton.tsx` to use `skeleton-shimmer` instead of `animate-pulse` so `HeroSkeleton`, `CardSkeleton`, `GridSkeleton`, and `ListSkeleton` all upgrade automatically with **0 KB** added JS.
- **Rationale:** Animating `background-position` would violate the `release-browsing-ui` spec rule restricting animations to `transform` and `opacity`.

### 3. Reusable `Spinner` component (`components/ui/spinner.tsx`)
- Minimal wrapper around `lucide-react`'s `Loader2` icon (`size-4 animate-spin motion-reduce:animate-none shrink-0`), defaulting to `aria-hidden="true"` so surrounding buttons/inputs own the accessible label and `aria-busy` state.
- Use it in:
  - `components/layout/SearchBox.tsx` (right slot inside the input while `/api/releases/suggest` is in flight; slot width reserved so input text never shifts).
  - `components/auth/AuthFlow.tsx` (inline next to `'Checking…'` / `'Sending…'` while `busy`).
  - Mutating controls in `components/watchlist/`, `components/lists/`, and `components/account/` where a `pending`/`busy` state already exists.
- In `components/browse/FilterBar.tsx` (and calendar filter transitions), add subtle dimming (`data-pending:opacity-60` / `aria-busy`) while keeping existing content visible instead of flashing back to empty skeletons.

### 4. Component ownership (no Go `internal/` changes)
- All changes are UI-only in `app/globals.css` and `components/`. No Go `internal/` packages are touched.

## Risks / Trade-offs

- **Risk:** `useLinkStatus` only triggers for `<Link>` navigations, not programmatic `router.push()` calls.
  - **Mitigation:** `FilterBar` and `SearchBox` already own their own `useTransition()` / fetch pending states, which are handled directly in Decision 3.
- **Risk:** Progress bar flickering on fast cached navigations (< 120 ms).
  - **Mitigation:** Use CSS `animation-delay: 120ms` (`opacity: 0` during delay) so fast clicks feel instant with no flash.
- **Risk:** Home bundle size creep from client components.
  - **Mitigation:** Verify with `npm run perf:bundle` that home first-load JS stays well under `200 KB` gzipped.
