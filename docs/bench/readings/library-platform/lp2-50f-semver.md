# LP2-50f: the semver candidate of Go packages

Result: every bar is met. The definite share is 159 of 309, which is close to the floor of 0.50.

## Method

The oracle in `calibration/oracles/lang-library/lp2-50f` runs `fathom-lang review` and `golang.org/x/exp/apidiff` on the same two trees. It has its own `go.mod`. The `apidiff` version is the one that file pins.

Sample rule: twelve consecutive minor releases of each of eight modules, listed in `pins.json`. A package pair is one public package path in either release. Commands and `internal` packages are not compared. A changed surface is a pair where `apidiff` reports any change, or a package that only one release has.

```
cd calibration/oracles/lang-library/lp2-50f
go build -o DIR/oracle .
DIR/oracle -fathom DIR/fathom-lang -work DIR
```

`report.txt` is the summary. `pairs.jsonl` holds every pair with a changed surface, every definite answer and every pair that was not compared. The run used darwin/arm64.

## Bars

| Bar | Needed | Read |
|---|---|---|
| package pairs with a changed surface | 150 | 309 |
| incompatible under apidiff | 40 | 115 |
| compatible under apidiff | 40 | 194 |
| with a removed name | 30 | 41 |
| majors that are not incompatible, minors that are incompatible | 0 | 0 of 41 and 118 |
| removed names not found | 0 | 0 of 81 |
| definite share | 0.50 | 0.51 (159 of 309) |

## Answers on the 309 pairs

major 41, minor 118, unknown 141, none 9. The 9 `none` pairs are changes `apidiff` reports that the reading does not see. They count against the definite share.

## Unknown by reason

One pair can carry more than one reason.

| Reason | Pairs |
|---|---|
| exported-declaration-changed | 118 |
| dependency-changed | 45 |
| embedded-type | 21 |
| referenced-declaration-changed | 21 |
| exported-member-removed | 17 |
| import-unresolved | 9 |
| file-not-read | 1 |

## Bounds

- Two pairs of one module are missing. The checksum database did not serve one release of `github.com/prometheus/common` (v0.67.0).
- 11 package pairs did not type-check on one side and were not compared. `pairs.jsonl` names them as `not-compared`.
- `apidiff` read one build configuration. The reading covers all files, and a name whose every declaration is build-constrained is never read major.
- `dependency-changed` follows what a type holds by value, variable and constant values, variable types and `internal` types. In a changed package of the same tree it compares the name in use and all it names. In another module it compares the `go.mod` lines of the module that provides it.
- A function signature or a pointer field that names an alias in another package is not followed. A retargeted alias there is not seen.
- An unchanged package that imports a changed one is not followed further.
- `import-unresolved` means a package name differs from the name guessed from its import path.
- A nested module that splits a package off is not read.
- Eight modules are not every Go style. The bar is zero wrong answers on this sample and is not a proof.
