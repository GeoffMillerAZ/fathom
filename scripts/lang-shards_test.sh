#!/usr/bin/env bash
# HK-19 controls for both shard packages and their retained timing records.
set -euo pipefail
export LC_ALL=C

scripts="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
root="$(cd "$scripts/.." && pwd -P)"
module="$(awk '$1 == "module" { print $2; exit }' "$root/go.mod")"
scratch="$(mktemp -d "${TMPDIR:-/tmp}/fathom-lang-shards-test.XXXXXX")"
trap 'rm -rf "$scratch"' EXIT

fail() { echo "lang-shards test: $*" >&2; exit 1; }

cat >"$scratch/fake.test" <<'FAKE'
#!/usr/bin/env bash
set -e
pattern=""
mode=""
verbose=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -test.list) mode=list; pattern="$2"; shift ;;
    -test.run=*) mode=run; pattern="${1#*=}" ;;
    -test.v=test2json) verbose=1 ;;
  esac
  shift
done
for name in TestA TestB TestC TestD TestE TestF; do
  [[ "$name" =~ $pattern ]] || continue
  if [ "$mode" = list ]; then
    printf '%s\n' "$name"
  else
    printf '%s\n' "$name" >>"$RAN"
    if [ -n "$verbose" ]; then
      printf '=== RUN   %s\n--- PASS: %s (0.01s)\n' "$name" "$name"
    fi
  fi
done
[ "$mode" = list ] || echo PASS
FAKE
chmod +x "$scratch/fake.test"
export FATHOM_TEST_SHARDS_BIN="$scratch/fake.test" FATHOM_TEST_SHARDS=4
export RAN="$scratch/ran"
unset FATHOM_TEST_SHARDS_JSON_DIR
printf '%s\n' TestA TestB TestC TestD TestE TestF >"$scratch/want"
mkdir -p "$scratch/bad-plan/scripts" "$scratch/bad-plan/cmd/fathom" "$scratch/bad-plan/cmd/fathom-lang"
cp "$root/go.mod" "$scratch/bad-plan/go.mod"

for pkg in cmd/fathom cmd/fathom-lang; do
  other=cmd/fathom
  [ "$pkg" != "$other" ] || other=cmd/fathom-lang
  export FATHOM_TEST_SHARDS_WEIGHTS="$scratch/${pkg##*/}.tsv"
  printf '# package: %s/%s\nTestA\t1\n' "$module" "$pkg" >"$FATHOM_TEST_SHARDS_WEIGHTS"

  : >"$RAN"
  bash "$scripts/test-shards.sh" "$pkg" >"$scratch/control.out" 2>&1 ||
    fail "$pkg control failed: $(cat "$scratch/control.out")"
  sort "$RAN" | cmp -s "$scratch/want" - || fail "$pkg did not run every listed test exactly once"

  expected_shards=4
  [ "$pkg" != cmd/fathom ] || expected_shards=6
  : >"$RAN"
  FATHOM_TEST_SHARDS=6 bash "$scripts/test-shards.sh" "$pkg" >"$scratch/override.out" 2>&1 ||
    fail "$pkg count override run failed: $(cat "$scratch/override.out")"
  actual_shards=$(grep -c "^ok .*shard " "$scratch/override.out")
  [ "$actual_shards" = "$expected_shards" ] ||
    fail "$pkg launched $actual_shards shards with FATHOM_TEST_SHARDS=6, expected $expected_shards"
  sort "$RAN" | cmp -s "$scratch/want" - || fail "$pkg count override changed test coverage"

  # Mutate only the production planner's output pipe in a disposable copy.
  for mutation in '1d' '1p'; do
    awk -v edit="$mutation" '
      /^plan "\$\{scratch\}\/list"/ {
        sub(/ >/, " | sed " edit " >")
        edits++
      }
      { print }
      END { if (edits != 1) exit 1 }
    ' "$scripts/test-shards.sh" >"$scratch/bad-plan/scripts/test-shards.sh" ||
      fail "could not inject a dropped or doubled planner row"
    : >"$RAN"
    if bash "$scratch/bad-plan/scripts/test-shards.sh" "$pkg" >"$scratch/mutation.out" 2>&1; then
      fail "$pkg accepted a plan mutated with sed $mutation"
    fi
    grep -Fq 'the plan does not cover the test list exactly' "$scratch/mutation.out" ||
      fail "$pkg failed for a reason other than the plan: $(cat "$scratch/mutation.out")"
    [ ! -s "$RAN" ] || fail "$pkg started a shard with an invalid plan"
  done

  printf '# package: %s/%s\n' "$module" "$other" >"$scratch/wrong.tsv"
  rc=0
  FATHOM_TEST_SHARDS_WEIGHTS="$scratch/wrong.tsv" bash "$scripts/test-shards.sh" "$pkg" >"$scratch/wrong.out" 2>&1 || rc=$?
  [ "$rc" = 1 ] || fail "$pkg weights mismatch exited $rc"
  grep -Fq "package $module/$pkg differs from weights package $module/$other " "$scratch/wrong.out" ||
    fail "weights mismatch must name both packages: $(cat "$scratch/wrong.out")"
  [ ! -s "$RAN" ] || fail "a shard started with another package's weights"
