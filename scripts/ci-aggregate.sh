#!/usr/bin/env bash
# ci-aggregate.sh — the decision of the Linux workflow's `validate` job
# (.github/workflows/ci.yml, HK-9): the gate runs as several jobs, and
# `validate` ("task validate (Linux)", the name tools outside this
# repository read) is green only when every job it needs succeeded. A
# failed, cancelled or skipped job, a job with no result, or no needs at all
# is a failure. Input: CI_NEEDS, the workflow's `${{ toJSON(needs) }}`.
# Prints one "ci-aggregate: <job> <result>" line per job, sorted, then the
# verdict. scripts/ci-aggregate_test.sh proves it over fixtures.

set -euo pipefail
export LC_ALL=C

verdict() {
  echo "ci-aggregate: FAIL ($*)"
  exit 1
}

command -v jq >/dev/null 2>&1 || verdict "jq is missing"
needs="${CI_NEEDS:-}"
[ -n "$needs" ] || verdict "CI_NEEDS is empty: no needed job"
jq -e 'type == "object" and length > 0' >/dev/null 2>&1 <<<"$needs" || verdict "CI_NEEDS is not a non-empty needs object"
jq -r 'to_entries | sort_by(.key)[] | "ci-aggregate: \(.key) \(.value.result // "no-result")"' <<<"$needs"
bad="$(jq -r '[to_entries[] | select(.value.result != "success") | .key] | sort | join(", ")' <<<"$needs")"
[ -z "$bad" ] || verdict "not success: $bad"
echo "ci-aggregate: ok ($(jq -r 'length' <<<"$needs") jobs succeeded)"
