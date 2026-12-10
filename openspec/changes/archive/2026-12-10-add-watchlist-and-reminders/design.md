# Design

## Context

Earlier changes provide these pieces:

- **Accounts:** users, sessions, `RequireUser`, the CSRF guard, the `email_outbox` and its worker, `JOBS_TOKEN`, and the maintenance job.
- **Daily sync:** a `release_changes` row is written by a trigger on every date or precision change.
- **Catalog:** titles hold one or more releases with `date_precision`.
- **Web UI:** cached catalog pages and Suspense-streamed regions.

Production runs Go routes in one process, but `next dev` runs one process per route. Any job exclusivity therefore lives in SQLite.

Requirements are in `specs/watchlist`, `specs/release-reminders` and `specs/platform-preferences`.

## Goals / Non-Goals

**Goals:**

- Reminders that are correct under postponements, imprecise dates, retries and crashes.
- An hourly job that costs a few indexed queries when nothing is due.
- Signed-in catalog pages that are as fast as signed-out ones.

**Non-Goals:**

- Push notifications (later).
- Per-user time zones: everything is shown in IST, per the source spec.
- Reminders per platform. A title-level reminder targets the preferred or earliest platform.

## Decisions

1. **Packages and routes.**
   - `internal/watchlist`, `internal/prefs` and `internal/reminders` (schedule, recompute, run, digest, tokens).
   - `app/api/watchlist/route.go` (GET/PUT/DELETE), `app/api/reminders/route.go` (GET/PUT/DELETE), `app/api/reminders/unsubscribe/route.go` (POST), `app/api/me/platforms/route.go` (GET/PUT) and `app/api/admin/reminders/route.go` (POST).

2. **Schema (migration 005).**
   - `watchlist(user_id, title_id, preferred_platform NULL, added_at, PRIMARY KEY(user_id, title_id))`, with cascades to users and titles.
   - `reminders(id, user_id, title_id, lead CHECK(release_day|1d|1w), target_release_id NULL, target_at NULL, due_at NULL, state CHECK(waiting|scheduled|paused|sent|skipped|suppressed), sent_for_target_at NULL, note NULL CHECK(date_changed|date_announced), note_old_at NULL, UNIQUE(user_id, title_id, lead))`, indexed on `(state, due_at)`. The column is `lead` because `OFFSET` is an SQL keyword; the API still calls it `offsets`.
   - `reminder_sends(reminder_id, target_at, sent_at, PRIMARY KEY(reminder_id, target_at))`, which is the idempotency ledger.
   - `user_platforms(user_id, platform, PRIMARY KEY(user_id, platform))`.
   - `users.reminder_emails_enabled INTEGER DEFAULT 1`.
   - `job_lock(name PRIMARY KEY, holder, expires_at)`, shared with future jobs.

3. **Target computation (pure function).** `target(title releases, preferred) -> (release_id, target_at) | none`.
   - It picks the earliest upcoming, non-stale, `day`-precision release, from the preferred platform when one is set, otherwise from any platform.
   - `due_at = date(target_at in IST) - offset days`, at 09:00 IST, converted to UTC.
   - A due time already in the past when a reminder is set gives the state `skipped`.
   - No target gives the state `waiting` (month or TBA dates) or `paused` (all releases stale).

   Being pure, the function is fully covered by property tests.

4. **Recompute on change.**
   - At the start of each hourly run, the job reads unprocessed `release_changes` rows, and also titles whose release status flipped since the last run, tracked through `releases.updated_at > last_run_at`.
   - For every reminder on an affected title, it recomputes the target. If `target_at` changed:
     - it sets `note`: `date_changed` (keeping the old date) or `date_announced` (when the previous state was `waiting`);
     - a `sent` reminder whose new target is later than `sent_for_target_at` returns to `scheduled`.
   - Processed `release_changes` rows are then marked as handled.

   Doing this in the job, rather than in the sync, keeps the sync free of user data and keeps all reminder logic in one package.

5. **Idempotent sending: claim, then send.**
   - The job takes `job_lock('reminders')` with a 10-minute expiry. If another run holds it, the call returns `409`.
   - It selects due reminders with `state='scheduled' AND due_at <= now`, joined to users with `reminder_emails_enabled`. Opted-out users' reminders are set to `suppressed`.
   - It groups them per user. In one transaction per user it:
     1. inserts `reminder_sends` rows with `INSERT OR IGNORE` (the primary key prevents double-sends);
     2. inserts one digest `email_outbox` row;
     3. sets those reminders to `sent` with `sent_for_target_at = target_at`.
   - The outbox worker delivers after commit.
   - A crash before commit sends nothing. A crash after commit is retried by the outbox, not by re-selecting reminders. So the same reminder can never produce two emails.

