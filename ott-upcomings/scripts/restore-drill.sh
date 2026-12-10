#!/usr/bin/env bash
# Restore drill for the documented procedure (docs/deployment.md "Restore"):
#   scripts/restore-drill.sh [docker compose options, e.g. -p ott]
# SNAPSHOT=releases-YYYY-MM-DD.db picks a snapshot; the default is the newest,
# which on a running install is yesterday's or today's.
# It marks the live database after the snapshot was taken, restores the
# snapshot, and checks the app comes back healthy without the marker.
set -euo pipefail

compose=(docker compose "$@")
port="${APP_PORT:-3000}"
marker="restore-drill-$(date +%s)"

in_app() { "${compose[@]}" exec -T app "$@"; }
sql() { in_app node --no-warnings -e "
  const { DatabaseSync } = require('node:sqlite')
  const db = new DatabaseSync('/app/data/releases.db')
  db.exec('PRAGMA busy_timeout = 5000')
  $1"; }
wait_healthy() {
  for _ in $(seq 1 90); do
    if curl -fsS "http://127.0.0.1:${port}/api/health" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  echo "restore-drill: app did not become healthy" >&2
  return 1
}

snapshot="${SNAPSHOT:-$(in_app sh -c 'ls -1 /app/data/backups | grep -E "^releases-[0-9-]+\.db$" | sort | tail -n 1')}"
if [ -z "$snapshot" ]; then
  echo "restore-drill: no snapshot in /app/data/backups (the hourly maintenance job writes one per day)" >&2
  exit 1
fi
echo "restore-drill: restoring $snapshot"

# Data created after the snapshot: it must be gone after the restore.
sql "db.prepare(\"INSERT INTO meta (key, value) VALUES ('restore_drill', ?)\").run('$marker')"

# The documented procedure.
"${compose[@]}" stop app scheduler
"${compose[@]}" run --rm --no-deps --entrypoint sh app -c \
  "cp /app/data/backups/$snapshot /app/data/releases.db && rm -f /app/data/releases.db-wal /app/data/releases.db-shm"
"${compose[@]}" start app scheduler

wait_healthy
left="$(sql "process.stdout.write(String(db.prepare(\"SELECT count(*) AS n FROM meta WHERE key = 'restore_drill'\").get().n))")"
if [ "$left" != "0" ]; then
  echo "restore-drill: FAIL data written after the snapshot survived the restore" >&2
  exit 1
fi
echo "restore-drill: OK, app healthy on $snapshot and later data is gone"
