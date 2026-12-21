#!/usr/bin/env bash
# gate-time.sh — where the gate's time goes (HK-5). `task validate:unleased`
# (and so `task validate` and CI) prints, at its end, how long each of its
# steps took, the 25 slowest test packages of each go test step, and every
# test that took 30 s or more. Additive only: no step runs differently, the
# verdict never depends on a time, and nothing is written into the tree.
#
#   gate-time.sh begin STEP          record STEP's start (a step's first cmd)
#   gate-time.sh end STEP [RC]       record STEP's end ({{.EXIT_CODE}} of a
#                                    task `defer`); after a step other than
#                                    `test` failed, the last step to end
#                                    prints the summary, once
#   gate-time.sh gotest STEP -- CMD  run CMD (a go test line) with -json after
#                                    its `test` word, keep the JSON, and print
#                                    it rendered back to go test's own output;
#                                    exits with CMD's status
#   gate-time.sh dir                 the run's record directory, or nothing
#                                    when recording is off
#   gate-time.sh summary             print the summary and remove the records
#   gate-time.sh render [-v|-1]      stdin go test -json -> human output (-v:
#                                    go test -v's output; -1: one test binary's
#                                    output, no last FAIL line); a non-JSON
#                                    line passes through as it is
#   gate-time.sh report DIR          print the summary of a record directory
#   gate-time.sh part PART           record that the test step ran only
#                                    TEST_PART=PART (HK-9 round 2): the
#                                    summary then says the run was partial
#                                    and names the part, first and last
#   gate-time.sh skips [DIR]         print the top-level tests each go test
#                                    step skipped (DIR, or the run's record
#                                    directory), keeping the records (HK-9: a
#                                    CI test job prints them before its summary)
#
# Recording is on only inside `task validate:unleased`: every task cmd runs
# as a child of the one task process, so this script's parent process is the
# task, and its command line names validate:unleased. The records live in
# ${TMPDIR:-/tmp}/fathom-gate-time.<task pid>, outside the repository, and
# the summary removes them. FATHOM_GATE_TIME_DIR=<dir> turns recording on
# into <dir> (the script test); FATHOM_GATE_TIME=off turns it off.
# FATHOM_GATE_TIME_KEEP copies the run's records to a caller-owned directory.
# Needs jq for the JSON (the step table does not); without jq, gotest runs
# CMD unchanged and the summary says the package and test tables are absent.
# Bash 3.2-compatible (macOS /bin/bash); perl reads the clock, as in
# scripts/test-shards.sh.

set -euo pipefail
export LC_ALL=C

SLOW_TEST_SECONDS=30
TOP_PACKAGES=25

die() {
  echo "gate-time: $*" >&2
  exit 2
}

now_ms() { perl -MTime::HiRes=time -e 'printf "%d\n", time * 1000'; }

have_jq() { command -v jq >/dev/null 2>&1; }

# record_dir prints the record directory when recording is on.
record_dir() {
  [ "${FATHOM_GATE_TIME:-}" != off ] || return 0
  if [ -n "${FATHOM_GATE_TIME_DIR:-}" ]; then
    echo "$FATHOM_GATE_TIME_DIR"
    return 0
  fi
  local args
  args="$(ps -o args= -p "$PPID" 2>/dev/null || true)"
  case " $args " in
    *" validate:unleased "*) echo "${TMPDIR:-/tmp}/fathom-gate-time.${PPID}" ;;
  esac
}

# sweep removes record directories a killed gate left behind (two days old).
sweep() {
  local base="${TMPDIR:-/tmp}"
  find "$base" -maxdepth 1 -type d -name 'fathom-gate-time.*' -mtime +1 -exec rm -rf {} + 2>/dev/null || true
}

event() {
  local dir="$1"
  shift
  mkdir -p "$dir"
  printf '%s\n' "$*" >>"$dir/events"
}

