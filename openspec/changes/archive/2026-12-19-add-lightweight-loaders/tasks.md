# Tasks

## 1. CSS Shimmer & Reusable Spinner

- [x] 1.1 Add `@keyframes skeleton-sweep` and `.skeleton-shimmer` (`transform: translateX(...)` only, disabled under `prefers-reduced-motion: reduce`) to `app/globals.css` and update `components/ui/skeleton.tsx` to use it; verify with `npm run typecheck && npm test`
- [x] 1.2 Add `components/ui/spinner.tsx` wrapping `lucide-react` `Loader2` (`animate-spin motion-reduce:animate-none`, `aria-hidden="true"`) with unit tests in `components/ui/ui.test.tsx`; verify with `npx vitest run components/ui/ui.test.tsx`

## 2. Top Navigation Progress Bar

- [x] 2.1 Add `@keyframes nav-progress` (`transform: scaleX(...)` and `opacity` only, 120 ms delay, disabled under `prefers-reduced-motion: reduce`) to `app/globals.css` and create `components/layout/NavProgress.tsx` using Next.js `useLinkStatus`; verify with unit tests in `components/layout/layout.test.tsx`
- [x] 2.2 Wire `NavProgress` into key internal navigation links (including `TitleCard` and primary header links) without adding `app/loading.tsx`; verify with `npm run lint && npm run typecheck && npx vitest run components/catalog/TitleCard.test.tsx components/layout/layout.test.tsx`

## 3. Inline Pending States (Search, Filters, Forms)

- [x] 3.1 Show `Spinner` inside the reserved right slot of `components/layout/SearchBox.tsx` while `/api/releases/suggest` is in flight; verify with updated tests in `components/layout/SearchBox.test.tsx`
- [x] 3.2 Add inline `Spinner` / `aria-busy` pending feedback to `components/auth/AuthFlow.tsx` and existing busy mutating controls in `components/account/AccountView.tsx` / `components/lists/` without shifting button width; verify with `npx vitest run components/auth/auth.test.tsx components/account/account.test.tsx components/lists/lists.test.tsx`
- [x] 3.3 Apply non-jarring pending dimming (`opacity-60`, `transition-opacity`) during `useTransition` in `components/browse/FilterBar.tsx`; verify with `npx vitest run components/browse/browse.test.tsx`

## 4. Verification, Accessibility & Performance Budgets

- [ ] 4.1 Add Playwright E2E assertions in `e2e/ui/` covering navigation progress bar visibility on delayed navigation, search in-flight spinner, auth pending state, reduced-motion static rendering, and axe accessibility checks (both themes, 360 px and 1280 px)
- [ ] 4.2 Run `npm run lint`, `npm run format:check`, `npm run typecheck`, `npm run test:coverage` (>= 80% TS coverage), `npm run build`, and `npm run perf:bundle` (home first-load JS <= 200 KB gzipped); confirm all pass and Lighthouse CI budgets stay green in CI

## Workflow follow-up

- Archive `add-lightweight-loaders` after review and CI pass.
- Verify the archived specs match `openspec/specs/release-browsing-ui/spec.md`.
