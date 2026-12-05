#!/usr/bin/env bash
# ci-jobs_test.sh — the Linux workflow runs the whole gate, each part once
# (HK-9). `task test` reads TEST_PART, and scripts/test-pkgs.sh `parts`
# names the values that together are the whole step: none (validate:unleased's
# other steps), shards, pkgs:1 .. pkgs:N. This test reads
# .github/workflows/ci.yml and fails unless its jobs cover every one of them
# exactly once: a `run: task validate:unleased` with no TEST_PART covers them
# all, a `run:` line's `TEST_PART=X` covers X, and a matrix `part: [...]`
# line covers each item (comments and step names count for nothing).
# So a package or step added later reaches CI with no workflow edit, and a
# part added to test-pkgs.sh fails here until the workflow runs it. When the
# gate is split over jobs, it also holds: every gate job installs the pinned
# tools and puts fathom on PATH and sets TMPDIR, GOFLAGS and
# FATHOM_TEST_SHARDS_TIMEOUT; every test job prints its skipped tests and its
# gate-time summary under `if: always()`; every job but commit-messages has a
# 60-minute timeout; and the `validate` job ("task validate (Linux)") runs
# `if: always()`, needs every job but commit-messages and decides through
# scripts/ci-aggregate.sh. In either shape the workflow is named ci and no job
# but `validate` has "validate" in its name. Mutated fixtures prove each rule
# fails. Run by `task scripts-check`.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd -P)"
WORKFLOW="${ROOT}/.github/workflows/ci.yml"

fail() {
  echo "ci-jobs test: $*" >&2
  exit 1
}

scratch="$(mktemp -d "${TMPDIR:-/tmp}/fathom-ci-jobs-test.XXXXXX")"
trap 'rm -rf "$scratch"' EXIT
export LC_ALL=C

parts="$(bash "${SCRIPT_DIR}/test-pkgs.sh" parts)" || fail "test-pkgs.sh parts failed"

