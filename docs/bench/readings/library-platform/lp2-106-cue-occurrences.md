# LP2-106: CUE occurrences, rename proof

Renaming exactly the ranges `fathom-lang occurrences` reports left `cue eval` succeeding
for 30 of 30 definitions, in every package that evaluated before.

## Instrument

`calibration/oracles/lang-library/lp2-106/rename.go`, run with CUE CLI v0.17.1.
The library parses with cuelang.org/go v0.16.1. For each name it copies the module,
rewrites the reported ranges to the name plus `Zzq`, and runs `cue eval` once per
package. As a control it renames only the declaration and stops at the first package
that fails.

The names are the first N, by SHA-256 of the module label and the name, among
definitions declared once in the module, outside `cue.mod`, in a package that
evaluates before the rename. N is 10, except 14 for netmeta, because the second
module has only 6 such names.

## Result

| Module | Repository | Pin | License | Packages evaluating | Names | Fail after rename | Control fails |
| --- | --- | --- | --- | ---: | ---: | ---: | ---: |
| cue | cue-lang/cue | `6d609d768f1686f9a3a2a20197cacdbb70e5c79d` | Apache-2.0 | 13 of 13 | 10 | 0 | 10 |
| ci (`internal/ci`) | cue-lang/cue | same | Apache-2.0 | 4 of 5 | 6 | 0 | 5 |
| netmeta | monogon/NetMeta | `b93a56d13f7333d5368f950f96faa7488f1719f2` | Apache-2.0 | 15 of 15 | 14 | 0 | 14 |

The one name whose control does not fail has a single range, so nothing reads it.

## Limits

- The two cue-lang/cue modules come from one repository. dagger/dagger at the
  development pool pin was tried first: none of its root packages evaluates with this CLI.
- A first run with a one-minute limit per `cue eval` reported failures in netmeta. They
  did not repeat with a five-minute limit. One package takes about 48 s on a busy machine.
- `occurrences` named 3 `.cue` files of the cue module as skipped. netmeta and ci had none.
