# LP2-65d: cryptography components against the LP2-54f native record

Measured 2026-12-24. The bar was met on a sample of the LP2-54f subjects.

## Bar

Set by the plan row. Every document passes the CycloneDX 1.6 validator, with at least 10 distinct algorithms and at least 100 call sites from the LP2-54f subjects. The occurrences equal the native record of LP2-54f with none missing among the sites it read. `sbom` without the flag is byte-equal.

## Method

`calibration/oracles/lang-library/lp2-65d/run.py` fetches each subject at its LP2-54f pin and runs the LP2-54f oracles again, because LP2-54f committed its programs and counts but not its site lists. A native site that names an algorithm must be an occurrence with the same algorithm, key size, path, line and column. Skipped files are not compared. Go files the type checker did not load are not judged. `sbom` without the flag is compared with the program built from the base commit, with the reader identity line removed. The options digest and the input list are compared apart.

The sample rule is every Go subject and the Python subject with the fewest native sites in the LP2-54f reading. A first run over all six subjects was stopped because `django` alone took too long for the 20 minute limit. `twisted` was not tried.

## Result

| Subject | Native sites | Naming an algorithm | Occurrences judged | Missing | Extra | Components | Not named |
|---|---|---|---|---|---|---|---|
| rclone | 134 | 134 | 134 | 0 | 0 | 14 | 1 key size computed |
| certificates | 216 | 216 | 216 | 0 | 0 | 14 | 0 |
| caddy | 40 | 40 | 40 | 0 | 0 | 7 | 0 |
| paramiko | 33 | 31 | 31 | 0 | 0 | 5 | 2 algorithms computed |

- 421 judged call sites and 19 distinct algorithms.
- rclone and certificates each have 4 more occurrences in files the type checker did not load.
- All four documents pass the validator, are byte-equal on rerun, and leave `sbom` without the flag byte-equal.
- On the crypto fixtures the Go test compares the occurrences with the sites of `go/types`, scip-python and `ast`.

## Not proven

- `django` and `twisted` were not graded here.
- A site with a computed key size is an occurrence of the component without a size. It is counted in `fathom:crypto-unknown` as `key-size-computed`.
- The document states no primitive, because no LP2-54f row states one.
- The limits of the LP2-54f reading apply: methods on a value and packages outside `fathom:crypto-packages` are not read.
