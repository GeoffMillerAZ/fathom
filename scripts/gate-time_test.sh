#!/usr/bin/env bash
# gate-time_test.sh — scripts/gate-time.sh, the gate's own time report
# (HK-5). Proves: go test -json renders back to go test's human output (a
# passing package is its ok line, a failing test leads with its --- FAIL
# line, a passing subtest and the === frames are dropped, a failing subtest
# is indented, a last FAIL follows, a non-JSON line passes through) and -v
# renders as -v; the summary's step table is sorted by time then name with
# fixed columns, its package table keeps the 25 slowest per step, its test
# table lists every test of 30 s or more, and the same records print the
# same summary; recording is off outside validate:unleased (no records, the
# command runs unchanged); gotest adds -json after the `test` word, keeps the
# JSON and exits with the command's status; after a failing step the last
# step to end prints the summary once, and no record changes a step's
# status; summary removes the records. Run by `task scripts-check`. Nothing here compiles Go.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
GT="${SCRIPT_DIR}/gate-time.sh"

fail() {
  echo "gate-time test: $*" >&2
  exit 1
}

[ -f "$GT" ] || fail "scripts/gate-time.sh is missing"
command -v jq >/dev/null 2>&1 || {
  echo "gate-time test: skipped -- jq is missing (the gate's summary degrades to the step table)"
  exit 0
}

scratch="$(mktemp -d "${TMPDIR:-/tmp}/fathom-gate-time-test.XXXXXX")"
trap 'rm -rf "$scratch"' EXIT
export LC_ALL=C
unset FATHOM_GATE_TIME FATHOM_GATE_TIME_DIR

# ─── render ────────────────────────────────────────────────────────────────
cat >"$scratch/red.json" <<'J'
{"Action":"start","Package":"x/a"}
{"Action":"run","Package":"x/a","Test":"TestPass"}
{"Action":"output","Package":"x/a","Test":"TestPass","Output":"=== RUN   TestPass\n"}
{"Action":"output","Package":"x/a","Test":"TestPass","Output":"    a_test.go:3: quiet when passing\n"}
{"Action":"output","Package":"x/a","Test":"TestPass","Output":"--- PASS: TestPass (0.00s)\n"}
{"Action":"pass","Package":"x/a","Test":"TestPass","Elapsed":0}
{"Action":"run","Package":"x/a","Test":"TestFail"}
{"Action":"output","Package":"x/a","Test":"TestFail","Output":"=== RUN   TestFail\n"}
{"Action":"output","Package":"x/a","Test":"TestFail","Output":"    a_test.go:5: context line\n"}
{"Action":"output","Package":"x/a","Test":"TestFail","Output":"    a_test.go:6: got 1, want 2\n"}
{"Action":"output","Package":"x/a","Test":"TestFail","Output":"--- FAIL: TestFail (0.00s)\n"}
{"Action":"fail","Package":"x/a","Test":"TestFail","Elapsed":0}
{"Action":"run","Package":"x/a","Test":"TestSub"}
{"Action":"output","Package":"x/a","Test":"TestSub","Output":"=== RUN   TestSub\n"}
{"Action":"run","Package":"x/a","Test":"TestSub/ok"}
{"Action":"output","Package":"x/a","Test":"TestSub/ok","Output":"=== RUN   TestSub/ok\n"}
{"Action":"output","Package":"x/a","Test":"TestSub/ok","Output":"    a_test.go:9: passing subtest log\n"}
{"Action":"run","Package":"x/a","Test":"TestSub/bad"}
{"Action":"output","Package":"x/a","Test":"TestSub/bad","Output":"=== RUN   TestSub/bad\n"}
{"Action":"output","Package":"x/a","Test":"TestSub/bad","Output":"    a_test.go:10: subtest boom\n"}
{"Action":"output","Package":"x/a","Test":"TestSub","Output":"--- FAIL: TestSub (0.00s)\n"}
{"Action":"output","Package":"x/a","Test":"TestSub/ok","Output":"--- PASS: TestSub/ok (0.00s)\n"}
{"Action":"pass","Package":"x/a","Test":"TestSub/ok","Elapsed":0}
{"Action":"output","Package":"x/a","Test":"TestSub/bad","Output":"--- FAIL: TestSub/bad (0.00s)\n"}
{"Action":"fail","Package":"x/a","Test":"TestSub/bad","Elapsed":0}
{"Action":"fail","Package":"x/a","Test":"TestSub","Elapsed":0}
{"Action":"output","Package":"x/a","Output":"FAIL\n"}
{"Action":"output","Package":"x/a","Output":"FAIL\tx/a\t0.004s\n"}
{"Action":"fail","Package":"x/a","Elapsed":0.004}
not json: a line from stderr
{"Action":"start","Package":"x/b"}
{"Action":"output","Package":"x/b","Test":"TestFine","Output":"=== RUN   TestFine\n"}
{"Action":"output","Package":"x/b","Test":"TestFine","Output":"--- PASS: TestFine (0.00s)\n"}
{"Action":"pass","Package":"x/b","Test":"TestFine","Elapsed":0}
{"Action":"output","Package":"x/b","Output":"PASS\n"}
{"Action":"output","Package":"x/b","Output":"ok  \tx/b\t0.003s\n"}
{"Action":"pass","Package":"x/b","Elapsed":0.003}
{"ImportPath":"x/c [x/c.test]","Action":"build-output","Output":"# x/c [x/c.test]\n"}
{"ImportPath":"x/c [x/c.test]","Action":"build-output","Output":"c/c_test.go:3:33: undefined: undefinedThing\n"}
{"ImportPath":"x/c [x/c.test]","Action":"build-fail"}
{"Action":"start","Package":"x/c"}
{"Action":"output","Package":"x/c","Output":"FAIL\tx/c [build failed]\n"}
{"Action":"fail","Package":"x/c","Elapsed":0,"FailedBuild":"x/c [x/c.test]"}
J
got="$(bash "$GT" render <"$scratch/red.json")"
want="$(printf '%s\n' \
  '--- FAIL: TestFail (0.00s)' \
  '    a_test.go:5: context line' \
  '    a_test.go:6: got 1, want 2' \
  '--- FAIL: TestSub (0.00s)' \
  '    --- FAIL: TestSub/bad (0.00s)' \
  '        a_test.go:10: subtest boom' \
  'FAIL' \
  "$(printf 'FAIL\tx/a\t0.004s')" \
  'not json: a line from stderr' \
  "$(printf 'ok  \tx/b\t0.003s')" \
  '# x/c [x/c.test]' \
  'c/c_test.go:3:33: undefined: undefinedThing' \
  "$(printf 'FAIL\tx/c [build failed]')" \
  'FAIL')"
