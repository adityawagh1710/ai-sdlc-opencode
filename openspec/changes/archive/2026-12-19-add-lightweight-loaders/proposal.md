# Proposal

## Why

The app currently renders flat `animate-pulse` skeletons for slow initial catalog reads (> 100 ms), while client-side navigations (especially to `/title/[id]`, which awaits data before rendering), search suggestions, filter transitions, and mutating forms lack consistent, accessible visual loading feedback. Adding lightweight, CSS-first loaders improves perceived responsiveness without adding `app/loading.tsx` (which delays LCP in React 19.3) or blowing the 200 KB gzipped home first-load JS budget.

## What Changes

- **Top navigation progress bar**: Add a thin `--signal` (amber) hairline bar at the top of the viewport driven by Next.js `useLinkStatus` inside a reusable link/indicator component and CSS `transform: scaleX(...)`, giving immediate feedback during route navigations (such as opening `/title/[id]`).
- **CSS shimmer skeletons**: Upgrade `components/ui/skeleton.tsx` from flat `animate-pulse` to a directional GPU-composited shimmer (`::after` gradient swept with `transform: translateX(...)` in `app/globals.css`), automatically improving `HomeSkeleton`, `BrowseSkeleton`, `GridSkeleton`, and `ListSkeleton` with zero added JS.
- **Inline pending spinners and transition feedback**:
  - Add a tiny reusable `Spinner` component built on `lucide-react`'s `Loader2` (`animate-spin motion-reduce:animate-none`, `aria-hidden="true"`).
  - Show the spinner inside `SearchBox` while `/api/releases/suggest` requests are in flight.
  - Show the spinner alongside existing `aria-busy` / `disabled` states on mutating auth/list/account buttons without shifting button width.
  - Dim in-page filter transitions in `FilterBar` / browse results (`opacity-60` on pending) instead of flashing back to empty skeletons.
- All animations strictly animate `transform` and `opacity` only and disable cleanly under `prefers-reduced-motion: reduce`.
- No `app/loading.tsx` is added, and no third-party loader or Lottie dependency is introduced.

### Dependencies

Depends on the already-archived changes:
- `add-tracker-web-ui`
- `add-passwordless-accounts`
- `add-watchlist-and-reminders`
- `add-release-calendar`

### External accounts, API keys, or manual steps

None. No new API keys, external accounts, or manual user steps are required.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-browsing-ui`: Extend `Loading, empty and error states` with requirements for the non-blocking top navigation progress bar, shimmer skeletons, inline pending feedback for search/forms/filters, and reduced-motion/performance compliance.

## Impact

- `app/globals.css` (shimmer and progress-bar keyframes, `prefers-reduced-motion` handling)
- `components/ui/skeleton.tsx` (CSS shimmer class)
- `components/ui/spinner.tsx` (new minimal `Loader2`-based spinner)
- `components/layout/NavProgressBar.tsx` and/or `components/layout/NavLink.tsx` (new thin `useLinkStatus`-driven progress bar)
- `components/layout/SearchBox.tsx` (in-flight suggestion spinner)
- `components/browse/FilterBar.tsx` (visual pending indicator alongside existing `aria-busy`)
- `components/auth/AuthFlow.tsx` (inline spinner during `busy`)
- `components/catalog/TitleCard.tsx` and `components/catalog/HomeView.tsx` / `app/layout.tsx` (wiring the navigation progress bar cleanly within bundle budget)
- No API changes, no database changes, no new npm or Go dependencies.
