#!/usr/bin/env bash
# test-pkgs_test.sh — scripts/test-pkgs.sh, the package list of `task test`
# and its TEST_PART split (HK-9). Proves: `parts` names none, shards, every cmd/fathom-lang part and every
# pkgs:K; a fixture list splits deterministically (whatever order it arrives
# in) into parts that are disjoint and whose union is the list, by the
# measured seconds, a package missing from the weights weighing the median;
# `select` answers every part and refuses an unknown one; the weights refresh
# keeps the `test` step's `ok` lines of a CI log only and names its run; and
# on the real tree the parts of the formula's output are disjoint and their
# union is the formula's output. Run by `task scripts-check`.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd -P)"
PKGS="${SCRIPT_DIR}/test-pkgs.sh"
module=$(awk '$1 == "module" { print $2; exit }' "$ROOT/go.mod")

fail() {
  echo "test-pkgs test: $*" >&2
  exit 1
}

[ -f "$PKGS" ] || fail "scripts/test-pkgs.sh is missing"

scratch="$(mktemp -d "${TMPDIR:-/tmp}/fathom-test-pkgs-test.XXXXXX")"
trap 'rm -rf "$scratch"' EXIT
export LC_ALL=C

# 1. The parts CI must cover, one per line.
parts="$(bash "$PKGS" parts)" || fail "parts failed"
want="$(printf '%s\n' none shards lang-shards:1 lang-shards:2)"
[ "$(bash "$PKGS" lang-count)" = 2 ] || fail "lang-count must print 2"
n="$(bash "$PKGS" count)" || fail "count failed"
case "$n" in '' | *[!0-9]* | 0) fail "count printed '$n', want a positive integer" ;; esac
k=1
while [ "$k" -le "$n" ]; do
  want="$(printf '%s\npkgs:%d' "$want" "$k")"
  k=$((k + 1))
done
[ "$parts" = "$want" ] || fail "parts printed:
$parts
want:
$want"

# 2. A fixture split: deterministic, disjoint, a cover, balanced by seconds.
weights="${scratch}/weights.tsv"
cat >"$weights" <<'W'
# fixture weights: median of 1 2 4 8 50 300 is 4 s (the lower median, as test-shards.sh plan)
example.test/a	300
example.test/b	50
example.test/c	8
example.test/d	4
example.test/e	2
example.test/f	1
example.test/gone	9000
W
printf '%s\n' example.test/c example.test/new example.test/a example.test/f example.test/b example.test/e example.test/d >"${scratch}/list1"
sort -r "${scratch}/list1" >"${scratch}/list2"
sort "${scratch}/list1" >"${scratch}/list.sorted"
: >"${scratch}/union"
k=1
while [ "$k" -le 2 ]; do
  bash "$PKGS" part "${scratch}/list1" "$weights" 2 "$k" >"${scratch}/p1.$k" || fail "part $k failed"
  bash "$PKGS" part "${scratch}/list2" "$weights" 2 "$k" >"${scratch}/p2.$k" || fail "part $k (reordered) failed"
  cmp -s "${scratch}/p1.$k" "${scratch}/p2.$k" || fail "part $k depends on the list's order"
  sort -c "${scratch}/p1.$k" 2>/dev/null || fail "part $k is not sorted"
  cat "${scratch}/p1.$k" >>"${scratch}/union"
  k=$((k + 1))
done
sort "${scratch}/union" >"${scratch}/union.sorted"
[ -z "$(uniq -d "${scratch}/union.sorted")" ] || fail "a package is in both parts: $(uniq -d "${scratch}/union.sorted")"
cmp -s "${scratch}/union.sorted" "${scratch}/list.sorted" || fail "the parts do not cover the list exactly:
$(diff "${scratch}/list.sorted" "${scratch}/union.sorted")"
# a (300 s) alone in part 1; everything else (and the unmeasured `new`, the median) in part 2.
[ "$(cat "${scratch}/p1.1")" = example.test/a ] || fail "part 1 is '$(tr '\n' ' ' <"${scratch}/p1.1")', want example.test/a alone"
grep -qx example.test/new "${scratch}/p1.2" || fail "the unmeasured package is in no part"
if bash "$PKGS" part "${scratch}/list1" "$weights" 2 3 >/dev/null 2>&1; then fail "part 3 of 2 must be refused"; fi
if bash "$PKGS" part "${scratch}/list1" "$weights" 2 0 >/dev/null 2>&1; then fail "part 0 must be refused"; fi