[ "$got" = "$want" ] || fail "render: got
$got
want
$want"

bash "$GT" render -v <"$scratch/red.json" >"$scratch/v.txt"
got="$(head -4 "$scratch/v.txt")"
want="$(printf '%s\n' '=== RUN   TestPass' '    a_test.go:3: quiet when passing' '--- PASS: TestPass (0.00s)' '=== RUN   TestFail')"
[ "$got" = "$want" ] || fail "render -v: got
$got"

# A test still running when its package ends (a timeout) prints whole.
got="$(printf '%s\n' \
  '{"Action":"output","Package":"x/t","Test":"TestHang","Output":"=== RUN   TestHang\n"}' \
  '{"Action":"output","Package":"x/t","Test":"TestHang","Output":"    t_test.go:4: waiting\n"}' \
  '{"Action":"output","Package":"x/t","Output":"panic: test timed out after 1s\n"}' \
  '{"Action":"output","Package":"x/t","Output":"FAIL\tx/t\t1.002s\n"}' \
  '{"Action":"fail","Package":"x/t","Elapsed":1.002}' | bash "$GT" render)"
want="$(printf '%s\n' '    t_test.go:4: waiting' 'panic: test timed out after 1s' "$(printf 'FAIL\tx/t\t1.002s')" 'FAIL')"
[ "$got" = "$want" ] || fail "render (timeout): got
$got"

# One test binary's output (a cmd/fathom shard) ends at its package's lines.
got="$(bash "$GT" render -1 <"$scratch/red.json" | tail -n 1)"
[ "$got" = "$(printf 'FAIL\tx/c [build failed]')" ] || fail "render -1: a last FAIL line: $got"

# ─── the summary ───────────────────────────────────────────────────────────
rec="$scratch/rec"
mkdir -p "$rec"
printf '%s\n' \
  "$(printf 'begin\tvet\t1000')" \
  "$(printf 'begin\ttest\t1000')" \
  "$(printf 'begin\tbuild\t1500')" \
  "$(printf 'begin\tbuild\t1600')" \
  "$(printf 'end\tbuild\t9500\t0')" \
  "$(printf 'end\tbuild\t11500\t0')" \
  "$(printf 'end\tvet\t11000\t0')" \
  "$(printf 'begin\tfmt-check\t2000')" \
  "$(printf 'end\tfmt-check\t12000\t0')" \
  "$(printf 'end\ttest\t101000\t1')" >"$rec/events"
{
  i=1
  while [ "$i" -le 30 ]; do
    printf '{"Action":"pass","Package":"x/p%02d","Elapsed":%d}\n' "$i" "$i"
    i=$((i + 1))
  done
  echo '{"Action":"fail","Package":"x/slow","Test":"TestSlow","Elapsed":45.5}'
  echo '{"Action":"pass","Package":"x/slow","Test":"TestSlow/case","Elapsed":31}'
  echo '{"Action":"pass","Package":"x/slow","Test":"TestQuick","Elapsed":29.9}'
  echo '{"Action":"fail","Package":"x/slow","Elapsed":80}'
} >"$rec/test.1.json"
printf '%s\n' '{"Action":"pass","Package":"example/cmd/fathom","Test":"TestBig","Elapsed":30}' \
  '{"Action":"pass","Package":"example/cmd/fathom","Elapsed":200}' >"$rec/test.shard-2.json"
