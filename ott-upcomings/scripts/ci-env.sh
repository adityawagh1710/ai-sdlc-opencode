#!/usr/bin/env bash
# Writes .env.ci with fresh random secrets for a CI or local verification stack:
#   scripts/ci-env.sh [app port]
# Values never reach logs; the file is git-ignored (.env.*).
set -euo pipefail
port="${1:-3000}"
umask 077
{
  echo "APP_URL=http://localhost:${port}"
  echo "AUTH_SECRET=$(openssl rand -hex 32)"
  echo "SYNC_TOKEN=$(openssl rand -hex 32)"
  echo "JOBS_TOKEN=$(openssl rand -hex 32)"
  echo 'EMAIL_FROM="OTT Tracker <no-reply@localhost>"'
  echo "PRIVACY_CONTACT_EMAIL=privacy@example.com"
  # Test clock for the scheduler: tick every 10 s instead of hourly.
  echo "SCHEDULER_TICK_MS=10000"
} >.env.ci
echo "ci-env: wrote .env.ci"