done

# Two parts of cmd/fathom-lang together run every test once, and each runs some.
export FATHOM_TEST_SHARDS_WEIGHTS="$scratch/fathom-lang.tsv"
: >"$scratch/parts.ran"
for k in 1 2; do
  : >"$RAN"
  FATHOM_TEST_SHARDS_PART="$k/2" bash "$scripts/test-shards.sh" cmd/fathom-lang >"$scratch/part.out" 2>&1 ||
    fail "part $k/2 failed: $(cat "$scratch/part.out")"
  [ -s "$RAN" ] || fail "part $k/2 ran no test"
  cat "$RAN" >>"$scratch/parts.ran"
done
sort "$scratch/parts.ran" | cmp -s "$scratch/want" - || fail "the two parts did not run every listed test exactly once"
: >"$RAN"
for bad in 3/2 0/2 1/0 1 x/2 1/; do
  if FATHOM_TEST_SHARDS_PART="$bad" bash "$scripts/test-shards.sh" cmd/fathom-lang >"$scratch/part.out" 2>&1; then fail "part $bad was accepted"; fi
done
if FATHOM_TEST_SHARDS_WEIGHTS="$scratch/fathom.tsv" FATHOM_TEST_SHARDS_PART=1/2 bash "$scripts/test-shards.sh" cmd/fathom >"$scratch/part.out" 2>&1; then
  fail "a part of cmd/fathom was accepted"
fi
[ ! -s "$RAN" ] || fail "a refused part started a shard"

for writer in FATHOM_LX40_NATIVE FATHOM_LX41_OUT FATHOM_LX42_OUT FATHOM_LX42_F205_OUT \
  FATHOM_LX43_OUT FATHOM_LX43_REVISIONS FATHOM_LX43B_OUT; do
  if env "$writer=" bash "$scripts/test-shards.sh" cmd/fathom-lang >"$scratch/writer.out" 2>&1; then
    fail "cmd/fathom-lang shards accepted set $writer"
  fi
  grep -Fq "$writer is set" "$scratch/writer.out" || fail "shard refusal must name $writer"
  [ ! -s "$RAN" ] || fail "a shard started with $writer set"
done

