# Proposal

## Why

The watchlist, reminders and calendar highlights need to know who the user is. Passwordless email codes avoid storing, leaking or resetting passwords, and they prove every account belongs to a reachable address. Accounts hold personal data (email addresses), so abuse limits, session handling and privacy rights must be built in from the start.

## What Changes

- **Sign up:** email, optional display name and consent to the privacy notice create a *pending* account and send a code. Signing up with an existing email silently sends a sign-in code instead.
- **Sign in:** email only. A 6-digit code is emailed and typed into the same tab, and a session starts. An account becomes *active* on its first verified code. Unverified accounts are deleted after 7 days.
- **Codes:**
  - generated with a CSPRNG and stored as a versioned HMAC-SHA256 under `AUTH_SECRET`;
  - valid for 10 minutes, single use, and replaced by any newer code;
  - 5 wrong tries per code, compared in constant time.
- **Abuse limits:**
  - 5 code emails per hour per address and per IP;
  - **10 per day per address**, and **20 failed verifications per address per day**;
  - a 30 s resend cooldown;
  - identical responses and timing whether or not the email exists.
- **Sessions:**
  - a 256-bit random token in a `__Host-` cookie (`HttpOnly`, `Secure`, `SameSite=Lax`), stored hashed;
  - a new token on every sign-in, with a 30-day absolute and 7-day idle limit;
  - users can list their sessions, revoke one, sign out, or sign out everywhere.
- **CSRF protection:** `SameSite=Lax`, an `Origin` check on every state-changing request, and JSON content type only.
- **Email delivery:**
  - an outbox table with a sending worker;
  - SMTP to **Mailpit** locally by default, with a real provider optional through `.env`;
  - code emails contain no links.
- **Privacy (aligned with India's DPDP Act):**
  - store only email, display name, consent, watchlist, reminders and sessions, with no IP addresses kept;
  - `/privacy` notice;
  - account data export;
  - account deletion that removes everything;
  - a grievance contact.
- **Hourly maintenance job:** `POST /api/admin/maintenance` with its own `JOBS_TOKEN`. It purges unverified accounts, expired codes and sessions, and old outbox rows.
- **UI:**
  - sign-up and sign-in forms;
  - a code screen with 6 boxes, paste support, auto-advance and a resend timer;
  - the account page (profile, sessions, export, delete);
  - a signed-in header state.
- **Endpoints:**
  - `POST /api/auth/signup`, `/request-code`, `/verify-code`, `/logout`, `/logout-all`;
  - `GET`/`DELETE /api/sessions[/{id}]`;
  - `GET /api/me`, `PATCH /api/me`, `DELETE /api/me`, `GET /api/me/export`;
  - `POST /api/admin/maintenance`.

## Capabilities

### New Capabilities
- `passwordless-auth`: Sign up and sign in with emailed one-time codes, including code rules, abuse limits, non-enumeration, email delivery and the auth screens.
- `user-sessions`: Session cookies, lifetime limits, listing and revocation, sign-out everywhere, and CSRF protection for authenticated requests.
- `account-privacy`: The current-user profile, data export, account deletion, privacy notice and consent, and retention clean-up of personal data.

### Modified Capabilities
- None.

## Impact

- Depends on: `add-releases-catalog-api` (DB, `internal/httpx`, CI) and `add-tracker-web-ui` (design system, layout, `proxy.ts` security headers).
- New code:
  - `internal/auth` (codes, limits, sessions, CSRF), `internal/mail` (outbox, SMTP/HTTP senders, templates), `internal/account`, `internal/maintenance`;
  - Go routes under `app/api/auth/*`, `app/api/sessions/*`, `app/api/me/*`, `app/api/admin/maintenance`;
  - pages `app/(auth)/signin`, `app/(auth)/signup`, `app/account`, `app/privacy`;
  - migration 004 (`004_accounts.sql`).
- New env vars: `APP_URL`, `AUTH_SECRET` (and optional `AUTH_SECRET_PREVIOUS` for rotation), `JOBS_TOKEN`, `EMAIL_FROM`, `SMTP_URL` (default `smtp://localhost:1025`, Mailpit), optional `EMAIL_API_KEY`, and `PRIVACY_CONTACT_EMAIL`.
- Local tooling: Mailpit (one binary or `docker run axllent/mailpit`), documented in `docs/auth.md`. Playwright reads codes through Mailpit's API in e2e tests.
- Needs from the user: nothing for local use. A real email provider with SPF, DKIM and DMARC is needed only before going public.
