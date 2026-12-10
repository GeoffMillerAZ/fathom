# LX-74h count instrument

The native side of the LX-74h count (K1 to K14, `LX-NOTE-74h` version 3,
ruling T70). It reuses the LX-74b native side in `../lx74b-holdout/`:
the pinned CUE v0.16.1 language server for names and starts, the
independent lexer for ends and token streams, the formatter as the
syntax veto and the LX-74b skip, withhold and dialect rules. No product
reader is imported here.

- `chain.py` is the enclosing-chain rule the note requires before K3 and
  K6 are read. It classifies each field's chain from the lexer's
  brackets: the opener of each enclosing bracket, the `for`, `if` or
  `let` clause before a `{` (inside a list too), and `|` or `&` at the
  frame's bracket depth. K14 counts labels under a struct-level `...T`,
  any bracket opened in a struct item that begins with `...`, or under a
  label expression. `test_chain.py` holds its fixtures.
- `rules.py` is the native expectation of Q1 to Q10 for one revision. It
  ports the URL userinfo rule from its text in `pkg/lang/redact.go`.
  `test_rules.py` holds fixtures from the note's build list. It needs
  `LX74H_RUNTIME`, a directory with the two runtime executables.
- `count.py` reads the frozen pool, the language server receipts and the
  reader facts, and writes `count.json` and `count.md`.

The opt-in Go test `TestLX74hCount` in `pkg/lang/cue/lx74h_count_test.go`
freezes the pool, captures the receipts and reads the three reader facts
(K9, K10 and the K13 symbols), then runs `count.py`. The runtime
executables are not tracked. Verify them against
`../lx74b-holdout/runtime-artifacts.sha256` and keep them outside tracked
files.

```sh
(cd calibration/oracles/lang-library/lx74h-count && python3.13 -B test_chain.py)
(cd calibration/oracles/lang-library/lx74h-count && LX74H_RUNTIME=RUNTIME python3.13 -B test_rules.py)
FATHOM_LX74H_REPOS=CLONES FATHOM_LX74H_RUNTIME=RUNTIME FATHOM_LX74H_OUT=OUT \
  go test -race -p 2 -count=1 -timeout 4h -run 'TestLX74hCount$' ./pkg/lang/cue/
```

`CLONES` holds bare clones `cue.git`, `netmeta.git`, `catalog.git` and
`dagger.git` from the subjects' public hosts. `OUT` must not exist.
