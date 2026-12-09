# Design

## Context

Earlier changes provide:
- the SQLite writer, `internal/httpx` (envelope, limits, client IP, rate limiter) and the CI gates (`add-releases-catalog-api`);
- the layout, design system and `proxy.ts` headers (`add-tracker-web-ui`).

The app runs locally on `http://localhost:3000`, where Chrome and Firefox treat localhost as a secure context, so `Secure` and `__Host-` cookies work. Go routes share one process under `next start` but run one per route under `next dev`, so anything that must hold across routes lives in SQLite, not in memory. Requirements are in `specs/passwordless-auth`, `specs/user-sessions` and `specs/account-privacy`.

## Goals / Non-Goals

**Goals:**
- Auth with no known weak spot at local scale, provable by tests.
- No slower than the catalog for signed-in page loads: one indexed session lookup per request, and a write at most every 5 minutes.

**Non-Goals:**
- Passkeys, Google sign-in and 2FA (later; this design does not block them).
- Email change flow (delete and re-create covers it for now).
- A production email domain setup (needed only before going public).

## Decisions

1. **Packages.**
   - `internal/auth`: email normalisation, code issue/verify, limits, sessions, CSRF guard and the `RequireUser(r)` helper.
   - `internal/mail`: the outbox, senders and `html/template` + `text/template` templates.
   - `internal/account`: profile, export and deletion.
   - `internal/maintenance`: retention clean-up.
   - Routes are thin: `app/api/auth/{signup,request-code,verify-code,logout,logout-all}/route.go`, `app/api/sessions/route.go`, `app/api/sessions/[id]/route.go`, `app/api/me/route.go`, `app/api/me/export/route.go`, `app/api/admin/maintenance/route.go`.

2. **Schema (migration 004, `004_accounts.sql`; 003 is the curated reference migration).**
   - `users(id, email UNIQUE, display_name, status CHECK(pending|active), consent_at, notice_version, created_at)`;
   - `login_codes(email PRIMARY KEY, code_hmac, key_id, expires_at, attempts, used_at, created_at)`. One row per email means a new code replaces the old one by upsert;
   - `auth_events(email_hash, kind CHECK(code_sent|verify_failed), at)`, indexed on `(email_hash, kind, at)` and used for the hourly, daily and failure caps across processes;
   - `ip_events(ip_hash, kind, at)`, with IP hashes salted by a daily-rotating key derived from `AUTH_SECRET`, so raw IPs are never stored;
   - `sessions(id, user_id REFERENCES users ON DELETE CASCADE, token_hash UNIQUE, created_at, last_seen_at, expires_at, device_label)`;
   - `email_outbox(id, to_email, kind, subject, body_text, body_html, attempts, next_attempt_at, status, created_at, user_id NULL REFERENCES users ON DELETE CASCADE)`.

   `email_hash` is `HMAC(AUTH_SECRET, email)`, so rate-limit rows don't expose emails.

3. **Codes.**
   - Generated with `crypto/rand` as a uniform integer below 10^6, zero-padded.
   - `code_hmac = HMAC-SHA256(key[key_id], "login|" + email + "|" + code)`.
   - `AUTH_SECRET` is required (at least 32 bytes) and is `key_id=1`. `AUTH_SECRET_PREVIOUS`, if set, is accepted for verification only, which allows rotation without logging anyone out mid-flow.
   - Comparison uses `hmac.Equal`.
   - An attempt increments `attempts` in the same `BEGIN IMMEDIATE` transaction as the check, so parallel guesses can't exceed 5.

4. **Non-enumeration.**
   - `request-code` and `signup` always do the same work: normalise, check limits, write an `auth_events` row and return `202`.
   - For an existing account, a code row and an outbox row are written too. For an unknown email, a dummy HMAC is computed and a no-op write is made in the same transaction, to equalise timing.
   - The email is sent by an asynchronous outbox worker, so SMTP latency never shows in the response.
   - Limit checks run before branching on existence, and `429` is returned the same way for both.
   - A Playwright test compares response-time medians.

5. **Limits.** All counted from `auth_events`/`ip_events` within one transaction:
   - per-email: 1 per 30 s, 5 per hour, 10 per day;
   - per-IP: 5 per hour;
   - per-email `verify_failed`: 20 per 24 h.

   The in-memory `httpx` limiter also guards each route (30/min/IP) as a cheap first filter.

6. **Sessions.**
   - Token: 32 bytes from `crypto/rand`, base64url-encoded. The cookie is `__Host-ott_session`, and the DB stores `sha256(token)`.
   - Lookup: one indexed query on `token_hash`, checking `expires_at > now AND last_seen_at > now - 7d`.
   - `last_seen_at` is updated only when it is more than 5 minutes old, which keeps writes off the hot path.
   - The device label is parsed from `User-Agent` into "Firefox on Linux" style text. The raw UA isn't stored.
   - Sign-in deletes any session matching the incoming cookie before creating the new one.

