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

### D6. Header menu built on the existing Radix package, loaded on first open
Add a `components/ui/dropdown-menu.tsx` shadcn-style wrapper over `DropdownMenu` from the already-installed `radix-ui` 1.8.4.
- `ThemeMenu` replaces `ThemeToggle`. It paints as a plain button labelled "Theme", with `aria-haspopup="menu"` and an icon for the current choice: Sun, Moon, or Monitor for System. It imports no Radix code.
- The first click, Enter, Space or ArrowDown loads `ThemeMenuPopup` with a dynamic `import()` and opens it. Hover and focus start the download early. The popup has a `DropdownMenuRadioGroup` with Light, Dark and System. Radix provides `menuitemradio`, `aria-checked`, arrow-key navigation, Enter and Escape, and focus return. On open, focus moves to the checked item.
- **Why lazy:** loading the Radix menu up front added about 32 KB gzipped of first-load JS to every page, taking `/` from 160.7 KB to 192.8 KB against a 200 KB budget. That also pushed the Lighthouse runs over their limits.
- **Non-modal** (`modal={false}`): a modal Radix menu locks page scroll by injecting an inline `<style>`, which the nonce-only `style-src-elem` CSP blocks. A small header menu doesn't need a scroll lock.

Alternative considered: a Popover with a hand-built radio group. It duplicates keyboard behaviour that Radix already gets right. A cycle button or segmented control was rejected on 2026-12-10: a cycle button is less discoverable, and a segmented control is too wide for the 360 px header.

## Risks / Trade-offs

- **[Risk]** The inline script grows, and it runs before paint on every page. → It stays a few hundred bytes. A unit test executes it against saved `light`, `dark`, missing, unknown and throwing storage, for both device appearances.
- **[Risk]** Changing the default changes the first paint for new visitors on light devices. Headless Chrome, and so Lighthouse and Playwright, report a light device by default, so with System as the default those runs now measure the light theme. → Both palettes already pass the a11y and contrast checks, and the Playwright theme tests pin `colorScheme` wherever the device matters.
- **[Risk]** Renaming the control breaks the Playwright specs that click "Switch to light theme". → Those specs are updated in the same task group as the menu.
- **[Trade-off]** A visitor whose storage is blocked can't keep Light or Dark across reloads. They fall back to System, which is closer to what they likely want than the old dark fallback.

## Migration Plan

- No data migration: existing `localStorage.theme` values of `light` and `dark` are read as before.
- Rollback is reverting the change. Saved values stay valid for the old toggle, and visitors with nothing saved go back to dark.
