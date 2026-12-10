# Proposal

## Why

The main reason to sign in is to follow titles and never miss a release. Users need a server-side watchlist that follows them across devices, and email reminders that stay correct when releases are postponed or only have a month announced. The home page also promises a "New on your platforms" row, which needs to know which platforms the user has.

## What Changes

- **Watchlist (per title):** `GET/PUT/DELETE /api/watchlist`. An entry may name a preferred platform when the title is on several platforms. Toggles in the UI are optimistic.
- **Reminders:**
  - `GET/PUT/DELETE /api/reminders`, set per title with any of: on release day, 1 day before, 1 week before;
  - sent at 09:00 IST on the target day;
  - at most 50 titles with active reminders per user.
- **Approximate dates:** reminders for titles whose date is only a month or TBA wait until an exact date is announced, then the user is told the date is now known.
- **Date changes:** when the daily sync changes a release date, pending reminders are recalculated, and the next email says the date changed. Reminders already sent for the old date are re-armed when a postponed date moves later. A stale release pauses its reminders.
- **Hourly job:** `POST /api/admin/reminders` (`JOBS_TOKEN`) sends every due reminder once. Several reminders due for one user in the same run are combined into one **digest** email, and there is a **daily cap of 5 reminder emails per user**. The job is idempotent, so retries never double-send.
- **Reminder emails:** each lists title, platform, IST date and a detail link, with a one-click unsubscribe link and `List-Unsubscribe`/`List-Unsubscribe-Post` headers (RFC 8058). Unsubscribing withdraws email consent without deleting the account.
- **Platform preferences:** `GET/PUT /api/me/platforms` power the home "New on your platforms" row.
- **UI:**
  - watchlist button on cards, hero and detail;
  - reminder bell with an offset picker on the detail page;
  - home "My watchlist" and "New on your platforms" rows when signed in;
  - account sections for watchlist, reminder settings, platform preferences and email opt-out;
  - an unsubscribe confirmation page.

## Capabilities

### New Capabilities

- `watchlist`: A server-side list of titles a signed-in user follows, with an optional preferred platform, and its UI states.
- `release-reminders`: Scheduling, recalculation and idempotent delivery of email reminders for followed titles, including digests, caps, approximate dates and unsubscribe.
- `platform-preferences`: The user's chosen platforms and the personalised "New on your platforms" home row.

### Modified Capabilities

- None. `account-privacy` is still in flight; its export and deletion already cover the watchlist and reminders by design.

## Impact

- Depends on:
  - `add-passwordless-accounts` (users, sessions, CSRF, outbox, `JOBS_TOKEN`, maintenance job);
  - `add-daily-release-sync` (`release_changes` log);
  - `add-tracker-web-ui` (cards, detail page, home rows).
- New code:
  - `internal/watchlist`, `internal/reminders` (scheduler, digest builder, unsubscribe tokens), `internal/prefs`;
  - routes `app/api/watchlist`, `app/api/reminders`, `app/api/reminders/unsubscribe`, `app/api/me/platforms`, `app/api/admin/reminders`;
  - page `app/unsubscribe/page.tsx`;
  - UI components;
  - migration 005.
- No new env vars: it reuses `JOBS_TOKEN`, `APP_URL` and `AUTH_SECRET` (for signing unsubscribe tokens).
- Needs from the user: nothing locally; emails go to Mailpit.
