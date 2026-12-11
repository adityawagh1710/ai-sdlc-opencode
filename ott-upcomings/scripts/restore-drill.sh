#!/usr/bin/env bash
# Restore drill for the documented procedure (docs/deployment.md "Restore"):
#   scripts/restore-drill.sh -p ott-ci -f compose.yaml -f compose.ci.yaml
#   scripts/restore-drill.sh --live [docker compose options]
# SNAPSHOT=releases-YYYY-MM-DD.db picks a snapshot; the default is the newest,
# which on a running install is yesterday's or today's.
# It marks the database, restores the snapshot over it, and checks the app
# comes back healthy without the marker, so everything written since the
# snapshot is lost: any project but ott-ci needs --live. If a step fails after
# app and scheduler are stopped, they are started again on exit.
set -euo pipefail

live=0
if [[ "${1:-}" == "--live" ]]; then
  live=1
  shift
fi
compose=(docker compose "$@")

project="${COMPOSE_PROJECT_NAME:-ott-upcomings}"
args=("$@")
for i in "${!args[@]}"; do
  case "${args[$i]}" in
  -p | --project-name) project="${args[$((i + 1))]:-}" ;;
  --project-name=*) project="${args[$i]#--project-name=}" ;;
  esac
done
if [[ "$project" != "ott-ci" && "$live" != 1 ]]; then
  echo "restore-drill: this replaces project $project's database with a snapshot, losing everything written since." >&2
  echo "restore-drill: run it on the ott-ci verification stack, or pass --live first to drill this project." >&2
  exit 2
fi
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
trap '"${compose[@]}" start app scheduler >/dev/null 2>&1 || true' EXIT
"${compose[@]}" run --rm --no-deps --entrypoint sh app -c \
  "cp /app/data/backups/$snapshot /app/data/releases.db && rm -f /app/data/releases.db-wal /app/data/releases.db-shm"
"${compose[@]}" start app scheduler
trap - EXIT

wait_healthy
left="$(sql "process.stdout.write(String(db.prepare(\"SELECT count(*) AS n FROM meta WHERE key = 'restore_drill'\").get().n))")"
if [ "$left" != "0" ]; then
  echo "restore-drill: FAIL data written after the snapshot survived the restore" >&2
  exit 1
fi
echo "restore-drill: OK, app healthy on $snapshot and later data is gone"