# ─── render: go test -json back to go test's human output ──────────────────
# Without -v, go test shows a passing package as its "ok" line and a failing
# test's own output (its subtests' too, when they failed); -json streams -v's
# output, so the filter keeps each top-level test's lines until it ends and
# prints them only if it failed, dropping the === RUN/PAUSE/CONT/NAME frames
# and the lines of subtests that passed. A package's text is held until the
# package ends (go test without -json prints a package whole, too), a failed
# test's "--- FAIL" line leads its output, a subtest's lines are indented by
# its depth, and a last FAIL line follows when any package failed, as go test
# prints them. A test still running when its package ends (a timeout, a
# panic) prints whole. Packages print in the order they finish (go test
# without -json holds them to the order of its package list).
RENDER_JQ='
def frame: test("^=== (RUN|PAUSE|CONT|NAME) ");
def ended: . == "pass" or . == "fail" or . == "skip";
def indent($n): [range($n)] | map("    ") | join("");
def failed_lines($s; $p; $top):
  ($s.buf[$p][$top] // []) as $b
  | (reduce $b[] as $x ([]; if index([$x[0]]) then . else . + [$x[0]] end)) as $names
  | [ $names[] as $n
      | select(($s.st[$p + " " + $n] // "running") as $a | $a == "fail" or $a == "running")
      | ($n | split("/") | length - 1) as $d
      | [ $b[] | select(.[0] == $n) | .[1] | select(frame | not) ] as $own
      | ([ $own[] | select(test("^ *--- FAIL: ")) ] + [ $own[] | select(test("^ *--- FAIL: ") | not) ])[]
      | indent($d) + . ] | join("");
def leftover($s; $p): [ ($s.buf[$p] // {}) | keys[] as $t | failed_lines($s; $p; $t) ] | join("");
foreach (inputs, {eof: true}) as $l ({buf: {}, st: {}, pkg: {}, out: ""};
  .out = ""
  | if ($l | type) == "object" then
      . as $s
      | .out = ([ ($s.pkg | keys[]) as $p | leftover($s; $p) + $s.pkg[$p] ] | join(""))
        + ([ ($s.buf | keys[]) as $p | select($s.pkg[$p] == null) | leftover($s; $p) ] | join(""))
      | .out += (if $s.anyfail and $tail then "FAIL\n" else "" end)
      | .pkg = {} | .buf = {}
    else
      ($l | try fromjson catch null) as $e
      | if ($e | type) != "object" or ($e.Action | type) != "string" then .out = $l + "\n"
        elif $e.Action == "build-output" then .out = ($e.Output // "")
        else
          ($e.Package // "") as $p
          | if ($e.Test | type) == "string" then
              ($e.Test | split("/")[0]) as $top
              | if $e.Action == "output" then .buf[$p][$top] += [[$e.Test, ($e.Output // "")]]
                elif ($e.Action | ended) then
                  .st[$p + " " + $e.Test] = $e.Action
                  | if $e.Test == $top then
                      (if $e.Action == "fail" then . as $s | .pkg[$p] += failed_lines($s; $p; $top) else . end)
                      | del(.buf[$p][$top])
                    else . end
                else . end
            elif $e.Action == "output" then
              (if $e.Output == "PASS\n" then . else .pkg[$p] += ($e.Output // "") end)
            elif ($e.Action | ended) then
              (if $e.Action == "fail" then .anyfail = true else . end)
              | . as $s
              | .out = leftover($s; $p) + ($s.pkg[$p] // "")
              | del(.pkg[$p]) | del(.buf[$p])
              | .st |= with_entries(select(.key | startswith($p + " ") | not))
            else . end
        end
    end;
  .out)
'

RENDER_VERBOSE_JQ='
inputs as $l
| ($l | try fromjson catch null) as $e
| if ($e | type) != "object" or ($e.Action | type) != "string" then $l + "\n"
  elif $e.Action == "output" or $e.Action == "build-output" then ($e.Output // "")
  else empty end
'

render() {
  case "${1:-}" in
    -v) jq -nRrj --unbuffered "$RENDER_VERBOSE_JQ" ;;
    -1) jq -nRrj --unbuffered --argjson tail false "$RENDER_JQ" ;;
    *) jq -nRrj --unbuffered --argjson tail true "$RENDER_JQ" ;;
  esac
}

# ─── gotest ─────────────────────────────────────────────────────────────────
gotest() {
  local step="$1" dir n verbose="" a inserted="" i
  shift
  [ "${1:-}" = -- ] || die "usage: gate-time.sh gotest STEP -- CMD..."
  shift
  [ "$#" -gt 0 ] || die "gotest: no command"
  dir="$(record_dir)"
  if [ -z "$dir" ] || ! have_jq; then
    [ -z "$dir" ] || event "$dir" "nojq	$step"
    exec "$@"
  fi
  local cmd=()
  for a in "$@"; do
    cmd+=("$a")
    if [ -z "$inserted" ] && [ "$a" = test ]; then
      cmd+=(-json)
      inserted=1
    fi
    case "$a" in -v | -v=true | -test.v | -test.v=true) verbose=-v ;; esac
  done
  [ -n "$inserted" ] || die "gotest: no 'test' word in: $*"
  mkdir -p "$dir"
  i=1
  while [ -e "$dir/$step.$i.json" ]; do i=$((i + 1)); done
  n="$dir/$step.$i.json"
  : >"$n"
  set +e
  "${cmd[@]}" 2>&1 | tee "$n" | render $verbose
  local st=("${PIPESTATUS[@]}")
  set -e
  return "${st[0]}"
}

# ─── the summary ────────────────────────────────────────────────────────────
# steps_table DIR — "seconds<TAB>start<TAB>rc<TAB>runs<TAB>step", slowest
# first, then by name; a step with a start and no end ran until the summary.
steps_table() {
  local dir="$1" t
  t="$(now_ms)"
  awk -F'\t' -v now="$t" '
    $1 == "begin" { if (!($2 in b) || $3 < b[$2]) b[$2] = $3; runs[$2]++; if (first == "" || $3 < first) first = $3; open[$2]++ }
    $1 == "end"   { if ($3 > e[$2]) e[$2] = $3; open[$2]--; if ($4 != "" && $4 != "0") rc[$2] = $4 }
    END {
      for (s in b) {
        end = (s in e) ? e[s] : now
        r = (s in rc) ? rc[s] : (open[s] > 0 ? "-" : "0")
        printf "%.1f\t%.1f\t%s\t%d\t%s\n", (end - b[s]) / 1000, (b[s] - first) / 1000, r, runs[s], s
      }
    }' "$dir/events" | sort -t "$(printf '\t')" -k1,1nr -k5,5
}

# json_rows DIR KIND — packages: "seconds<TAB>result<TAB>step<TAB>package";
# tests: "seconds<TAB>result<TAB>step<TAB>package<TAB>test" (>= 30 s).
json_rows() {
  local dir="$1" kind="$2" f base step label
  for f in "$dir"/*.json; do
    [ -e "$f" ] || continue
    base="$(basename "$f" .json)"
    step="${base%%.*}"
    label=""
    case "$base" in *.shard-*) label=" [shard ${base##*.shard-}]" ;; esac
    if [ "$kind" = packages ]; then
      jq -R -r --arg step "$step" --arg label "$label" '
        fromjson? | select(type == "object" and (.Test == null) and (.Action == "pass" or .Action == "fail" or .Action == "skip") and (.Elapsed != null))
        | [(.Elapsed | tostring), .Action, $step, (.Package // "") + $label] | @tsv' "$f"
    else
      jq -R -r --arg step "$step" --argjson min "$SLOW_TEST_SECONDS" '
        fromjson? | select(type == "object" and (.Test | type) == "string" and (.Action == "pass" or .Action == "fail") and ((.Elapsed // 0) >= $min))
        | [(.Elapsed | tostring), .Action, $step, (.Package // ""), .Test] | @tsv' "$f"
    fi
  done
}

# host_line — the CPU count and model: two trees three commits and 99 lines
# apart measured 57.7 min (107911f6b, the older) and 35.3 min (25ff9e6e0) in
# overlapping runs on two CI runners of one label, and a reading needs to
# tell the runner from the code
# (docs/bench/readings/hk-5-gate-time-2026-12-03.md).
host_line() {
  local n model
  case "$(uname -s)" in
    Darwin)
      n="$(sysctl -n hw.ncpu 2>/dev/null || echo '?')"
      model="$(sysctl -n machdep.cpu.brand_string 2>/dev/null || echo unknown)"
      ;;
    *)
      n="$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo '?')"
      model="$(awk -F': *' '/^model name/ { print $2; exit }' /proc/cpuinfo 2>/dev/null)"
      ;;
  esac
  echo "$(uname -s) ${n} CPUs, ${model:-unknown}"
}

# partial_line DIR — one line when the test step ran only a TEST_PART part.
partial_line() {
  local parts
  parts="$(awk -F'\t' '$1 == "part" { print $2 }' "$1/events" | sort -u | paste -sd, -)"
  [ -z "$parts" ] || echo "gate-time: PARTIAL run, TEST_PART=${parts}: the test step ran only this part, so this is not a whole gate"
}

report() {
  local dir="$1"
  report_body "$dir"
  [ ! -s "$dir/events" ] || partial_line "$dir"
}

report_body() {
  local dir="$1" tab steps rows total n s
  tab="$(printf '\t')"
  [ -s "$dir/events" ] || {
    echo "gate-time: no step records in $dir"
    return 0
  }
  echo
  echo "gate-time: where the gate's time went (steps run concurrently, so their times overlap)"
  partial_line "$dir"
  echo "gate-time: host: $(host_line)"
  steps="$(steps_table "$dir")"
  [ -n "$steps" ] || {
    echo "gate-time: no step began"
    return 0
  }
  total="$(awk -F'\t' '{ e = $1 + $2; if (e > m) m = e } END { printf "%.1f", m }' <<<"$steps")"
  echo "gate-time: steps, slowest first (wall ${total}s from the first step's start)"
  printf 'gate-time: %10s %9s %4s %4s  %s\n' seconds start rc runs step
  awk -F'\t' '{ printf "gate-time: %10.1f %9.1f %4s %4d  %s\n", $1, $2, $3, $4, $5 }' <<<"$steps"
  if grep -q '^nojq' "$dir/events"; then
    echo "gate-time: jq is not installed: no package or test tables (go test ran without -json)"
    return 0
  fi
  rows="$(json_rows "$dir" packages | sort -t "$tab" -k3,3 -k1,1gr -k4,4)"
  for s in $(cut -f3 <<<"$rows" | sort -u); do
    [ -n "$s" ] || continue
    n="$(awk -F'\t' -v s="$s" '$3 == s' <<<"$rows" | wc -l | tr -d ' ')"
    echo "gate-time: step $s, slowest test packages ($([ "$n" -gt "$TOP_PACKAGES" ] && echo "$TOP_PACKAGES of $n" || echo "$n"))"
    printf 'gate-time: %10s %-6s  %s\n' seconds result package
    awk -F'\t' -v s="$s" '$3 == s' <<<"$rows" | sort -t "$tab" -k1,1gr -k4,4 | head -n "$TOP_PACKAGES" |
      awk -F'\t' '{ printf "gate-time: %10.1f %-6s  %s\n", $1, $2, $4 }'
  done
  rows="$(json_rows "$dir" tests | sort -t "$tab" -k1,1gr -k3,3 -k4,4 -k5,5)"
  n=0
  [ -z "$rows" ] || n="$(wc -l <<<"$rows" | tr -d ' ')"
  echo "gate-time: tests that took ${SLOW_TEST_SECONDS}s or more ($n; subtests listed too, inside their parent's time)"
  printf 'gate-time: %10s %-6s %-21s %s\n' seconds result step 'package test'
  [ -z "$rows" ] || awk -F'\t' '{ printf "gate-time: %10.1f %-6s %-21s %s %s\n", $1, $2, $3, $4, $5 }' <<<"$rows"
}

# skips DIR — "step package test" of every top-level test a step skipped.
skips() {
  local dir="$1" f base rows n
  [ -n "$dir" ] && [ -d "$dir" ] || return 0
  have_jq || {
    echo "gate-time: jq is not installed: no skipped-test list"
    return 0
  }
  rows="$(for f in "$dir"/*.json; do
    [ -e "$f" ] || continue
    base="$(basename "$f" .json)"
    jq -R -r --arg step "${base%%.*}" '
      fromjson? | select(type == "object" and .Action == "skip" and (.Test | type) == "string" and (.Test | contains("/") | not))
      | [$step, (.Package // ""), .Test] | join(" ")' "$f"
  done | sort -u)"
  n=0
  [ -z "$rows" ] || n="$(wc -l <<<"$rows" | tr -d ' ')"
  echo "gate-time: skipped top-level tests ($n)"
  [ -z "$rows" ] || sed 's/^/gate-time: skip /' <<<"$rows"
}

# failed_and_settled DIR — "yes" when a step other than test failed and
# every step that began has ended.
failed_and_settled() {
  awk -F'\t' '
    $1 == "begin" { open[$2]++ }
    $1 == "end"   { open[$2]--; if ($2 != "test" && $4 != "" && $4 != "0") failed = 1 }
    END { for (s in open) if (open[s] > 0) busy = 1; print (failed && !busy) ? "yes" : "no" }
  ' "$1/events"
}

failed_steps() {
  awk -F'\t' '$1 == "end" && $4 != "" && $4 != "0" { printf "%s%s exit %s", sep, $2, $4; sep = ", " }' "$1/events"
}

# finish DIR — keep records before removing the summary's scratch directory.
finish() {
  local dir="$1" keep="${FATHOM_GATE_TIME_KEEP:-}" file
  if [ -n "$keep" ]; then
    # Resolve aliases before copying so cleanup cannot remove the kept records.
    if mkdir -p "$keep" && keep="$(cd "$keep" && pwd -P)"; then
      case "$keep/" in
        "$(cd "$dir" && pwd -P)/"*)
          echo "gate-time: FATHOM_GATE_TIME_KEEP must be outside the record directory" >&2
          return 1
          ;;
      esac
      for file in "$dir"/*; do
        [ -f "$file" ] || continue
        cp "$file" "$keep/" || return 1
      done
    else
      return 1
    fi
  fi
  rm -rf "$dir"
}

summary() {
  local dir
  dir="$(record_dir)"
  [ -n "$dir" ] && [ -d "$dir" ] || return 0
  if mkdir "$dir/printed" 2>/dev/null; then
    report "$dir" || echo "gate-time: the summary failed (exit $?); the gate's verdict is unchanged"
    finish "$dir" || echo "gate-time: could not keep records; original records remain in $dir" >&2
  fi
}

case "${1:-}" in
  begin)
    [ "$#" -eq 2 ] || die "usage: gate-time.sh begin STEP"
    set +e # a record never fails a step
    dir="$(record_dir)"
    [ -n "$dir" ] || exit 0
    [ -d "$dir" ] || sweep
    event "$dir" "begin	$2	$(now_ms)"
    exit 0
    ;;
  end)
    [ "$#" -ge 2 ] && [ "$#" -le 3 ] || die "usage: gate-time.sh end STEP [RC]"
    set +e
    dir="$(record_dir)"
    [ -n "$dir" ] || exit 0
    [ -d "$dir" ] || exit 0 # no begin, or the summary already printed
    rc="${3:-0}"
    event "$dir" "end	$2	$(now_ms)	${rc:-0}"
    # validate:unleased's deferred summary never runs when a dependency
    # failed (go-task skips the task's cmds), and go-task lets the other
    # dependencies finish: the last step to end after a failure prints it.
    if [ "$2" != test ] && [ "$(failed_and_settled "$dir")" = yes ] && mkdir "$dir/printed" 2>/dev/null; then
      echo "gate-time: a step failed ($(failed_steps "$dir")); every started step has ended"
      report "$dir" || true
      finish "$dir" || echo "gate-time: could not keep records; original records remain in $dir" >&2
    fi
    exit 0
    ;;
  part)
    [ "$#" -eq 2 ] || die "usage: gate-time.sh part PART"
    set +e
    dir="$(record_dir)"
    [ -n "$dir" ] || exit 0
    [ -d "$dir" ] || sweep
    event "$dir" "part	$2"
    exit 0
    ;;
  gotest)
    [ "$#" -ge 3 ] || die "usage: gate-time.sh gotest STEP -- CMD..."
    shift
    gotest "$@"
    ;;
  dir) record_dir ;;
  summary)
    set +e
    summary
    exit 0
    ;;
  render)
    shift
    render "${1:-}"
    ;;
  report)
    [ "$#" -eq 2 ] || die "usage: gate-time.sh report DIR"
    report "$2"
    ;;
  skips)
    [ "$#" -le 2 ] || die "usage: gate-time.sh skips [DIR]"
    if [ "$#" -eq 2 ]; then skips "$2"; else skips "$(record_dir)"; fi
    ;;
  *) die "usage: gate-time.sh begin|end|part|gotest|dir|summary|render|report|skips (see the header)" ;;
esac
