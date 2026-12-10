## Why

`spec-reconcile` wrote eight behaviours into the specs that match the code but that no test pins. Without a test, any of them can regress without CI noticing, and the specs would go stale again.

## What Changes

Tests only. No code, spec or doc behaviour changes.
- **Calendar:** the "Sometime this month" link carries only the calendar's platform, genre, language and type filters (Vitest).
- **Detail page:** a title with no backdrop renders no hero image, and its poster loads with high priority (Vitest).
- **Save-to-list picker:** its code loads on the first hover or focus of the button, and not before (Vitest).
- **API:** endpoints outside the catalog ignore unknown query parameters (Go).
- **API:** one user using up the per-user write limit does not limit another user (Go).
- **Reminders:** a suppressed reminder stays unsent after the user turns reminder emails back on, and the next due reminder is sent (Go).
- **Privacy page:** it states that backups are kept for at most 7 days (Playwright).
- **Container:** `/tmp` is a writable in-memory filesystem, so its files don't persist (CI runtime check).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. Every behaviour is already specified, by `spec-reconcile` or earlier changes. This change sets `skip_specs: true`.

## Impact

- Adds or extends tests in `components/calendar`, `components/catalog`, `components/watchlist`, `internal/api`, `internal/reminders`, `e2e/ui/account.spec.ts` and `scripts/check-runtime.sh`.
- Depends on `spec-reconcile` (#37, #38), which specified these behaviours. Both are merged.
- Needs no external account, API key or manual step.
