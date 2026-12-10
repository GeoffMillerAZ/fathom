# LX-74v count instrument

The counts V-W0 to V-W6 of `LX-NOTE-74v` version 3 (ruling F152-R7) on
the LX-74h pool, counter and sizing as frozen. `../lx74h-count/` and
`../lx74v-sizing/` are imported, not changed. The native rules this
instrument applies (the step facts, the token rule for `placed`, keys,
lists and the interpretation choices I1 to I13) are written in
`docs/bench/readings/library-excellence/lx-74v-wcount.md` under "Native
rules".

- `w.py` holds the step facts, one engine that reads a revision under a
  configuration of switches, and the count. With every switch off the
  engine applies the sizing's P4 to P10 as `v.py` writes them, taking
  `items` and `dynamic` (without `try`) from the restated step facts and
  `index` from the separator counter. That is control V-W0: unless it
  gives the frozen `v.json` figures exactly (201,652 and 204,317 with
  equal pairs, every subject, with and without equal pairs, and the
  LX-74h K11), nothing else is counted. `SWITCHES` turns the note's rules
  on one at a time and attributes the difference from 201,652 by cause.
- `test_w.py` holds the fixtures: step facts and `placed` (tokens only),
  the rules on revisions, each rule isolated by the reason it gives, the
  two shapes F152-R7 owes on the pinned `cue`, and the legacy switch
  against `v.py`. Every rule mutant of `w.py` the reading lists turns a
  fixture red except three, each equivalent: the depth dropped from the
  key (V-Q1(d) gives every occurrence of an indexed name the same depth
  at each step), V-Q4's prefix half of the list path condition (an
  occurrence lies inside its P, so its steps always begin with P's), and
  `!=` weakened to `>` on the depth of the steps below P (a list inside
  P's value has at least P's label count above it). The revision
  fixtures need `LX74H_RUNTIME`, a directory with the two runtime
  executables.
- `w.json` lists under `escalations` the two rules of the note's text
  that need a choice (F152-R8): `depth` against the walk, and `placed`
  under a pattern label.

The opt-in Go test `TestLX74vWCount` in `pkg/lang/cue/lx74v_wcount_test.go`
checks the frozen inputs and the runtime by digest, reruns `count.py` and
`v.py` and requires the frozen `count.json` and `v.json` byte for byte,
then runs `w.py`.

```sh
(cd calibration/oracles/lang-library/lx74v-wcount && LX74H_RUNTIME=RUNTIME python3.13 -B test_w.py)
FATHOM_LX74VW_FROZEN=FROZEN FATHOM_LX74VW_RUNTIME=RUNTIME FATHOM_LX74VW_OUT=OUT \
  go test -race -p 2 -count=1 -timeout 180m -run 'TestLX74vWCount$' ./pkg/lang/cue/
```

`FROZEN` is the directory an LX-74h count run wrote. `OUT` must not exist
and must sit outside the repository: the fixtures are `.cue` files.
