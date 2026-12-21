#!/usr/bin/env bash
# test-shards_test.sh — scripts/test-shards.sh, the cmd/fathom shard runner
# behind `task test`. Proves: the same list and weights give byte-identical
# shards (whatever order the list arrives in); the shards cover the list
# exactly; the largest shard weighs at most total/N plus the largest single
# weight; a test missing from the weights file gets the median weight; a
# failing shard fails the script and its output is shown; a shard pattern
# that selects other than its planned names fails the script; and the
# weights refresh keeps top-level tests only; and the gate's JSON branch
# (FATHOM_TEST_SHARDS_JSON_DIR, HK-5) passes and fails as the plain run does,
# shows a failing test's output and name as the plain run shows them, and
# writes a timing record per shard either way. Run by `task scripts-check`.
# A fake test binary stands in for the race build: nothing here compiles
# fathom (the JSON branch builds go's own cmd/test2json, as the gate does).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
SHARDS="${SCRIPT_DIR}/test-shards.sh"

fail() {
  echo "test-shards test: $*" >&2
  exit 1
}

[ -f "$SHARDS" ] || fail "scripts/test-shards.sh is missing"

scratch="$(mktemp -d "${TMPDIR:-/tmp}/fathom-test-shards-test.XXXXXX")"
trap 'rm -rf "$scratch"' EXIT
export LC_ALL=C

# Eleven weights (an odd count, so the median is one entry): in ms, floored
# at 1, sorted 1 10 500 1000 2000 3250 3250 4000 7000 12500 99000 — the
# median is 3250. TestGone and TestOld are in the file but not in the list.
weights="${scratch}/weights.tsv"
cat >"$weights" <<'W'
# package: github.com/geoffmilleraz/fathom/cmd/fathom
TestA	12.5
TestB	7
TestC	3.25
TestD	3.25
TestE	1
TestF	0.5
TestG	0.01
TestH	0
TestI	2
TestGone	99
TestOld	4
W
printf '%s\n' TestE TestNew1 TestA TestH TestC TestB TestNew2 TestG TestD TestF TestI >"${scratch}/list1"
printf '%s\n' TestI TestF TestD TestG TestNew2 TestB TestC TestH TestA TestNew1 TestE >"${scratch}/list2"
sort "${scratch}/list1" >"${scratch}/list.sorted"

for n in 1 2 3 4 20; do
  bash "$SHARDS" plan "${scratch}/list1" "$weights" "$n" >"${scratch}/plan1.$n" || fail "plan N=$n failed"
  bash "$SHARDS" plan "${scratch}/list2" "$weights" "$n" >"${scratch}/plan2.$n" || fail "plan N=$n (reordered list) failed"
  bash "$SHARDS" plan "${scratch}/list1" "$weights" "$n" >"${scratch}/plan3.$n"

  # 1. Deterministic: byte-identical across runs and list orders.
  cmp -s "${scratch}/plan1.$n" "${scratch}/plan3.$n" || fail "N=$n: two plans of the same input differ"
  cmp -s "${scratch}/plan1.$n" "${scratch}/plan2.$n" || fail "N=$n: the plan depends on the list's order:
$(diff "${scratch}/plan1.$n" "${scratch}/plan2.$n")"

  # 2. Exact cover: every listed name once, nothing else.
  cut -f3 "${scratch}/plan1.$n" | sort >"${scratch}/covered.$n"
  cmp -s "${scratch}/covered.$n" "${scratch}/list.sorted" || fail "N=$n: the shards do not cover the list exactly:
$(diff "${scratch}/list.sorted" "${scratch}/covered.$n")"
  awk -F'\t' -v n="$n" '$1 < 1 || $1 > n { bad = 1 } END { exit bad }' "${scratch}/plan1.$n" || fail "N=$n: a shard index is out of 1..$n"

  # 3. Balance: largest shard <= total/N + largest single weight.
  awk -F'\t' -v n="$n" '
    { load[$1] += $2; total += $2; if ($2 > max) max = $2 }
    END {
      top = 0; for (s in load) if (load[s] > top) top = load[s]
      if (top * n > total + n * max) { printf "largest shard %d ms > total %d/%d + max %d\n", top, total, n, max; exit 1 }
    }' "${scratch}/plan1.$n" || fail "N=$n: unbalanced"
done

