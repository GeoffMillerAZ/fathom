# LX-53b cost instrument

The timing of LX-53b N-B8 and N-B9: CPU time of the whole read of each pool
on one tree over the same on another. N-B9 times the tree with LX-3a over the
commit before it. N-B8 times the step 1 tree over the main it stands on.

- `main.go` is the driver. It is self-contained against the public reader
  (`lang.New`, `Reader.Extract` on a whole file, the path `fathom-lang
  extract` reads through), so it builds on a tree that predates it. One run
  is one process that reads every pool on one tree in one order:
  - before the first pool, one fixed file of each grammar, in no pool, read
    and left out of the timing, so the first load of a grammar stays out of
    both sides;
  - per pool: read the bytes and check each file's sha256, `runtime.GC()`,
    then the span: process CPU (getrusage user+sys, every thread) and wall
    time over `Extract` of every file in the pool;
  - after the span: errors, incomplete reads, skips, dialect mismatches, the
    symbol count and a digest of the results.
- `cost.py run` copies `main.go` into `workspace/tmp/` of the tree under
  test (gitignored), builds it with that tree's module, removes the copy and
  runs the binary once in one order. The run record carries the tree's
  commit, which the binary's own VCS stamp must equal on a clean tree.
- `cost.py ratios` reads the run records. Per pool and order, ratio =
  CPU(head) / CPU(base). The highest ratio of the orders governs. The
  trigger fires when any pool's governing ratio is over the line (default
  1.10). A run with an error, a skip, a dialect mismatch or a side that read
  different files is refused, not read.
- `test_cost.py` holds the fixtures of that arithmetic and of the plan
  checks.

Inputs, by digest in the record that reads them:

- pool files in the shape `{"pools": [{"pool", "subject", "perFile": [{"path",
  "dialect", "sha256"}]}]}`, the subjects checked out at their pins under one
  directory;
- an orders file `{"orders": {NAME: [pool, ...]}, "warmup": [{"dialect",
  "subject", "path", "sha256"}]}`. Every order is a permutation of every pool
  given, and every dialect a pool holds has a warm-up file in no pool.

A pool file's `dialect` names the grammar (`typescript`, `tsx`, `javascript`).
The reader reads `.tsx` as its `typescript` dialect with the tsx grammar, so
the driver checks a `tsx` file against `typescript` (`READER_DIALECT`).

A pool added later, such as the Dockerfile files of N-C4, is one more pool
file, one more name in each order and a warm-up file for its grammar.

```sh
python3 cost.py run --tree TREE --pools POOLS.json --subjects SUBJECTS \
  --orders ORDERS.json --order A --bin-dir BIN --build-flags '-p 2' --out RUN.json
python3 cost.py ratios RUN-1.json ... RUN-6.json --base BASE --head HEAD
python3 -B test_cost.py
```
