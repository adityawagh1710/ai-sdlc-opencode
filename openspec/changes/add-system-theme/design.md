# Design

## Context

- `lib/theme.ts` models the theme as `'dark' | 'light'`. The root `<html>` is server-rendered with `class="dark"`. An inline script in `<head>` swaps it to `light` before first paint when `localStorage.theme === 'light'`. The script carries the per-request CSP nonce, because `script-src` allows only `'self'`, the nonce and `'strict-dynamic'`.
- `globals.css` defines the palettes on `:root` (dark) and `.light`. Tailwind's `dark:` variant keys off the `.dark` class.
- `ThemeToggle` reads the resolved class through `useSyncExternalStore` and flips between the two themes.
- This is front-end only. No Go code or `internal/` package is involved: all theme logic stays in `lib/theme.ts`, and the menu lives in `components/layout/`.

See proposal.md for motivation; the requirements are in `specs/release-browsing-ui/spec.md`.

## Goals / Non-Goals

**Goals:**
- Separate the user's *choice* (`light | dark | system`) from the *resolved* theme (`light | dark`) that the root class carries.
- Keep the no-flash guarantee for all three choices, using the existing nonce'd inline script.

**Non-Goals:**
- Syncing the theme to the account or across devices. Storage stays local, and the server never learns the choice.
- Per-page or high-contrast themes, or changing either palette.
- Theming without JavaScript. With scripts disabled the page stays dark, as it does today.

## Decisions

### D1. Default to System (deviation from the source spec)
The source spec and the current `release-browsing-ui` Theme requirement say "default to the dark theme". The user decided on 2026-12-10 that a visitor with no saved choice follows the device instead. Saved `light` or `dark` values keep working unchanged, so existing users see no difference.

### D2. "System" is the absence of a saved value
Choosing System removes `localStorage.theme` instead of storing `"system"`.
- With nothing saved, the default and the System choice behave identically.
- The pre-paint script only has to recognise `light` and `dark`; anything else, including an unknown value, means System.
- Client storage stays limited to the theme, as `web-security-policy` requires.

Alternative considered: store `"system"` explicitly. That adds a third value for the script and tests to handle, and gains nothing.

### D3. Resolve in the pre-paint script with `matchMedia`
The inline script resolves the theme in this order:
1. saved `light` or `dark`;
2. otherwise `matchMedia('(prefers-color-scheme: light)').matches`.

It then sets the root class, wrapped in `try/catch` as today. The server keeps rendering `class="dark"`, so a server-side fallback is unchanged.

Alternative considered: CSS-only `@media (prefers-color-scheme)` palettes. Rejected because Tailwind's `dark:` variant and the stored overrides both need a class on `<html>`, and two sources of truth would drift.

### D4. Live tracking only while System is chosen
`lib/theme.ts` holds one `MediaQueryList` listener. It re-resolves the root class when the device appearance changes and the choice is System, and it notifies subscribers. A saved Light or Dark choice ignores device changes.

### D5. Choice store for React
`lib/theme.ts` exposes:
- `readChoice()`, from storage, falling back to `system` when storage throws;
- `readResolved()`, from the root class;
- `setChoice(choice)`, which persists or clears the saved value, resolves the theme, updates the class and notifies subscribers;
- `subscribeTheme()`.

Components use `useSyncExternalStore`, as `ThemeToggle` does today. The server snapshot is `system`, so the menu renders without a hydration mismatch.

### D6. Header menu built on the existing Radix package
Add a `components/ui/dropdown-menu.tsx` shadcn-style wrapper over `DropdownMenu` from the already-installed `radix-ui` 1.8.4.
- `ThemeMenu` replaces `ThemeToggle`. It has a trigger button labelled "Theme", whose icon shows the resolved theme (Sun, Moon, or Monitor for System).
- Inside is a `DropdownMenuRadioGroup` with Light, Dark and System. Radix provides `menuitemradio`, `aria-checked`, arrow-key navigation, Enter and Escape, and focus return.

Alternative considered: a Popover with a hand-built radio group. It duplicates keyboard behaviour that Radix already gets right. A cycle button or segmented control was rejected on 2026-12-10: a cycle button is less discoverable, and a segmented control is too wide for the 360 px header.

## Risks / Trade-offs

- **[Risk]** The inline script grows, and it runs before paint on every page. → It stays a few hundred bytes. A unit test executes it against saved `light`, `dark`, missing, unknown and throwing storage, for both device appearances.
- **[Risk]** Changing the default changes the first paint for new visitors on light devices, which can shift Lighthouse runs. → The palettes are unchanged and both are already covered by the a11y and Lighthouse checks. Lighthouse runs emulate the default dark appearance, so the measured pages don't change.
- **[Risk]** Renaming the control breaks the Playwright specs that click "Switch to light theme". → Those specs are updated in the same task group as the menu.
- **[Trade-off]** A visitor whose storage is blocked can't keep Light or Dark across reloads. They fall back to System, which is closer to what they likely want than the old dark fallback.

## Migration Plan

- No data migration: existing `localStorage.theme` values of `light` and `dark` are read as before.
- Rollback is reverting the change. Saved values stay valid for the old toggle, and visitors with nothing saved go back to dark.