6. **Daily cap and digests.**
   - Before building a digest, the job counts that user's reminder outbox rows since 00:00 IST. At 5 or more, it leaves the reminders `scheduled` and sets `due_at` to the next day's 00:05 IST, so they join the first digest of the next day.
   - The digest template lists titles sorted by date, with any change or announced note.

7. **Unsubscribe tokens.**
   - `token = base64url(user_id || issued_day || HMAC-SHA256(AUTH_SECRET, "unsub|" + user_id + "|" + issued_day)[:16])`, with no email inside.
   - Tokens are verified with `hmac.Equal`. They don't expire, as one-click unsubscribe links must keep working.
   - The `POST /api/reminders/unsubscribe` body is the form-encoded `List-Unsubscribe=One-Click` from mail clients, or JSON from the confirmation page. It is exempt from Origin and session checks because the signed token is the credential. It is idempotent and rate-limited per IP.
   - `app/unsubscribe/page.tsx` reads `?t=` and shows a confirm button. A GET never changes state, which protects against link scanners.

8. **Email headers.** `List-Unsubscribe: <${APP_URL}/api/reminders/unsubscribe?t=...>` and `List-Unsubscribe-Post: List-Unsubscribe=One-Click` are set through `internal/mail` extra headers. Detail links use `${APP_URL}/title/<id>`.

9. **Fast signed-in pages.**
   - Catalog content keeps using the cached `'use cache'` reads from the web UI change.
   - A `<WatchlistProvider>` sits in a separate `<Suspense>` boundary. It is a server component that calls `GET /api/watchlist?ids_only=1`, forwarding the cookie with no cache, and passes a `Set<title_id>` to a small client context.
   - Cards read that context to show the filled state, so the user lookup is one indexed query that streams in parallel.
   - Toggles use React 19 `useOptimistic` plus a `fetch` to the API, with a rollback toast on error.
   - Home rows "My watchlist" and "New on your platforms" are separate per-user Suspense regions with no cache.

10. **Limits.**
    - The watchlist cap of 500 and reminder cap of 50 titles are checked in the same transaction as the insert.
    - The per-user API rate limit is 60 writes per minute, through the `httpx` limiter keyed by user id.

11. **Scheduling.**
    - The hourly scheduler (Docker change, or a crontab line in `docs/reminders.md`) calls `POST /api/admin/reminders`, then `POST /api/admin/maintenance`.
    - Because sending is due-based, a scheduler that misses hours, for example while the laptop sleeps, simply sends overdue reminders on the next run. Any reminder more than 24 hours late is marked `skipped`, so stale reminders are never sent days afterwards.

12. **Testing.**
    - **Unit tests:** cover every scenario in the three specs, using a fake clock and the fake mail sender.
    - **rapid properties:**
      - `target()` always returns a `day`-precision, non-stale release from the preferred platform when one exists;
      - `due_at` is always 09:00 IST and `offset` days before the IST date;
      - over any random sequence of date changes, job runs and crashes (simulated by aborting the transaction), each (reminder, target) is emailed at most once and every due, non-suppressed reminder is eventually emailed;
      - the daily cap is never exceeded on any IST day;
      - unsubscribe tokens never verify after any single-byte change.
    - **Playwright** (with Mailpit):
      - add and remove on the watchlist, the optimistic rollback (forced 500), and the signed-out redirect-back;
      - setting reminders;
      - driving the job through the admin endpoint, with a test-only clock offset header honoured only when `NODE_ENV=test`, to check emails, digest and headers;
      - a postponement through a fake sync, followed by the "Date changed" email;
      - one-click unsubscribe POST and the confirmation page;
      - platform preferences and the home row;
      - axe on the new UI.

## Risks / Trade-offs

- [Everything is in IST, which is wrong for users abroad] → This follows the source spec. Times are stored in UTC, so per-user time zones can be added later without migrating data.
- [A test clock override could be abused] → It is honoured only when `NODE_ENV=test`, and is ignored and logged otherwise. A unit test asserts it is ignored in production mode.
- [Re-arming sent reminders after a postponement could feel noisy] → Only when the date moves _later_, with a clear "date changed" note, and the daily cap still applies.
- [Unsubscribe tokens never expire] → They only allow opting out (a harmless action), carry no email, and are HMAC-protected.
- [Digest grouping delays a reminder by up to one hour] → Accepted, given 09:00 IST targets and hourly runs.

## Migration Plan

Migration 005 is additive. Rollback means disabling the reminders job; the watchlist data stays. Existing users default to `reminder_emails_enabled = 1`, since they consented at sign-up.

## Open Questions

- None.
