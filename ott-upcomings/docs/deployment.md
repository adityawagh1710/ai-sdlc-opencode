# Local deployment with Docker

One machine runs the app, a scheduler and Mailpit with Docker Compose. Everything binds to `127.0.0.1`; nothing is reachable from the network.

## First run

```bash
cp .env.example .env   # then fill in the secrets below
docker compose up -d --build
docker compose ps      # app becomes "healthy" within about 30 seconds
```

Open http://localhost:3000. Sign-in emails land in Mailpit at http://localhost:8025.

## Environment

Secrets are read from `.env` at runtime and are never copied into the image (`.dockerignore` excludes every `.env*` file except `.env.example`, and `scripts/check-image.sh` fails the build if one appears in any layer).

| Variable                                               | Notes                                                                                                                                              |
| ------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `AUTH_SECRET`, `SYNC_TOKEN`, `JOBS_TOKEN`              | At least 32 characters each and all different (`openssl rand -hex 32`). The container refuses to start otherwise and logs only the variable names. |
| `APP_URL`                                              | `http://localhost:3000`, or the port you set with `APP_PORT`.                                                                                      |
| `TMDB_READ_TOKEN`, `WATCHMODE_API_KEY`                 | Optional; without them the sync uses only the curated dataset.                                                                                     |
| `EMAIL_FROM`, `EMAIL_API_KEY`, `PRIVACY_CONTACT_EMAIL` | `SMTP_URL` is set by Compose to the bundled Mailpit.                                                                                               |

`APP_PORT` and `MAILPIT_PORT` change the host ports (defaults 3000 and 8025).

## What runs

- `app`: the Next.js standalone server. Go route handlers are compiled into one executable at `.next/standalone/.next/server/go-routes-<hash>` during `npm run build`; the runtime image has no Go toolchain.
- `scheduler` (`scripts/scheduler.mjs`): a full sync at 02:00 IST, an `if_stale` sync every hour and at start-up, catalog revalidation after a sync that changed data, then the hourly jobs: reminders, which queues due reminder digests, and then maintenance, which delivers queued email and writes the daily backup. `SCHEDULER_TICK_MS` (at least 1000) is a test clock that ticks every N milliseconds instead of hourly; leave it unset in production.
- `mailpit`: catches all email. Its SMTP port is reachable only inside the Compose network.

Containers run as uid 10001 with a read-only root filesystem, no capabilities and `no-new-privileges`. Check this on a running stack with `scripts/check-runtime.sh`.

## Data volume

Everything that changes lives on the `ott-data` volume at `/app/data`:

| Path                             | Contents                                                      |
| -------------------------------- | ------------------------------------------------------------- |
| `releases.db`                    | SQLite database (catalog, accounts, sessions)                 |
| `overrides.json`                 | Curated overrides, applied on the next sync without a rebuild |
| `backups/releases-YYYY-MM-DD.db` | Daily snapshots, 7 kept                                       |
| `cache/`                         | Image optimizer and fetch cache                               |

Edit overrides in place: `docker compose exec -T app sh -c 'cat > /app/data/overrides.json' < overrides.json`. `scripts/check-persistence.mjs` checks that data survives `down` and `up --build` and that an override applies after a sync.

## Backups and restore

The hourly maintenance job writes one consistent snapshot per IST day with `VACUUM INTO`, renames it into place atomically with mode `0600`, and keeps the newest 7. Snapshots of deleted accounts therefore expire within a week.

To restore a snapshot:

```bash
docker compose exec app ls /app/data/backups
docker compose stop app scheduler
docker compose run --rm --no-deps --entrypoint sh app -c \
  'cp /app/data/backups/releases-YYYY-MM-DD.db /app/data/releases.db && rm -f /app/data/releases.db-wal /app/data/releases.db-shm'
docker compose start app scheduler
```

`scripts/restore-drill.sh` runs exactly this against the newest snapshot and checks that the app comes back healthy without data written after the snapshot. It runs on the `ott-ci` verification stack (see CI below). On any other project it refuses unless `--live` comes first, since the drill discards everything written since the snapshot. If a step fails after `stop`, it starts `app` and `scheduler` again.

## Apple silicon and other architectures

Go routes compile for the CPU of the machine that runs `npm run build` (no cross-compilation). Build the image on the machine that runs it; CI builds and tests `linux/amd64` only.

## Go 1.26 fallback

The build uses Go 1.27.5, pinned by digest. If that image is unavailable, build with `docker compose build --build-arg GO_IMAGE=golang:1.26-bookworm`; an override must not keep the old digest.

## Upgrading

```bash
git pull
docker compose up -d --build
```

Migrations run at start-up. Take a manual snapshot first if you want one: the newest daily snapshot is at most a day old.

## Verification

CI's `docker` job runs, against `compose.yaml` plus `compose.ci.yaml` (generated secrets in `.env.ci`, offline curated source only):

```bash
scripts/ci-env.sh 3900
docker compose -p ott-ci -f compose.yaml -f compose.ci.yaml build
scripts/check-image.sh ott-upcomings:local
APP_PORT=3900 MAILPIT_PORT=3901 docker compose -p ott-ci -f compose.yaml -f compose.ci.yaml up -d --wait
scripts/check-runtime.sh -p ott-ci -f compose.yaml -f compose.ci.yaml
scripts/check-scheduler.sh -p ott-ci -f compose.yaml -f compose.ci.yaml
ENV_FILE=.env.ci APP_PORT=3900 MAILPIT_PORT=3901 node scripts/check-persistence.mjs -p ott-ci -f compose.yaml -f compose.ci.yaml
APP_PORT=3900 MAILPIT_PORT=3901 scripts/restore-drill.sh -p ott-ci -f compose.yaml -f compose.ci.yaml
docker compose -p ott-ci -f compose.yaml -f compose.ci.yaml down -v
```
