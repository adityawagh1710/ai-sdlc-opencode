#!/usr/bin/env bash
# Go gate self-test: proves every Go gate still fails, for the expected reason,
# on planted bad code. It works in a throwaway detached worktree of
# SELFTEST_REF (default HEAD), so the real checkout is never touched:
#   1. baseline: every gate must pass on the clean tree;
#   2. per gate: reset the tree, plant one canary, run the gate, and require a
#      non-zero exit plus the gate's marker in its output.
# Exits non-zero if any gate passes, fails for another reason, or the baseline
# is broken. See docs/quality.md.
set -euo pipefail

app_dir=$(cd "$(dirname "$0")/.." && pwd)
repo=$(git -C "$app_dir" rev-parse --show-toplevel)
app_rel=${app_dir#"$repo"}
app_rel=${app_rel#/}
ref=${SELFTEST_REF:-HEAD}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/go-gates-selftest.XXXXXX")
wt="$tmp/wt"
trap 'git -C "$repo" worktree remove --force "$wt" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT

git -C "$repo" worktree add --detach --quiet "$wt" "$ref"
cd "$wt/$app_rel"
echo "selftest: $(git rev-parse --short HEAD) ($ref), $(go version | cut -d' ' -f3)"

gates=(gofmt vet:go lint:go coverage:go vuln:go)

# run_gate <gate> <log>: runs the gate exactly as CI does, returns its exit code.
run_gate() {
  local rc=0
  case "$1" in
    gofmt) bash -c 'out=$(gofmt -l internal app); [ -z "$out" ] || { echo "$out"; exit 1; }' >"$2" 2>&1 || rc=$? ;;
    *) npm run --silent "$1" >"$2" 2>&1 || rc=$? ;;
  esac
  return "$rc"
}

reset_tree() {
  git checkout --quiet -- .
  git clean -fdq
}

canary_dir=internal/selftestcanary
canary=$canary_dir/canary.go

plant() {
  mkdir -p "$canary_dir"
  case "$1" in
    gofmt)
      printf 'package selftestcanary\n\nfunc  Unformatted()  int { return 1 }\n' >"$canary"
      ;;
    vet:go)
      printf 'package selftestcanary\n\nimport "fmt"\n\nfunc Mismatch() string {\n\treturn fmt.Sprintf("%%d", "not-an-int")\n}\n' >"$canary"
      ;;
    lint:go)
      printf 'package selftestcanary\n\nimport (\n\t"crypto/md5"\n\t"os"\n)\n\nfunc Weak(b []byte, path string) [16]byte {\n\tos.Remove(path)\n\treturn md5.Sum(b)\n}\n' >"$canary"
      ;;
    coverage:go)
      # As many untested statements as the baseline has, so coverage halves.
      {
        printf 'package selftestcanary\n\nfunc Padding(x int) int {\n'
        for ((i = 1; i <= baseline_statements; i++)); do printf '\tx += %d\n' "$i"; done
        printf '\treturn x\n}\n'
      } >"$canary"
      ;;
    vuln:go)
      # GO-2022-1059: language.ParseAcceptLanguage DoS, fixed in x/text v0.3.8.
      printf 'package selftestcanary\n\nimport "golang.org/x/text/language"\n\nfunc Langs(s string) int {\n\ttags, _, _ := language.ParseAcceptLanguage(s)\n\treturn len(tags)\n}\n' >"$canary"
      if ! go get golang.org/x/text@v0.3.7 >"$logs/vuln-go-get.log" 2>&1; then
        echo "selftest: could not downgrade golang.org/x/text for the vuln:go canary" >&2
        cat "$logs/vuln-go-get.log" >&2
        exit 1
      fi
      ;;
  esac
}

# Every listed marker must appear in the failing gate's output.
markers() {
  case "$1" in
    gofmt) echo "$canary" ;;
    vet:go) echo "wrong type" ;;
    lint:go) printf '%s\n' G401 errcheck ;;
    coverage:go) echo "below 80%" ;;
    vuln:go) echo GO-2022-1059 ;;
  esac
}

logs="$tmp/logs"
mkdir -p "$logs"
log_of() { echo "$logs/${2}-${1//:/_}.log"; }

echo "selftest: baseline (every gate must pass on the clean tree)"
baseline_ok=1
for gate in "${gates[@]}"; do
  log=$(log_of "$gate" baseline)
  if run_gate "$gate" "$log"; then
    printf '  %-12s pass\n' "$gate"
  else
    printf '  %-12s FAIL (a failing baseline proves nothing)\n' "$gate"
    tail -n 15 "$log" | sed 's/^/    | /'
    baseline_ok=0
  fi
done
if [ "$baseline_ok" -ne 1 ]; then
  echo "selftest: baseline failed; fix the gates above first" >&2
  exit 1
fi
baseline_statements=$(awk 'NR > 1 { n += $2 } END { print n + 0 }' coverage.out)
if [ "$baseline_statements" -lt 1 ]; then
  echo "selftest: could not read the statement count from coverage.out" >&2
  exit 1
fi

echo "selftest: canaries (every gate must fail for the expected reason)"
status=0
for gate in "${gates[@]}"; do
  reset_tree
  plant "$gate"
  log=$(log_of "$gate" canary)
  if run_gate "$gate" "$log"; then
    printf '  %-12s FAIL: gate passed on its canary\n' "$gate"
    status=1
    continue
  fi
  missing=()
  while read -r marker; do
    grep -qF -- "$marker" "$log" || missing+=("$marker")
  done < <(markers "$gate")
  if [ "${#missing[@]}" -eq 0 ]; then
    printf '  %-12s failed as expected\n' "$gate"
  else
    printf '  %-12s FAIL: marker not found: %s\n' "$gate" "${missing[*]}"
    tail -n 15 "$log" | sed 's/^/    | /'
    status=1
  fi
done

if [ "$status" -eq 0 ]; then
  echo "selftest: OK, all ${#gates[@]} Go gates fail on bad code"
else
  echo "selftest: FAILED, at least one Go gate no longer catches its canary" >&2
fi
exit "$status"