printf '%s\n' '{"Action":"pass","Package":"x/perf","Elapsed":12.25}' >"$rec/perfgate.1.json"

got="$(bash "$GT" report "$rec")"
again="$(bash "$GT" report "$rec")"
[ "$got" = "$again" ] || fail "report: the same records printed two summaries"
grep -q '^gate-time: steps, slowest first (wall 100.0s from the first step' <<<"$got" || fail "report: no wall line
$got"
grep -Eq '^gate-time: host: [A-Za-z]+ [0-9?]+ CPUs, .+$' <<<"$got" || fail "report: no host line
$got"
steps="$(sed -n '/^gate-time: steps, slowest/,/slowest test packages/p' <<<"$got" | sed '1,2d;$d')"
want="$(printf '%s\n' \
  'gate-time:      100.0       0.0    1    1  test' \
  'gate-time:       10.0       0.5    0    2  build' \
  'gate-time:       10.0       1.0    0    1  fmt-check' \
  'gate-time:       10.0       0.0    0    1  vet')"
[ "$steps" = "$want" ] || fail "report: step table
$steps
want
$want"
grep -q '^gate-time: step test, slowest test packages (25 of 32)$' <<<"$got" || fail "report: no 25-of-32 header
$got"
pk="$(sed -n '/step test, slowest test packages/,/^gate-time: tests that took/p' <<<"$got" | sed '1,2d;$d')"
[ "$(wc -l <<<"$pk" | tr -d ' ')" = 25 ] || fail "report: want 25 package rows, got
$pk"
[ "$(sed -n 1p <<<"$pk")" = 'gate-time:      200.0 pass    example/cmd/fathom [shard 2]' ] || fail "report: first package row
$pk"
[ "$(sed -n 2p <<<"$pk")" = 'gate-time:       80.0 fail    x/slow' ] || fail "report: second package row
$pk"
[ "$(sed -n 25p <<<"$pk")" = 'gate-time:        8.0 pass    x/p08' ] || fail "report: last package row
$pk"
grep -q '^gate-time: step perfgate, slowest test packages (1)$' <<<"$got" || fail "report: no perfgate table"
grep -qx 'gate-time:       12.2 pass    x/perf' <<<"$got" || grep -qx 'gate-time:       12.3 pass    x/perf' <<<"$got" || fail "report: perfgate row
$got"
tests="$(sed -n '/^gate-time: tests that took 30s or more/,$p' <<<"$got")"
want="$(printf '%s\n' \
  'gate-time: tests that took 30s or more (3; subtests listed too, inside their parent'"'"'s time)' \
  'gate-time:    seconds result step                  package test' \
  'gate-time:       45.5 fail   test                  x/slow TestSlow' \
  'gate-time:       31.0 pass   test                  x/slow TestSlow/case' \
  'gate-time:       30.0 pass   test                  example/cmd/fathom TestBig')"
[ "$tests" = "$want" ] || fail "report: test table
$tests
want
$want"

# skips (HK-9): the top-level tests each go test step skipped, from its
# JSON, step and package and test sorted; a skipped subtest is not listed.
printf '%s\n' '{"Action":"skip","Package":"x/slow","Test":"TestNeedsCue","Elapsed":0}' \
  '{"Action":"skip","Package":"x/slow","Test":"TestSlow/skipped","Elapsed":0}' \
  '{"Action":"skip","Package":"x/empty","Elapsed":0}' >>"$rec/test.1.json"
printf '%s\n' '{"Action":"skip","Package":"example/cmd/fathom","Test":"TestAlsoNeedsTask","Elapsed":0}' >>"$rec/test.shard-2.json"
got="$(bash "$GT" skips "$rec")"
want="$(printf '%s\n' \
  'gate-time: skipped top-level tests (2)' \
  'gate-time: skip test example/cmd/fathom TestAlsoNeedsTask' \
  'gate-time: skip test x/slow TestNeedsCue')"
