# Tasks

## 1. Theme model and pre-paint script

- [x] 1.1 In `lib/theme.ts`, split choice from resolved theme. Add `ThemeChoice = 'light' | 'dark' | 'system'`, `readChoice()`, `readResolved()`, `setChoice()` and `subscribeTheme()`. `setChoice('system')` removes the saved value; storage errors fall back to System and still apply the theme for this page view. Verify with Vitest unit tests for each choice, a throwing `localStorage`, and subscriber notification
- [x] 1.2 Update `THEME_INIT_SCRIPT` so saved `light` or `dark` wins, and anything else follows `matchMedia('(prefers-color-scheme: light)')`. Verify with Vitest that executes the script against saved `light`, `dark`, missing, unknown and throwing storage, crossed with both device appearances (10 cases), plus a fast-check property that any stored string other than `light` or `dark` resolves to the device appearance
- [x] 1.3 Track the device appearance live: one `MediaQueryList` change listener that re-resolves the root class only while the choice is System. Verify with Vitest using a mocked `matchMedia`: a change updates the class under System and is ignored under a saved Light or Dark

## 2. Header theme menu

- [x] 2.1 Add `components/ui/dropdown-menu.tsx`, a shadcn-style wrapper over `DropdownMenu` from the installed `radix-ui`, with no new dependency. Verify with a Vitest render test in `components/ui/ui.test.tsx` and that `npm run typecheck` passes
- [x] 2.2 Replace `ThemeToggle` with `ThemeMenu` in `components/layout/`. The trigger is labelled "Theme" and its icon reflects the current choice. Inside, a radio group offers Light, Dark and System, marks the current choice, and works from the keyboard. Wire it into `app/layout.tsx`. Verify with Vitest in `components/layout/layout.test.tsx`: renders three `menuitemradio` items, marks the current choice with `aria-checked`, and selecting an item calls `setChoice`
- [x] 2.3 Update the Playwright specs that used the old toggle (`e2e/ui/layout.spec.ts`, `e2e/ui/audits.spec.ts`, `e2e/ui/a11y.spec.ts`) to drive the menu. Add a System leg to the a11y matrix using `page.emulateMedia({ colorScheme })`. Verify by running these specs against a production build
- [x] 2.4 Add Playwright tests for the new behaviour against a production build:
  - a first visit with `colorScheme: 'light'` paints light before app JavaScript runs, and the menu marks System;
  - a saved dark choice overrides a light device;
  - under System, switching `emulateMedia` from light to dark changes the theme without a reload;
  - picking System clears `localStorage.theme`;
  - keyboard only: open the menu, arrow to Light, press Enter, and the theme becomes light

## 3. Specs, docs and CI

- [ ] 3.1 Run `npm run -s perf:bundle` and `npm run -s perf:lighthouse`. Verify that first-load JS stays within budget and that the Lighthouse budgets pass with no budget changed
- [ ] 3.2 Confirm the full CI pipeline is green for this change, on the pull request checks page: lint, unit, perf, e2e and security pass, and TypeScript and Go coverage are both at least 80%

## Workflow follow-up

- Archive `add-system-theme` after its PR merges; the archive syncs the modified Theme requirement into `openspec/specs/release-browsing-ui/spec.md`.
