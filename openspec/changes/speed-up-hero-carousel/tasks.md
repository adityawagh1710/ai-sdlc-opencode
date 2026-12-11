# Tasks

Each task is test-first: change the test, confirm it fails on the current code, change the code, confirm it passes. Run app commands from `ott-upcomings/`.

## 1. Two-second auto-advance

- [x] 1.1 Update the Vitest tests in `components/catalog/HeroCarousel.test.tsx` so the auto-advance test is named and asserted for 2 seconds: no change at 1999 ms, the second slide at 2000 ms, and wrapping to the first slide. Add an assertion that `ADVANCE_MS` is 2000. Confirm the tests fail, then set `ADVANCE_MS = 2000` and update the "7 s rotation" comment in `components/catalog/HeroCarousel.tsx`. Verify with `npm run test -- components/catalog/HeroCarousel.test.tsx`.
- [x] 1.2 Update `e2e/ui/home-carousel.spec.ts` to advance the Playwright clock by 2 seconds and rename the test to "auto-advances every 2 seconds". Verify with `npx playwright test e2e/ui/home-carousel.spec.ts` against the production build.

## 2. Verification

- [x] 2.1 Run `npm run lint`, `npm run format:check`, `npm run typecheck` and `npm run test:coverage` (80% coverage holds), and confirm the full CI pipeline is green on the pull request.

## Workflow follow-up

- Archive the change after review, which syncs the delta into `openspec/specs/release-browsing-ui/spec.md`.
