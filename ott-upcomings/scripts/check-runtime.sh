#!/usr/bin/env bash
# Checks the hardened runtime of a running Compose stack (specs/local-deployment
# "Hardened runtime", "Local-only exposure"):
#   scripts/check-runtime.sh [docker compose options, e.g. -p ott -f compose.yaml]
# The server runs as uid 10001, only /app/data, the image cache and an in-memory
# /tmp are writable, there is no Go toolchain, Go's HTTPS client has CA roots to
# verify TMDB and Watchmode, and every published port binds to loopback. The
# scheduler runs as uid 10001 on a read-only root with an in-memory /tmp, and
# holds no session secret, mail credentials or provider keys.
set -euo pipefail

compose=(docker compose "$@")
fail=0
check() {
  local what="$1"
  shift
  if "$@"; then echo "ok    $what"; else echo "FAIL  $what" >&2; fail=1; fi
}
in_app() { "${compose[@]}" exec -T app sh -c "$1" >/dev/null 2>&1; }
fails_in_app() { ! in_app "$1"; }
in_scheduler() { "${compose[@]}" exec -T scheduler sh -c "$1" >/dev/null 2>&1; }
fails_in_scheduler() { ! in_scheduler "$1"; }
on_loopback() { [[ "$1" == 127.0.0.1:* ]]; }
# `compose port` prints a host port of 0 for a port the image exposes but
# Compose doesn't publish (":0", "0.0.0.0:0" or "[::]:0" by version).
unpublished() {
  local b
  b="$("${compose[@]}" port "$1" "$2" 2>/dev/null || true)"
  [[ -z "$b" || "$b" =~ :0$ ]]
}

check "server process (pid 1) runs as uid 10001" in_app 'grep -Eq "^Uid:[[:space:]]+10001[[:space:]]" /proc/1/status'
check "root filesystem is read-only" fails_in_app 'touch /app/probe'
check "/etc is not writable" fails_in_app 'touch /etc/probe'
check "/app/data is writable" in_app 'touch /app/data/.probe && rm /app/data/.probe'
check "image cache (/app/.next/cache) is writable" in_app 'touch /app/.next/cache/.probe && rm /app/.next/cache/.probe'
check "/tmp is writable" in_app 'touch /tmp/.probe && rm /tmp/.probe'
check "/tmp is tmpfs, so its files do not persist" in_app 'grep -Eq "^[^ ]+ /tmp tmpfs " /proc/mounts'
check "no Go toolchain in the image" in_app '! command -v go && [ ! -e /usr/local/go ]'
check "CA roots for outbound HTTPS" in_app 'grep -q "BEGIN CERTIFICATE" /etc/ssl/certs/ca-certificates.crt'

check "scheduler (pid 1) runs as uid 10001" in_scheduler 'grep -Eq "^Uid:[[:space:]]+10001[[:space:]]" /proc/1/status'
check "scheduler root filesystem is read-only" fails_in_scheduler 'touch /app/probe'
check "scheduler /tmp is tmpfs" in_scheduler 'grep -Eq "^[^ ]+ /tmp tmpfs " /proc/mounts'
check "scheduler holds no session secret, mail credentials or provider keys" in_scheduler \
  '[ -z "${AUTH_SECRET:-}${AUTH_SECRET_PREVIOUS:-}${EMAIL_API_KEY:-}${SMTP_URL:-}${TMDB_READ_TOKEN:-}${TMDB_API_KEY:-}${WATCHMODE_API_KEY:-}" ]'
check "scheduler has its job tokens" in_scheduler '[ -n "${SYNC_TOKEN:-}" ] && [ -n "${JOBS_TOKEN:-}" ]'

check "app publishes on loopback only" on_loopback "$("${compose[@]}" port app 3000)"
check "mailpit UI publishes on loopback only" on_loopback "$("${compose[@]}" port mailpit 8025)"
check "mailpit SMTP (1025) is not published" unpublished mailpit 1025

exit "$fail"
