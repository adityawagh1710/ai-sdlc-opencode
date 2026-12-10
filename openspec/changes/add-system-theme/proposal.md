# Proposal

## Why

The UI offers only dark and light themes, defaults to dark, and switches with a single toggle. People who keep their device on a light or automatic appearance get a dark page until they find the toggle, and the toggle can't follow the device setting as it changes through the day. A "System" option that tracks the operating system's appearance is the usual expectation for a modern site.

## What Changes

- Add a third theme choice, **System**, that follows the device's light or dark appearance and updates live when that appearance changes, without a reload.
- **BREAKING (default behavior):** a visitor with no saved choice now gets System instead of dark. Visitors who already saved light or dark keep their choice.
- Replace the header's two-state theme toggle with a menu offering Light, Dark and System, with the current choice marked.
- The correct theme still applies before first paint for every choice, including System, so there is no flash of the wrong theme.
- Choosing System clears the saved preference; choosing Light or Dark saves it as today. Client storage still holds only the theme.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-browsing-ui`: the Theme requirement changes. The default becomes System, a System choice follows and tracks the device appearance, and the header control becomes a three-option menu.

## Impact

- **Code:** `lib/theme.ts` (theme model and the inline pre-paint script), `components/layout/ThemeToggle.tsx` (replaced by a menu), `components/ui/` (a dropdown menu primitive from the already-installed `radix-ui` package), `app/layout.tsx`.
- **Tests:** `components/layout/layout.test.tsx`, and the Playwright specs that drive the old toggle by name: `e2e/ui/layout.spec.ts`, `e2e/ui/audits.spec.ts` and `e2e/ui/a11y.spec.ts`.
- **Dependencies:** none new. `radix-ui` 1.8.4 already ships the dropdown menu.
- **Security:** the inline theme script keeps its per-request CSP nonce; no new storage keys, cookies or network requests.
- **Depends on:** `add-tracker-web-ui` (archived), which introduced the theme and the pre-paint script.
- **External accounts or manual steps:** none.
