# LP2-43 grader

Grades the `match.*` facts of the Kyverno and Gatekeeper packs against each
engine's own matching. Reading: `docs/bench/readings/library-platform/lp2-43-policy-match.md`.

It needs `fathom-lang` built from this tree, the Kyverno CLI of a release that
still runs `kyverno.io` policies (v1.19.2), and the corpora cloned at the pins in
the reading. Gatekeeper comes from `go.mod` here.

```sh
go build -o "$WORK/grade" .
mkdir "$WORK/cases"
"$WORK/grade" -lang "$WORK/fathom-lang" -kyverno "$WORK/kyverno" -work "$WORK/cases" \
  gatekeeper-library kyverno-policies kyverno-policies-main
```

Each graded rule is saved under `-work`, so a second start goes on from there.
To record the fixture answers that `TestMatchTargetsAgreeWithEngines` replays:

```sh
"$WORK/grade" ... -record answers.json fixtures
```
