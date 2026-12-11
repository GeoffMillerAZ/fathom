# LX-53b cost instrument

The timing of LX-53b N-B8 and N-B9: CPU time of the whole read of each pool
on one tree over the same on another. N-B9 times the tree with LX-3a over the
commit before it. N-B8 times the step 1 tree over the main it stands on.

- `main.go` is the driver. It reads through the public reader (`lang.New`,
  `Reader.Extract` on a whole file, the path `fathom-lang extract` reads
  through) and `tsengine.PooledModules`, both present on the trees it times,
  so it builds on a tree that predates it. One run
  is one process that reads every pool on one tree in one order:
  - before the first pool, one fixed file of each grammar, in no pool, read
    and left out of the timing, so the first load of a grammar stays out of
    both sides;
  - per pool: the warm-up set read again, outside the span, its CPU recorded
    as the pool's `rewarm_cpu_ns` and never in its figure (the grammar pool
    closes a module idle for `tsengine.PoolIdleClose`, two minutes of wall
    time); the bytes read and each file's sha256 checked; `runtime.GC()`;
    `tsengine.PooledModules()` recorded as `modules_at_span`, and the run
    refused if it is fewer than the run's grammars; then the span: process
    CPU (getrusage user+sys, every thread) and wall time over `Extract` of
    every file in the pool;
  - after the span: errors, incomplete reads, skips, dialect mismatches, the
    symbol count and a digest of the results.
- `cost.py run` copies `main.go` into `workspace/tmp/` of the tree under
  test (gitignored), builds it with that tree's module, removes the copy and
  runs the binary once in one order. The run record carries the tree's
  commit, which the binary's own VCS stamp must equal on a clean tree.
- `cost.py ratios` reads the run records against the orders file. Per pool
  and order, ratio = CPU(head) / CPU(base). The highest ratio of the orders
  governs. The trigger fires when any pool's governing ratio is over the
  line (default 1.10). Beside each ratio it reports both sides' CPU, the
  file count and, for a duplicate pool, its CPU over its partner's per order
  and side. It refuses, and does not read:
  - a run with an error, a skip, a dialect mismatch, a span that started
    with fewer modules than grammars, or a pool not rewarmed;
  - a record without its UTC `started_at` and `finished_at`;
  - an order not in the orders file, or an order of it without exactly one
    base and one head run;
  - sides of an order with different plans or files;
  - runs that differ in orders file, driver source, Go version, GOMAXPROCS
    or CPU count, or whose orders file is not the one given;
  - runs that overlap or do not follow the file's `schedule` by start time.
- `test_cost.py` holds the fixtures of that arithmetic, of each refusal and
  of the plan checks. `main_test.go` holds the driver's rewarm and module
  refusal.

Inputs, by digest in the record that reads them:

- pool files in the shape `{"pools": [{"pool", "subject", "perFile": [{"path",
  "dialect", "sha256"}]}]}`, the subjects checked out at their pins under one
  directory;
- an orders file `{"orders": {NAME: [pool, ...]}, "warmup": [{"dialect",
  "subject", "path", "sha256"}], "schedule": [{"side", "order"}, ...],
  "duplicates": [[pool, pool], ...]}`. Every order is a permutation of every pool
  given, and every dialect a pool holds has a warm-up file in no pool.

A pool file's `dialect` names the grammar (`typescript`, `tsx`, `javascript`).
The reader reads `.tsx` as its `typescript` dialect with the tsx grammar, so
the driver checks a `tsx` file against `typescript` (`READER_DIALECT`).

A pool added later, such as the Dockerfile files of N-C4, is one more pool
file, one more name in each order and a warm-up file for its grammar.

```sh
python3 cost.py run --tree TREE --pools POOLS.json --subjects SUBJECTS \
  --orders ORDERS.json --order A --bin-dir BIN --build-flags '-p 2' --out RUN.json
python3 cost.py ratios RUN-1.json ... RUN-6.json --orders ORDERS.json --base BASE --head HEAD
python3 -B test_cost.py
```