# Both streams write shard 1 into the same recorder directory. Prove it can
# label both, retain every record byte-for-byte, and delete its scratch.
command -v jq >/dev/null 2>&1 || fail "jq is needed to check shard JSON"
export FATHOM_GATE_TIME_DIR="$scratch/records"
export FATHOM_TEST_SHARDS_JSON_DIR="$FATHOM_GATE_TIME_DIR"
export FATHOM_GATE_TIME_KEEP="$scratch/kept"
bash "$scripts/gate-time.sh" begin test
for pkg in cmd/fathom cmd/fathom-lang; do
  export FATHOM_TEST_SHARDS_WEIGHTS="$scratch/${pkg##*/}.tsv"
  bash "$scripts/test-shards.sh" "$pkg" >"$scratch/record.out" 2>&1 ||
    fail "$pkg JSON run failed: $(cat "$scratch/record.out")"
  grep -Fq "test-shards: $module/$pkg: 6 tests in 4 shards" "$scratch/record.out" ||
    fail "the shard summary does not name the package and test count"
  for i in 1 2 3 4; do
    rec="$FATHOM_GATE_TIME_DIR/test.${pkg##*/}.shard-$i.json"
    [ -s "$rec" ] || fail "missing $rec"
    jq -e -s --arg pkg "$module/$pkg" 'any(.[]; .Package == $pkg and .Action == "pass" and .Test == null)' "$rec" >/dev/null ||
      fail "$rec has no passing package terminal"
  done
done
bash "$scripts/gate-time.sh" end test 0
cp -R "$FATHOM_GATE_TIME_DIR" "$scratch/expected"
bash "$scripts/gate-time.sh" summary >"$scratch/summary"
for pkg in cmd/fathom cmd/fathom-lang; do
  grep -Fq "$module/$pkg [shard 1]" "$scratch/summary" || fail "summary did not label shard 1 of $pkg"
done
[ ! -e "$FATHOM_GATE_TIME_DIR" ] || fail "summary left its scratch directory"
cmp_records() { diff -qr "$scratch/expected" "$FATHOM_GATE_TIME_KEEP" >/dev/null; }
cmp_records || fail "retained records differ from the original records"
rm "$FATHOM_GATE_TIME_KEEP/test.fathom-lang.shard-1.json"
if cmp_records; then fail "the keep check accepted a missing record"; fi

# A real signal disposition probe runs at shard entry in both output modes.
cat >"$scratch/signal.test" <<'PERL'
#!/usr/bin/env perl
use strict;
use warnings;
use POSIX qw(SIGINT sigaction);
if ($ARGV[0] eq '-test.list') {
    print map { "$_\n" } grep { /$ARGV[1]/ } qw(TestA TestB TestC TestD);
    exit;
}
my $action = POSIX::SigAction->new;
sigaction(SIGINT, undef, $action) or die "sigaction: $!";
open my $entry, '>>', $ENV{SHARD_SIGNALS} or die "open signal record: $!";
print {$entry} $action->handler, " ", $$, "\n";
close $entry or die "close signal record: $!";
if ($ENV{WAIT_FOR_INTERRUPT}) {
    sleep 30 while 1;
}
print "PASS\n";
PERL
chmod +x "$scratch/signal.test"
export FATHOM_TEST_SHARDS_BIN="$scratch/signal.test" SHARD_SIGNALS="$scratch/signals"
# Some shells start a background job with SIGINT at its default, others
# ignore it. Both runs below start from a parent that ignores SIGINT, so the
# shim is needed, and its absence shows, on every host.
ignoring_interrupt() { (trap '' INT; exec "$@"); }
check_default_signals() {
  [ "$(wc -l <"$SHARD_SIGNALS" | tr -d ' ')" = 4 ] &&
    [ "$(awk '$1 == "DEFAULT"' "$SHARD_SIGNALS" | wc -l | tr -d ' ')" = 4 ]
}
for pkg in cmd/fathom cmd/fathom-lang; do
  for mode in plain json; do
    jsondir=""
    [ "$mode" != json ] || jsondir="$scratch/signal-json"
    : >"$SHARD_SIGNALS"
    FATHOM_TEST_SHARDS_WEIGHTS="$scratch/${pkg##*/}.tsv" FATHOM_TEST_SHARDS_JSON_DIR="$jsondir" \
      ignoring_interrupt bash "$scripts/test-shards.sh" "$pkg" >"$scratch/signal.out" 2>&1 ||
      fail "$pkg $mode signal run failed: $(cat "$scratch/signal.out")"
    check_default_signals || fail "$pkg $mode expected four default SIGINT dispositions: $(cat "$SHARD_SIGNALS")"
  done
done

