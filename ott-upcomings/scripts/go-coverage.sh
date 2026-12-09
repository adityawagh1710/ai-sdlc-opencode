#!/usr/bin/env bash
# Runs Go tests for internal/... with the race detector and fails when total
# statement coverage is below the threshold (default 80).
set -euo pipefail

threshold="${GO_COVERAGE_THRESHOLD:-80}"
profile="${GO_COVERAGE_PROFILE:-coverage.out}"

pkgs=$(go list ./internal/... 2>/dev/null || true)
if [ -z "$pkgs" ]; then
  echo "go-coverage: no packages under ./internal" >&2
  exit 1
fi

# shellcheck disable=SC2086
go test -race -count=1 -covermode=atomic -coverprofile="$profile" $pkgs

total=$(go tool cover -func="$profile" | awk '/^total:/ {sub("%", "", $3); print $3}')
echo "go-coverage: total ${total}% (threshold ${threshold}%)"

if awk -v t="$total" -v min="$threshold" 'BEGIN { exit !(t + 0 < min + 0) }'; then
  echo "go-coverage: FAIL, coverage ${total}% is below ${threshold}%" >&2
  exit 1
fi
echo "go-coverage: OK"