7. **CSRF guard.** The `internal/auth.Mutating(r)` middleware compares `Origin` to `APP_URL`'s origin and checks `Content-Type: application/json` on bodies. Admin routes use bearer auth and skip the Origin check. Next.js page navigations never call mutating Go routes through forms; all calls are `fetch` with JSON.

8. **Using auth from Next.js pages.**
   - Server components on `/account` call `GET /api/me` and `/api/sessions` over loopback, forwarding the incoming `Cookie` header, with no caching.
   - Signed-out visitors are redirected to `/signin` in the page component.
   - The header's signed-in state is a small server component in a `<Suspense>` boundary, so catalog pages keep their cached data path.
   - On sign-out, the client calls the API, then `router.refresh()` and `router.replace('/')`. With no client data cache, nothing user-specific remains, which satisfies the source spec's "query cache cleared on sign-out".

9. **Email delivery.**
   - The `internal/mail.Sender` interface has two implementations: `SMTPSender` (default `SMTP_URL=smtp://localhost:1025`, Mailpit) and an optional HTTPS API sender for a real provider, used when `EMAIL_API_KEY` is set and restricted to that provider's host through `internal/outbound`.
   - After commit, the outbox worker is started for the new rows, and the hourly maintenance job retries due rows: 5 attempts, with backoff of 1, 5, 15 and 30 minutes.
   - Templates escape everything. Subjects are fixed strings ("Your OTT Tracker sign-in code"); the code is not in the subject, to avoid lock-screen previews.

10. **Account deletion and export.** Deletion is one transaction:
    - delete from `users`, which cascades to sessions, watchlist, reminders and outbox rows linked by `user_id`;
    - delete `login_codes` by email, `auth_events` by email hash, and outbox rows by `to_email`.

    The export assembles JSON from the same tables, with no token hashes. A test asserts that no table references the user or email afterwards.

11. **Maintenance job.** `POST /api/admin/maintenance` uses its own `JOBS_TOKEN` (at least 32 chars, constant-time compare, disabled when unset), separate from `SYNC_TOKEN`. It performs the clean-ups from `specs/account-privacy`, plus outbox retries, in bounded batches of 500 per table per run. The reminders change reuses the same token for `/api/admin/reminders`.

12. **UI.**
    - `app/(auth)/signin/page.tsx` and `signup/page.tsx` are client islands with React 19 `useActionState`. The flow state (email, step) lives in component state, never in the URL.
    - The `OtpInput` component handles paste, auto-advance and backspace navigation, with an ARIA group label.
    - The resend timer starts at 30 s.
    - `app/account/page.tsx` contains the profile form, sessions list, export link and a delete dialog (shadcn Dialog) that requires typing the email.
    - `app/privacy/page.tsx` holds the static notice. Its version constant lives in `lib/privacy.ts` and is sent with sign-up.

13. **Local email testing.** `docs/auth.md` explains how to run Mailpit (`mailpit` binary or `docker run -p 1025:1025 -p 8025:8025 axllent/mailpit`). Playwright starts Mailpit as a second `webServer` and reads codes from `http://localhost:8025/api/v1/messages`. Go tests use an in-memory `Sender` fake.

14. **Testing.**
    - **Unit tests:** every code, limit and session rule, the CSRF guard, the UA label, export/deletion completeness and maintenance purges.
    - **rapid properties:**
      - normalisation is idempotent, and `normalize(x)` is either valid or rejected without panicking;
      - codes are always 6 digits and roughly uniform (a chi-square bound over 100k samples);
      - an HMAC never verifies with a different email or code;
      - limit counters never allow more than N events in any window, across interleaved requests;
      - concurrent verify attempts never exceed 5.
    - **Playwright:**
      - sign-up, sign-in via Mailpit, paste, resend timer and generic errors;
      - session list/revoke, logout-all, cross-origin POST rejected, cookie attributes;
      - export, deletion and re-sign-up;
      - `/account` redirect, axe on all auth screens, and the URL-clean check.
    - **Log audit:** a test captures logs during the flows and checks that no code, token or unmasked email appears.

## Risks / Trade-offs

- [Safari doesn't treat `http://localhost` as secure for cookies] → Local development is documented for Chrome and Firefox, or `next dev --experimental-https`. The cookie design is unchanged, so nothing changes when the app goes public over HTTPS.
- [The 20-failure daily cap lets an attacker lock a victim out for a day] → This is an accepted trade-off against brute force at personal scale, and requesting a new code doesn't reset it. It can be revisited with passkeys.
- [Timing equalisation is best-effort] → Asynchronous email removes the large signal, and a test bounds the median difference at 50 ms.
- [Mailpit is a local dependency] → It's a single binary or one container, and only e2e tests need it.
- [Hashing IPs with a daily-rotating salt limits per-IP limits to a day] → That's enough for the hourly IP limit, and raw IPs are never stored.

## Migration Plan

Migration 004 is additive. Rollback means removing the auth routes; the catalog is unaffected. Rotating `AUTH_SECRET` works by moving the old value to `AUTH_SECRET_PREVIOUS` for 10 minutes.

## Open Questions

- The final privacy notice wording and grievance contact address, which are content and don't change behaviour.
