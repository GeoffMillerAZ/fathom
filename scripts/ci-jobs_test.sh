#!/usr/bin/env bash
# ci-jobs_test.sh — the Linux workflow runs the whole gate, each part once
# (HK-9). `task test` reads TEST_PART, and scripts/test-pkgs.sh `parts`
# names the values that together are the whole step: none (validate:unleased's
# other steps), shards, lang-shards:1 .. lang-shards:M, pkgs:1 .. pkgs:N. This test reads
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
# but `validate` has "validate" in its name. And nothing in a job that runs a
# gate task may drop a part or hide a red one (round 2): no matrix `exclude:`
# or `include:`, no `continue-on-error`, no job-level `if:`, no step `if:`
# but the reporting step's exact `if: always()`, no run text with `||`,
# `; true` or `set +e`, and each gate command is a one-line `run:` equal to
# one of the expected lines (GATE_RUNS). Mutated fixtures prove each rule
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

# Round 2: the gate command lines, exactly (the one-job shape, the steps job
# and the test matrix), and the one step in a gate job that may carry an
# if: (exactly `if: always()`): the test job's reporting step.
GATE_RUNS='task validate:unleased --output prefixed
task validate:unleased TEST_PART=none --output prefixed
task test TEST_PART=${{ matrix.part }} --output prefixed'
ALWAYS_STEP='Skipped tests and gate-time summary'