# 3. select: the packages a TEST_PART value runs (TEST_PKGS_LIST stands in for go list).
export TEST_PKGS_LIST="${scratch}/list1" TEST_PKGS_WEIGHTS="$weights" TEST_PKGS_PARTS=2
[ "$(bash "$PKGS" select '')" = "$(cat "${scratch}/list1")" ] || fail "select '' must print the whole formula, in its order"
[ -z "$(bash "$PKGS" select lang-shards)" ] || fail "select lang-shards must print nothing"
[ -z "$(bash "$PKGS" select lang-shards:2)" ] || fail "select lang-shards:2 must print nothing"
printf '%s\n' "$module/cmd/fathom-lang" "$module/cmd/fathom-lang/sub" >"${scratch}/filter"
[ "$(TEST_PKGS_LIST="${scratch}/filter" bash "$PKGS" select '')" = "$module/cmd/fathom-lang/sub" ] ||
  fail "the formula must exclude only cmd/fathom-lang and preserve its subpackage"
[ -z "$(bash "$PKGS" select shards)" ] || fail "select shards must print nothing"
[ -z "$(bash "$PKGS" select none)" ] || fail "select none must print nothing"
[ "$(bash "$PKGS" select pkgs:1)" = "$(cat "${scratch}/p1.1")" ] || fail "select pkgs:1 is not part 1"
[ "$(bash "$PKGS" select pkgs:2)" = "$(cat "${scratch}/p1.2")" ] || fail "select pkgs:2 is not part 2"
for bad in pkgs:3 pkgs:0 pkgs: pkgs:x lang-shards:0 lang-shards:3 lang-shards: lang-shards:x all shard; do
  if bash "$PKGS" select "$bad" >/dev/null 2>&1; then fail "select '$bad' must be refused"; fi
done
unset TEST_PKGS_LIST TEST_PKGS_WEIGHTS TEST_PKGS_PARTS