# 4. Unknown tests weigh the median (3250 ms); known ones their own.
for t in TestNew1 TestNew2; do
  w=$(awk -F'\t' -v t="$t" '$3 == t { print $2 }' "${scratch}/plan1.4")
  [ "$w" = 3250 ] || fail "$t (not in the weights file) weighs ${w:-nothing}, want the median 3250"
done
[ "$(awk -F'\t' '$3 == "TestA" { print $2 }' "${scratch}/plan1.4")" = 12500 ] || fail "TestA must weigh its measured 12500 ms"
[ "$(awk -F'\t' '$3 == "TestH" { print $2 }' "${scratch}/plan1.4")" = 1 ] || fail "TestH (0 s) must weigh the 1 ms floor"

# The run: a fake test binary. -test.list prints the names its pattern
# matches (minus FAKE_HIDE, to simulate a pattern that loses a name);
# -test.run records each name it runs and fails FAKE_FAIL.
fake="${scratch}/fake.test"
cat >"$fake" <<'FAKE'
#!/usr/bin/env bash
names="TestA TestB TestC TestD TestE TestF TestG TestH TestI TestNew1 TestNew2 BenchmarkZ"
list="" run="" bad=0 verbose=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -test.list) list="$2"; shift 2 ;;
    -test.list=*) list="${1#*=}"; shift ;;
    -test.run) run="$2"; shift 2 ;;
    -test.run=*) run="${1#*=}"; shift ;;
    -test.v=*) verbose=1; echo "$1" >>"${FAKE_ARGS}"; shift ;;
    *) echo "$1" >>"${FAKE_ARGS}"; shift ;;
  esac
done
echo "$PWD" >>"${FAKE_CWD}"
if [ -n "$list" ]; then
  for n in $names; do
    if [[ "$n" =~ $list ]] && { [ "$list" = '.*' ] || [ "$n" != "${FAKE_HIDE:-}" ]; }; then echo "$n"; fi
  done
  exit 0
fi
for n in $names; do
  case "$n" in Benchmark*) continue ;; esac
  if [[ "$n" =~ $run ]]; then
    echo "$n" >>"${FAKE_RAN}"
    [ -z "$verbose" ] || echo "=== RUN   $n"
    if [ "$n" = "${FAKE_FAIL:-}" ]; then
      if [ -n "$verbose" ]; then
        # -v order: the test's output, then its --- FAIL line.
        echo "    fake_test.go:3: boom MARKER-$n"
        echo "--- FAIL: $n (0.00s)"
      else
        echo "--- FAIL: $n (0.00s)"
        echo "    fake_test.go:3: boom MARKER-$n"
      fi
      bad=1
    elif [ -n "$verbose" ]; then
      echo "--- PASS: $n (0.00s)"
    fi
  fi
done
if [ "$bad" = 1 ]; then echo FAIL; exit 1; fi
echo PASS
FAKE
chmod +x "$fake"
export FAKE_ARGS="${scratch}/args" FAKE_RAN="${scratch}/ran" FAKE_CWD="${scratch}/cwd"
export FATHOM_TEST_SHARDS_BIN="$fake" FATHOM_TEST_SHARDS_WEIGHTS="$weights" FATHOM_TEST_SHARDS=3

# A clean run: exit 0, every test ran exactly once, from the package
# directory, with go test's own flags, and each shard's wall time printed.
: >"$FAKE_ARGS"; : >"$FAKE_RAN"; : >"$FAKE_CWD"
bash "$SHARDS" >"${scratch}/ok.out" 2>&1 || fail "a passing run failed:
$(cat "${scratch}/ok.out")"
sort "$FAKE_RAN" | cmp -s - "${scratch}/list.sorted" || fail "the shards did not run each test exactly once:
$(sort "$FAKE_RAN" | diff "${scratch}/list.sorted" -)"
grep -qx -- '-test.paniconexit0' "$FAKE_ARGS" || fail "a shard ran without -test.paniconexit0"
grep -qE -- '^-test\.timeout=[0-9]+m[0-9]+s$' "$FAKE_ARGS" || fail "a shard ran without an explicit -test.timeout"
[ "$(sort -u "$FAKE_CWD")" = "$(cd "${SCRIPT_DIR}/../cmd/fathom" && pwd -P)" ] || fail "the binary did not run from cmd/fathom: $(sort -u "$FAKE_CWD")"
[ "$(grep -cE $'^ok  \t[^\t]+/cmd/fathom\t[0-9]+\\.[0-9]+s\tshard [1-3]/3' "${scratch}/ok.out")" = 3 ] || fail "want one ok line with a wall time per shard:
$(cat "${scratch}/ok.out")"

