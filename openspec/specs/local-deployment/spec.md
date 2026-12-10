# local-deployment Specification

## Purpose

Defines how the tracker is packaged and run as containers on the local machine: secure by default, persistent across restarts, and observable through health and freshness signals.

## Requirements

### Requirement: Image contains no secrets or data
The application image SHALL NOT contain `.env` files, database files, the `.git` directory, test reports or coverage output, in any layer. Secrets SHALL be provided only at container runtime.

#### Scenario: Image content check
- **WHEN** CI builds the image and lists every file in every layer
- **THEN** no path matches `.env*` (other than `.env.example`), `*.db`, `*.db-wal`, `.git/` or `coverage/`, and a secret scan of the image finds nothing

#### Scenario: Developer has a local .env
- **WHEN** the image is built on a machine whose working copy contains `.env` and `data/releases.db`
- **THEN** neither file is present in the built image

### Requirement: Hardened runtime
The app container SHALL:
- run as a non-root user with a read-only root filesystem;
- have write access only to the data volume, the image-optimizer cache and an in-memory `/tmp`;
- run without a Go toolchain or build tools.

#### Scenario: Non-root process
- **WHEN** the running container is inspected
- **THEN** the server process runs as uid 10001, and writing outside `/app/data`, the cache directory and `/tmp` fails

#### Scenario: Temporary files do not persist
- **WHEN** the app writes a file under `/tmp` and the container is restarted
- **THEN** the file is gone, and nothing under `/tmp` reached the data volume

### Requirement: Local-only exposure
The Compose setup SHALL publish the app only on `127.0.0.1:3000` and the mail catcher UI only on `127.0.0.1:8025`. Mail SMTP SHALL be reachable only inside the Compose network.

#### Scenario: Not reachable from the LAN
- **WHEN** another machine on the network connects to the host's LAN IP on port 3000 or 1025
- **THEN** the connection is refused

### Requirement: Persistent data
The database, backups, image-optimizer cache and curated overrides file SHALL live on a named volume mounted at `/app/data`. Rebuilding or recreating containers SHALL keep accounts, watchlists and the catalog.

#### Scenario: Recreate containers
- **WHEN** a user runs `docker compose down` and then `docker compose up -d --build`
- **THEN** previously created accounts and watchlists still exist

#### Scenario: Edit overrides without rebuild
- **WHEN** a curator edits `/app/data/overrides.json` and triggers a sync
- **THEN** the overrides are applied without rebuilding the image

### Requirement: Container health
The app container SHALL declare a health check that calls `/api/health` every 30 seconds. It is healthy only when the endpoint returns `200`.

#### Scenario: Database unavailable
- **WHEN** the data volume becomes unreadable
- **THEN** `/api/health` returns `503`, and the container is reported unhealthy

### Requirement: Catalog freshness signal
`GET /api/health` SHALL include `sync: "ok"` or `sync: "stale"`, where `stale` means no successful or partial sync in the last 36 hours. It SHALL NOT expose secrets, paths or error text. When the catalog is stale, pages SHALL show a dismissible "Data may be out of date" notice next to "Last updated".

#### Scenario: Scheduler stopped for two days
- **WHEN** no sync has succeeded for 48 hours
- **THEN** health reports `sync: "stale"` with status `200`, and the UI shows the out-of-date notice

### Requirement: Required configuration is checked at start
The app SHALL start only when `AUTH_SECRET`, `SYNC_TOKEN` and `JOBS_TOKEN` are each at least 32 characters and differ from one another. Otherwise it SHALL log which variable names are missing or invalid, without their values, and the container SHALL exit with a non-zero status.

#### Scenario: Reused token
- **WHEN** `SYNC_TOKEN` equals `JOBS_TOKEN`
- **THEN** the container exits non-zero, and the log names both variables without printing their values
