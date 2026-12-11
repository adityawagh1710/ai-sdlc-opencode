# Accounts and sign-in

Accounts are passwordless: you enter your email, the app emails a 6-digit code, and you type it into the same tab. Locally, the emails go to **Mailpit**, a mail catcher with a web inbox, so no real email is sent and no email provider account is needed.

## Run Mailpit

Pick one:

```bash
# With Docker (the pinned image the tests use):
npm run mailpit

# Or with the Mailpit binary (https://mailpit.axllent.org/docs/install/):
mailpit --smtp 127.0.0.1:1025 --listen 127.0.0.1:8025
```

- SMTP listens on `127.0.0.1:1025`, which matches the default `SMTP_URL`.
- Open the inbox at <http://127.0.0.1:8025> to read sign-in codes.
- Both bind to loopback only.

`scripts/mailpit.mjs` (behind `npm run mailpit`) uses a `mailpit` binary on `PATH` when there is one, and otherwise runs the pinned Docker image `axllent/mailpit:v1.34.1`.

## Environment

Set these in `.env` (see `.env.example`). Only `AUTH_SECRET` is required.

| Variable                | Default                            | Purpose                                                                                                                                                                                                                                                        |
| ----------------------- | ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `AUTH_SECRET`           | none                               | Keys the code HMACs and the hashes used for rate limits. At least 32 bytes; every auth route answers `503 auth_disabled` without it. Generate with `openssl rand -hex 32`. Must differ from `SYNC_TOKEN` and `JOBS_TOKEN`.                                     |
| `AUTH_SECRET_PREVIOUS`  | empty                              | The previous secret during a rotation. Accepted for verifying codes only.                                                                                                                                                                                      |
| `APP_URL`               | `http://localhost:3000`            | Its origin is the only one allowed to make state-changing API calls (the CSRF check).                                                                                                                                                                          |
| `JOBS_TOKEN`            | empty                              | Bearer token for `POST /api/admin/maintenance` and `POST /api/admin/reminders`. At least 32 characters, or the endpoints are disabled.                                                                                                                         |
| `EMAIL_FROM`            | `OTT Tracker <no-reply@localhost>` | Sender of code emails.                                                                                                                                                                                                                                         |
| `SMTP_URL`              | `smtp://localhost:1025`            | Outgoing mail server. `smtps://user:pass@host:465` for a real server; credentials are only sent over TLS. A non-loopback `smtp://` server must offer STARTTLS; add `?starttls=optional` only for a relay on a private network (Compose does this for Mailpit). |
| `EMAIL_API_KEY`         | empty                              | When set, email goes through the provider's HTTPS API (`api.resend.com`, the only host the sender may reach) instead of SMTP.                                                                                                                                  |
| `PRIVACY_CONTACT_EMAIL` | empty                              | Grievance contact shown on `/privacy`.                                                                                                                                                                                                                         |

The app checks these when an auth route runs. Error messages name the variable, never its value.

## Rotating `AUTH_SECRET`

1. Move the current value to `AUTH_SECRET_PREVIOUS`.
2. Set a new `AUTH_SECRET` and restart.
3. After 10 minutes, when every outstanding code has expired, remove `AUTH_SECRET_PREVIOUS` and restart.

Sessions are not signed with the secret, so rotating it signs nobody out.

## Browsers

Session cookies use the `__Host-` prefix and `Secure`. Chrome and Firefox treat `http://localhost` as a secure context, so sign-in works locally over plain HTTP. Safari does not; use Chrome or Firefox locally, or `next dev --experimental-https`.

## How email is sent

Emails are written to the `email_outbox` table in the same transaction as the code, then sent in the background, so SMTP latency never shows in a response.

- A failed send is retried after 1, 5, 15 and 30 minutes: 5 attempts within an hour, then the row is marked `failed`.
- The hourly maintenance job also retries due rows.
- Send errors record the failing SMTP step and reply code only, never the recipient.

## Tests

- Go tests use an in-memory fake sender, plus a minimal SMTP server for the SMTP sender itself.
- Playwright starts Mailpit as a second `webServer` (`playwright.config.ts`) and reads codes through its API with the helpers in `e2e/mailpit.ts`. Docker or a `mailpit` binary must be available, as on GitHub's Ubuntu runners.
