# Tasks

## 1. Schema, secrets and email plumbing

- [x] 1.1 Add migration 004 (`users`, `login_codes`, `auth_events`, `ip_events`, `sessions`, `email_outbox` with cascades and indexes); verify `go test ./internal/db` runs migrations 001-004 twice and `user_version` is 4 (003 was taken by `add-daily-release-sync`)
- [x] 1.2 Add config loading for `APP_URL`, `AUTH_SECRET` (≥32 bytes, required for auth routes), `AUTH_SECRET_PREVIOUS`, `JOBS_TOKEN`, `EMAIL_FROM`, `SMTP_URL`, `EMAIL_API_KEY`, `PRIVACY_CONTACT_EMAIL` and `.env.example` entries; verify unit tests that auth routes return 503 when `AUTH_SECRET` is missing or short, and gitleaks passes
- [x] 1.3 Implement `internal/mail` (outbox, SMTP sender, optional API sender via `internal/outbound`, escaped templates, backoff); verify unit tests with a fake sender for retry/backoff and a template test that a display name `<b>x</b>` is escaped
- [x] 1.4 Document Mailpit setup and auth env in `docs/auth.md`, and add Mailpit as a Playwright `webServer`; verify a placeholder e2e test reads a message from the Mailpit API

## 2. Codes and abuse limits (`internal/auth`)

- [x] 2.1 Implement email normalisation and display-name validation; verify table tests for every scenario and a rapid property that normalisation is idempotent and never panics
- [x] 2.2 Implement code issue (CSPRNG, versioned HMAC, replace-on-issue, 10-minute expiry) and verify (constant-time, 5 attempts in one transaction, single use, previous-key acceptance); verify unit tests, a chi-square uniformity test, and rapid properties that a code never verifies for another email and concurrent attempts never exceed 5
- [x] 2.3 Implement DB-backed limits (30 s, 5/h, 10/day per email, 5/h per IP hash, 20 failed/day) checked before account-existence branching; verify unit tests per limit and a rapid property that no interleaving allows more than N events per window
- [x] 2.4 Implement non-enumerating `signup` and `request-code` flows with asynchronous email; verify unit tests that both known and unknown paths perform the same DB writes and return identical bodies

## 3. Sessions and CSRF

- [x] 3.1 Implement sessions (256-bit token, `__Host-` cookie attributes, hashed storage, 30-day absolute and 7-day idle limits, 5-minute throttled `last_seen_at`, replacement on sign-in, coarse device label); verify unit tests for each lifetime rule and fixation replacement
- [x] 3.2 Implement the CSRF guard (Origin equals `APP_URL` origin, JSON content type, admin exemption) and private-response headers; verify unit tests for missing, wrong and correct Origin and wrong content type
- [x] 3.3 Add Go routes for signup, request-code, verify-code, logout, logout-all, sessions list and revoke; verify `go vet` and golangci-lint pass and Playwright API tests cover every scenario in `specs/user-sessions` and the endpoint scenarios in `specs/passwordless-auth`

## 4. Account, privacy and maintenance

- [x] 4.1 Implement `internal/account` profile get/patch, export (no token hashes) and transactional deletion; verify a unit test that after deletion no table references the user id or email
- [x] 4.2 Implement `internal/maintenance` purges and outbox retries, and `app/api/admin/maintenance/route.go` with `JOBS_TOKEN`; verify unit tests for each purge and a Playwright test that the sync token is rejected with 401
- [x] 4.3 Add a log-redaction helper (masked emails) and a test capturing logs through full auth flows; verify no code, token or unmasked email appears

## 5. Auth and account UI

- [x] 5.1 Build sign-up and sign-in pages and the `OtpInput` component (6 boxes, `one-time-code`, paste, auto-advance, backspace, ARIA labels, 30 s resend timer, generic errors); verify Vitest tests for paste and navigation and a fast-check property that any pasted string yields at most 6 digits in order
- [x] 5.2 Build the signed-in header state, `/account` (profile edit, sessions with revoke, sign out everywhere, export, delete with typed-email confirmation) with redirect when signed out, and sign-out clearing via `router.refresh()`; verify Playwright tests for each and the back-button-after-sign-out scenario
- [x] 5.3 Build `/privacy` with the versioned notice content (stored data, purposes, retention, rights, grievance contact, breach notice); verify a Playwright test that sign-up records the current version
- [x] 5.4 Add Playwright end-to-end flows via Mailpit: full sign-up, sign-in with paste, expired and reused codes, resend cooldown, URL never containing email or code, timing-median comparison for known vs unknown email, and axe on every auth and account screen; verify all pass

## 6. CI gate

- [ ] 6.1 Confirm the full CI pipeline is green for this change: lint, unit, perf, e2e (with Mailpit) and security pass, TypeScript and Go coverage are both at least 80%, and Lighthouse budgets still hold for catalog pages; verify on the pull request checks page
