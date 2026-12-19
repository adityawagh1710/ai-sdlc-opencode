# Tasks

## 1. Bounded rate-limiter memory (`internal/httpx`)

- [x] 1.1 Add `DefaultMaxBuckets` (10,000) and eviction logic to `internal/httpx/ratelimit.go` so `Allow()` sweeps idle buckets first and evicts the oldest entry if still at capacity; verify with `go test -race ./internal/httpx/...`
- [x] 1.2 Add unit tests and a `pgregory.net/rapid` property-based test in `internal/httpx/` proving `Limiter.Len()` never exceeds its cap under unique-key floods and active rate-limited keys remain enforced when idle keys are evicted; verify with `go test -race -v ./internal/httpx/...`

## 2. Read-time `reference_url` sanitization (`internal/releases`)

- [x] 2.1 Sanitize `rd.ReferenceURL` in `internal/releases/query.go` `Get()` using `linkhosts.Allowed`, returning `nil` for non-https or non-allow-listed URLs; verify with `go test -race ./internal/releases/...`
- [x] 2.2 Add unit tests and a `pgregory.net/rapid` property-based test in `internal/releases/` confirming `http://`, `javascript:`, credentialed, explicit-port, and off-list hosts return `reference_url: null` while allow-listed `https://` URLs pass through; verify with `go test -race -v ./internal/releases/...`

## 3. Auth service cache key & verification timing (`internal/api`, `internal/auth`)

- [x] 3.1 Update `authService()` in `internal/api/accounts.go` to key the cached `*auth.Service` on `store.Writer`, hashed `c.Secret` and `c.PreviousSecret`, and `c.SMTPURL`, `c.EmailAPIKey`, `c.EmailFrom`; add unit tests verifying changes to `PreviousSecret` or mail settings rebuild the service; verify with `go test -race ./internal/api/...`
- [x] 3.2 Update `VerifyCode()` in `internal/auth/codes.go` to compute a dummy `codeMAC(k.Current, email, code)` before returning `false, nil` on used, expired, attempt-locked, and mismatched-key rows; add unit tests covering each non-matching branch; verify with `go test -race ./internal/auth/...`

## 4. Verification & Security Checks

- [x] 4.1 Run `npm audit --audit-level=high` and `npm run vuln:go` from `ott-upcomings/` and record/address any high or critical findings (or confirm none are reported)
- [ ] 4.2 Run `npm run lint`, `npm run format:check`, `npm run typecheck`, `npm run vet:go`, `npm run lint:go`, and `npm run test:coverage` + `npm run coverage:go` from `ott-upcomings/`, confirming Go and TS coverage remain >= 80%
- [ ] 4.3 Run Playwright E2E checks for catalog detail and auth flows against a production build (`npm run build && npm run e2e`) and confirm the full CI pipeline is green

## Workflow follow-up

- Archive `harden-security-defenses` after review and CI pass.
- Verify the archived specs match `openspec/specs/`.