# With its default weights and no package argument, keep the legacy cwd and ok line.
: >"$FAKE_CWD"
(unset FATHOM_TEST_SHARDS_WEIGHTS; bash "$SHARDS") >"${scratch}/default.out" 2>&1 ||
  fail "the default invocation failed: $(cat "${scratch}/default.out")"
[ "$(sort -u "$FAKE_CWD")" = "$(cd "${SCRIPT_DIR}/../cmd/fathom" && pwd -P)" ] ||
  fail "the default invocation selected a different package"
grep -qE $'^ok  \t[^\t]+/cmd/fathom\t' "${scratch}/default.out" ||
  fail "the default invocation did not print the legacy ok line"

# 5. A failing shard fails the script and shows that shard's output.
: >"$FAKE_RAN"
set +e
FAKE_FAIL=TestC bash "$SHARDS" >"${scratch}/fail.out" 2>&1
rc=$?
set -e
[ "$rc" -ne 0 ] || fail "a failing shard must fail the script"
grep -q -- '--- FAIL: TestC (' "${scratch}/fail.out" || fail "the failing shard's output is not shown:
$(cat "${scratch}/fail.out")"
grep -q 'MARKER-TestC' "${scratch}/fail.out" || fail "the failing test's message is not shown"
grep -qE $'^FAIL\t[^\t]+/cmd/fathom\t' "${scratch}/fail.out" || fail "no go-test FAIL line for the package"
sort "$FAKE_RAN" | cmp -s - "${scratch}/list.sorted" || fail "a failing shard must not stop the other shards"

# 6. A shard whose pattern selects other than its planned names fails the
# run before any test runs (a test dropped or run twice).
: >"$FAKE_RAN"
set +e
FAKE_HIDE=TestB bash "$SHARDS" >"${scratch}/drop.out" 2>&1
rc=$?
set -e
[ "$rc" -ne 0 ] || fail "a shard pattern that drops TestB must fail the run"
grep -q 'TestB' "${scratch}/drop.out" || fail "the dropped test is not named:
$(cat "${scratch}/drop.out")"
[ ! -s "$FAKE_RAN" ] || fail "no test may run when the shard selection is wrong"

# 8. The gate's JSON branch (HK-5: FATHOM_TEST_SHARDS_JSON_DIR, set by
# `task test` inside validate:unleased). The same shards run under
# -test.v=test2json through go's own cmd/test2json (built from the Go build
# cache), each shard's events are kept as test.fathom.shard-<i>.json, and a failing
# shard's log is those events rendered back by scripts/gate-time.sh. Needs jq
# and go (the branch itself falls back to the plain run without them).
if command -v jq >/dev/null 2>&1 && command -v go >/dev/null 2>&1; then
  # 8a. Every shard passes: exit 0, the same ok lines, a record per shard
  # whose package ends in pass, and no FAIL anywhere.
  jd="${scratch}/json-ok"
  : >"$FAKE_RAN"
  FATHOM_TEST_SHARDS_JSON_DIR="$jd" bash "$SHARDS" >"${scratch}/json-ok.out" 2>&1 || fail "a passing JSON run failed:
$(cat "${scratch}/json-ok.out")"
  grep -qx -- '-test.v=test2json' "$FAKE_ARGS" || fail "the JSON branch did not run the shards with -test.v=test2json"
  sort "$FAKE_RAN" | cmp -s - "${scratch}/list.sorted" || fail "the JSON run did not run each test exactly once"
  [ "$(grep -cE $'^ok  \t[^\t]+/cmd/fathom\t[0-9]+\\.[0-9]+s\tshard [1-3]/3' "${scratch}/json-ok.out")" = 3 ] || fail "JSON run: want one ok line per shard:
$(cat "${scratch}/json-ok.out")"
  ! grep -q 'FAIL' "${scratch}/json-ok.out" || fail "a passing JSON run printed FAIL:
$(cat "${scratch}/json-ok.out")"
  for i in 1 2 3; do
    rec="${jd}/test.fathom.shard-$i.json"
    [ -s "$rec" ] || fail "a passing JSON run wrote no timing record for shard $i"
    [ "$(jq -r 'select(.Test == null and .Action != "output" and .Action != "start") | .Action' "$rec")" = pass ] || fail "shard $i's record does not end its package in pass:
