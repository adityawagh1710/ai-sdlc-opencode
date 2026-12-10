# Design

## Context

Earlier changes deliver a Next.js 16.5.1 app with Go route handlers, SQLite at `DATABASE_PATH`, admin endpoints for sync, reminders and maintenance (bearer tokens), a revalidation endpoint, Mailpit-based email, and CI gates.

Facts from the Next.js Go-route docs:
- `output: 'standalone'` copies the shared Go executable into `.next/standalone`, so `node server.js` serves Go routes without a Go toolchain.
- Builds target the build host's OS and CPU architecture, and cross-compilation is unsupported.
- Files read at runtime are not traced.

The target is a local machine, with nothing public. Requirements are in `specs/local-deployment` and `specs/scheduled-operations`.

## Goals / Non-Goals

**Goals:**
- `docker compose up -d` gives a working, self-maintaining tracker on localhost.
- A small, hardened runtime image, verified in CI.

**Non-Goals:**
- Public hosting, TLS, a reverse proxy and multi-replica setups. Designs stay proxy-ready through `APP_URL` and `TRUSTED_PROXIES`.
- Off-machine backup copies. The user can sync `/app/data/backups` elsewhere.

## Decisions

1. **Dockerfile.** This keeps the source spec's structure, with fixes:
   ```dockerfile
   ARG GO_VERSION=1.27
   FROM golang:${GO_VERSION}-bookworm AS go
   FROM node:22-bookworm-slim AS build
   WORKDIR /app
   COPY --from=go /usr/local/go /usr/local/go
   ENV PATH="/usr/local/go/bin:${PATH}" CGO_ENABLED=0 NEXT_TELEMETRY_DISABLED=1
   COPY package.json package-lock.json go.mod go.sum ./
   RUN npm ci && go mod download
   COPY . .
   RUN npm run build
   FROM node:22-bookworm-slim
   ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0 DATABASE_PATH=/app/data/releases.db OVERRIDES_PATH=/app/data/overrides.json
   WORKDIR /app
   RUN useradd --system --uid 10001 app && mkdir -p /app/data /app/.next/cache && chown app /app/data /app/.next/cache
   COPY --from=build --chown=app /app/.next/standalone ./
   COPY --from=build --chown=app /app/.next/static ./.next/static
   COPY --from=build --chown=app /app/public ./public
   COPY --from=build --chown=app /app/scripts/scheduler.mjs ./scripts/scheduler.mjs
   USER app
   EXPOSE 3000
   HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD ["node","-e","fetch('http://127.0.0.1:3000/api/health').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"]
   CMD ["node", "server.js"]
   ```
   - **Go version:** `GO_VERSION=1.26` is documented as the fallback if 1.27 fails, per source spec risk §9.
   - **Health check:** uses Node's `fetch` because `curl` isn't in the slim image.
   - **Writable paths:** the image-optimizer cache, `/app/.next/cache`, is pointed at the volume by a symlink to `/app/data/cache`, so it persists across restarts and works with a read-only root.
   - **Standalone output:** task 1.2 confirms where the Go executable lands inside it (source spec §7).

2. **`.dockerignore`.** It excludes `.env*` (keeping `!.env.example`), `data/`, `*.db*`, `.git`, `node_modules`, `.next`, `coverage`, `playwright-report`, `test-results`, `e2e/.auth` and `*.log`. It is required, because `COPY . .` would otherwise copy secrets into the build stage's layers and cache.

3. **Compose (`compose.yaml`).** `Dockerfile`, `.dockerignore`, `compose.yaml` and `compose.ci.yaml` live in the app directory, `ott-upcomings/`, which is the Docker build context. So `build: .` refers to `ott-upcomings/`, and `docker compose` commands run from there. The repo root (`openspec/`, agent folders) is never sent to the Docker daemon.
   - `app`:
     - `build: .`, `env_file: .env`, `read_only: true`, `tmpfs: /tmp`;
     - `volumes: ott-data:/app/data`, `ports: "127.0.0.1:3000:3000"`;
     - `security_opt: no-new-privileges`, `cap_drop: [ALL]`, `restart: unless-stopped`;
     - `environment: SMTP_URL=smtp://mailpit:1025, APP_URL=http://localhost:3000`.
   - `scheduler`: the same image, `command: node scripts/scheduler.mjs`, `env_file: .env`, `APP_INTERNAL_URL=http://app:3000`, `depends_on: app (service_healthy)`, read-only, with all capabilities dropped.
   - `mailpit`: `axllent/mailpit` pinned by digest, `ports: "127.0.0.1:8025:8025"`, with SMTP 1025 not published.
   - **One app replica only**, because SQLite has a single writer (source spec §7).