# 4. weights: the `test` step's ok lines of a CI log (timestamps, ANSI and the
# step prefix), never another step's, a shard line, or a cached package.
esc="$(printf '\033')"
cat >"${scratch}/ci.log" <<LOG
2026-12-04T23:21:41.0149663Z [${esc}[93mtenancy-lint${esc}[0m] ok  	example.test/a	22.594s
2026-12-04T23:40:00.0000000Z [${esc}[31mtest${esc}[0m] ok  	example.test/a	301.5s
2026-12-04T23:40:01.0000000Z [${esc}[31mtest${esc}[0m] ok  	example.test/b	(cached)
2026-12-04T23:40:02.0000000Z [${esc}[31mtest${esc}[0m] ok  	example.test/c	8.25s
2026-12-04T23:40:03.0000000Z [${esc}[31mtest${esc}[0m] ok  	example.test/fathom	818.420s	shard 1/4 (670 tests, planned 90.9s)
2026-12-04T23:40:04.0000000Z [${esc}[31mtest${esc}[0m] ok  	example.test/e	0.010s	coverage: 50.0% of statements
2026-12-04T23:40:05.0000000Z ok  	example.test/d	4.000s
LOG
bash "$PKGS" weights 12345 "${scratch}/out.tsv" "${scratch}/ci.log" >/dev/null || fail "weights failed"
grep -q '^# .*run 12345' "${scratch}/out.tsv" || fail "the weights header must name the run"
grep -q '^# .*test-pkgs.sh weights' "${scratch}/out.tsv" || fail "the weights header must name the refresh command"
got="$(grep -v '^#' "${scratch}/out.tsv")"
want="$(printf 'example.test/a\t301.5\nexample.test/c\t8.25\nexample.test/d\t4\nexample.test/e\t0.01')"
[ "$got" = "$want" ] || fail "weights wrote:
$got
want:
$want"
if bash "$PKGS" weights 12345 "${scratch}/empty.tsv" /dev/null >/dev/null 2>&1; then fail "a log with no ok lines must be refused"; fi

# 5. The real tree: the parts of the formula's output are disjoint and cover it.
# (CGO_ENABLED=1 as the test task exports it before its pkgs= line.)
export CGO_ENABLED=1
(cd "$ROOT" && bash "$PKGS" select '') >"${scratch}/all" || fail "select '' failed on the tree"
[ -s "${scratch}/all" ] || fail "the formula printed no package"
(cd "$ROOT" && bash scripts/fathom-go.sh list ./...) >"${scratch}/module-list" || fail "go list failed on the tree"
awk -v mod="$module" '
  $0 != mod "/cmd/fathom" && $0 != mod "/cmd/fathom-lang" &&
  $0 != mod "/internal/fusion/perfgate" && index($0, mod "/third_party/") != 1
' "${scratch}/module-list" >"${scratch}/expected"
cmp -s "${scratch}/all" "${scratch}/expected" ||
  fail "the race formula differs from the module list less the four prescribed exclusions"
: >"${scratch}/real.union"
k=1
n="$(bash "$PKGS" count)"
while [ "$k" -le "$n" ]; do
  (cd "$ROOT" && bash "$PKGS" select "pkgs:$k") >"${scratch}/real.$k" || fail "select pkgs:$k failed on the tree"
  [ -s "${scratch}/real.$k" ] || fail "pkgs:$k is empty on the tree"
  cat "${scratch}/real.$k" >>"${scratch}/real.union"
  k=$((k + 1))
done
sort "${scratch}/real.union" >"${scratch}/real.union.sorted"
sort "${scratch}/all" >"${scratch}/all.sorted"
[ -z "$(uniq -d "${scratch}/real.union.sorted")" ] || fail "a package is in two parts: $(uniq -d "${scratch}/real.union.sorted")"
cmp -s "${scratch}/real.union.sorted" "${scratch}/all.sorted" || fail "the parts do not cover the formula exactly:
$(diff "${scratch}/all.sorted" "${scratch}/real.union.sorted")"

# 6. TEST_PART from the environment as well as the command line (go-task
# reads both). A copy of the Taskfile in a scratch repository, a stub go, and
# stub test-shards.sh, gate-log.sh and gate-lease.sh (the last two only mark that the leased gate started).
# (a) whenever TEST_PART is set, `task test` prints one line naming the part
# and saying the run is partial; (b) the leased `validate` refuses to start
# when TEST_PART is set by either route, so no pre-push gate or gate receipt
# comes from a partial run; (c) the part is recorded, and the gate-time
# summary says the run was partial and names the part.
unset TRACE_PACKAGES FAIL_PACKAGES FATHOM_TEST_SERIAL_LANES
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
repo="${scratch}/repo"
mkdir -p "$repo/scripts/lib" "${scratch}/tools"
cp "$ROOT/Taskfile.yml" "$repo/Taskfile.yml"
printf 'module example.test\n' >"$repo/go.mod"
cp "$ROOT"/scripts/*.sh "$ROOT"/scripts/*.tsv "$repo/scripts/"
cp "$ROOT"/scripts/lib/*.sh "$repo/scripts/lib/"
cat >"$repo/scripts/test-shards.sh" <<'STUB'
#!/usr/bin/env bash
pkg="$1"
printf '%s start\n' "$pkg" >>"$SHARD_TRACE"
printf '%s %s\n' "$pkg" "${FATHOM_TEST_SHARDS:-unset}${FATHOM_TEST_SHARDS_PART:+ part $FATHOM_TEST_SHARDS_PART}" >>"$SHARD_COUNTS"
sleep 0.1
rc=0
FATHOM_SHARD_BUILD="$pkg" bash scripts/fathom-go.sh test -race -c "./$pkg" || rc=$?
if [ "$rc" = 0 ] && [ "$pkg" = "${FAIL_SHARD:-}" ]; then
  rc=1
  printf 'FAIL\texample.test/%s [shard failed]\n' "$pkg"
elif [ "$rc" = 0 ]; then
  printf 'ok\texample.test/%s\t0.1s\tshard 1/1\n' "$pkg"
fi
printf '%s end\n' "$pkg" >>"$SHARD_TRACE"
exit "$rc"
STUB
for stub in gate-log.sh gate-lease.sh; do
  printf '#!/usr/bin/env bash\necho started >>"%s/gate-started"\nexit 0\n' "$scratch" >"$repo/scripts/$stub"
done
cat >"${scratch}/tools/go" <<'STUB'
#!/bin/sh
if [ -n "${FATHOM_SHARD_BUILD:-}" ]; then
  if [ "$FATHOM_SHARD_BUILD" = "${FAIL_BUILD:-}" ]; then
    printf 'FAIL\texample.test/%s [build failed]\n' "$FATHOM_SHARD_BUILD"
    exit 1
  fi
  exit 0
fi
if [ "$1" = vet ]; then printf '%s\n' "$*" >>"$VET_TRACE"; fi
for a in "$@"; do [ "$a" != -json ] || json=1; done
if [ "$1" = test ]; then
  if [ "${TRACE_PACKAGES:-}" = 1 ]; then
    printf 'packages %s\n' "$*" >>"$SHARD_TRACE"
    if [ "${FAIL_PACKAGES:-}" = 1 ]; then exit 1; fi
  fi
  if [ -n "${json:-}" ]; then
    printf '%s\n' '{"Action":"pass","Package":"example.test/a","Elapsed":0.1}'
  else
    printf 'ok\texample.test/a\t0.1s\n'
  fi
fi
exit 0
STUB
chmod +x "${scratch}/tools/go"
printf '%s\n' example.test/a example.test/b >"${scratch}/tp-list"
export FATHOM_GO_BINARY="${scratch}/tools/go" TEST_PKGS_LIST="${scratch}/tp-list" TEST_PKGS_WEIGHTS="$weights" TEST_PKGS_PARTS=2
export SHARD_TRACE="${scratch}/shard-trace" SHARD_COUNTS="${scratch}/shard-counts" VET_TRACE="${scratch}/vet-trace"
check_order() {
  [ "$(cat "$1")" = "$(printf '%s\n' 'cmd/fathom start' 'cmd/fathom end' 'cmd/fathom-lang start' 'cmd/fathom-lang end')" ]
}
: >"$SHARD_TRACE"
(cd "$repo" && env -u TEST_PART FATHOM_TEST_SHARDS=6 task test >"${scratch}/order.out" 2>&1) ||
  fail "both shard sets should pass: $(cat "${scratch}/order.out")"
check_order "$SHARD_TRACE" || fail "expected the first set to end before the second starts: $(cat "$SHARD_TRACE")"
[ "$(cat "$SHARD_COUNTS")" = "$(printf '%s\n' 'cmd/fathom 4' 'cmd/fathom-lang 4')" ] ||
  fail "the local gate must pass four to both CLI sets: $(cat "$SHARD_COUNTS")"
printf '%s\n' 'cmd/fathom start' 'cmd/fathom-lang start' 'cmd/fathom end' 'cmd/fathom-lang end' >"${scratch}/overlap"
if check_order "${scratch}/overlap"; then fail "the order check accepted overlapping sets"; fi
for kind in BUILD SHARD; do
  for pkg in cmd/fathom cmd/fathom-lang; do
    other=cmd/fathom
    [ "$pkg" != "$other" ] || other=cmd/fathom-lang
    : >"$SHARD_TRACE"
    if (cd "$repo" && env -u TEST_PART "FAIL_${kind}=$pkg" task test >"${scratch}/fail-shard.out" 2>&1); then
      fail "$kind failure of $pkg must fail task test"
    fi
    check_order "$SHARD_TRACE" || fail "$kind failure curtailed a result or changed the order"
    grep -Fq "$(printf 'FAIL\texample.test/%s' "$pkg")" "${scratch}/fail-shard.out" ||
      fail "$kind failure of $pkg was not printed"
    grep -Fq "$(printf 'ok\texample.test/%s\t' "$other")" "${scratch}/fail-shard.out" ||
      fail "$kind failure of $pkg hid the result of $other"
  done
done
# Low concurrency changes only the overlap between the two lanes. Both
# results must still reach the gate, including when the first lane fails.
for bad in none cmd/fathom cmd/fathom-lang packages; do
  : >"$SHARD_TRACE"
  : >"$SHARD_COUNTS"
  : >"$VET_TRACE"
  rc=0
  fail_packages=0
  if [ "$bad" = packages ]; then fail_packages=1; fi
  (cd "$repo" && env -u TEST_PART FATHOM_TEST_SERIAL_LANES=1 TRACE_PACKAGES=1 \
    FAIL_SHARD="$bad" FAIL_PACKAGES="$fail_packages" task test >"${scratch}/serial.out" 2>&1) || rc=$?
  if [ "$bad" = none ]; then
    [ "$rc" = 0 ] || fail "serial lanes failed: $(cat "${scratch}/serial.out")"
  else
    [ "$rc" != 0 ] || fail "serial lanes ignored the failure in $bad"
  fi
  sed '/^packages /d' "$SHARD_TRACE" >"${scratch}/serial-cli"
  check_order "${scratch}/serial-cli" ||
    fail "serial lanes lost or reordered CLI tests: $(cat "$SHARD_TRACE")"
  [ "$(wc -l <"$SHARD_TRACE" | tr -d ' ')" = 5 ] &&
    tail -n 1 "$SHARD_TRACE" | grep -Eq '^packages test (-json )?-race -p 4 example\.test/a example\.test/b$' ||
    fail "package tests must follow both CLI sets exactly once: $(cat "$SHARD_TRACE")"
  [ "$(cat "$SHARD_COUNTS")" = "$(printf '%s\n' 'cmd/fathom 4' 'cmd/fathom-lang 4')" ] ||
    fail "serial lanes changed the shard counts"
  [ "$(grep -c '^vet -tags=' "$VET_TRACE")" = 2 ] || fail "serial lanes lost a tagged vet check"
done
: >"$SHARD_TRACE"
: >"$VET_TRACE"
: >"$SHARD_COUNTS"
(cd "$repo" && FATHOM_TEST_SHARDS=6 task test TEST_PART=lang-shards >"${scratch}/lang-part.out" 2>&1) ||
  fail "task test TEST_PART=lang-shards failed: $(cat "${scratch}/lang-part.out")"
[ "$(cat "$SHARD_TRACE")" = "$(printf '%s\n' 'cmd/fathom-lang start' 'cmd/fathom-lang end')" ] ||
  fail "lang-shards ran the wrong package"
[ ! -s "$VET_TRACE" ] || fail "the vet lines must stay with shards alone"
cp "$SHARD_COUNTS" "${scratch}/counts.kept"
: >"$SHARD_COUNTS"
: >"$SHARD_TRACE"
(cd "$repo" && task test TEST_PART=lang-shards:2 >"${scratch}/lang-half.out" 2>&1) ||
  fail "task test TEST_PART=lang-shards:2 failed: $(cat "${scratch}/lang-half.out")"
[ "$(cat "$SHARD_COUNTS")" = 'cmd/fathom-lang 4 part 2/2' ] || fail "lang-shards:2 must run part 2/2 of cmd/fathom-lang alone: $(cat "$SHARD_COUNTS")"
[ ! -s "$VET_TRACE" ] || fail "the vet lines must stay with shards alone"
cp "${scratch}/counts.kept" "$SHARD_COUNTS"
(cd "$repo" && FATHOM_TEST_SHARDS=6 task test TEST_PART=shards >"${scratch}/fathom-part.out" 2>&1) ||
  fail "task test TEST_PART=shards failed: $(cat "${scratch}/fathom-part.out")"
[ "$(cat "$SHARD_COUNTS")" = "$(printf '%s\n' 'cmd/fathom-lang 4' 'cmd/fathom 4')" ] ||
  fail "the CI parts must pass four to each CLI set: $(cat "$SHARD_COUNTS")"
[ "$(grep -c '^vet -tags=' "$VET_TRACE")" = 2 ] || fail "shards part must still run both tagged vet commands"
partial_line() { grep -E "TEST_PART=$1.*partial" "${scratch}/task.out" | wc -l | tr -d ' '; }
(cd "$repo" && env TEST_PART=none task test >"${scratch}/task.out" 2>&1) || fail "TEST_PART=none (environment) task test failed: $(cat "${scratch}/task.out")"
[ "$(partial_line none)" = 1 ] || fail "TEST_PART=none (environment): task test must print one line naming the part and saying the run is partial, printed:
$(cat "${scratch}/task.out")"
(cd "$repo" && task test TEST_PART=pkgs:1 >"${scratch}/task.out" 2>&1) || fail "task test TEST_PART=pkgs:1 failed: $(cat "${scratch}/task.out")"
[ "$(partial_line pkgs:1)" = 1 ] || fail "TEST_PART=pkgs:1 (command line): task test must print one partial-run line, printed:
$(cat "${scratch}/task.out")"
(cd "$repo" && env -u TEST_PART task test >"${scratch}/task.out" 2>&1) || fail "task test with no TEST_PART failed: $(cat "${scratch}/task.out")"
! grep -q partial "${scratch}/task.out" || fail "task test with no TEST_PART must not call itself partial"
for route in env cli; do
  rm -f "${scratch}/gate-started"
  rc=0
  if [ "$route" = env ]; then
    (cd "$repo" && env TEST_PART=none task validate >"${scratch}/task.out" 2>&1) || rc=$?
  else
    (cd "$repo" && env -u TEST_PART task validate TEST_PART=pkgs:1 >"${scratch}/task.out" 2>&1) || rc=$?
  fi
  [ "$rc" != 0 ] || fail "task validate with TEST_PART set ($route) must refuse to start"
  [ ! -e "${scratch}/gate-started" ] || fail "task validate with TEST_PART set ($route) started the gate"
  grep -q 'TEST_PART' "${scratch}/task.out" || fail "task validate's refusal ($route) must say why (name TEST_PART), printed:
$(cat "${scratch}/task.out")"
done
rm -f "${scratch}/gate-started"
(cd "$repo" && env -u TEST_PART task validate >"${scratch}/task.out" 2>&1) || fail "task validate with no TEST_PART must start, printed: $(cat "${scratch}/task.out")"
[ -e "${scratch}/gate-started" ] || fail "task validate with no TEST_PART did not start the gate"
for part in none pkgs:2; do
  gtdir="${scratch}/gate-time.${part%%:*}"
  (cd "$repo" && FATHOM_GATE_TIME_DIR="$gtdir" task test TEST_PART="$part" >/dev/null 2>&1) || fail "task test TEST_PART=$part (recorded) failed"
  (cd "$repo" && FATHOM_GATE_TIME_DIR="$gtdir" bash scripts/gate-time.sh summary) >"${scratch}/summary.out" 2>&1
  grep -qiE "partial.*TEST_PART=$part" "${scratch}/summary.out" || fail "the gate-time summary of a TEST_PART=$part run must say it is partial and name the part, printed:
$(cat "${scratch}/summary.out")"
done
unset FATHOM_GO_BINARY TEST_PKGS_LIST TEST_PKGS_WEIGHTS TEST_PKGS_PARTS

echo "test-pkgs test: ok ($(wc -l <"${scratch}/all" | tr -d ' ') packages in $n parts: $(for f in "${scratch}"/real.[0-9]*; do wc -l <"$f" | tr -d ' '; done | paste -sd/ -))"