[ "$got" = "$want" ] || fail "skips:
$got
want
$want"
[ "$(FATHOM_GATE_TIME_DIR="$rec" bash "$GT" skips)" = "$want" ] || fail "skips: without DIR it must read the record directory"
[ "$(FATHOM_GATE_TIME=off bash "$GT" skips)" = "" ] || fail "skips: with recording off it must print nothing"
[ -d "$rec" ] || fail "skips must keep the records for the summary"

# Without jq records (gotest ran with jq missing), the step table alone.
printf 'nojq\ttest\n' >>"$rec/events"
grep -q '^gate-time: jq is not installed' <<<"$(bash "$GT" report "$rec")" || fail "report: no jq note"

# ─── recording off and on ──────────────────────────────────────────────────
fakego="$scratch/fakego"
cat >"$fakego" <<'F'
#!/usr/bin/env bash
# Prints its arguments, then a test event, and exits with $FAKE_RC.
echo "args: $*"
echo '{"Action":"pass","Package":"x/f","Test":"TestF","Elapsed":31}'
echo '{"Action":"output","Package":"x/f","Output":"ok  \tx/f\t31.0s\n"}'
echo '{"Action":"pass","Package":"x/f","Elapsed":31}'
exit "${FAKE_RC:-0}"
F
chmod +x "$fakego"

# Off: this shell's parent is no task process.
off="$(TMPDIR="$scratch/offtmp" bash -c 'mkdir -p "$TMPDIR"; bash "$1" begin vet; bash "$1" end vet 1; bash "$1" dir; ls "$TMPDIR"' _ "$GT")"
[ -z "$off" ] || fail "recording off: wrote or printed something: $off"
set +e
out="$(FAKE_RC=3 bash "$GT" gotest x -- "$fakego" test -race ./x)"
rc=$?
set -e
[ "$rc" = 3 ] || fail "gotest off: want exit 3, got $rc"
grep -qx 'args: test -race ./x' <<<"$out" || fail "gotest off: the command changed: $out"
FATHOM_GATE_TIME=off FATHOM_GATE_TIME_DIR="$scratch/never" bash "$GT" begin vet
[ ! -e "$scratch/never" ] || fail "FATHOM_GATE_TIME=off still recorded"

# On.
on="$scratch/on"
export FATHOM_GATE_TIME_DIR="$on"
bash "$GT" begin vet
[ "$(bash "$GT" dir)" = "$on" ] || fail "dir: want $on"
set +e
out="$(FAKE_RC=3 bash "$GT" gotest test -- "$fakego" test -race ./x)"
rc=$?
set -e
[ "$rc" = 3 ] || fail "gotest on: want exit 3, got $rc"
grep -qx 'args: test -json -race ./x' <<<"$out" || fail "gotest on: no -json after test: $out"
grep -q "$(printf '^ok  \tx/f\t31.0s$')" <<<"$out" || fail "gotest on: not rendered: $out"
[ -s "$on/test.1.json" ] || fail "gotest on: the JSON was not kept"
out="$(bash "$GT" gotest test -- "$fakego" test -v ./x)"
grep -qx 'args: test -json -v ./x' <<<"$out" || fail "gotest -v: $out"
[ -s "$on/test.2.json" ] || fail "gotest: a second run overwrote the first"

# After a failing step, the last step to end prints the summary once, and
# end exits 0 whatever happened.
bash "$GT" begin lint
out="$(bash "$GT" end vet 2)" || fail "end: a failing step's record changed its status"
[ -z "$out" ] || fail "end: printed while a step was still running: $out"
out="$(bash "$GT" end lint 0)"
grep -q '^gate-time: a step failed (vet exit 2); every started step has ended' <<<"$out" || fail "end: no summary after the last step: $out"
grep -q 'x/f TestF' <<<"$out" || fail "end: the summary lacks the test table: $out"
[ ! -e "$on" ] || fail "end: the records were not removed"
out="$(bash "$GT" end other 2)"
[ -z "$(grep 'gate-time: a step failed' <<<"$out")" ] || fail "end: printed the summary twice: $out"
bash "$GT" summary >/dev/null || fail "summary: nonzero exit"
[ ! -e "$on" ] || fail "summary: the records were not removed"
# A failing test step leaves the summary to validate:unleased's defer.
bash "$GT" begin test
out="$(bash "$GT" end test 1)"
[ -z "$out" ] || fail "end: a failing test step printed: $out"
bash "$GT" summary >/dev/null
out="$(bash "$GT" summary)" || fail "summary: nonzero exit with no records"
[ -z "$out" ] || fail "summary: printed with no records: $out"

# The final summary prints when no step failed early.
bash "$GT" begin vet
bash "$GT" end vet 0
out="$(bash "$GT" summary)"
grep -q '^gate-time: where the gate' <<<"$out" || fail "summary: nothing printed: $out"

echo "gate-time test: ok"
