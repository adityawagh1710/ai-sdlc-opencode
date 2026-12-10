# Proposal

## Why

`npm run dev` is enough while building, but running the tracker day to day needs one reproducible command that keeps the app, its daily sync, the hourly reminder and maintenance jobs, and the database running and backed up on the local machine. The source spec's Dockerfile is a good start, but it has gaps:
- `COPY . .` without a `.dockerignore` would bake `.env` and the database into image layers;
- `data/overrides.json` isn't included in the standalone output;
- there's no health check, scheduler or backups.

## What Changes

- **Multi-stage Dockerfile** (Node 22 and Go to build, Node only to run):
  - standalone output with the compiled Go route executable;
  - non-root user (uid 10001) and a read-only root filesystem;
  - writable `/app/data` volume and image cache directory;
  - `HEALTHCHECK` using `/api/health`;
  - the Go version as a build argument (1.27, falling back to 1.26).
- **Required `.dockerignore`:** it excludes `.env*`, `data/`, `.git`, `node_modules`, `.next`, test reports and coverage. A CI check fails if any secret or database file is found in the image.
- **`compose.yaml` for local use:**
  - `app`, published only on `127.0.0.1:3000`;
  - `scheduler`, the same image running `scripts/scheduler.mjs`;
  - `mailpit`, on `127.0.0.1:8025` for the web UI, with SMTP reachable only inside the Compose network.

  Secrets are passed at runtime with `env_file: .env`, never at build time.
- **Scheduler:**
  - sync at 02:00 IST plus hourly `if_stale` catch-up;
  - reminders and then maintenance every hour;
  - catalog revalidation after a sync that changed data;
  - every action retried with backoff, and logged without secrets.
- **Nightly backups:** a consistent SQLite snapshot (`VACUUM INTO`) to `/app/data/backups/`, keeping 7 days, so backups of deleted accounts expire within a week. Restore is documented and tested.
- **Operational health:** `/api/health` reports database status and catalog freshness (`sync: ok|stale`, where stale means no successful sync in 36 h) without secrets. The UI shows a "Data may be out of date" notice when the catalog is stale.
- **Overrides on the volume:** `OVERRIDES_PATH=/app/data/overrides.json`, so curators edit them without rebuilding.
- **CI:**
  - an image build for linux/amd64;
  - Trivy vulnerability and secret scans (fail on HIGH or CRITICAL);
  - an image content check;
  - a container smoke test (`compose up`, health, sync from the offline curated list, Playwright smoke against the container).

## Capabilities

### New Capabilities
- `local-deployment`: How the tracker is packaged and run locally in containers, covering image contents and hardening, runtime secrets, ports, persistence, health and freshness signals.
- `scheduled-operations`: Time-based jobs (daily sync with catch-up, hourly reminders and maintenance) and database backup and restore.

### Modified Capabilities
- None. The health endpoint's freshness field and the stale-data notice are specified here as deployment behaviour. The in-flight catalog and UI specs are not edited.

## Impact

- Depends on: all earlier changes (it packages and schedules them).
- New files, all inside `ott-upcomings/`, which is the build context: `Dockerfile`, `.dockerignore`, `compose.yaml`, `scripts/scheduler.mjs`, `scripts/check-image.sh`, `internal/maintenance/backup.go`, `docs/deployment.md`.
- Changes `next.config.ts` (`output: 'standalone'`) and the CI workflows (`docker` job, Trivy).
- Needs from the user: Docker Engine with Compose v2 on the local machine, and a filled-in `.env` (from `.env.example`) with `SYNC_TOKEN`, `JOBS_TOKEN`, `AUTH_SECRET` and the TMDB token.
