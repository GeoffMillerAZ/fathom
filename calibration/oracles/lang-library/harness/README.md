# Language evidence runner

The coordinator owns the journal and the reader checkout. Workers execute
only local, preselected commands. A proposal, native preflight result or
successful split-work report cannot update a plan check or a capability.
See the [inventory](../../../../docs/bench/readings/language-bringup/lh-1.md)
and the [route evidence](../../../../docs/bench/readings/language-bringup/lh-3.md).

## Replay the controller

Use Python 3.12 or later on a POSIX host with process group and process
start-time inspection. Set TMPDIR and GOTMPDIR to the same private directory
outside either module. Use a clean repository root. The tests create local
temporary repositories and short-lived process groups. No model is needed.

```sh
h="$PWD/calibration/oracles/lang-library/harness"
python3 -BWerror -m unittest discover -s "$h"
(cd "$h" && python3 -BWerror -m unittest test_roster test_policy_binding \
  test_route test_eligibility test_independence test_transport test_ladder)
```

The offline checker and its fixture tests live in Agentic Kit under
`examples/split-work/check`. Build them in the sibling module. The tested
revision is `dd30a1ebec977b936a82a6ea4b8627fdb820e813`. Use an independent,
clean checkout of that revision and existing dependencies. The examples run
the real Kit request adapters against a test executable and an HTTP stub.
They never dispatch an installed CLI or a remote request.

```sh
set -eu
test "$(git -C ../agentic-kit rev-parse HEAD)" = dd30a1ebec977b936a82a6ea4b8627fdb820e813
test -z "$(git -C ../agentic-kit status --porcelain)"
tools=$(mktemp -d "$TMPDIR/language-check.XXXXXXXX")
(
  cd ../agentic-kit
  export GOWORK=off GOPROXY=off
  go test -race -p 1 -count=1 ./examples/split-work/check
  go build -p 1 -buildvcs=true -o "$tools/checksplit" ./examples/split-work/check
)
go build -p 1 -buildvcs=true -o "$tools/indexbench" ./cmd/indexbench
```

## Enroll and resume

Use a new label after the normal validation workflow has built a private
gate store at the current commit. The snapshot checks the checkout path,
store identity, stamped binaries, evidence and derived files. Keep the
initial tool pair and the whole private run directory together.

```sh
label=first-reading
python3 -B "$h/capture.py" "$label"
assignment=$(python3 -B "$h/enroll.py" "$label")
status=0
python3 -B "$h/grade.py" "$label" "$assignment" "$tools/indexbench" "$tools/checksplit" || status=$?
case "$status" in
  0|2) python3 -B "$h/reconcile.py" "$label" "$assignment" ;;
  *) exit "$status" ;;
esac
test "$status" -eq 0
```

An exit of 2 from the grader means the batch contains a held report.
The example reconciles held reports and leaves the shell nonzero for inspection.
A native miss or an unmeasured state creates work. A missing state holds
the item for diagnosis. A surprising pass means the open projection
needs investigation. Treat a failed process or malformed reply separately
from all of these.

Use the same assignment to resume. Every completed baseline is compared
to the stored receipt before any other command runs for that item.
After the initial calibration use `enroll.py LABEL START SIZE` for the
next ordered batch, with size at most 20. Use a different label for a
different revision. Never replace a missing journal with an empty one.
Reconcile uncertain leases with process identity and proof of exit.
Do not signal a recovered PID on the basis of the number alone.

## Evidence and routing

* A sample must cover headroom, swap growth and lease contention. Native
  calibration starts serially. Additional specialists require current
  capacity and repeated matched trials with independent receipts.
  Keep the owner of SQLite on the main thread and commands in private
  directories. An expired sample or a shutdown stops new launches.
* `propose_packet` consumes scoped host and quality observations. Its
  result is data for the coordinator. A missing grant, stale policy,
  revoked selector, unverified billing method or uncertain attempt holds
  the route. No credential, login or provider dispatch is part of this
  command set. A live host still needs to check its own runtime policy.
* Validate candidate deltas against native answers, negative and held-out
  controls and uncached downstream tests before independent review.
  The publication check re-reads the local full-gate receipt and remote
  branch after a normal, successful push. It cannot publish a branch.

## Check historical readings

Run `python3 -B "$h/reading_health.py" "$label"` at the snapshot revision
before choosing positive examples. A missing pooled count remains unknown.
Review each above-threshold result against the original subjects and
measurement rules before using it as evidence. See the
[recorded parser review](../../../../docs/bench/readings/language-bringup/lh-5-parser-review.md).