# facts WORKFLOW — "job<TAB>fact<TAB>value" lines for the jobs under `jobs:`.
facts() {
  awk '
    function out(k, v) { if (job != "") printf "%s\t%s\t%s\n", job, k, v }
    # A step ends at the next step, job or top-level key: its if: (with its
    # name) is a fact then, so the name may come before or after the if:.
    # runtext: a gate command anywhere in a run makes the job a gate job, and
    # a run that could hide a red exit is a fact ("||", "; true", "set +e").
    function runtext(t) {
      if (t ~ /(^|[^A-Za-z0-9_:-])task (validate:unleased|test)([ \t]|$)/) out("gate", 1)
      if (t ~ /\|\|/ || t ~ /;[ \t]*true([ \t;]|$)/ || t ~ /set[ \t]+\+[a-zA-Z]*e/) out("hide", t)
    }
    function flush() { if (instep && stepif != "") out("stepif", stepname " if: " stepif); instep = 0; stepname = ""; stepif = ""; inblock = 0 }
    function items(k, s, n, a, i) {
      sub(/^[^[]*\[/, "", s); sub(/\].*$/, "", s)
      n = split(s, a, ",")
      for (i = 1; i <= n; i++) { gsub(/^[ \047"]+|[ \047"]+$/, "", a[i]); if (a[i] != "") out(k, a[i]) }
    }
    /^[ \t]*#/ { next }
    /^[a-z]/ { flush(); injobs = ($0 ~ /^jobs:/); job = ""; if ($0 ~ /^name: /) { v = $0; sub(/^name: */, "", v); printf "\tworkflow-name\t%s\n", v } ; next }
    injobs && /^  [A-Za-z0-9_-]+:[ \t]*$/ { flush(); job = $1; sub(/:$/, "", job); out("job", job); next }
    job == "" { next }
    # A run: block scalar: its lines (indented past the run: key) are run text.
    inblock && ((match($0, /^ */) && RLENGTH > blockindent) || $0 ~ /^[ \t]*$/) { runtext($0) }
    inblock && !((match($0, /^ */) && RLENGTH > blockindent) || $0 ~ /^[ \t]*$/) { inblock = 0 }
    /^      - / { flush(); instep = 1 }
    instep && /^      (- |  )name: / { v = $0; sub(/^      (- |  )name: */, "", v); stepname = v }
    instep && /^      (- |  )if: / { v = $0; sub(/^      (- |  )if: */, "", v); stepif = v }
    /^    if: / { v = $0; sub(/^    if: */, "", v); out("jobif", v) }
    /^[ \t]*(exclude|include):/ { v = $0; sub(/^[ \t]*/, "", v); out("matrixedit", v) }
    /continue-on-error:/ { out("coe", 1) }
    /^ *(- )?run: *[|>][-+]?[ \t]*$/ { inblock = 1; match($0, /^ */); blockindent = RLENGTH; out("runblock", 1); next }
    /^ *(- )?run: / { v = $0; sub(/^ *(- )?run: */, "", v); out("run", v); runtext(v) }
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
    END { flush() }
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
  [ -n "$gatejobs" ] || { echo "no job runs a gate task"; return 1; }
  # Round 2: in a gate job nothing may drop a part or hide a red one.
  for j in $gatejobs; do
    [ -z "$(fact "$j" matrixedit)" ] || { echo "gate job $j has a matrix $(fact "$j" matrixedit | head -n1) (a part could be dropped or added)"; return 1; }
    [ -z "$(fact "$j" coe)" ] || { echo "gate job $j has continue-on-error (a red part could pass)"; return 1; }
    [ -z "$(fact "$j" jobif)" ] || { echo "gate job $j has a job-level if: $(fact "$j" jobif | head -n1)"; return 1; }
    got="$(fact "$j" stepif | grep -vxF -- "$ALWAYS_STEP if: always()" || true)"
    [ -z "$got" ] || { echo "gate job $j has a step if: other than '$ALWAYS_STEP' if: always(): $(head -n1 <<<"$got")"; return 1; }
    [ -z "$(fact "$j" hide)" ] || { echo "gate job $j has a run that can hide a red exit: $(fact "$j" hide | head -n1)"; return 1; }
    got="$(fact "$j" run | grep -E '(^|[^A-Za-z0-9_:-])task (validate:unleased|test)([[:space:]]|$)' || true)"
    while IFS= read -r line; do
      [ -n "$line" ] || continue
      grep -qxF -- "$line" <<<"$GATE_RUNS" || { echo "gate job $j runs '$line', not one of the expected gate command lines"; return 1; }
    done <<<"$got"
    n="$(fact "$j" gate | wc -l | tr -d ' ')"
    [ "$n" = "$(grep -c . <<<"$got" || true)" ] || { echo "gate job $j runs a gate task outside a one-line run: (a run block or a changed line)"; return 1; }
  done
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
        part: [shards, 'lang-shards:1', 'lang-shards:2', 'pkgs:1', 'pkgs:2', 'pkgs:3', 'pkgs:4']
    steps:
      - name: Install the pinned gate tools
        run: true
      - name: Put a fathom binary on PATH
        run: true
      - name: task test, one part
        env:
          TMPDIR: ${{ runner.temp }}
          GOFLAGS: -timeout=30m
          FATHOM_TEST_SHARDS_TIMEOUT: 30m0s
          FATHOM_GATE_TIME_DIR: ${{ runner.temp }}/gate-time
        run: task test TEST_PART=${{ matrix.part }} --output prefixed
      - name: Skipped tests and gate-time summary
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
while [ "$k" -le "$(bash "${SCRIPT_DIR}/test-pkgs.sh" lang-count)" ]; do
  items="${items}, 'lang-shards:${k}'"
  k=$((k + 1))
done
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
mutate 'a lang-shards part missing' 's/, .lang-shards:1.//'
mutate 'a lang-shards part twice' 's/, (.lang-shards:1.)/, $1, $1/'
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
# Round 2: edits that drop a part or hide a red one.
mutate 'a matrix exclude of a part' "s/(\n        part: \\[[^\n]*)/\$1\n        exclude:\n          - part: 'pkgs:${n}'/"
mutate 'a matrix include' "s/(\n        part: \\[[^\n]*)/\$1\n        include:\n          - part: shards\n            extra: 1/"
mutate 'an if: on the task test step' "s/(\n      - name: task test, one part\n)/\$1        if: matrix.part != 'pkgs:${n}'\n/"
mutate 'an if: on the steps job run step' 's/(\n      - name: steps\n)/$1        if: github.event_name == '"'push'"'\n/'
mutate 'an if: on a gate job' 's/(\n  test:\n)/$1    if: false\n/'
mutate '|| true on the task test line' 's/(run: task test [^\n]*)/$1 || true/'
mutate '|| on the steps line' 's/(run: task validate:unleased [^\n]*)/$1 || echo red/'
mutate '; true on the task test line' 's/(run: task test [^\n]*)/$1; true/'
mutate 'set +e before the task test line' 's/run: (task test [^\n]*)/run: |\n          set +e\n          $1/'
mutate 'set +e in a gate job step' 's/(\n      - name: Put a fathom binary on PATH\n        run: )true/$1|\n          set +e\n          true/'
mutate 'continue-on-error on a gate job' 's/(\n  test:\n)/$1    continue-on-error: true\n/'
mutate 'continue-on-error on the run step' 's/(\n      - name: task test, one part\n)/$1        continue-on-error: true\n/'
mutate 'continue-on-error on the steps run step' 's/(\n      - name: steps\n)/$1        continue-on-error: true\n/'
mutate 'the task test line changed' 's/run: task test TEST_PART=\$\{\{ matrix.part \}\} --output prefixed/run: task test TEST_PART=\${{ matrix.part }} --output prefixed -- -short/'
mutate 'the task test line in a run block' 's/run: (task test [^\n]*)/run: |\n          $1/'
mutate 'the always step renamed' 's/- name: Skipped tests and gate-time summary/- name: Report/'

echo "ci-jobs test: ok ($(tr '\n' ' ' <<<"$parts")each once)"
