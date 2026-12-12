# LX-43e review syntax instrument

The instrument of the [LX-43e reading](../../../../docs/bench/readings/library-excellence/lx-43e-review-syntax.md):
the E3 `syntax` section of `fathom-lang review`, checked from outside the product. It reads the LX-43a pool
(`../lx43-review/pool.tsv`) and the LX-3 corpus, regenerated at the LX-3a pins by `../lx3-check/replay.py`, with
every identity and digest checked against the published per-case receipt. Run every script with Python 3.13 from
the repository root, with scratch directories outside the module.

| File | Role |
|---|---|
| `count.py` | N43e-B1 members, counted before any review output exists, with the native tools and the `check` binary. It counted with Python admitted (the note's list before F213-R3). |
| `compare.py` | N43e-B2: runs the delivered `review`, runs `check` on each side of every changed and added file it finds itself, applies N43e-D4 (with the Go amendment of F213-R5) and N43e-D5, and compares the list with the review's `syntax` section. Also records the fields N43e-B3 and F213-R6 c read. |
| `aggregate.py` | Reads B1 for JavaScript, B2, B3 and the R6 c Go figure from `compare.py`'s results and `count.py`'s members. |
| `goparse/main.go` | Go's native grader: `go/parser` of the toolchain it is built with, all errors; exit 0 accepts, 2 rejects. |

Native tools: CPython 3.13.17 `ast.parse` through `../lx3-check/native-python.py`, Node v26.10.0 `--check` in
the authored mode, and `goparse` built with the pinned Go toolchain.

```
python3.13 count.py --repo "$PWD" --pins "$PINS" --receipt "$CASES" --pool calibration/oracles/lang-library/lx43-review/pool.tsv \
  --repos "$BARE" --check "$FATHOM_LANG" --python "$PY313" --node "$NODE" --scratch "$S/count" --out "$S/members.jsonl"
python3.13 compare.py --repo "$PWD" --pins "$PINS" --receipt "$CASES" --pool calibration/oracles/lang-library/lx43-review/pool.tsv \
  --repos "$BARE" --fathom-lang "$FATHOM_LANG" --python "$PY313" --node "$NODE" --goparse "$GOPARSE" \
  --scratch "$S/b2" --out "$S/results.jsonl" [--only pool|corpus] [--workers N]
python3.13 aggregate.py "$S/results.jsonl" "$S/members.jsonl"
```

`$BARE` holds a bare clone of each pool repository named as the pool's repo column, and `$PINS` is the LX-3a
pins checkout `../lx3-check/prepare.py` writes.
