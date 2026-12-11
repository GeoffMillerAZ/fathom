# LX-3c sizing instrument

The verdict and output readings of the LX-3c sizing (ruling F169-R4, with
F170-R2 to R5). It does not time anything: the cost reading is the LX-53b
cost instrument (`../lx53b-cost/`) run on the prototype tree.

A prototype tree is a scratch branch that never lands (F169-R6). It stands on
the unmodified tree and carries a probe hook, `extractor.LX3CProbe`, called at
the syntax step of every read that reaches one. The hook reports what the step
did (`Gate`: `query`, `skip` or `joined`, the report's count, whether the run
failed) and the probe's own readings on the same tree: `tsErrorCount`, the K1
export flag when the blob carries it, and the K2 flag read from guest memory.

## The driver

`main.go.txt` is the driver. It is kept as text because it compiles only with the run's build overlay
(`lang.LX3CSetRaw`), and `sizing.py run` copies it into the tree under test as `main.go`. It reads JSON
lines on stdin, one file each, through the public reader
(`lang.New`, `Reader.Extract`), twice:

- `public`: as the reader serves it;
- `raw`: with syntax withholding off, the raw door of the LX-3 replay
  (`../lx3-check/build_raw_door.py`), so the TypeScript report, which the
  reader withholds, is compared too. The build overlay adds a switch,
  `lang.LX3CSetRaw`, to `pkg/lang/capabilities.go`, so one binary reads both.

For each read it writes the dialect, skip, `Incomplete`, `SyntaxErrorCount`,
whether `SyntaxErrors` is nil, a digest of the count and positions (nil kept
apart from empty) and a digest of the whole result. On a tree with the hook,
`probe.go.txt` is added as `probe.go` and the raw read's syntax steps are
written as `probe`.

## The runner

```sh
python3 sizing.py run --tree TREE --population pools --pools POOLS.json \
  --subjects SUBJECTS --bin-dir BIN --build-flags '-p 2' --out RUN.jsonl
python3 sizing.py run --tree TREE --population lx3 --repo TREE --pins PINS \
  --receipt CASES.json --scratch SCRATCH --bin-dir BIN --build-flags '-p 2' --out RUN.jsonl
python3 sizing.py compare --base BASE.jsonl --proto PROTO.jsonl --base-commit SHA \
  --proto-commit SHA --kind k1|k2|k3|probe --population pools|lx3 [--receipt CASES.json] --out SUMMARY.json
python3 -B test_sizing.py
```

`run` refuses a tree that is not clean, builds the driver inside it (in the
gitignored `workspace/tmp/`, removed afterwards) and records the binary's VCS
stamp in the first line. `compare` refuses a run whose stamp is not the
commit named or is modified.

Populations:

- `pools`: every membership of a pool file in the `subjects.json` shape,
  read from the subjects at their pins, each checked by digest. The named
  skip of the LX-53b orders file is read like any other member; it reaches
  no syntax step.
- `lx3`: every applicable case of the LX-3 frozen corpus, original and
  mutants, regenerated with the replay's own `entries` and `variants`
  (`../lx3-check/replay.py`) from the pins checkout. Each case's identity and
  digest must equal the published per-case receipt's, in its order, or the
  run stops.

## The readings

Output (F169-R4): per read and side, the syntax digest of the prototype
against the base run of the unmodified tree; the differences, as a count and
the first ten by path; the `Incomplete` differences the same way (F170-R5);
and the count of whole-result digest differences.

Verdict, over every syntax step of the prototype's raw reads:

- (a) the final answer, count 0, against `tsErrorCount == 0` on the same tree.
  A step whose run failed is counted as a failed syntax run (F170-R5) and
  has no answer;
- for a gate (`k1`, `k2`): (b1) flag clean while `tsErrorCount > 0`, the
  unsound direction, and (b2) flag set while `tsErrorCount == 0`, by pool and
  by grammar (F170-R2). K1 steps on a blob without the export are counted
  as `flag_absent`;
- on every tree: the K1 flag against the K2 flag wherever both exist
  (F170-R3);
- on `lx3`: steps with the K2 flag set and `tsErrorCount == 0`, by grammar
  and by the receipt's native grade, accepted, rejected or ungraded
  (F170-R4).

`--kind probe` reads a tree that carries only the hook: its output against
the unmodified tree shows the hook changes nothing, and its failed syntax
runs are the unmodified tree's.