$(cat "$rec")"
  done
  jq -r 'select(.Action == "pass" and .Test != null and .Elapsed != null) | .Test' "$jd"/test.fathom.shard-*.json | sort |
    cmp -s - "${scratch}/list.sorted" || fail "the records do not time every test exactly once"

  # 8b. A failing shard: the failing status, the failing test's output and
  # name as the plain run shows them (case 5), the package FAIL line, and
  # still a timing record that names the failure.
  jd="${scratch}/json-fail"
  : >"$FAKE_RAN"
  set +e
  FAKE_FAIL=TestC FATHOM_TEST_SHARDS_JSON_DIR="$jd" bash "$SHARDS" >"${scratch}/json-fail.out" 2>&1
  rc=$?
  set -e
  [ "$rc" -ne 0 ] || fail "a failing shard must fail the JSON run"
  sed -n '/^--- FAIL: TestC (/,/MARKER-TestC/p' "${scratch}/fail.out" >"${scratch}/fail.plain"
  sed -n '/^--- FAIL: TestC (/,/MARKER-TestC/p' "${scratch}/json-fail.out" >"${scratch}/fail.json"
  [ -s "${scratch}/fail.plain" ] || fail "case 5 shows no failing test to compare against"
  cmp -s "${scratch}/fail.plain" "${scratch}/fail.json" || fail "the JSON run shows the failing test differently from the plain run:
$(diff "${scratch}/fail.plain" "${scratch}/fail.json")
--- the JSON run's output:
$(cat "${scratch}/json-fail.out")"
  grep -qE $'^FAIL\t[^\t]+/cmd/fathom\t' "${scratch}/json-fail.out" || fail "the JSON run prints no go-test FAIL line for the package"
  ! grep -qE '^(=== RUN|--- PASS)' "${scratch}/json-fail.out" || fail "the JSON run shows -v frames a plain run never prints:
$(cat "${scratch}/json-fail.out")"
  sort "$FAKE_RAN" | cmp -s - "${scratch}/list.sorted" || fail "a failing shard must not stop the other shards (JSON run)"
  for i in 1 2 3; do
    [ -s "${jd}/test.fathom.shard-$i.json" ] || fail "the failing JSON run wrote no timing record for shard $i"
  done
  [ "$(jq -r 'select(.Action == "fail" and .Test == "TestC" and .Elapsed != null) | .Test' "$jd"/test.fathom.shard-*.json)" = TestC ] || fail "the timing records do not name TestC's failure"
else
  echo "test-shards test: JSON branch skipped -- jq or go is missing"
fi

# 7. The weights refresh keeps top-level tests' Elapsed, sorted by name.
json="${scratch}/run.json"
cat >"$json" <<'J'
{"Time":"t","Action":"start","Package":"github.com/geoffmilleraz/fathom/cmd/fathom"}
{"Time":"t","Action":"run","Package":"github.com/geoffmilleraz/fathom/cmd/fathom","Test":"TestZ"}
{"Time":"t","Action":"pass","Package":"github.com/geoffmilleraz/fathom/cmd/fathom","Test":"TestZ/sub","Elapsed":0.5}
{"Time":"t","Action":"pass","Package":"github.com/geoffmilleraz/fathom/cmd/fathom","Test":"TestZ","Elapsed":1.25}
{"Time":"t","Action":"fail","Package":"github.com/geoffmilleraz/fathom/cmd/fathom","Test":"TestY","Elapsed":0}
{"Time":"t","Action":"skip","Package":"github.com/geoffmilleraz/fathom/cmd/fathom","Test":"TestX","Elapsed":0.01}
{"Time":"t","Action":"output","Package":"github.com/geoffmilleraz/fathom/cmd/fathom","Test":"TestW","Output":"\"Elapsed\":9\n"}
{"Time":"t","Action":"pass","Package":"github.com/geoffmilleraz/fathom/cmd/fathom","Elapsed":1.3}
J
bash "$SHARDS" weights "$json" "${scratch}/refreshed.tsv" || fail "weights refresh failed"
got="$(grep -v '^#' "${scratch}/refreshed.tsv" | tr '\t\n' ' |')"
[ "$got" = "TestX 0.01|TestY 0|TestZ 1.25|" ] || fail "refreshed weights: got '$got'"

echo "test-shards test: ok"
