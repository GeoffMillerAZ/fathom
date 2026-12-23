# LP2-67b: interface changes against terraform validate

Date: 2026-12-23. Test: `TestInterfaceChangeAgreesWithTerraformValidate`. Verdict: the bar is met.

## Oracle

`calibration/oracles/lang-library/lp2-67b`, in its own Go module, with Terraform v1.17.3. Each release is cut to its
variable and output blocks. Every output value is null. Every validation block is dropped. A full caller sets every
input and reads every output. A minimal caller sets only the required inputs. A pair is asked only when the new cut
copy validates and both callers validate against the old one. Each breaking change is also applied alone to the old
release.

## Subjects

The full run read 5789 consecutive release pairs of 66 public projects. 3665 had an unchanged interface. 420 could
not be asked and 1704 were graded.

| Left out because | Pairs |
|---|---|
| The new cut copy does not validate | 268 |
| The old release fails its own callers | 108 |
| A file does not parse | 31 |
| config-inspect reports an error | 13 |

`releases.tsv` pins 200 of the graded pairs, from 57 projects, so that the file stays small. They were picked from
the answers of Terraform and a hash of the folder name, never from the answers of `DiffModuleInterface`. The pick is
all 10 pairs with a lost default, then the first 50 other pairs that fail a caller and the first 140 that pass both,
in the order of the SHA-256 of the new folder name. The list of all 5789 pairs is not committed.

To replay, from the oracle folder with a new folder `CORPUS`:

```
GOWORK=off go run . fetch releases.tsv CORPUS
GOWORK=off go run . grade TERRAFORM CORPUS CORPUS/pairs.tsv
FATHOM_LP2_67B_CORPUS=CORPUS go test ./pkg/lang/iac -run TestInterfaceChangeAgreesWithTerraformValidate
```

`TERRAFORM` and `CORPUS` are absolute paths.

## Result

| Measure | Bar | Pinned sample | Full run |
|---|---|---|---|
| Pairs with a changed interface | 150 | 200 | 1704 |
| Fail a caller | 40 | 60 | 316 |
| Pass both | 40 | 140 | 1388 |
| With a lost default | 10 | 10 | 10 |
| Read compatible | | 117 | 1135 |
| Read unknown | at most 0.40 | 42 (0.21) | 361 (0.21) |
| Partial | | 1 | 7 |
| Compatible pairs that fail a caller | 0 | 0 | 0 |

The test also held that every removal applied alone fails the full caller, that every lost default and new required
input applied alone fails the minimal caller, and that the breaking changes of each complete pair equal that list.

## Not proven

- The lost default count is exactly at the bar.
- Whether projects were added after an earlier partial grade was not recorded.
- Validation blocks are dropped from the oracle, so a changed validation is never checked. It reads unknown.
- Types are tried with one value each. A compatible read does not depend on it, because a changed type reads unknown.
- The release pairs run only when `FATHOM_LP2_67B_CORPUS` is set. Without it the test reads 12 hand-written pairs.
