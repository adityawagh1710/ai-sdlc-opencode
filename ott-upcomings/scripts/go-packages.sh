#!/usr/bin/env bash
# Prints the Go packages every Go gate checks (vet, golangci-lint, govulncheck
# and the CodeQL build): import paths by default, directories with --dirs.
# Bracketed Next.js route folders such as app/api/releases/[id] are not valid
# Go import paths; they are skipped with a note on stderr and compiled by
# next build instead. Any other go list error fails the script, so no gate
# silently checks fewer packages.
set -euo pipefail
cd "$(dirname "$0")/.."

mode=path
case "${1:-}" in
  '') ;;
  --dirs) mode=dir ;;
  *)
    echo "usage: $0 [--dirs]" >&2
    exit 2
    ;;
esac

# Fields are split on the non-whitespace \x1f so empty fields (go list gives
# no Dir for an invalid import path) are kept rather than collapsed.
listing=$(go list -e -f '{{.ImportPath}}{{"\x1f"}}{{.Dir}}{{"\x1f"}}{{if .Error}}{{printf "%q" .Error.Err}}{{end}}' ./internal/... ./app/...)

failed=0
pkgs=()
while IFS=$'\x1f' read -r path dir err; do
  [ -n "$path" ] || continue
  if [ -z "$err" ]; then
    if [ "$mode" = dir ]; then pkgs+=("$dir"); else pkgs+=("$path"); fi
  elif [[ "$path" == *'['* && "$err" == *'malformed import path'* ]]; then
    echo "go-packages: skipped ${path#*/} (bracketed route folder, compiled by next build)" >&2
  else
    echo "go-packages: $path: $err" >&2
    failed=1
  fi
done <<<"$listing"

if [ "$failed" -ne 0 ]; then
  exit 1
fi
if [ "${#pkgs[@]}" -eq 0 ]; then
  echo "go-packages: no Go packages found" >&2
  exit 1
fi
printf '%s\n' "${pkgs[@]}"
