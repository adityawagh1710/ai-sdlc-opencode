# Tasks

Each task is test-first: write the test, confirm it fails on the current code, implement, confirm it passes. Run app commands from `ott-upcomings/`. Production builds compile Go routes offline, so run `go mod download` once with Go 1.27.5 on `PATH` before any local `npm run build` or Playwright run.

## 1. Rotation state and progress segments (D1 to D4, D6)

- [x] 1.1 In `components/catalog/HeroCarousel.tsx`, expose `data-rotation` (`running`, `paused`, `stopped`) and `data-cycle` (`a`/`b`, flipped each time rotation goes from paused or stopped to running) on the carousel root, and `data-segment` (`done`, `current`, `next`) on each slide button's bar, with a fill child element. Keep each button's size, label and `aria-current`. Vitest tests with fake timers in `HeroCarousel.test.tsx`:
  - `running` at start, `paused` while hovered, focused or hidden, `stopped` after a control or under reduced motion;
  - `data-cycle` flips on resume after a hover and does not flip on a slide change;
  - on slide 2 of 3 the segments read `done`, `current`, `next`, and after wrapping to slide 1 they read `current`, `next`, `next`.

  Add a fast-check property: for any slide count from 2 to 5 and any active index, exactly one segment is `current`, all before it are `done` and all after it are `next`. Verify with `npm run test -- components/catalog/HeroCarousel.test.tsx`.
- [x] 1.2 In `app/globals.css`, draw the segments: a muted track; `done` full; `current` filling with `transform: scaleX(0 -> 1)` over 2 s under `running` (keyframes `hero-fill-a`/`hero-fill-b` chosen by `data-cycle`), frozen under `paused`, full under `stopped`; `animation: none` under `prefers-reduced-motion: reduce`. Measure the filled and empty colours against the hero panel in both themes (at least 3:1) and note the ratios for the PR. Playwright in `e2e/ui/home-carousel.spec.ts`:
  - while rotating, the current segment's fill has a running `scaleX` animation, and its play state is `paused` while the pointer is over the carousel;
  - after the next button is pressed, no segment fill is animating and the current one is full;
  - under reduced motion, no segment fill has an animation.

  Verify with `npx playwright test e2e/ui/home-carousel.spec.ts` against the production build.

## 2. Backdrop zoom (D5, D6)

- [x] 2.1 Add an optional `zoom` prop to `components/catalog/HeroBackdrop.tsx` (off by default) that sets `data-hero-zoom` on the image, and pass it from `components/catalog/Hero.tsx` for carousel slides only. Vitest tests: `HeroBackdrop` without `zoom` has no `data-hero-zoom`; a multi-title `Hero` sets it on every slide's backdrop; a single-title `Hero` does not. Verify with `npm run test -- components/catalog`.
- [x] 2.2 In `app/globals.css`, animate `[data-hero-zoom]` inside the non-inert slide with `scale(1 -> 1.05)` over 2 s (`hero-zoom-a`/`hero-zoom-b` chosen by `data-cycle`), only under `running` or `paused` (paused freezes it), never under `stopped`, and `animation: none` under reduced motion. Playwright tests:
  - while rotating, only the current slide's backdrop has a running zoom animation;
  - the title page's backdrop has no animation (add to `e2e/ui/home-carousel.spec.ts`, or to the detail spec if that fits better);
  - under reduced motion, no backdrop has an animation;
  - the existing "changing slides never moves the hero or the rows below it" test still passes.

  Verify with `npx playwright test e2e/ui/home-carousel.spec.ts` against the production build.

## 3. Verification

- [x] 3.1 Run `npm run build` and `npm run perf:bundle` (home first-load JS at most 200 KB gzipped; record the size in the PR), plus `npm run lint`, `npm run format:check`, `npm run typecheck` and `npm run test:coverage` (80% holds). Confirm the full CI pipeline is green, including the Lighthouse budgets on `/` and the carousel axe checks in both themes.

## Workflow follow-up

- Archive the change after review, which syncs its two requirements into `openspec/specs/release-browsing-ui/spec.md`.
