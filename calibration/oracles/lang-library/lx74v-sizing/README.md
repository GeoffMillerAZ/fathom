# LX-74v sizing instrument

The sizing count of ruling F139-R5 (V1 to V5) for LX-74v, CUE field
identity inside list elements. It runs on the LX-74h pool and counter as
frozen: `../lx74h-count/` is imported, not changed. `count.Natives`,
`count.repeat_cause` and `rules.compare` pick K3's list-element repeats,
and `v.py` recomputes the K3 list-element and K11 figures and stops unless
they equal the frozen `count.json`.

- `v.py` holds the index-path rule (the element index joined to the
  written path, one index per list level), the count-equality rule (equal
  element counts at every enclosing list), the V3 admission (K11
  recomputed with Q4 kept, its bounds and the Q4 refusal causes), the V4
  element alignment and the V5 tooling probe. Its docstring states the
  rules.
- `test_v.py` holds the fixtures. The revision fixtures need
  `LX74H_RUNTIME`, a directory with the two runtime executables. The
  alignment fixtures need nothing.

The opt-in Go test `TestLX74vSizing` in `pkg/lang/cue/lx74v_sizing_test.go`
checks the frozen inputs and the runtime by digest, reruns `count.py` and
requires the LX-74h `count.json` byte for byte, then runs `v.py`.

```sh
(cd calibration/oracles/lang-library/lx74v-sizing && LX74H_RUNTIME=RUNTIME python3.13 -B test_v.py)
FATHOM_LX74V_FROZEN=FROZEN FATHOM_LX74V_RUNTIME=RUNTIME FATHOM_LX74V_OUT=OUT \
  go test -race -p 2 -count=1 -timeout 180m -run 'TestLX74vSizing$' ./pkg/lang/cue/
```

`FROZEN` is the directory an LX-74h count run wrote. `OUT` must not exist
and must sit outside the repository: the V5 fixtures are `.cue` files.
