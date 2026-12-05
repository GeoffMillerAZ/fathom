#!/usr/bin/env bash
# ci-aggregate_test.sh — scripts/ci-aggregate.sh, the decision of the Linux
# workflow's `validate` job (HK-9): green only when every job it needs
# succeeded. Fixtures stand in for `${{ toJSON(needs) }}`: all success
# passes; a failure, a cancelled job, a skipped job, a job with no result,
# no needs at all, and input that is not a needs object each fail. Run by
# `task scripts-check`.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
AGG="${SCRIPT_DIR}/ci-aggregate.sh"

fail() {
  echo "ci-aggregate test: $*" >&2
  exit 1
}

[ -f "$AGG" ] || fail "scripts/ci-aggregate.sh is missing"
command -v jq >/dev/null 2>&1 || {
  echo "ci-aggregate test: skipped -- jq is missing (the runner has it)"
  exit 0
}

ok='{"steps":{"result":"success","outputs":{}},"test":{"result":"success","outputs":{}}}'
out="$(CI_NEEDS="$ok" bash "$AGG")" || fail "all success must pass:
$out"
grep -qx 'ci-aggregate: steps success' <<<"$out" || fail "the job lines must name each job and result:
$out"
grep -q '^ci-aggregate: ok' <<<"$out" || fail "a pass must say ok:
$out"

expect_fail() {
  local label="$1" needs="$2" out rc=0
  out="$(CI_NEEDS="$needs" bash "$AGG" 2>&1)" || rc=$?
  [ "$rc" -ne 0 ] || fail "$label must fail:
$out"
  grep -q '^ci-aggregate: FAIL' <<<"$out" || fail "$label must say FAIL:
$out"
}
expect_fail failure '{"steps":{"result":"success"},"test":{"result":"failure"}}'
expect_fail cancelled '{"steps":{"result":"cancelled"},"test":{"result":"success"}}'
expect_fail skipped '{"steps":{"result":"success"},"test":{"result":"skipped"}}'
expect_fail 'missing result' '{"steps":{"result":"success"},"test":{"outputs":{}}}'
expect_fail 'empty needs' '{}'
expect_fail 'no needs' ''
expect_fail 'not an object' '["success"]'
expect_fail 'not JSON' 'success'
echo "ci-aggregate test: ok"
