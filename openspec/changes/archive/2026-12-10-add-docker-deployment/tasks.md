# Tasks

## 1. Image

- [x] 1.1 Add `.dockerignore` (env files except example, data, db files, git, node_modules, .next, coverage, reports, logs) and `scripts/check-image.sh` that fails on forbidden paths in any layer; verify building with a dummy `.env` and `data/releases.db` present produces an image the check passes
- [x] 1.2 Set `output: 'standalone'` and write the multi-stage Dockerfile with `GO_VERSION` build arg, non-root uid 10001, cache symlink to the volume, Node-based `HEALTHCHECK` and `scripts/start.mjs`; verify `docker build` succeeds, record where the Go executable lands in `.next/standalone` in `docs/deployment.md`, and `docker run` serves `/api/health` with 200
- [x] 1.3 Implement `internal/config.Validate()` and the Node start wrapper (lengths ≥32, distinct secrets, names-only logging, non-zero exit); verify unit tests and a container test where reused tokens make the container exit non-zero without printing values

## 2. Compose and runtime hardening

- [x] 2.1 Write `compose.yaml` (app on `127.0.0.1:3000`, scheduler, Mailpit pinned by digest on `127.0.0.1:8025` with SMTP unpublished, `env_file`, named volume, `read_only`, tmpfs, `cap_drop: ALL`, `no-new-privileges`, healthcheck dependency); verify `docker compose up -d` reaches healthy and `docker compose port` shows only loopback bindings
- [x] 2.2 Verify the hardened runtime: process uid 10001, writes outside `/app/data` and cache fail, no `go` binary in the image; verify via a scripted `docker compose exec` check in `scripts/check-runtime.sh`
- [x] 2.3 Verify persistence and overrides: create an account and watchlist, `down` and `up --build`, data remains; edit `/app/data/overrides.json`, run a sync, override applied; verify with a scripted check

## 3. Scheduler

- [x] 3.1 Implement `scripts/scheduler.mjs` (IST hour math, 02:00 full sync, hourly and start-up `if_stale`, revalidate on change, reminders then maintenance, retries with backoff except 401/409/429, JSON logs without tokens) with an injectable clock and fetch; verify Vitest tests for the asleep-at-02:00, normal-night, retry and 409 scenarios and a fast-check property that every IST day gets exactly one full-sync request when awake all day
- [x] 3.2 Run the scheduler in Compose against the offline curated source with a test clock; verify logs show a sync, reminders and maintenance call per tick and no token text

## 4. Backups and freshness

- [x] 4.1 Implement daily `VACUUM INTO` snapshots with atomic rename, `0600` permissions and 7-file retention in `internal/maintenance/backup.go`; verify unit tests for once-per-IST-day, retention and permissions, and that a backup opened read-only contains the expected rows
- [x] 4.2 Write and script the restore procedure in `docs/deployment.md` and `scripts/restore-drill.sh`; verify the drill restores yesterday's snapshot and the app starts healthy without newer data
- [x] 4.3 Add the `sync: ok|stale` field to `/api/health` (36 h rule, no secrets) and the in-memory dismissible "Data may be out of date" notice; verify a Go unit test for the rule and a Playwright test with a 48 h-old last sync showing the notice

## 5. CI and documentation

- [x] 5.1 Add the `docker` CI job: amd64 build with cache, `check-image.sh`, Trivy vuln and secret scan failing on HIGH/CRITICAL, `compose.ci.yaml` up syncing from the offline curated list (the production image never uses fake sources), Playwright smoke suite against the container, restore drill, teardown; verify the job passes and fails when a dummy secret file is force-added to the image
- [x] 5.2 Write `docs/deployment.md` (first run, env setup, ports, volume layout, overrides, backups and restore, architecture note for Apple silicon, Go 1.26 fallback, upgrading); verify each command in it is exercised by CI or the scripted checks
- [x] 5.3 Confirm the full CI pipeline is green for this change: lint, unit, perf, e2e, docker and security pass, and TypeScript and Go coverage are both at least 80%; verify on the pull request checks page