# facts WORKFLOW — "job<TAB>fact<TAB>value" lines for the jobs under `jobs:`.
facts() {
  awk '
    function out(k, v) { if (job != "") printf "%s\t%s\t%s\n", job, k, v }
    function items(k, s, n, a, i) {
      sub(/^[^[]*\[/, "", s); sub(/\].*$/, "", s)
      n = split(s, a, ",")
      for (i = 1; i <= n; i++) { gsub(/^[ \047"]+|[ \047"]+$/, "", a[i]); if (a[i] != "") out(k, a[i]) }
    }
    /^[ \t]*#/ { next }
    /^[a-z]/ { injobs = ($0 ~ /^jobs:/); job = ""; if ($0 ~ /^name: /) { v = $0; sub(/^name: */, "", v); printf "\tworkflow-name\t%s\n", v } ; next }
    injobs && /^  [A-Za-z0-9_-]+:[ \t]*$/ { job = $1; sub(/:$/, "", job); out("job", job); next }
    job == "" { next }
    /^    name: / { v = $0; sub(/^    name: */, "", v); out("name", v) }
    /^    needs: / { items("needs", $0) }
    /^    if: always\(\)[ \t]*$/ { out("always", 1) }
    /^    timeout-minutes: / { v = $0; sub(/^.*: */, "", v); out("timeout", v) }
    /^        part: \[/ { items("part", $0) }
    /run: .*TEST_PART=/ {
      s = $0
      while (match(s, /TEST_PART=[^ \t"\047]+/)) {
        v = substr(s, RSTART + 10, RLENGTH - 10)
        if (v !~ /^\$/) out("testpart", v)
        s = substr(s, RSTART + RLENGTH)
      }
    }
    /run: task validate:unleased/ && !/TEST_PART=/ { out("cover-all", 1) }
    /run: task (validate:unleased|test)([ \t]|$)/ { out("gate", 1) }
    /run: task test / { out("tasktest", 1) }
    /- name: Install the pinned gate tools$/ { out("install", 1) }
    /- name: Put a fathom binary on PATH$/ { out("fathombin", 1) }
    /^          TMPDIR: \$\{\{ runner.temp \}\}$/ { out("tmpdir", 1) }
    /^          GOFLAGS: -timeout=30m$/ { out("goflags", 1) }
    /^          FATHOM_TEST_SHARDS_TIMEOUT: 30m0s$/ { out("shardstimeout", 1) }
    /^          FATHOM_GATE_TIME_DIR: / { out("gtdir", 1) }
    /^        if: always\(\)/ { stepalways = 1 }
    /^      - / { stepalways = 0 }
    /bash scripts\/gate-time.sh skips/ { out("skips", stepalways) }
    /bash scripts\/gate-time.sh summary/ { out("summary", stepalways) }
    /bash scripts\/ci-aggregate.sh/ { out("aggregate", 1) }
    /CI_NEEDS: \$\{\{ toJSON\(needs\) \}\}/ { out("cineeds", 1) }
  ' "$1"
}

# check WORKFLOW — every rule above; prints the first broken one and fails.
check() {
  local wf="$1" f jobs gatejobs covered j want got
  f="$(facts "$wf")"
  fact() { awk -F'\t' -v j="$1" -v k="$2" '$1 == j && $2 == k { print $3 }' <<<"$f"; }
  [ "$(awk -F'\t' '$2 == "workflow-name" { print $3 }' <<<"$f")" = ci ] || { echo "the workflow is not named ci"; return 1; }
  jobs="$(awk -F'\t' '$2 == "job" { print $3 }' <<<"$f")"
  for j in $jobs; do
    [ "$j" = validate ] && continue
    case "$(fact "$j" name)" in *[Vv]alidate*) echo "job $j has validate in its name"; return 1 ;; esac
  done
  grep -qx validate <<<"$jobs" || { echo "no job validate"; return 1; }
  [ "$(fact validate name)" = 'task validate (Linux)' ] || { echo "job validate is not named 'task validate (Linux)'"; return 1; }

  # Coverage: each part exactly once.
  covered="$(
    awk -F'\t' '$2 == "testpart" || $2 == "part" { print $3 }' <<<"$f"
    n="$(awk -F'\t' '$2 == "cover-all"' <<<"$f" | wc -l | tr -d ' ')"
    while [ "$n" -gt 0 ]; do
      printf '%s\n' "$parts"
      n=$((n - 1))
    done
  )"
  want="$(sort <<<"$parts")"
  got="$(grep -v '^$' <<<"$covered" | sort || true)"
  [ "$got" = "$want" ] || {
    echo "the jobs do not cover each TEST_PART exactly once (< want, > workflow):"
    diff <(echo "$want") <(echo "$got") || true
    return 1
  }

  gatejobs="$(awk -F'\t' '$2 == "gate" { print $1 }' <<<"$f" | sort -u)"
  if [ "$gatejobs" = validate ]; then
    return 0 # the gate as one job: validate runs task validate:unleased itself
  fi
  grep -qx validate <<<"$gatejobs" && { echo "job validate runs a gate task but is not the only gate job"; return 1; }
  for j in $gatejobs; do
    for k in install fathombin tmpdir goflags shardstimeout; do
      [ -n "$(fact "$j" "$k")" ] || { echo "gate job $j lacks $k"; return 1; }
    done
    if [ -n "$(fact "$j" tasktest)" ]; then
      [ -n "$(fact "$j" gtdir)" ] || { echo "test job $j sets no FATHOM_GATE_TIME_DIR"; return 1; }
      [ "$(fact "$j" skips)" = 1 ] || { echo "test job $j prints no skipped tests under if: always()"; return 1; }
      [ "$(fact "$j" summary)" = 1 ] || { echo "test job $j prints no gate-time summary under if: always()"; return 1; }
    fi
  done
  for j in $jobs; do
    [ "$j" = commit-messages ] && continue
    [ "$(fact "$j" timeout)" = 60 ] || { echo "job $j has no 60-minute timeout"; return 1; }
  done
  [ "$(fact validate always)" = 1 ] || { echo "job validate does not run if: always()"; return 1; }
  [ -n "$(fact validate aggregate)" ] && [ -n "$(fact validate cineeds)" ] || { echo "job validate does not decide through scripts/ci-aggregate.sh over toJSON(needs)"; return 1; }
  want="$(grep -vx -e validate -e commit-messages <<<"$jobs" | sort)"
  got="$(fact validate needs | sort)"
  [ "$got" = "$want" ] || {
    echo "job validate must need every job but commit-messages (< want, > needs):"
    diff <(echo "$want") <(echo "$got") || true
    return 1
  }
}

# The real workflow passes.
out="$(check "$WORKFLOW")" || fail ".github/workflows/ci.yml: $out"

# A split fixture passes, and each mutation of it fails.
split="${scratch}/split.yml"
cat >"$split" <<'YML'
name: ci

on:
  pull_request:

jobs:
  commit-messages:
    name: Commit message policy
    runs-on: ubuntu-latest
    steps:
      - run: true

  steps:
    name: gate steps (Linux)
    timeout-minutes: 60
    steps:
      - name: Install the pinned gate tools
        run: true
      - name: Put a fathom binary on PATH
        run: true
      - name: steps
        env:
          TMPDIR: ${{ runner.temp }}
          GOFLAGS: -timeout=30m
          FATHOM_TEST_SHARDS_TIMEOUT: 30m0s
        run: task validate:unleased TEST_PART=none --output prefixed

  test:
    name: gate tests ${{ matrix.part }} (Linux)
    timeout-minutes: 60
    strategy:
      fail-fast: false
      matrix:
        part: [shards, 'pkgs:1', 'pkgs:2']
    steps:
      - name: Install the pinned gate tools
        run: true
      - name: Put a fathom binary on PATH
        run: true
      - name: tests
        env:
          TMPDIR: ${{ runner.temp }}
          GOFLAGS: -timeout=30m
          FATHOM_TEST_SHARDS_TIMEOUT: 30m0s
          FATHOM_GATE_TIME_DIR: ${{ runner.temp }}/gate-time
        run: task test TEST_PART=${{ matrix.part }} --output prefixed
      - name: summary
        if: always()
        run: |
          bash scripts/gate-time.sh skips
          bash scripts/gate-time.sh summary

  validate:
    name: task validate (Linux)
    needs: [steps, test]
    if: always()
    timeout-minutes: 60
    steps:
      - name: decide
        env:
          CI_NEEDS: ${{ toJSON(needs) }}
        run: bash scripts/ci-aggregate.sh
YML
# The fixture's matrix must match the real part count.
n="$(bash "${SCRIPT_DIR}/test-pkgs.sh" count)"
items="shards"
k=1
while [ "$k" -le "$n" ]; do
  items="${items}, 'pkgs:${k}'"
  k=$((k + 1))
done
sed -i.bak "s/^        part: \[.*\]$/        part: [${items}]/" "$split" && rm -f "${split}.bak"
out="$(check "$split")" || fail "the split fixture must pass: $out"

# mutate LABEL PERL — the split fixture through one perl -0pe substitution
# (perl, not sed: one expression on macOS and Linux) must fail the check,
# with the substitution having changed the fixture.
mutate() {
  local label="$1" expr="$2" m="${scratch}/m.yml" out
  perl -0pe "$expr" "$split" >"$m"
  ! cmp -s "$m" "$split" || fail "$label: the mutation changed nothing"
  if out="$(check "$m")"; then
    fail "$label must fail"
  fi
  [ -z "${CI_JOBS_TEST_VERBOSE:-}" ] || echo "ci-jobs test: $label -> $out"
}
mutate 'a part missing' "s/, 'pkgs:${n}'\\]/]/"
mutate 'a part twice' 's/part: \[shards, /part: [shards, shards, /'
mutate 'none missing' 's/ TEST_PART=none//; s/task validate:unleased/task validate:unleased TEST_PART=shards/'
mutate 'the whole gate beside the parts' 's/task validate:unleased TEST_PART=none/task validate:unleased/'
mutate 'validate not needing test' 's/needs: \[steps, test\]/needs: [steps]/'
mutate 'validate needing commit-messages' 's/needs: \[steps, test\]/needs: [commit-messages, steps, test]/'
mutate 'validate without always' 's/\n    if: always\(\)\n/\n/'
mutate 'validate without the aggregator' 's/run: bash scripts\/ci-aggregate.sh/run: true/'
mutate 'another job named validate' 's/name: gate steps \(Linux\)/name: validate steps (Linux)/'
mutate 'validate renamed' 's/name: task validate \(Linux\)/name: gate (Linux)/'
mutate 'the workflow renamed' 's/^name: ci$/name: gate/m'
mutate 'a gate job without the pinned tools' 's/- name: Install the pinned gate tools/- name: Install tools/'
mutate 'a gate job without fathom on PATH' 's/- name: Put a fathom binary on PATH/- name: Build fathom/'
mutate 'a test job without TMPDIR' 's/(\n          TMPDIR: [^\n]*)(.*?)\n          TMPDIR: [^\n]*/$1$2/s'
mutate 'a test job without GOFLAGS' 's/(\n          GOFLAGS: [^\n]*)(.*?)\n          GOFLAGS: [^\n]*/$1$2/s'
mutate 'a test job without FATHOM_GATE_TIME_DIR' 's/\n          FATHOM_GATE_TIME_DIR: [^\n]*//'
mutate 'a test job without its skips' 's/\n          bash scripts\/gate-time.sh skips//'
mutate 'a test job summary without always' 's/\n        if: always\(\)//'
mutate 'a job without the 60-minute timeout' 's/timeout-minutes: 60/timeout-minutes: 90/'

echo "ci-jobs test: ok ($(tr '\n' ' ' <<<"$parts")each once)"