4. **Scheduler (`scripts/scheduler.mjs`).** A dependency-free Node loop in the app image, so no extra image or `curl` is needed.
   - It computes IST from UTC with the fixed +05:30 offset and wakes at each top of the hour, plus once at start.
   - Each tick does:
     1. if the IST hour is 2, a `sync` (full); otherwise `sync` with `if_stale`;
     2. if the sync reported changes, `revalidate`;
     3. `reminders`;
     4. `maintenance`.
   - Retries: 3, with backoff of 2, 8 and 30 s on network errors and `5xx`. There are no retries on `401`, `409` or `429`.
   - Logs are structured JSON lines, with tokens never logged.
   - *Alternative:* host crontab or a busybox `crond` container. Rejected because it needs a separate image or host setup, and cron doesn't catch up after sleep. The hourly `if_stale` design does.

5. **Startup configuration check.** `internal/config.Validate()` runs from the shared DB/config package's `init` path. Go route package init runs at Go-process start under `next start`. It checks the token lengths and that the three secrets are distinct. On failure, it logs the variable names and exits non-zero. Node's `server.js` launches the Go process. If the Go process fails at start-up, Next logs the failure and Go routes return errors, so a start wrapper (`scripts/start.mjs`, the image `CMD`) also runs the same checks in Node before launching `server.js`. That guarantees the container exits non-zero.

6. **Backups.**
   - `internal/maintenance/backup.go`: once per IST day (tracked in `meta.last_backup_day`), the maintenance job runs `VACUUM INTO '/app/data/backups/releases-<date>.db.tmp'` on the writer connection, then renames the file atomically.
   - `VACUUM INTO` produces a consistent snapshot without blocking WAL readers.
   - Files are created with `0600`, and the newest 7 are kept.
   - **Restore** (in `docs/deployment.md`): `docker compose stop app scheduler`, copy the snapshot to `releases.db` inside the volume with a one-off `docker compose run --rm --entrypoint sh app -c 'cp ...'`, remove the `-wal`/`-shm` files, then `docker compose start`.

7. **Freshness.**
   - `/api/health` (catalog route) gains a `sync` field computed from the latest successful or partial `sync_runs` row. It returns `200` either way, because stale data is not an outage.
   - The UI header reads `last_updated` (already provided). When it is older than 36 h, it shows the dismissible notice.
   - The dismissal is kept in React state only, not in `localStorage` or `sessionStorage`. `web-security-policy` allows only the theme in client storage, so the notice comes back on reload while the data is still stale.

8. **CI additions.** A `docker` job in `/.github/workflows/ci.yml`, running with `working-directory: ott-upcomings`:
   1. build for `linux/amd64` with BuildKit cache;
   2. run `scripts/check-image.sh`, which exports the image filesystem and greps for forbidden paths;
   3. run Trivy `image --scanners vuln,secret --severity HIGH,CRITICAL --exit-code 1`;
   4. run `docker compose -f compose.yaml -f compose.ci.yaml up -d`, where the CI override sets test tokens and leaves the network sources unset, so the sync uses only the offline curated list (the image always runs in production mode, which disables fake sources); then wait for healthy;
   5. run the Playwright smoke suite (`e2e/smoke/*`: home, browse, detail, sign-in via Mailpit, health) against the container;
   6. run a restore drill script;
   7. `compose down -v`.

9. **Architecture note.** Images are built on the machine that runs them, or in CI for linux/amd64, because Go routes can't cross-compile. `docs/deployment.md` states that Apple-silicon users should build locally (arm64) rather than pull an amd64 image.

## Risks / Trade-offs

- [The `golang:1.27-bookworm` image may not exist yet] → The `GO_VERSION` build arg defaults to 1.27, with a documented 1.26 fallback. CI pins the version that builds green.
- [Pages have no rate limit of their own; only `/api/*` routes are limited per IP] → Acceptable while ports bind to loopback only. Exposing the app beyond localhost needs a reverse proxy with page rate limits, which belongs with public hosting (a non-goal here), not this change.
- [The read-only root filesystem may break something Next writes at runtime] → Task 1.3 runs the full smoke suite with `read_only: true`, and any extra writable path gets its own tmpfs or volume mount.
- [The scheduler shares the app image, so the image is larger than a cron container] → There's no extra image to maintain, and its size is the app's size anyway.
- [Backups live on the same volume as the database] → Acceptable for local use. The docs recommend copying `/app/data/backups` elsewhere.
- [The stale-notice dismissal doesn't persist] → This is deliberate, to honour the client-storage rule.

## Migration Plan

First run: `cp .env.example .env`, fill in the secrets, then `docker compose up -d --build`. Migrations run automatically at app start. Moving from `npm run dev` data: copy `data/releases.db` into the volume with the documented one-off command. Rollback: `docker compose down`; the volume keeps the data.

## Open Questions

- None.
