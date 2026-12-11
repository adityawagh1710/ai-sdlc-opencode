#!/usr/bin/env bash
# Checks the scheduler on a verification stack whose .env.ci sets the test
# clock (SCHEDULER_TICK_MS): within a few ticks the logs must show a sync, the
# reminders job and maintenance on every tick, no job failing for any reason
# but throttling (409 job running, 429 rate limited), and no secret value.
#   scripts/check-scheduler.sh -p ott-ci -f compose.yaml -f compose.ci.yaml
set -euo pipefail
compose=(docker compose "$@")
env_file="${ENV_FILE:-.env.ci}"
want_ticks=2

count() { grep -c "\"job\":\"$1" <<<"$2" || true; }
failures() { grep '"outcome":"failed"' <<<"$1" | grep -Ev '"status":(409|429)[,}]' || true; }

logs=""
for _ in $(seq 1 60); do
  logs="$("${compose[@]}" logs --no-color scheduler)"
  if (($(count maintenance "$logs") >= want_ticks)); then break; fi
  sleep 2
done

syncs=$(count sync: "$logs")
reminders=$(count reminders "$logs")
maintenance=$(count maintenance "$logs")
echo "check-scheduler: sync=$syncs reminders=$reminders maintenance=$maintenance"
if ((maintenance < want_ticks || syncs < maintenance || reminders < maintenance)); then
  echo "check-scheduler: expected a sync, reminders and maintenance on each of $want_ticks ticks" >&2
  exit 1
fi
failed="$(failures "$logs")"
if [[ -n "$failed" ]]; then
  echo "check-scheduler: a scheduled job failed:" >&2
  echo "$failed" >&2
  exit 1
fi

all="$("${compose[@]}" logs --no-color scheduler app)"
for k in AUTH_SECRET SYNC_TOKEN JOBS_TOKEN; do
  v="$(grep "^$k=" "$env_file" | cut -d= -f2-)"
  if [[ -n "$v" ]] && grep -qF -- "$v" <<<"$all"; then
    echo "check-scheduler: $k leaked into the logs" >&2
    exit 1
  fi
done
echo "check-scheduler: ok, no secret in the logs"
