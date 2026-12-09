#!/usr/bin/env bash
# Fails when any layer of an image holds a secret or data file:
#   scripts/check-image.sh <image>
# Every layer is listed, not just the final filesystem, because a file deleted
# in a later layer still ships in the earlier one.
set -euo pipefail

image="${1:?usage: check-image.sh <image>}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

docker save "$image" -o "$work/image.tar"
mkdir "$work/image"
tar -xf "$work/image.tar" -C "$work/image"

# Layers are tar files inside the saved image (blobs/sha256/* or */layer.tar);
# config and manifest blobs are JSON and fail tar -t, so they are skipped.
: >"$work/paths"
while IFS= read -r -d '' blob; do
  if tar -tf "$blob" >"$work/list" 2>/dev/null; then
    cat "$work/list" >>"$work/paths"
  fi
done < <(find "$work/image" -type f \( -path '*/blobs/sha256/*' -o -name layer.tar \) -print0)

if [ ! -s "$work/paths" ]; then
  echo "check-image: no layer contents found in $image" >&2
  exit 2
fi

forbidden='(^|/)\.env($|\.)|(^|/)[^/]*\.db(-wal|-shm|-journal)?$|(^|/)\.git(/|$)|(^|/)coverage/|(^|/)playwright-report/|(^|/)test-results/|(^|/)e2e/\.auth/'
found="$(grep -E "$forbidden" "$work/paths" | grep -vE '(^|/)\.env\.example$' | sort -u || true)"
if [ -n "$found" ]; then
  echo "check-image: forbidden paths in $image:" >&2
  echo "$found" >&2
  exit 1
fi
echo "check-image: $image OK ($(wc -l <"$work/paths") paths checked)"
