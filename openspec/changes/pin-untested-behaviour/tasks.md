# Tasks

## 1. Pin the UI behaviours (Vitest)

- [x] 1.1 In `components/calendar/calendar.test.tsx`, test that "Sometime this month" for the December 2026 calendar filtered to Netflix movies links to browse with only `platform=netflix&type=movie`, and renders nothing when the count is 0. Confirm it fails when the link also carries another calendar field, such as `page`.
- [x] 1.2 In `components/catalog/TitleDetailView.test.tsx`, test that a title with `backdrop_url: null` renders no hero image, and that its poster is the priority image. Confirm it fails if a fallback hero is rendered.
- [x] 1.3 In `components/watchlist/save-to-list.test.tsx`, test that the picker module is not loaded on render, and is loaded on the first `pointerover` and, in a separate render, the first `focusin` of the trigger. Confirm it fails with the warm listeners removed.

## 2. Pin the server behaviours (Go)

- [x] 2.1 In `internal/api`, test that `GET /api/watchlist`, `GET /api/lists`, `GET /api/releases/{id}` and `GET /api/health` with `foo=1` return `200`. Confirm it fails if one of them rejects unknown parameters.
- [x] 2.2 In `internal/api`, test that after user A sends 70 writes in a minute and gets `429`, user B's write still succeeds. Confirm it fails with the limiter keyed globally.
- [x] 2.3 In `internal/reminders`, test that a reminder suppressed while emails were off is not sent after emails are turned back on, and that the user's next due reminder is sent. Confirm it fails if re-enabling re-arms suppressed reminders.
- [x] 2.4 Run `go test -race ./internal/...` and confirm Go coverage stays at or above 80%.

## 3. Pin the page and container behaviours

- [x] 3.1 In `e2e/ui/account.spec.ts`, extend the `/privacy` test to assert that the page says backups are kept for at most 7 days. Run it against a production build.
- [x] 3.2 In `scripts/check-runtime.sh`, add checks that `/tmp` is writable and is mounted as `tmpfs`. Confirm the script parses (`bash -n`). It runs in CI's docker job.

## 4. Land

- [x] 4.1 Run lint, format, typecheck, the full Vitest suite with coverage, Go vet and golangci-lint, and confirm TS and Go coverage are at or above 80%. Commit no secrets, `.env` files or `data/releases.db`.
- [ ] 4.2 Open the PR and confirm the full CI pipeline is green, including the docker job's runtime check and the e2e shards.