# Failing disposition twin: omit the launcher shim in a disposable copy.
awk '
  /^for i in \$shards; do$/ && !replaced++ { print "shard_cmd=(\"$bin\")" }
  { print }
' "$scripts/test-shards.sh" >"$scratch/bad-plan/scripts/test-shards.sh"
# The real runner now uses the array for exec. The mutated assignment restores
# the old direct invocation while preserving the rest of the runner.
: >"$SHARD_SIGNALS"
FATHOM_TEST_SHARDS_JSON_DIR= ignoring_interrupt bash "$scratch/bad-plan/scripts/test-shards.sh" cmd/fathom-lang >"$scratch/ignored.out" 2>&1 ||
  fail "signal negative twin failed to run: $(cat "$scratch/ignored.out")"
[ "$(awk '$1 == "IGNORE"' "$SHARD_SIGNALS" | wc -l | tr -d ' ')" = 4 ] ||
  fail "the old launcher did not reproduce four ignored dispositions: $(cat "$SHARD_SIGNALS")"
if check_default_signals; then fail "the disposition check accepted ignored SIGINT"; fi

# Drive the runner from a parent which starts it with SIGINT at its default
# and puts it in a private process group for cleanup of the failing twin.
check_interrupt() {
  WAIT_FOR_INTERRUPT=1 perl -MPOSIX=WNOHANG,setpgid -e '
    use strict;
    use warnings;
    my ($runner, $pkg, $record) = @ARGV;
    my $pid = fork();
    die "fork: $!" unless defined $pid;
    if (!$pid) {
        setpgid(0, 0) == 0 or die "setpgid: $!";
        $SIG{INT} = "DEFAULT";
        exec "bash", $runner, $pkg or die "exec: $!";
    }
    my @shards;
    # A minute: in json mode the runner first builds test2json, slow on a fresh runner.
    for (1 .. 3000) {
        open my $f, "<", $record or die "open signal record: $!";
        @shards = map { / (\d+)$/ ? $1 : () } <$f>;
        last if @shards == 4;
        select undef, undef, undef, 0.02;
    }
    my $ready = @shards == 4;
    my ($runner_status, $live);
    if ($ready) {
        kill "INT", $pid;
        for (1 .. 1500) {
            if (!defined($runner_status) && waitpid($pid, WNOHANG) == $pid) {
                $runner_status = $? >> 8;
            }
            $live = grep { kill 0, $_ } @shards;
            last if defined($runner_status) && !$live;
            select undef, undef, undef, 0.02;
        }
    }
    kill "TERM", -$pid;
    waitpid($pid, 0) unless defined $runner_status;
    die "four shards did not start\n" unless $ready;
    die "SIGINT cleanup left $live live shards\n" if $live;
    die "runner did not exit with 130 after SIGINT\n" unless ($runner_status // -1) == 130;
    print "SIGINT cleanup ended all four shards\n";
  ' -- "$1" cmd/fathom-lang "$SHARD_SIGNALS"
}
for mode in plain json; do
  jsondir=""
  [ "$mode" != json ] || jsondir="$scratch/interrupt-json"
  : >"$SHARD_SIGNALS"
  FATHOM_TEST_SHARDS_JSON_DIR="$jsondir" check_interrupt "$scripts/test-shards.sh" >"$scratch/interrupt.out" 2>&1 ||
    fail "$mode interrupt control failed: $(cat "$scratch/interrupt.out")"
done
sed 's/^trap interrupt INT TERM$/trap interrupt TERM/' "$scripts/test-shards.sh" >"$scratch/bad-plan/scripts/test-shards.sh"
: >"$SHARD_SIGNALS"
if FATHOM_TEST_SHARDS_JSON_DIR= check_interrupt "$scratch/bad-plan/scripts/test-shards.sh" >"$scratch/no-trap.out" 2>&1; then
  fail "the interrupt check accepted a runner without SIGINT cleanup"
fi
grep -Eq 'SIGINT cleanup left [1-4] live shards' "$scratch/no-trap.out" ||
  fail "interrupt negative twin failed for another reason: $(cat "$scratch/no-trap.out")"

echo "lang-shards test: ok"
