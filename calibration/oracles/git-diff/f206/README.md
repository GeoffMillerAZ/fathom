# F206 LX-42 oracle run

`TestLX42F206Oracle` reads the preregistered pair file under its exact SHA-256 and writes
one JSON Lines receipt per first and second read. The original `TestLX42TreeDeltaOracle`
keeps its original manifest and environment. The new corpus test skips unless
`FATHOM_LX42_F205_MANIFEST` is set. Fixtures and native-expectation controls do not
invoke either corpus test.

The selected repository directory contains bare `<name>.git` stores at the registered Git
pins. Use `preflight.py MANIFEST REPOS TEMP CHECKOUT RECEIPT` after review and before the run.
It hydrates only the selected trees' missing blobs, checks both volumes, estimates the largest
pair with block rounding and entry overhead, and refuses when that allocation would cross
45 GiB. `CHECKOUT` is the exact reviewed harness checkout. `TEMP` is the dedicated ignored
workspace location that will also be the test process's `TMPDIR`.

After the pair record lands, the foreman accepts the exact harness and control receipts, and
the preregistration digest is recorded, run the single test under the lane lock and E8 with
these absolute paths:

- `FATHOM_LX42_F205_MANIFEST` points to the reviewed `f205-pairs.tsv`.
- `FATHOM_LX42_F205_REPOS` and `TMPDIR` point to the same directories as the disk receipt.
- `FATHOM_LX42_F205_DISK` points to that receipt.
- `FATHOM_LX42_F205_OUT` is a new run directory in the ignored workspace.

Run `go test -p 2 -race -count=1 -timeout 60m ./cmd/fathom-lang -run '^TestLX42F206Oracle$'`
with `GOMAXPROCS=4`. A disagreement or time-budget difference writes the summary before the
test returns failure. An instrument stop may leave only the started and completed pair ledgers.
Keep those receipts and have the foreman classify the result under F206 before any further run.
